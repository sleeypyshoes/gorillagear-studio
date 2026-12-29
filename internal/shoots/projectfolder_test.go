package shoots

import (
	"os"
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

func TestProjectsInFoldersOfThePersonsOwn(t *testing.T) {
	root := t.TempDir()
	project := func(dir, id string) {
		t.Helper()
		write(t, filepath.Join(dir, "project.json"), `{"format":"project","version":1,"id":"`+id+`","name":"`+filepath.Base(dir)+`"}`)
		write(t, filepath.Join(dir, "1 Intro", "part.json"), `{"format":"part","version":1,"project":"`+id+`","id":"a-`+id+`","name":"Intro"}`)
		write(t, filepath.Join(dir, "1 Intro", "Take", "shoot.json"), `{"format":"shoot","version":1,"id":"take-`+id+`","started":{"ts":1}}`)
	}
	project(filepath.Join(root, "Loose"), "top")
	project(filepath.Join(root, "The show", "Series one", "Episode one"), "e1")
	project(filepath.Join(root, "The show", "Series one", "Episode two"), "e2")
	deep := filepath.Join(root, "a", "b", "c", "d", "e", "f", "g")
	project(filepath.Join(deep, "Eight down"), "eight")
	project(filepath.Join(deep, "h", "Nine down"), "nine")
	// Not looked into: a project's own folder, a recording, a hidden folder, and a project from a newer Studio
	project(filepath.Join(root, "Loose", "Scripts", "Inside a project"), "inside")
	write(t, filepath.Join(root, "2026-12-25 1000 Recording", "shoot.json"), `{"format":"shoot","version":1,"id":"loose","started":{"ts":1}}`)
	project(filepath.Join(root, "2026-12-25 1000 Recording", "Inside a recording"), "inrec")
	project(filepath.Join(root, ".old copies", "Kept"), "kept")
	write(t, filepath.Join(root, "Newer", "project.json"), `{"format":"project","version":2,"id":"p2"}`)
	project(filepath.Join(root, "Newer", "Inside a newer one"), "innew")

	ids := []string{}
	for _, f := range ProjectFolders([]string{root}) {
		ids = append(ids, f.ID)
		if len(f.Parts) != 1 || f.Folder == "" {
			t.Errorf("each with its part and its place: %+v", f)
		}
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"e1", "e2", "eight", "top"}) {
		t.Errorf("found in folders up to eight deep, and nowhere it shouldn't look: %v", ids)
	}
	takes := []string{}
	for _, s := range (&Lister{}).All([]string{root}) {
		takes = append(takes, s.ID)
	}
	slices.Sort(takes)
	if !slices.Equal(takes, []string{"loose", "take-e1", "take-e2", "take-eight", "take-top"}) {
		t.Errorf("their recordings too: %v", takes)
	}
	if folder, id := ProjectFolder(filepath.Join(root, "The show", "Series one", "Episode two", "1 Intro", "Take")); id != "e2" || filepath.Base(folder) != "Episode two" {
		t.Errorf("%q %q", folder, id)
	}
}

// A recording filmed for a part has its cut in the editors' folders at the top of its project (AnySync writes it
// there and says its name in Misc/AnySync/cut.json). The folder is shared, so only its own files are found.
func TestAPartsCutIsFoundInItsProjectsEditorFolders(t *testing.T) {
	project := filepath.Join(t.TempDir(), "The Last Shot")
	put := func(text string, at ...string) string {
		t.Helper()
		file := filepath.Join(append([]string{project}, at...)...)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return file
	}
	put(`{"format":"project","version":1,"id":"s1"}`, "project.json")
	put(`{"format":"part","version":1,"project":"s1","id":"p1"}`, "1 Warm evening", "part.json")
	first := filepath.Join(project, "1 Warm evening", "2026-12-28 0311 Warm evening")
	second := filepath.Join(project, "1 Warm evening", "2026-12-29 0900 Warm evening")
	put(`{"format":"cut","version":1,"name":"1 Warm evening"}`, "1 Warm evening", filepath.Base(first), "Misc", "AnySync", "cut.json")
	put(`{"format":"cut","version":1,"name":"1 Warm evening take 2"}`, "1 Warm evening", filepath.Base(second), "Misc", "AnySync", "cut.json")
	mine := put("x", "Premiere", "1 Warm evening.prproj")
	later := put("x", "Premiere", "1 Warm evening 2.prproj")
	other := put("x", "Premiere", "1 Warm evening take 2.prproj")
	put("x", "Premiere", "The Last Shot.prproj")
	put("x", "Premiere", "1 Warm evening notes.prproj")
	resolve := put("x", "DaVinci Resolve", "1 Warm evening.xml")
	put("x", "DaVinci Resolve", "The Last Shot.xml")
	final := put("x", "Final Cut Pro", "1 Warm evening.fcpxml")

	got := Timelines(first)
	want := []string{resolve, final, later, mine}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the first recording's timelines are %v, want %v", got, want)
	}
	if got := Timelines(second); !slices.Equal(got, []string{other}) {
		t.Errorf("the second recording's timelines are %v, want only %s", got, other)
	}
	root, err := os.OpenRoot(second)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if got := findEdit(root, second); got != other {
		t.Errorf("the second recording's edit is %q, want %q", got, other)
	}

	// A name that isn't the part's own names nobody's files
	for _, name := range []string{"The Last Shot", `..\\elsewhere`, "1 Warm evening take x", ""} {
		put(`{"format":"cut","version":1,"name":"`+name+`"}`, "1 Warm evening", filepath.Base(second), "Misc", "AnySync", "cut.json")
		if got := Timelines(second); len(got) != 0 {
			t.Errorf("with the name %q the timelines are %v, want none", name, got)
		}
	}
	// And a part that belongs to another project is not gone by
	put(`{"format":"part","version":1,"project":"s9","id":"p1"}`, "1 Warm evening", "part.json")
	if got := Timelines(first); len(got) != 0 {
		t.Errorf("in a part of another project the timelines are %v, want none", got)
	}
}

