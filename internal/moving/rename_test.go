package moving

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func said(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A project put in a folder on the same disk: nothing is copied, and every timeline still finds its clips.
func TestRenameChangesEveryMentionAndCanBePutBack(t *testing.T) {
	place := filepath.Join(t.TempDir(), "GORILLAGEAR Studio")
	old := filepath.Join(place, "Episode one")
	take := filepath.Join(old, "1 Intro", "2026-12-28 0434 Intro")
	clip := filepath.Join(take, "Footage", "A7 IV", "C0001.MP4")
	put(t, clip, []byte("\x00\x00footage "+old))
	xml := `<pathurl>` + address(clip) + `</pathurl><name>Tom &amp; Jerry</name>`
	put(t, filepath.Join(take, "XML", "Synced.xml"), []byte(xml))
	put(t, filepath.Join(take, "Premiere", "Intro.prproj"), zipped(t, "<ActualMediaFilePath>"+clip+"</ActualMediaFilePath>"))
	put(t, filepath.Join(take, "Premiere", "Intro.prproj.backup-2026-12-28"), zipped(t, "<Path>"+clip+"</Path>"))
	put(t, filepath.Join(take, "shoot.json"), []byte(`{"format":"shoot","clips":["Footage/A7 IV/C0001.MP4"]}`))
	put(t, filepath.Join(old, "project.json"), []byte(`{"format":"project","version":1,"id":"s1"}`))
	// Another project's edit uses the same recording, and a put-aside copy names it too
	other := filepath.Join(place, "Episode two", "Edit", "Episode two.xml")
	put(t, other, []byte(`<pathurl>`+address(clip)+`</pathurl>`))
	aside := filepath.Join(place, ".old copies", "Episode one", "Edit", "old.xml")
	put(t, aside, []byte(`<pathurl>`+address(clip)+`</pathurl>`))
	before := map[string]string{}
	for _, f := range []string{filepath.Join(take, "XML", "Synced.xml"), other, aside} {
		before[f] = said(t, f)
	}

	if err := os.MkdirAll(filepath.Join(place, "The show"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := filepath.Join(place, "The show", "Episode one")
	keep := filepath.Join(place, ".old copies", "renames", "1")
	r, err := Rename(old, now, keep, []string{place})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Files) != 4 || r.Places != 4 {
		t.Fatalf("changed %d files in %d places, want 4 and 4: %+v", len(r.Files), r.Places, r.Files)
	}
	if exists(old) {
		t.Error("the folder is still at its old place")
	}
	moved := filepath.Join(now, "1 Intro", "2026-12-28 0434 Intro")
	newClip := filepath.Join(moved, "Footage", "A7 IV", "C0001.MP4")
	if got := said(t, filepath.Join(moved, "XML", "Synced.xml")); !strings.Contains(got, address(newClip)) || strings.Contains(got, address(clip)) || !strings.Contains(got, "Tom &amp; Jerry") {
		t.Errorf("the timeline says %s", got)
	}
	for _, name := range []string{"Intro.prproj", "Intro.prproj.backup-2026-12-28"} {
		if got := unzipped(t, filepath.Join(moved, "Premiere", name)); !strings.Contains(got, newClip) {
			t.Errorf("%s says %s", name, got)
		}
	}
	if got := said(t, other); !strings.Contains(got, address(newClip)) {
		t.Errorf("the other project's edit says %s", got)
	}
	if got := said(t, aside); got != before[aside] {
		t.Error("a put-aside copy was changed")
	}
	if got := said(t, newClip); !strings.HasSuffix(got, old) {
		t.Error("footage was changed")
	}
	for _, left := range []string{".moving", ".renaming"} {
		filepath.WalkDir(place, func(path string, d os.DirEntry, err error) error {
			if strings.HasSuffix(path, left) {
				t.Errorf("%s was left behind", path)
			}
			return nil
		})
	}
	if got, err := Read(keep); err != nil || got.From != old || got.To != now {
		t.Errorf("the note says %+v, %v", got, err)
	}

	if err := PutBack(keep); err != nil {
		t.Fatal(err)
	}
	if exists(now) || exists(keep) {
		t.Error("the new place or the old files are still there")
	}
	for f, was := range before {
		if got := said(t, f); got != was {
			t.Errorf("%s isn't as it was", f)
		}
	}
	if got := unzipped(t, filepath.Join(take, "Premiere", "Intro.prproj")); !strings.Contains(got, clip) {
		t.Errorf("the Premiere project says %s", got)
	}
}

// A plain folder renamed takes every project in it along.
func TestRenameOfAFolderOfProjects(t *testing.T) {
	place := t.TempDir()
	clip := filepath.Join(place, "Show", "Series one", "Episode one", "1 Intro", "Take", "Footage", "C1.MP4")
	put(t, clip, []byte("x"))
	edit := filepath.Join(place, "Show", "Series one", "Episode one", "Edit", "Episode one.xml")
	put(t, edit, []byte(`<pathurl>`+address(clip)+`</pathurl>`))
	r, err := Rename(filepath.Join(place, "Show"), filepath.Join(place, "The big show"), filepath.Join(place, ".keep"), nil)
	if err != nil || r.Places != 1 {
		t.Fatal(r, err)
	}
	now := strings.Replace(clip, "Show", "The big show", 1)
	if got := said(t, strings.Replace(edit, "Show", "The big show", 1)); !strings.Contains(got, address(now)) {
		t.Errorf("the edit says %s", got)
	}
}

func TestRenameChangesNothingWhenSomethingIsInTheWay(t *testing.T) {
	place := t.TempDir()
	from, to := filepath.Join(place, "One"), filepath.Join(place, "Two")
	put(t, filepath.Join(from, "Edit", "One.xml"), []byte(`<p>`+filepath.Join(from, "a.mp4")+`</p>`))
	put(t, filepath.Join(to, "project.json"), []byte(`{}`))
	keep := filepath.Join(place, ".keep")
	for name, try := range map[string][2]string{
		"taken":          {from, to},
		"into itself":    {from, filepath.Join(from, "Inside")},
		"no such folder": {filepath.Join(place, "None"), filepath.Join(place, "Three")},
		"nowhere to go":  {from, filepath.Join(place, "No", "Where")},
	} {
		if _, err := Rename(try[0], try[1], keep, nil); err == nil || errors.Is(err, ErrOtherDisk) {
			t.Errorf("%s: %v", name, err)
		}
		if exists(keep) {
			t.Errorf("%s: old files were kept though nothing was done", name)
		}
	}
	if got := said(t, filepath.Join(from, "Edit", "One.xml")); !strings.Contains(got, filepath.Join(from, "a.mp4")) {
		t.Error("a refused rename changed a file")
	}
	// A folder of old files is never written over
	put(t, filepath.Join(keep, "x"), nil)
	if _, err := Rename(from, filepath.Join(place, "Three"), keep, nil); err == nil || !exists(from) {
		t.Error("it wrote into a folder of old files that was there already")
	}
}

func TestPutBackRefusesWhenTheOldPlaceIsTaken(t *testing.T) {
	place := t.TempDir()
	from, to, keep := filepath.Join(place, "One"), filepath.Join(place, "Two"), filepath.Join(place, ".keep")
	put(t, filepath.Join(from, "Edit", "One.xml"), []byte(`<p>`+filepath.Join(from, "a.mp4")+`</p>`))
	if _, err := Rename(from, to, keep, nil); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(from, "new.txt"), []byte("somebody made this since"))
	if err := PutBack(keep); err == nil {
		t.Fatal("it put the folder back over another")
	}
	if got := said(t, filepath.Join(to, "Edit", "One.xml")); !strings.Contains(got, filepath.Join(to, "a.mp4")) || !exists(keep) {
		t.Error("a refused put back changed something")
	}
}

// Copied to another disk: the copy is right already, and what others say of the old place is changed and can be put back.
func TestRepointChangesOnlyWhatOthersSay(t *testing.T) {
	place, disk := t.TempDir(), t.TempDir()
	from, to := filepath.Join(place, "One"), filepath.Join(disk, "One")
	clip := filepath.Join(from, "1 Intro", "Take", "C1.MP4")
	put(t, clip, []byte("x"))
	put(t, filepath.Join(from, "Edit", "One.xml"), []byte(`<p>`+clip+`</p>`))
	put(t, filepath.Join(to, "Edit", "One.xml"), []byte(`<p>`+filepath.Join(to, "1 Intro", "Take", "C1.MP4")+`</p>`))
	other := filepath.Join(place, "Two", "Edit", "Two.xml")
	put(t, other, []byte(`<p>`+clip+`</p>`))
	keep := filepath.Join(place, ".keep")
	r, err := Repoint(from, to, keep, []string{place, disk})
	if err != nil || len(r.Files) != 1 || r.Files[0].File != other {
		t.Fatal(r, err)
	}
	if got := said(t, other); !strings.Contains(got, filepath.Join(to, "1 Intro")) {
		t.Errorf("the other project says %s", got)
	}
	if got := said(t, filepath.Join(from, "Edit", "One.xml")); !strings.Contains(got, clip) {
		t.Error("the old folder was changed")
	}
	if err := PutBack(keep); err != nil {
		t.Fatal(err)
	}
	if got := said(t, other); !strings.Contains(got, clip) || !exists(from) || !exists(to) {
		t.Errorf("after putting back the other project says %s", got)
	}
}
