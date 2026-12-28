// Package library is the sounds and music an edit can use: the ones that come
// with Studio, and the person's own, from the folders they chose. It knows
// what each may be used for, and copies the ones that are used into a project.
// It knows nothing of any editing app.
package library

import (
	"cmp"
	"context"
	"crypto/sha1"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	Effect = "effect"
	Music  = "music"

	// NotNoted is the licence of a person's own sound until they say.
	NotNoted = "Not noted"

	musicFrom  = 30.0 // seconds: one of the person's own that is this long, with nothing else said, is music
	mostFiles  = 20_000
	lookAgain  = time.Minute
	listName   = "list.json"
	givenName  = "Sounds"
	usedName   = "Sounds used.txt"
	savedName  = "sounds.json"
	lengthName = "sounds-seen.json"
)

// Sound is one sound or piece of music.
type Sound struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Kind    string  `json:"kind"`
	Group   string  `json:"group"`
	About   string  `json:"about,omitempty"`
	Seconds float64 `json:"seconds,omitempty"` // 0: not known yet
	Rate    int     `json:"rate,omitempty"`    // samples a second
	Own     bool    `json:"own"`               // the person's, and not one that comes with Studio
	Licence string  `json:"licence"`
	Free    bool    `json:"free"` // it may be used in anything, sold or not, with no credit
	Maker   string  `json:"maker,omitempty"`
	Source  string  `json:"source,omitempty"`
	Link    string  `json:"link,omitempty"`

	file  string // where it is: a path, or a name in the stock
	words string // where else to look for a word: its folders
}

