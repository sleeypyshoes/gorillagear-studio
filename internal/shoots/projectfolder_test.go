package shoots

import (
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestRecordingsInAProjectsFolder(t *testing.T) {
	root := t.TempDir()
	potato := filepath.Join(root, "Potato history")
	shoot := func(dir, id string) {
		t.Helper()
		write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"id":"`+id+`","started":{"ts":1}}`)
	}
	write(t, filepath.Join(potato, "project.json"), `{"format":"project","version":1,"id":"p1","name":"Potato history"}`)
	write(t, filepath.Join(potato, "1 Intro", "part.json"), `{"format":"part","version":1,"project":"p1","id":"a","name":"Intro"}`)
	shoot(filepath.Join(potato, "1 Intro", "2026-12-26 2319 Potato intro"), "intro")
	shoot(filepath.Join(potato, "Unsorted", "2026-12-27 0900 Chips"), "chips")
	shoot(filepath.Join(potato, "Edit", "Not a recording"), "edit")
	shoot(filepath.Join(potato, "Scripts", "Nor is this"), "scripts")
	shoot(filepath.Join(potato, ".hidden", "No"), "hidden")
	shoot(filepath.Join(root, "2026-12-25 1000 Loose"), "loose")
	// A folder that only looks like a project's: nothing in it is looked for
	write(t, filepath.Join(root, "Newer", "project.json"), `{"format":"project","version":2,"id":"p2"}`)
	shoot(filepath.Join(root, "Newer", "1 Part", "Later"), "later")
	write(t, filepath.Join(root, "Other", "project.json"), `{"format":"shoot","version":1,"id":"p3"}`)
	shoot(filepath.Join(root, "Other", "1 Part", "Never"), "never")

	l := &Lister{}
	ids := []string{}
	for _, s := range l.All([]string{root}) {
		ids = append(ids, s.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"chips", "intro", "loose"}) {
		t.Errorf("the project's recordings, and the loose one: %v", ids)
	}

	folder, id := ProjectFolder(filepath.Join(potato, "1 Intro", "2026-12-26 2319 Potato intro"))
	if folder != potato || id != "p1" {
		t.Errorf("%q %q", folder, id)
	}
	if folder, id := ProjectFolder(filepath.Join(root, "2026-12-25 1000 Loose")); folder != "" || id != "" {
		t.Errorf("a loose recording is in no project's folder: %q %q", folder, id)
	}
	if ProjectOf(filepath.Join(root, "Newer")) != "" || ProjectOf(filepath.Join(root, "Other")) != "" || ProjectOf(root) != "" {
		t.Error("only a project.json of a version we know names a project")
	}
}

func TestClipsCopiedIntoAPartsFolder(t *testing.T) {
	root, now := t.TempDir(), time.Now()
	potato := filepath.Join(root, "Potato history")
	write(t, filepath.Join(potato, "project.json"), `{"format":"project","version":1,"id":"p1"}`)
	write(t, filepath.Join(potato, "1 Intro", "Helmet", "A.MP4"), "x")
	write(t, filepath.Join(potato, "Edit", "Renders", "B.MP4"), "x")
	l := &Lister{Now: func() time.Time { return now.Add(time.Hour) }}
	found := l.Footage([]string{root})
	if len(found) != 1 || found[0].Name != "Helmet" {
		t.Errorf("the helmet's clips, and not the project's folder or its edit: %+v", found)
	}
}

func TestProjectFoldersSayWhatTheyAre(t *testing.T) {
	drive, other := t.TempDir(), t.TempDir()
	potato := filepath.Join(drive, "Potato history")
	write(t, filepath.Join(potato, "project.json"), `{"format":"project","version":1,"id":"p1","name":"Potato history"}`)
	write(t, filepath.Join(potato, "2 The famine", "part.json"), `{"format":"part","version":1,"project":"p1","id":"b","name":"The famine"}`)
	write(t, filepath.Join(potato, "1 Intro", "part.json"), `{"format":"part","version":1,"project":"p1","id":"a","name":"Intro"}`)
	write(t, filepath.Join(potato, "Extras", "part.json"), `{"format":"part","version":1,"project":"p1","id":"x","name":""}`)
	write(t, filepath.Join(potato, "9 Someone elses", "part.json"), `{"format":"part","version":1,"project":"p9","id":"z","name":"No"}`)
	write(t, filepath.Join(potato, "Unsorted", "x", "shoot.json"), `{}`)
	write(t, filepath.Join(potato, "3 Newer", "part.json"), `{"format":"part","version":2,"project":"p1","id":"n","name":"No"}`)
	// the same project again in another listed folder, with one more part
	write(t, filepath.Join(other, "Spuds", "project.json"), `{"format":"project","version":1,"id":"p1","name":"Spuds"}`)
	write(t, filepath.Join(other, "Spuds", "3 Chips today", "part.json"), `{"format":"part","version":1,"project":"p1","id":"c","name":"Chips today"}`)
	write(t, filepath.Join(other, "Spuds", "1 Intro", "part.json"), `{"format":"part","version":1,"project":"p1","id":"a","name":"Intro"}`)
	write(t, filepath.Join(other, "Not one", "project.json"), `{"format":"shoot","version":1,"id":"p3"}`)
	write(t, filepath.Join(other, "Nameless", "project.json"), `{"format":"project","version":1,"id":"p4"}`)

	found := ProjectFolders([]string{drive, other, filepath.Join(drive, "gone")})
	if len(found) != 2 {
		t.Fatalf("two projects, one of them in two folders: %+v", found)
	}
	p := found[0]
	names := []string{}
	for _, part := range p.Parts {
		names = append(names, part.ID+" "+part.Name)
	}
	if p.ID != "p1" || p.Name != "Potato history" || p.Folder != potato || !slices.Equal(names, []string{"a Intro", "b The famine", "c Chips today", "x Extras"}) {
		t.Errorf("its parts in the order of their folders, the unnumbered last, each once: %+v %v", p, names)
	}
	if found[1].ID != "p4" || found[1].Name != "Nameless" || len(found[1].Parts) != 0 {
		t.Errorf("one with no name is called as its folder: %+v", found[1])
	}
}