// A project laid out the newer way keeps its parts' folders in Recordings: they are found there as at the top.
func TestPartsInAProjectsRecordingsFolder(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "The Last Shot")
	write(t, filepath.Join(project, "project.json"), `{"format":"project","version":1,"id":"s1","name":"The Last Shot"}`)
	inside := filepath.Join(project, "Recordings", "1 Warm evening")
	write(t, filepath.Join(inside, "part.json"), `{"format":"part","version":1,"project":"s1","id":"p1","name":"Warm evening"}`)
	top := filepath.Join(project, "2 Cold morning")
	write(t, filepath.Join(top, "part.json"), `{"format":"part","version":1,"project":"s1","id":"p2","name":"Cold morning"}`)
	loose := filepath.Join(project, "Recordings", "Not in a part yet")
	recording := filepath.Join(inside, "Take 1")
	write(t, filepath.Join(recording, "shoot.json"), `{"format":"shoot","version":1,"id":"r1","started":{"ts":1}}`)
	write(t, filepath.Join(loose, "A recording", "shoot.json"), `{"format":"shoot","version":1,"id":"r2","started":{"ts":2}}`)

	homes := Folders([]string{root})
	for _, want := range []string{inside, top, loose} {
		if !slices.Contains(homes, want) {
			t.Errorf("recordings are not looked for in %s (%v)", want, homes)
		}
	}
	if slices.Contains(homes, filepath.Join(project, "Recordings")) {
		t.Errorf("Recordings itself is taken for a part's folder: %v", homes)
	}
	found := ProjectFolders([]string{root})
	if len(found) != 1 || len(found[0].Parts) != 2 || found[0].Parts[0].ID != "p1" || found[0].Parts[1].ID != "p2" {
		t.Errorf("the project's parts are %+v, want p1 then p2", found)
	}
	if folder, id := ProjectFolder(recording); folder != project || id != "s1" {
		t.Errorf("the recording's project is %q %q, want %q s1", folder, id, project)
	}
	if folder, _ := ProjectFolder(filepath.Join(top, "Take 1")); folder != project {
		t.Errorf("a recording in a part at the top has the project %q, want %q", folder, project)
	}
	// Its cut is still found in the project's Premiere folder
	write(t, filepath.Join(recording, "Misc", "AnySync", "cut.json"), `{"format":"cut","version":1,"name":"1 Warm evening"}`)
	cut := filepath.Join(project, "Premiere", "1 Warm evening.prproj")
	write(t, cut, "x")
	if got := Timelines(recording); !slices.Equal(got, []string{cut}) {
		t.Errorf("its timelines are %v, want %s", got, cut)
	}
	// A part that is itself called Recordings is still a part, and what is in it is its recordings
	other := filepath.Join(root, "Another")
	write(t, filepath.Join(other, "project.json"), `{"format":"project","version":1,"id":"s2"}`)
	write(t, filepath.Join(other, "Recordings", "part.json"), `{"format":"part","version":1,"project":"s2","id":"p9"}`)
	if folder, _ := ProjectFolder(filepath.Join(other, "Recordings", "Take 1")); folder != other {
		t.Errorf("a recording in a part called Recordings has the project %q, want %q", folder, other)
	}
	if !slices.Contains(Folders([]string{root}), filepath.Join(other, "Recordings")) {
		t.Error("a part called Recordings is not looked in for recordings")
	}
	if slices.Contains(Folders([]string{root}), filepath.Join(other, "Recordings", "Take 1")) {
		t.Error("a recording in a part called Recordings is taken for a part's folder")
	}
}