// Entry is a line of a list.json, in the stock and in any pack of sounds that
// is put in one of the person's folders.
type Entry struct {
	File    string  `json:"file"` // from the folder the list is in
	Title   string  `json:"title"`
	Kind    string  `json:"kind"`
	Group   string  `json:"group"`
	About   string  `json:"about,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	Rate    int     `json:"rate,omitempty"`
	Licence string  `json:"licence"`
	Maker   string  `json:"maker,omitempty"`
	Source  string  `json:"source,omitempty"`
	Link    string  `json:"link,omitempty"`
}

//go:embed stock
var stockFiles embed.FS

// Stock is what comes with Studio.
var Stock = sync.OnceValue(func() []Sound {
	data, err := stockFiles.ReadFile("stock/" + listName)
	if err != nil {
		return nil
	}
	var list []Entry
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	all := make([]Sound, len(list))
	for i, e := range list {
		all[i] = e.sound()
		all[i].ID, all[i].file = "stock-"+slug(e.Title), "stock/"+e.File
	}
	return all
})

func (e Entry) sound() Sound {
	return Sound{Title: e.Title, Kind: e.Kind, Group: e.Group, About: e.About, Seconds: e.Seconds, Rate: e.Rate,
		Licence: e.Licence, Free: free(e.Licence), Maker: e.Maker, Source: e.Source, Link: e.Link}
}

func free(licence string) bool {
	l := strings.ToLower(licence)
	return strings.HasPrefix(l, "cc0") || strings.HasPrefix(l, "public domain")
}

func slug(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }), "-")
}

// Folder is one that Studio keeps up to date with.
type Folder struct {
	Path    string `json:"path"`
	Licence string `json:"licence,omitempty"` // what the person noted, for all in it that has nothing of its own
	Given   bool   `json:"given,omitempty"`   // Studio's own, for sounds that were handed to it
	Count   int    `json:"count"`
	Gone    bool   `json:"gone,omitempty"` // it can't be found now, like one on a drive that isn't plugged in
	Full    bool   `json:"full,omitempty"` // it holds more than Studio looks at
}

type saved struct {
	Folders  []Folder          `json:"folders"`
	Given    string            `json:"given,omitempty"`    // the licence of all that was handed over
	Licences map[string]string `json:"licences,omitempty"` // of one file that was handed over
}

type length struct {
	Size    int64   `json:"size"`
	At      int64   `json:"at"`
	Seconds float64 `json:"seconds,omitempty"` // 0: it can't be read
	Rate    int     `json:"rate,omitempty"`
}

// Library is the stock and the person's own, on one machine.
type Library struct {
	Dir string // the shared Studio folder

	mu      sync.Mutex
	own     []Sound
	folders []Folder
	looked  time.Time
	looking chan struct{} // closed when the look that is going on ends
	stale   bool          // something changed since that look began

	saving  sync.Mutex // held while the choices are changed
	copying sync.Mutex // held while a sound is copied or handed over
}

// Problem is something the person can put right.
type Problem string

func (p Problem) Error() string { return string(p) }

// Given is Studio's own folder, for sounds that were handed to it.
func (l *Library) Given() string { return filepath.Join(l.Dir, givenName) }

func (l *Library) read() (s saved, err error) {
	data, err := os.ReadFile(filepath.Join(l.Dir, savedName))
	if err == nil {
		err = json.Unmarshal(data, &s)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	if s.Licences == nil {
		s.Licences = map[string]string{}
	}
	return s, err
}

func (l *Library) change(do func(*saved) error) error {
	l.saving.Lock()
	defer l.saving.Unlock()
	s, err := l.read()
	if err != nil {
		return err // never write over choices that couldn't be read
	}
	if err := do(&s); err != nil {
		return err
	}
	if err := suite.WriteJSON(filepath.Join(l.Dir, savedName), s); err != nil {
		return err
	}
	l.mu.Lock()
	l.looked, l.stale = time.Time{}, true
	l.mu.Unlock()
	return nil
}

// AddFolder has Studio keep up to date with a folder. Adding one that is there
// already only changes what is noted about it.
func (l *Library) AddFolder(folder, licence string) error {
	folder, licence = filepath.Clean(folder), strings.TrimSpace(licence)
	if st, err := os.Stat(folder); err != nil || !st.IsDir() {
		return Problem("There's no folder at " + folder)
	}
	home, _ := os.UserHomeDir()
	if filepath.Dir(folder) == folder || home != "" && inside(home, folder) {
		return Problem("That's nearly everything on this computer. Choose the folder your sounds are in.")
	}
	if inside(folder, l.Dir) || inside(l.Dir, folder) {
		return Problem("Studio keeps its own files there. Choose the folder your sounds are in.")
	}
	return l.change(func(s *saved) error {
		for i := range s.Folders {
			if same(s.Folders[i].Path, folder) {
				if licence != "" {
					s.Folders[i].Licence = licence
				}
				return nil
			}
		}
		s.Folders = append(s.Folders, Folder{Path: folder, Licence: licence})
		return nil
	})
}

// DropFolder stops keeping up with one. Nothing in it is touched.
func (l *Library) DropFolder(folder string) error {
	return l.change(func(s *saved) error {
		n := len(s.Folders)
		s.Folders = slices.DeleteFunc(s.Folders, func(f Folder) bool { return same(f.Path, folder) })
		if len(s.Folders) == n {
			return Problem("That folder isn't on the list.")
		}
		return nil
	})
}

// Note keeps what the person says about a folder's licence.
func (l *Library) Note(folder, licence string) error {
	return l.change(func(s *saved) error {
		if folder == l.Given() {
			s.Given = strings.TrimSpace(licence)
			return nil
		}
		for i := range s.Folders {
			if same(s.Folders[i].Path, folder) {
				s.Folders[i].Licence = strings.TrimSpace(licence)
				return nil
			}
		}
		return Problem("That folder isn't on the list.")
	})
}

func same(a, b string) bool {
	if a == b {
		return true
	}
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	return err == nil && err2 == nil && os.SameFile(x, y)
}

// inside says whether path is folder, or in it.
func inside(path, folder string) bool {
	in, err := filepath.Rel(folder, path)
	return err == nil && filepath.IsLocal(in)
}

// Add keeps a sound that was handed over, under its own name, and says which
// it is. The same one twice is kept once.
func (l *Library) Add(name, licence string, from io.Reader) (Sound, error) {
	name = plainName(name)
	if !IsSound(name) {
		return Sound{}, Problem(name + " isn't a sound Studio can use. It takes WAV, AIFF, MP3, FLAC and M4A.")
	}
	l.copying.Lock()
	defer l.copying.Unlock()
	if err := os.MkdirAll(l.Given(), 0o755); err != nil {
		return Sound{}, err
	}
	tmp, err := os.CreateTemp(l.Given(), ".tmp-*"+filepath.Ext(name))
	if err != nil {
		return Sound{}, err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, from)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Sound{}, err
	}
	if _, _, err := measure(tmp.Name()); err != nil {
		return Sound{}, Problem(name + " can't be read as a sound. It may be damaged, or not what its name says.")
	}
	to, there, err := place(tmp.Name(), l.Given(), name)
	if err != nil {
		return Sound{}, err
	}
	if !there {
		if err := os.Rename(tmp.Name(), to); err != nil {
			return Sound{}, err
		}
		_ = os.Chmod(to, 0o644)
	}
	licence = strings.TrimSpace(licence)
	if err := l.change(func(s *saved) error {
		if licence != "" {
			s.Licences[filepath.Base(to)] = licence
		}
		return nil
	}); err != nil {
		return Sound{}, err
	}
	s := l.one(to, Folder{Path: l.Given(), Licence: licence, Given: true})
	s.Seconds, s.Rate, _ = measure(to)
	s.Kind = cmp.Or(s.Kind, kindOf(s))
	return s, nil
}

// plainName is a name that any system takes, and that can't lead elsewhere.
func plainName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, name)
	return strings.TrimLeft(strings.TrimRight(name, ". "), ". ")
}

// place finds where a file goes in a folder: under its name, or that name with
// a number if another file has it. There says that the very same one is there.
func place(from, folder, name string) (to string, there bool, err error) {
	ext := filepath.Ext(name)
	for n := 1; n < 1000; n++ {
		try := name
		if n > 1 {
			try = fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, ext), n, ext)
		}
		to = filepath.Join(folder, try)
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return to, false, nil
		} else if err != nil {
			return "", false, err
		}
		if alike(from, to) {
			return to, true, nil
		}
	}
	return "", false, Problem("There are too many files called " + name + " there.")
}

func alike(a, b string) bool {
	x, err := os.Stat(a)
	y, err2 := os.Stat(b)
	if err != nil || err2 != nil || x.Size() != y.Size() || !y.Mode().IsRegular() {
		return false
	}
	return sum(a) != "" && sum(a) == sum(b)
}

func sum(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha1.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ---- Looking through the folders

// Own gives the person's sounds. It looks again when the last time is a while
// ago, and waits for that only as long as ctx lasts: a folder in a cloud can be
// slow. Looking says that there may be more to come.
func (l *Library) Own(ctx context.Context) (list []Sound, folders []Folder, looking bool) {
	l.mu.Lock()
	if l.looking == nil && (l.stale || time.Since(l.looked) > lookAgain) {
		l.looking, l.stale = make(chan struct{}), false
		go l.look(l.looking)
	}
	wait := l.looking
	l.mu.Unlock()
	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.own), slices.Clone(l.folders), l.looking != nil || l.stale
}

// Again has the next Own look, however short ago the last time was.
func (l *Library) Again() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stale = true
}

func (l *Library) look(done chan struct{}) {
	defer func() {
		l.mu.Lock()
		l.looked, l.looking = time.Now(), nil
		l.mu.Unlock()
		close(done)
	}()
	s, err := l.read()
	if err != nil {
		return
	}
	keep := filepath.Join(l.Dir, lengthName)
	known, now := map[string]length{}, map[string]length{}
	if data, err := os.ReadFile(keep); err == nil {
		_ = json.Unmarshal(data, &known)
	}
	folders := append([]Folder{{Path: l.Given(), Licence: s.Given, Given: true}}, s.Folders...)
	var all []Sound
	infos := map[string]fs.FileInfo{}
	for i := range folders {
		f := &folders[i]
		f.Count = 0
		if st, err := os.Stat(f.Path); err != nil || !st.IsDir() {
			f.Gone = !f.Given
			for path, was := range known { // so it needn't all be read again once it is back
				if inside(path, f.Path) {
					now[path] = was
				}
			}
			continue
		}
		lists := map[string]map[string]Entry{}
		_ = filepath.WalkDir(f.Path, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if path != f.Path && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if entries := readList(filepath.Join(path, listName)); entries != nil {
					lists[path] = entries
				}
				return nil
			}
			if !IsSound(path) || !d.Type().IsRegular() {
				return nil
			}
			if _, twice := infos[path]; twice {
				return nil
			}
			if len(infos) >= mostFiles {
				f.Full = true
				return fs.SkipAll
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			infos[path] = info
			f.Count++
			one := l.one(path, *f)
			if f.Given {
				one.setLicence(s.Licences[d.Name()])
			}
			for in, entries := range lists {
				if rel, err := filepath.Rel(in, path); err == nil {
					if e, ok := entries[filepath.ToSlash(rel)]; ok {
						one = e.over(one)
					}
				}
			}
			if was, ok := known[path]; ok && was.Size == info.Size() && was.At == info.ModTime().UnixMilli() {
				one.Seconds, one.Rate = was.Seconds, was.Rate
				now[path] = was
			}
			all = append(all, one)
			return nil
		})
	}
	show := func() {
		list := make([]Sound, 0, len(all))
		for _, s := range all {
			if was, ok := now[s.file]; ok && was.Seconds == 0 {
				continue // it was read, and there is no sound in it
			}
			s.Kind = cmp.Or(s.Kind, kindOf(s))
			list = append(list, s)
		}
		l.mu.Lock()
		l.own, l.folders = list, folders
		l.mu.Unlock()
	}
	show() // the names are there at once. How long each is can take a while
	fresh := 0
	for i := range all {
		s := &all[i]
		info := infos[s.file]
		if _, ok := now[s.file]; ok || onlineOnly(info) {
			continue
		}
		s.Seconds, s.Rate, _ = measure(s.file)
		now[s.file] = length{Size: info.Size(), At: info.ModTime().UnixMilli(), Seconds: s.Seconds, Rate: s.Rate}
		if fresh++; fresh%500 == 0 {
			show()
			_ = suite.WriteJSON(keep, now)
		}
	}
	show()
	if fresh > 0 || len(now) != len(known) {
		_ = suite.WriteJSON(keep, now)
	}
}

func readList(path string) map[string]Entry {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 8<<20 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var list []Entry
	if json.Unmarshal(data, &list) != nil { // some other program's list
		return nil
	}
	all := map[string]Entry{}
	for _, e := range list {
		if e.File != "" && e.Title != "" {
			all[cleanEntry(e.File)] = e
		}
	}
	return all
}

func cleanEntry(file string) string { return path.Clean(strings.ReplaceAll(file, `\`, "/")) }

// over puts what a pack says about a file on what the file itself shows.
func (e Entry) over(s Sound) Sound {
	p := e.sound()
	p.ID, p.Own, p.file, p.words = s.ID, true, s.file, s.words
	p.Seconds, p.Rate = s.Seconds, s.Rate
	p.Group = cmp.Or(p.Group, s.Group)
	if p.Kind != Effect && p.Kind != Music {
		p.Kind = ""
	}
	if p.Licence == "" {
		p.Licence, p.Free = s.Licence, s.Free
	}
	if !strings.HasPrefix(p.Link, "https://") {
		p.Link = ""
	}
	return p
}

// one is a file as it shows itself: by its name and the folder it is in.
func (l *Library) one(file string, f Folder) Sound {
	h := sha1.Sum([]byte(file))
	name := filepath.Base(file)
	s := Sound{ID: "own-" + hex.EncodeToString(h[:6]), Title: titleOf(name), Own: true, Group: filepath.Base(filepath.Dir(file)), file: file}
	if f.Given {
		s.Group = "Given to Studio"
	}
	if in, err := filepath.Rel(filepath.Dir(f.Path), filepath.Dir(file)); err == nil && !f.Given {
		s.words = in
	}
	s.setLicence(f.Licence)
	return s
}

func (s *Sound) setLicence(licence string) {
	if s.Licence == "" || licence != "" {
		s.Licence = cmp.Or(licence, NotNoted)
		s.Free = free(s.Licence)
	}
}

func titleOf(name string) string {
	t := strings.TrimSuffix(name, filepath.Ext(name))
	if !strings.Contains(t, " ") {
		t = strings.NewReplacer("_", " ", "-", " ").Replace(t)
	}
	return cmp.Or(strings.Join(strings.Fields(t), " "), name)
}

func kindOf(s Sound) string {
	for _, w := range words(s.words + " " + s.Group) {
		if w == "music" || w == "song" || w == "track" || w == "soundtrack" {
			return Music
		}
		if w == "sfx" || w == "effect" || w == "foley" || w == "ambience" {
			return Effect
		}
	}
	if s.Seconds >= musicFrom {
		return Music
	}
	return Effect
}

// ---- Using one

// Get finds a sound by its id.
func (l *Library) Get(ctx context.Context, id string) (Sound, bool) {
	if strings.HasPrefix(id, "stock-") {
		i := slices.IndexFunc(Stock(), func(s Sound) bool { return s.ID == id })
		if i < 0 {
			return Sound{}, false
		}
		return Stock()[i], true
	}
	l.mu.Lock()
	own := slices.Clone(l.own)
	l.mu.Unlock()
	for {
		if i := slices.IndexFunc(own, func(s Sound) bool { return s.ID == id }); i >= 0 {
			return own[i], true
		}
		var looking bool
		if own, _, looking = l.Own(ctx); !looking || ctx.Err() != nil {
			i := slices.IndexFunc(own, func(s Sound) bool { return s.ID == id })
			if i < 0 {
				return Sound{}, false
			}
			return own[i], true
		}
	}
}

// Open gives a sound's own bytes, its file's name and when it was changed.
func (l *Library) Open(s Sound) (io.ReadSeekCloser, string, time.Time, error) {
	if !s.Own {
		f, err := stockFiles.Open(s.file)
		if err != nil {
			return nil, "", time.Time{}, err
		}
		return f.(io.ReadSeekCloser), path.Base(s.file), time.Time{}, nil
	}
	f, err := os.Open(s.file)
	if err != nil {
		return nil, "", time.Time{}, Problem(s.Title + " has moved or gone. It was at " + s.file)
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = errNotSound
	}
	if err != nil {
		f.Close()
		return nil, "", time.Time{}, err
	}
	return f, filepath.Base(s.file), st.ModTime(), nil
}

// Into copies a sound into the Sounds folder of a project's folder, so that
// the edit keeps it whatever happens to the first one, and notes its licence
// beside it. One that is there already is used again.
func (l *Library) Into(ctx context.Context, id, folder string) (Sound, string, error) {
	s, ok := l.Get(ctx, id)
	if !ok {
		return s, "", Problem("There's no sound with the id " + id + ". find_sounds lists them.")
	}
	l.copying.Lock()
	defer l.copying.Unlock()
	from, name, _, err := l.Open(s)
	if err != nil {
		return s, "", err
	}
	defer from.Close()
	to := filepath.Join(folder, givenName)
	if err := os.MkdirAll(to, 0o755); err != nil {
		return s, "", err
	}
	if !s.Own {
		name = plainName(s.Title) + filepath.Ext(name)
	}
	tmp, err := os.CreateTemp(to, ".tmp-*"+filepath.Ext(name))
	if err != nil {
		return s, "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, from)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return s, "", err
	}
	if s.Seconds == 0 { // it was only in the cloud until now
		if s.Seconds, s.Rate, err = measure(tmp.Name()); err != nil {
			return s, "", Problem(s.Title + " can't be read as a sound.")
		}
	}
	file, there, err := place(tmp.Name(), to, name)
	if err != nil {
		return s, "", err
	}
	if !there {
		_ = os.Chmod(tmp.Name(), 0o644)
		if err := os.Rename(tmp.Name(), file); err != nil {
			return s, "", err
		}
	}
	return s, file, note(filepath.Join(to, usedName), filepath.Base(file), s)
}

func note(list, name string, s Sound) error {
	old, err := os.ReadFile(list)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if len(old) == 0 {
		old = []byte("The sounds and music used in this project, and what each may be used for.\r\nCC0 and public domain are free for anything, with no credit needed. Check any that say \"" + NotNoted + "\" before you publish.\r\n")
	}
	line := name + ": " + s.Licence
	if s.Maker != "" {
		line += ". By " + s.Maker
	}
	if s.Source != "" {
		line += ". From " + s.Source
	}
	if s.Link != "" {
		line += ", " + s.Link
	}
	kept := slices.DeleteFunc(strings.Split(strings.TrimRight(string(old), "\r\n"), "\r\n"), func(was string) bool { return strings.HasPrefix(was, name+": ") })
	return suite.WriteFile(list, []byte(strings.Join(append(kept, line), "\r\n")+"\r\n"))
}
