package suite

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

type fields = map[string]json.RawMessage

// ReadShared reads such a file.
func ReadShared(path string, v any) error { return readFile(path, v) }

// ChangeShared changes one part of a file all the apps share: it takes the
// lock, reads the file again, keeps whatever it doesn't know, and saves in one
// step. A damaged file is left alone.
func ChangeShared(path string, change func(fields) error) error {
	return changeLocked(path, change, false)
}

// replaceShared does the same, but starts again from nothing if the file is
// damaged. It is for a person putting something right.
func replaceShared(path string, change func(fields) error) error {
	return changeLocked(path, change, true)
}

func changeLocked(path string, change func(fields) error, startAgain bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// The lock is on a file beside it, because saving replaces the file itself.
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close() // also lets go of the lock
	if err := lockFile(lock); err != nil {
		return err
	}
	f := fields{}
	if err := readFile(path, &f); err != nil && !errors.Is(err, fs.ErrNotExist) {
		if !startAgain {
			return errors.New(filepath.Base(path) + " can't be read, so it wasn't changed")
		}
		f = fields{}
	}
	if f == nil {
		f = fields{}
	}
	version := 1
	if v, ok := f["version"]; ok && json.Unmarshal(v, &version) != nil || version > 1 {
		return errors.New(filepath.Base(path) + " was made by a newer version. Update the hub")
	}
	f["version"] = json.RawMessage("1")
	if err := change(f); err != nil {
		return err
	}
	return WriteJSON(path, f)
}

// Theme is the colours every app uses, or "" if nobody has chosen.
func Theme(dir string) string {
	var s struct {
		Theme string `json:"theme"`
	}
	readFile(filepath.Join(dir, "settings.json"), &s)
	return s.Theme
}

func SetTheme(dir, theme string) error {
	return ChangeShared(filepath.Join(dir, "settings.json"), func(f fields) (err error) {
		f["theme"], err = json.Marshal(theme)
		return err
	})
}

// Premiere is the year of the Premiere the person edits with, or 0 if nobody
// has said. It is about the computer they edit on, not this machine.
func Premiere(dir string) int {
	var s struct {
		Editors struct {
			Premiere json.RawMessage `json:"premiere"`
		} `json:"editors"`
	}
	year := 0
	readFile(filepath.Join(dir, "settings.json"), &s)
	if json.Unmarshal(s.Editors.Premiere, &year) != nil || !PremiereYear(year) {
		return 0
	}
	return year
}

func PremiereYear(year int) bool { return year >= 2020 && year <= 2099 }

// SetPremiere saves the year, or takes it away if it is 0.
func SetPremiere(dir string, year int) error {
	return ChangeShared(filepath.Join(dir, "settings.json"), func(f fields) (err error) {
		editors := fields{}
		if raw, ok := f["editors"]; ok && json.Unmarshal(raw, &editors) != nil {
			return errors.New("settings.json can't be read, so it wasn't changed")
		}
		if editors == nil {
			editors = fields{}
		}
		if delete(editors, "premiere"); year != 0 {
			if editors["premiere"], err = json.Marshal(year); err != nil {
				return err
			}
		}
		f["editors"], err = json.Marshal(editors)
		return err
	})
}

// ShootFolders are the folders on this machine that shoots are kept in. One
// that isn't there now, such as an unplugged drive, is still listed.
func ShootFolders(dir string) []string {
	var s struct {
		Folders []string `json:"folders"`
	}
	readFile(filepath.Join(dir, "shoots.json"), &s)
	return slices.DeleteFunc(s.Folders, func(f string) bool { return !filepath.IsAbs(f) })
}

// ChangeShootFolders adds one folder and removes another. Either can be "". One that is removed is noted, so that the app that
// keeps its shoots there doesn't put it back by itself.
func ChangeShootFolders(dir, add, remove string) error {
	return ChangeShared(filepath.Join(dir, "shoots.json"), func(f fields) (err error) {
		folders, removed := []string{}, []string{}
		for key, into := range map[string]*[]string{"folders": &folders, "removed": &removed} {
			if raw, ok := f[key]; ok && json.Unmarshal(raw, into) != nil {
				return errors.New("shoots.json can't be read, so it wasn't changed")
			}
		}
		removed = slices.DeleteFunc(removed, func(x string) bool { return x == add || x == remove })
		if remove != "" {
			removed = append(removed, remove)
		}
		if f["removed"], err = json.Marshal(removed); err != nil {
			return err
		}
		folders = slices.DeleteFunc(folders, func(x string) bool { return x == remove })
		if add != "" && !slices.Contains(folders, add) {
			folders = append(folders, add)
		}
		f["folders"], err = json.Marshal(folders)
		return err
	})
}

// Exists says whether a folder is there right now.
func Exists(folder string) bool {
	info, err := os.Stat(folder)
	return err == nil && info.IsDir()
}

// ProjectsPlace is the folder new projects' own folders are made in, if one was chosen: "" when none was, and they go
// where the prompter has always kept them. PiPrompter reads the same line (its projectfolder.py).
func ProjectsPlace(dir string) string {
	var s struct {
		Projects string `json:"projects"`
	}
	readFile(filepath.Join(dir, "shoots.json"), &s)
	if !filepath.IsAbs(s.Projects) {
		return ""
	}
	return filepath.Clean(s.Projects)
}

// KnowsProjectsPlace is whether the prompter on this machine looks for projects in the place chosen here. One from before
// it did keeps making them in its own Projects folder, so no place is chosen until it has said so in shoots.json.
func KnowsProjectsPlace(dir string) bool {
	var s struct {
		Known bool `json:"projects_known"`
	}
	readFile(filepath.Join(dir, "shoots.json"), &s)
	return s.Known
}

// SetProjectsPlace chooses where new projects' folders are made, and has that folder looked through for recordings.
// Nothing that is there already is moved.
func SetProjectsPlace(dir, place string) error {
	if !filepath.IsAbs(place) {
		return errors.New("the place for projects has to be a whole path")
	}
	place = filepath.Clean(place)
	if err := ChangeShootFolders(dir, place, ""); err != nil {
		return err
	}
	return ChangeShared(filepath.Join(dir, "shoots.json"), func(f fields) (err error) {
		f["projects"], err = json.Marshal(place)
		return err
	})
}
