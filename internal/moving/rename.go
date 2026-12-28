package moving

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

// ErrOtherDisk is Rename's answer when the two places are on different disks: the folder has to be copied there.
var ErrOtherDisk = errors.New("the two places are on different disks")

// record is the name of the note Rename leaves in the folder it keeps old files in, which PutBack reads.
const record = "renamed.json"

// Kept is one file whose text was changed, and where the file as it was is kept.
type Kept struct {
	File   string `json:"file"`   // where the file is now
	Was    string `json:"was"`    // where it was, if the rename moved it too
	Copy   string `json:"copy"`   // the file as it was, by its name in the folder of old files
	Places int    `json:"places"` // how many mentions of the old place were changed in it
}

// Renamed is what a rename did, and all that is needed to put it back.
type Renamed struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Keep   string `json:"keep"`             // the folder the old files are in
	Copied bool   `json:"copied,omitempty"` // the folder was copied to another disk by someone else: only others' files were changed
	Files  []Kept `json:"files"`
	Places int    `json:"places"`
}

// media are files that are never text, and can be very large: they are not opened to look for the folder's name.
var media = map[string]bool{}

func init() {
	for _, ext := range strings.Fields(".mp4 .mov .mxf .mts .m2ts .avi .mkv .webm .braw .r3d .crm .insv .lrv .thm " +
		".wav .mp3 .aac .m4a .flac .aif .aiff .ogg .opus .jpg .jpeg .png .gif .tif .tiff .webp .heic .dng .arw .cr2 .cr3 " +
		".psd .pdf .zip .7z .gz .cfa .pek .ims .mcdb .prmdc2 .cube .ttf .otf .exe .dll .lock") {
		media[ext] = true
	}
}

// texts gives each file under a folder that could name another folder in its text. Folders whose names begin with a
// dot are passed by, as the apps pass them by, and so is the folder skip.
func texts(root, skip string, each func(path string, info fs.FileInfo) error) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil // a folder that can't be read names nothing we can change
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || skip != "" && path == skip) {
				return filepath.SkipDir
			}
			return nil
		}
		// A Premiere project's older copies are called name.prproj.backup-date: text too
		if media[strings.ToLower(filepath.Ext(path))] && !strings.Contains(strings.ToLower(d.Name()), ".prproj") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > biggest {
			return nil
		}
		return each(path, info)
	})
}

// Rename gives a folder another name or place on the same disk, without copying what is in it, and changes every
// mention of its old place to the new one: in its own files, and in the files under each folder of others, which are
// the places where something may point into it (a project that uses a recording kept in another). The folder to mustn't
// be there yet. Each file whose text is changed is first copied as it was into the new folder keep, with a note of what
// was done, so that PutBack can undo all of it. Nothing is changed if anything is in the way.
func Rename(from, to, keep string, others []string) (Renamed, error) {
	from, to = filepath.Clean(from), filepath.Clean(to)
	r := Renamed{From: from, To: to, Keep: keep, Files: []Kept{}}
	if info, err := os.Stat(from); err != nil || !info.IsDir() {
		return r, fmt.Errorf("there's no folder at %s", from)
	}
	// Only a change of capitals is the same folder to Windows and most Macs, and is still a rename
	if _, err := os.Lstat(to); err == nil && !sameFile(from, to) {
		return r, fmt.Errorf("there's already something at %s", to)
	}
	if rel, err := filepath.Rel(from, to); err == nil && rel != "." && filepath.IsLocal(rel) {
		return r, errors.New("a folder can't be put inside itself")
	}
	if info, err := os.Stat(filepath.Dir(to)); err != nil || !info.IsDir() {
		return r, fmt.Errorf("there's no folder at %s", filepath.Dir(to))
	}
	return repoint(r, true, others, func() error {
		err := rename(from, to)
		if err != nil && (errors.Is(err, syscall.EXDEV) || otherDisk(err)) {
			return ErrOtherDisk
		}
		return err
	})
}

// Repoint is for a folder that was copied to another disk with Copy, which changed the copy's own files: it changes the
// mentions of the old place in the files of others, as Rename does, keeping each as it was in keep. PutBack undoes it,
// and leaves the two folders to the one who copied.
func Repoint(from, to, keep string, others []string) (Renamed, error) {
	from, to = filepath.Clean(from), filepath.Clean(to)
	return repoint(Renamed{From: from, To: to, Keep: keep, Copied: true, Files: []Kept{}}, false, others, func() error { return nil })
}

