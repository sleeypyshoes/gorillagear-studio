package projects

import (
	"errors"
	"reflect"
	"testing"
)

func TestScriptsAreListedInFolders(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	folder, err := s.AddFolder("Openers", "", "scripts")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Add("Crisps")
	if err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := func() Listed {
		t.Helper()
		v, err := s.Listed("script")
		ok(err)
		return v
	}
	ok(s.List("script", []string{"saved/A.md", "saved/B.md"}, folder, "", nil, true))
	ok(s.List("script", []string{"saved/C.md"}, folder, "saved/B.md", []string{"saved/A.md", "saved/B.md"}, true))
	if v := at(); v.In["saved/C.md"] != folder || !reflect.DeepEqual(v.Order[folder], []string{"saved/A.md", "saved/C.md", "saved/B.md"}) {
		t.Fatal(v)
	}
	ok(s.Relist("script", "saved/C.md", "saved/D.md"))
	if v := at(); v.In["saved/D.md"] != folder || v.In["saved/C.md"] != "" || v.Order[folder][1] != "saved/D.md" {
		t.Fatal(v)
	}
	// PiPrompter knows a script's project, and Studio a look's
	ok(s.List("script", []string{"saved/A.md"}, project, "", nil, true))
	ok(s.List("look", []string{"1"}, project, "", nil, false))
	if v := at(); v.In["saved/A.md"] != "" || v.Order[project][0] != "saved/A.md" {
		t.Fatal(v)
	}
	if v, _ := s.Listed("look"); v.In["1"] != project {
		t.Fatal(v)
	}
	// A folder for scripts alone is still that. With a look in it, it is on every page
	if v, _ := s.Look(nil); v.Folders[0].For != "scripts" {
		t.Fatal(v.Folders)
	}
	ok(s.List("look", []string{"2"}, folder, "", nil, false))
	if v, _ := s.Look(nil); v.Folders[0].For != "" {
		t.Fatal(v.Folders)
	}
	// While the folder is in the recycle bin they are in none, and they are in it again when it comes back
	if _, err := s.MarkFolder(folder, Deleted, nil); err != nil {
		t.Fatal(err)
	}
	if v := at(); v.In["saved/B.md"] != "" {
		t.Fatal(v)
	}
	if _, err := s.MarkFolder(folder, "", nil); err != nil {
		t.Fatal(err)
	}
	if v := at(); v.In["saved/B.md"] != folder {
		t.Fatal(v)
	}
	if err := s.List("script", []string{"x"}, "nowhere", "", nil, true); !errors.Is(err, ErrGone) {
		t.Fatal(err)
	}
	if err := s.List("sound", []string{"x"}, "", "", nil, true); !errors.Is(err, ErrListed) {
		t.Fatal(err)
	}
}
