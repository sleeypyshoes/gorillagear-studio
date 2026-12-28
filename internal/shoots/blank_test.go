package shoots

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaysWhatToBringIntoAnEmptyProject(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Dawn")
	project := filepath.Join(dir, "Premiere", "Dawn.prproj")
	pack := func(inside string) {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write([]byte(`<?xml version="1.0"?><PremiereData Version="3">` + inside + `</PremiereData>`))
		w.Close()
		write(t, project, b.String())
	}
	var l Lister
	look := func(what, want string) {
		t.Helper()
		if got := l.List([]string{root})[0]; got.Import != want || !got.HasEdit {
			t.Errorf("%s: got %q, want %q", what, got.Import, want)
		}
	}
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1}`)
	pack(`<Project ObjectRef="1"/>`)
	look("no timeline to bring in", "")
	write(t, filepath.Join(dir, "XML", "Dawn synced.xml"), "")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1 }`)
	look("AnySync's", "Dawn synced.xml")
	write(t, filepath.Join(dir, "XML", "Dawn - Premiere.xml"), "")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1  }`)
	look("PiPrompter's has more in it", "Dawn - Premiere.xml")

	// The person brings it in and saves: nothing else in the shoot changes
	pack(`<Project ObjectRef="1"/><Sequence ObjectUID="a"/>`)
	later := time.Now().Add(time.Minute)
	os.Chtimes(project, later, later)
	look("edited", "")
	write(t, project, "not a project")
	look("can't be read", "")
}
