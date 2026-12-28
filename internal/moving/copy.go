package moving

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// biggest is the largest file that is read for mentions of the folder. Footage is far larger, and names no folder.
const biggest = 300 << 20

// Link is a file in the folder that points at another.
type Link struct {
	File string `json:"file"` // the file that points, under the folder
	At   string `json:"at"`   // what it points at, under the folder
}

// Report is what copying a folder did, and what was found when the copy was checked.
type Report struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Files   int            `json:"files"`
	Bytes   int64          `json:"bytes"`
	Changed map[string]int `json:"changed"` // each file whose text was changed, and in how many places
	Places  int            `json:"places"`
	Links   int            `json:"links"`   // how many of those places point at a file, all of which are there
	Left    []string       `json:"left"`    // files of the copy that still name the old folder
	Broken  []Link         `json:"broken"`  // points at a file the copy hasn't got, though the old folder has
	Already []Link         `json:"already"` // pointed at a file that wasn't there before either
	Packed  []string       `json:"packed"`  // Premiere projects that name the old folder inside packed data, which can't be changed
	Passed  []string       `json:"passed"`  // what wasn't copied: links to other places
}

// Good is whether the copy can take the old folder's place: every file came, and nothing in it points at the old one.
func (r Report) Good() bool { return len(r.Left)+len(r.Broken)+len(r.Packed) == 0 }

// text is a file's text as it is read, and how to write it back the way it was kept.
type text struct {
	data  []byte
	kind  Kind
	gz    bool
	wide  binary.ByteOrder // UTF-16, with its mark
	utf8m bool             // UTF-8 with a mark
}

// read gives a file's text, or false if it isn't text: footage, a picture, sound.
func read(raw []byte, name string) (text, bool) {
	t := text{data: raw}
	// A Premiere project, or a copy of one kept beside it under a longer name, is its text packed small
	if bytes.HasPrefix(raw, []byte{0x1f, 0x8b}) && strings.Contains(strings.ToLower(filepath.Base(name)), ".prproj") {
		z, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return t, false
		}
		data, err := io.ReadAll(z)
		if err != nil {
			return t, false
		}
		t.data, t.gz = data, true
	}
	switch {
	case bytes.HasPrefix(t.data, []byte{0xff, 0xfe}):
		t.wide = binary.LittleEndian
	case bytes.HasPrefix(t.data, []byte{0xfe, 0xff}):
		t.wide = binary.BigEndian
	case bytes.HasPrefix(t.data, []byte{0xef, 0xbb, 0xbf}):
		t.utf8m, t.data = true, t.data[3:]
	}
	if t.wide != nil {
		body := t.data[2:]
		units := make([]uint16, len(body)/2)
		for i := range units {
			units[i] = t.wide.Uint16(body[2*i:])
		}
		t.data = []byte(string(utf16.Decode(units)))
	} else if bytes.IndexByte(t.data[:min(len(t.data), 8192)], 0) >= 0 {
		return t, false
	}
	switch start := bytes.TrimLeft(t.data[:min(len(t.data), 256)], " \t\r\n"); {
	case strings.EqualFold(filepath.Ext(name), ".json"):
		t.kind = JSON
	case bytes.HasPrefix(start, []byte("<")):
		t.kind = XML
	case (bytes.HasPrefix(start, []byte("{")) || bytes.HasPrefix(start, []byte("["))) && json.Valid(t.data):
		t.kind = JSON
	}
	return t, true
}

