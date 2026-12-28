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

func TestOpensTheProjectWithTheTimelinesInIt(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Call")
	at := time.Now().Add(-time.Hour)
	put := func(name, inside string) {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write([]byte(`<?xml version="1.0"?><PremiereData Version="3">` + inside + `</PremiereData>`))
		w.Close()
		path := filepath.Join(dir, "Premiere", name+".prproj")
		write(t, path, b.String())
		at = at.Add(time.Minute) // each is newer than the one before
		os.Chtimes(path, at, at)
	}
	look := func(want string) {
		t.Helper()
		var l Lister
		if got := l.List([]string{root})[0].Edit; filepath.Base(got) != want+".prproj" {
			t.Errorf("got %s, want %s", filepath.Base(got), want)
		}
	}
	const empty, full = `<Project ObjectRef="1"/>`, `<Project ObjectRef="1"/><Sequence ObjectUID="a"/>`
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1}`)
	put("a", empty)
	put("b", empty)
	look("b") // nothing better: the newest
	put("c", full)
	look("c")
	put("d", empty)
	look("c") // not the empty one, though it is newer
	put("e", full)
	look("e")
}
