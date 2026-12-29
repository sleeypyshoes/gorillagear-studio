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
	look("AnySync's", "Dawn synced.xml")
	write(t, filepath.Join(dir, "XML", "Dawn - Premiere.xml"), "")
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

// AnySync writes nothing in shoot.json or jobs.json, so what it adds has to be seen by itself, also in a shoot that was
// looked at before.
func TestSeesWhatAnySyncAddsLater(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "Dawn")
	part := filepath.Join(project, "1 Intro")
	dir := filepath.Join(part, "Take 1")
	write(t, filepath.Join(project, "project.json"), `{"format":"project","version":1,"id":"p1"}`)
	write(t, filepath.Join(part, "part.json"), `{"format":"part","version":1,"project":"p1"}`)
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1}`)
	at := time.Now().Add(-time.Hour) // the same for all, as two changes can share a time
	put := func(path, inside string) {
		t.Helper()
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write([]byte(`<?xml version="1.0"?><PremiereData Version="3">` + inside + `</PremiereData>`))
		w.Close()
		write(t, path, b.String())
		os.Chtimes(path, at, at)
		os.Chtimes(filepath.Dir(path), at, at)
	}
	var l Lister // one for all, as in Studio
	look := func(what, want string, empty bool) {
		t.Helper()
		list := l.List([]string{root})
		if len(list) != 1 {
			t.Fatalf("%s: %d shoots", what, len(list))
		}
		if got := list[0]; got.Edit != want || got.Empty() != empty {
			t.Errorf("%s: got %q, empty %v, want %q", what, got.Edit, got.Empty(), want)
		}
	}
	const empty, full = `<Project ObjectRef="1"/>`, `<Project ObjectRef="1"/><Sequence ObjectUID="a"/>`
	look("no edit yet", "", false)
	one, two := filepath.Join(dir, "Premiere", "Take 1.prproj"), filepath.Join(dir, "Premiere", "Take 1 2.prproj")
	put(one, empty)
	look("the first one", one, true)
	put(two, full)
	look("a finished one beside it", two, false)

	os.RemoveAll(filepath.Join(dir, "Premiere"))
	look("taken away", "", false)
	one, two = filepath.Join(project, "Premiere", "1 Intro.prproj"), filepath.Join(project, "Premiere", "1 Intro 2.prproj")
	put(one, empty)
	look("not known to be this one's", "", false)
	write(t, filepath.Join(dir, "Misc", "AnySync", "cut.json"), `{"format":"cut","name":"1 Intro"}`)
	look("a part's cut", one, true)
	put(two, full)
	look("a finished cut beside it", two, false)
}