func repoint(r Renamed, own bool, others []string, act func() error) (Renamed, error) {
	from, to, keep := r.From, r.To, r.Keep
	if _, err := os.Lstat(keep); err == nil {
		return r, fmt.Errorf("there's already something at %s", keep)
	}

	// What will be written, worked out before anything is touched
	type change struct {
		path string // where the file is now
		mode fs.FileMode
		raw  []byte // as it is
		out  []byte // as it will be
		n    int
	}
	var changes []change
	seen := map[string]bool{}
	look := func(path string, info fs.FileInfo) error {
		if seen[path] {
			return nil
		}
		seen[path] = true
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		t, ok := read(raw, path)
		if !ok {
			return nil
		}
		var n int
		if t.data, n = Swap(t.data, from, to, t.kind); n == 0 {
			return nil
		}
		if t.gz && inPacked(t.data, from) {
			return fmt.Errorf("%s names the folder in a way that can't be changed safely", path)
		}
		out, err := t.written()
		if err != nil {
			return err
		}
		changes = append(changes, change{path, info.Mode().Perm(), raw, out, n})
		return nil
	}
	if own {
		if err := texts(from, "", look); err != nil {
			return r, err
		}
	}
	for _, other := range others {
		other = filepath.Clean(other)
		if _, err := os.Stat(other); err != nil {
			continue
		}
		// Neither the folder itself nor its copy: the first is done above or stays as it was, the second is right already
		if err := texts(other, from, func(path string, info fs.FileInfo) error {
			if _, in := Under(path, to, to); in && !own {
				return nil
			}
			return look(path, info)
		}); err != nil {
			return r, err
		}
	}

	// The files as they are, kept first
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return r, err
	}
	for i, c := range changes {
		k := Kept{Copy: strconv.Itoa(i+1) + " " + filepath.Base(c.path), Places: c.n}
		k.File, k.Was = c.path, ""
		if now, in := Under(c.path, from, to); in {
			k.File, k.Was = now, c.path
		}
		if err := os.WriteFile(filepath.Join(keep, k.Copy), c.raw, 0o644); err != nil {
			os.RemoveAll(keep)
			return r, err
		}
		r.Files = append(r.Files, k)
		r.Places += c.n
	}
	if err := note(r); err != nil {
		os.RemoveAll(keep)
		return r, err
	}

	if err := act(); err != nil {
		os.RemoveAll(keep)
		return r, err
	}
	for i, c := range changes {
		if err := replace(r.Files[i].File, c.out, c.mode); err != nil {
			// Half changed is worse than not changed: everything goes back as it was
			if back := PutBack(keep); back != nil {
				return r, fmt.Errorf("%w, and it couldn't all be put back: %v. The files as they were are in %s", err, back, keep)
			}
			return r, err
		}
	}
	return r, nil
}

// PutBack undoes a rename (or a Repoint) from the folder of old files it left: the folder gets its old name and place, each changed
// file is as it was, and the folder of old files goes. It does nothing it can't finish safely: if the old place has
// been taken since, it says so and changes nothing.
func PutBack(keep string) error {
	raw, err := os.ReadFile(filepath.Join(keep, record))
	if err != nil {
		return fmt.Errorf("there's nothing to put back in %s", keep)
	}
	var r Renamed
	if err := json.Unmarshal(raw, &r); err != nil || r.From == "" || r.To == "" {
		return fmt.Errorf("the note in %s can't be read", keep)
	}
	_, gone := os.Lstat(r.From)
	if r.Copied {
		// The two folders are the copier's to change round
	} else if _, err := os.Stat(r.To); err == nil {
		if gone == nil && !sameFile(r.From, r.To) {
			return fmt.Errorf("there's already something at %s", r.From)
		}
		if err := rename(r.To, r.From); err != nil {
			return err
		}
	} else if gone != nil {
		return fmt.Errorf("the folder is at neither %s nor %s", r.To, r.From)
	}
	var failed []string
	for _, k := range r.Files {
		was := k.Was
		if was == "" {
			was = k.File
		}
		old, err := os.ReadFile(filepath.Join(keep, k.Copy))
		if err == nil {
			err = replace(was, old, 0o644)
		}
		if err != nil {
			failed = append(failed, was)
		}
	}
	if len(failed) > 0 {
		slices.Sort(failed)
		return fmt.Errorf("these couldn't be put back as they were, and are still kept in %s: %s", keep, strings.Join(failed, ", "))
	}
	return os.RemoveAll(keep)
}

// Read gives what a rename did, from the folder of old files it left.
func Read(keep string) (Renamed, error) {
	var r Renamed
	raw, err := os.ReadFile(filepath.Join(keep, record))
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(raw, &r)
}

func note(r Renamed) error {
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.Keep, record), out, 0o644)
}

// rename moves a folder. Where only the capitals of the last name change, it goes by way of another name, as Windows
// and a Mac take the two for one folder.
func rename(from, to string) error {
	if from != to && filepath.Dir(from) == filepath.Dir(to) && strings.EqualFold(filepath.Base(from), filepath.Base(to)) && sameFile(from, to) {
		between := from + ".renaming"
		if err := os.Rename(from, between); err != nil {
			return err
		}
		if err := os.Rename(between, to); err != nil {
			os.Rename(between, from)
			return err
		}
		return nil
	}
	return os.Rename(from, to)
}

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// otherDisk is whether a rename failed because Windows won't move a folder to another drive.
func otherDisk(err error) bool {
	var no syscall.Errno
	return runtime.GOOS == "windows" && errors.As(err, &no) && uintptr(no) == 17 // ERROR_NOT_SAME_DEVICE
}

// replace writes a file whole or not at all, keeping the name it has.
func replace(path string, data []byte, mode fs.FileMode) error {
	tmp := path + ".moving"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// InUse is whether a rename or a write failed because a program has the folder, or a file in it, open: Windows won't
// rename what is open. Nothing was changed by a rename that failed so.
func InUse(err error) bool {
	var no syscall.Errno
	return errors.Is(err, fs.ErrPermission) || runtime.GOOS == "windows" && errors.As(err, &no) && (uintptr(no) == 32 || uintptr(no) == 5)
}
