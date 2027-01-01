package shoots

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A Premiere project with nothing in it is about 5 KB. One this big has something in it.
const blankMost = 64 << 10

// toImport names the timeline to bring into a Premiere project that has nothing
// in it yet. AnySync makes the project, named after the shoot, and only
// sometimes can put the timeline in it. Without this, the person opens an
// "edit" and finds it empty.
func toImport(project string, timelines []string) string {
	if !strings.EqualFold(filepath.Ext(project), ".prproj") || !blank(project) {
		return ""
	}
	// PiPrompter's has every timeline in it, and AnySync's is everything in sync
	for _, ending := range []string{" - premiere.xml", " synced.xml"} {
		for _, path := range timelines {
			if strings.HasSuffix(strings.ToLower(path), ending) {
				return filepath.Base(path)
			}
		}
	}
	return ""
}

// Empty says whether a recording's edit is a Premiere project with nothing in it yet.
func (s Shoot) Empty() bool {
	return strings.EqualFold(filepath.Ext(s.Edit), ".prproj") && blank(s.Edit)
}

// Blank is the same for any file.
func Blank(project string) bool {
	return strings.EqualFold(filepath.Ext(project), ".prproj") && blank(project)
}

// blank says whether a Premiere project has no clips and no timelines. One that can't be read isn't said to be.
func blank(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() > blankMost {
		return false
	}
	unpacked, err := gzip.NewReader(f)
	if err != nil {
		return false
	}
	text, err := io.ReadAll(io.LimitReader(unpacked, 8<<20))
	return err == nil && bytes.Contains(text, []byte("<PremiereData")) && !bytes.Contains(text, []byte("<Sequence ObjectUID")) && !bytes.Contains(text, []byte("<MasterClip ObjectUID"))
}