// written gives the text back in the form the file was kept in.
func (t text) written() ([]byte, error) {
	data := t.data
	if t.wide != nil {
		units := utf16.Encode([]rune(string(data)))
		data = make([]byte, 2+2*len(units))
		t.wide.PutUint16(data, 0xfeff)
		for i, u := range units {
			t.wide.PutUint16(data[2+2*i:], u)
		}
	} else if t.utf8m {
		data = append([]byte{0xef, 0xbb, 0xbf}, data...)
	}
	if !t.gz {
		return data, nil
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	if _, err := z.Write(data); err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

var packed = regexp.MustCompile(`>\s*([A-Za-z0-9+/][A-Za-z0-9+/\s]{38,}={0,2})\s*<`)

// inPacked is whether a Premiere project names the folder inside data it keeps packed, where it can't be changed safely.
func inPacked(data []byte, folder string) bool {
	root := tidy(folder)
	units := utf16.Encode([]rune(string(root)))
	wide := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(wide[2*i:], u)
	}
	lower := func(b []byte) []byte { return bytes.ReplaceAll(bytes.ToLower(b), []byte("/"), []byte(`\`)) }
	root, wide = lower(root), bytes.ReplaceAll(bytes.ToLower(wide), []byte{'/', 0}, []byte{'\\', 0})
	for _, m := range packed.FindAllSubmatch(data, -1) {
		raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(string(m[1])), ""))
		if err != nil {
			continue
		}
		if low := bytes.ToLower(raw); bytes.Contains(lower(raw), root) || bytes.Contains(bytes.ReplaceAll(low, []byte{'/', 0}, []byte{'\\', 0}), wide) {
			return true
		}
	}
	return false
}

// Copy copies the folder from into the new folder dest, which mustn't be there yet, changing each mention of from in
// its files to the folder final: the place the copy will be known by, which is dest unless it is renamed afterwards.
// Then it checks the copy. Nothing in from is changed, and dest is left as it is whatever the check finds: the one who
// asked decides by the report. progress is told the bytes done so far.
func Copy(ctx context.Context, from, dest, final string, progress func(done int64)) (Report, error) {
	r := Report{From: from, To: final, Changed: map[string]int{}, Left: []string{}, Broken: []Link{}, Already: []Link{}, Packed: []string{}, Passed: []string{}}
	if info, err := os.Stat(from); err != nil || !info.IsDir() {
		return r, fmt.Errorf("there's no folder at %s", from)
	}
	if _, err := os.Lstat(dest); err == nil {
		return r, fmt.Errorf("there's already something at %s", dest)
	}
	if rel, err := filepath.Rel(from, dest); err == nil && !strings.HasPrefix(rel, "..") {
		return r, errors.New("a folder can't be copied into itself")
	}
	if err := os.Mkdir(dest, 0o755); err != nil {
		return r, err
	}
	type pointing struct {
		file string
		at   []string
	}
	var points []pointing
	err := filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, path)
		if rel == "." {
			return nil
		}
		to := filepath.Join(dest, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.Mkdir(to, 0o755)
		case !info.Mode().IsRegular():
			r.Passed = append(r.Passed, filepath.ToSlash(rel))
			return nil
		}
		r.Files++
		r.Bytes += info.Size()
		changed := false
		if info.Size() <= biggest {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if t, ok := read(raw, rel); ok {
				var n int
				if t.data, n = Swap(t.data, from, final, t.kind); n > 0 {
					out, err := t.written()
					if err != nil {
						return err
					}
					if err := os.WriteFile(to, out, info.Mode().Perm()); err != nil {
						return err
					}
					changed = true
					r.Changed[filepath.ToSlash(rel)] = n
					r.Places += n
					points = append(points, pointing{filepath.ToSlash(rel), Mentions(t.data, final, t.kind)})
					if len(Mentions(t.data, from, t.kind)) > 0 {
						r.Left = append(r.Left, filepath.ToSlash(rel))
					}
				}
				if t.gz && inPacked(t.data, from) {
					r.Packed = append(r.Packed, filepath.ToSlash(rel))
				}
			}
			if !changed {
				if err := os.WriteFile(to, raw, info.Mode().Perm()); err != nil {
					return err
				}
			}
		} else if err := copyFile(path, to, info); err != nil {
			return err
		}
		if !changed {
			if now, err := os.Stat(to); err != nil || now.Size() != info.Size() {
				return fmt.Errorf("%s didn't all arrive", rel)
			}
		}
		os.Chtimes(to, info.ModTime(), info.ModTime())
		if progress != nil {
			progress(r.Bytes)
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	// Folders keep their dates too, which the walk's own writing has changed
	filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if info, err := d.Info(); err == nil {
				rel, _ := filepath.Rel(from, path)
				os.Chtimes(filepath.Join(dest, rel), info.ModTime(), info.ModTime())
			}
		}
		return nil
	})
	for _, p := range points {
		for _, at := range p.at {
			if at == "" {
				continue
			}
			here := filepath.FromSlash(at)
			switch {
			case exists(filepath.Join(dest, here)):
				r.Links++
			case exists(filepath.Join(from, here)):
				r.Broken = append(r.Broken, Link{p.file, at})
			default:
				r.Already = append(r.Already, Link{p.file, at})
			}
		}
	}
	slices.Sort(r.Left)
	return r, nil
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func copyFile(from, to string, info fs.FileInfo) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
