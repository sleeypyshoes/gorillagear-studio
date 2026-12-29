package hub

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func reads(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// A project put into a folder of the person's own, then put back: its timeline follows it both ways, a second project
// that uses its recording follows too, and the project is found at each place.
func TestAFolderMovedOnDiskAndPutBack(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	was := premiereOpen
	premiereOpen = func() bool { return false }
	t.Cleanup(func() { premiereOpen = was })
	place := filepath.Join(t.TempDir(), "GORILLAGEAR Studio")
	if err := suite.ChangeShootFolders(h.Dir, place, ""); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(place, "Episode one")
	clip := filepath.Join(old, "1 Intro", "Take", "Footage", "C1.MP4")
	write(t, clip, "footage")
	write(t, filepath.Join(old, "project.json"), `{"format":"project","version":1,"id":"s1","name":"Episode one"}`)
	write(t, filepath.Join(old, "Edit", "Episode one.xml"), "<p>"+clip+"</p>")
	other := filepath.Join(place, "Episode two", "Edit", "Episode two.xml")
	write(t, other, "<p>"+clip+"</p>")
	ctx := context.Background()

	now := filepath.Join(place, "The show", "Series one", "Episode one")
	m, err := h.moveOnDisk(ctx, old, now)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(now, "1 Intro", "Take", "Footage", "C1.MP4")
	if m.Copied || m.Places != 2 || m.Files != 2 || reads(t, moved) != "footage" {
		t.Errorf("%+v", m)
	}
	for _, f := range []string{filepath.Join(now, "Edit", "Episode one.xml"), other} {
		if got := reads(t, f); got != "<p>"+moved+"</p>" {
			t.Errorf("%s says %s", f, got)
		}
	}
	if found := shoots.ProjectFolders(suite.ShootFolders(h.Dir)); len(found) != 1 || found[0].Folder != now {
		t.Errorf("the project is found at %+v", found)
	}

	// Renamed where it is, capitals only: still one folder
	loud := filepath.Join(filepath.Dir(now), "EPISODE ONE")
	again, err := h.moveOnDisk(ctx, now, loud)
	if err != nil || !strings.Contains(reads(t, other), "EPISODE ONE") {
		t.Fatal(again, err)
	}
	if err := h.putBackOnDisk(ctx, again); err != nil {
		t.Fatal(err)
	}

	if err := h.putBackOnDisk(ctx, m); err != nil {
		t.Fatal(err)
	}
	if got := reads(t, other); got != "<p>"+clip+"</p>" || reads(t, clip) != "footage" {
		t.Errorf("after putting back the other project says %s", got)
	}
	if _, err := os.Stat(m.Keep); err == nil {
		t.Error("the files as they were are still kept after putting back")
	}
}

// What it won't do, each time changing nothing.
func TestAFolderThatIsntMoved(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	open := false
	was := premiereOpen
	premiereOpen = func() bool { return open }
	t.Cleanup(func() { premiereOpen = was })
	place, elsewhere := filepath.Join(t.TempDir(), "Projects"), t.TempDir()
	if err := suite.ChangeShootFolders(h.Dir, place, ""); err != nil {
		t.Fatal(err)
	}
	one := filepath.Join(place, "One")
	write(t, filepath.Join(one, "Edit", "One.xml"), "<p>"+filepath.Join(one, "a.mp4")+"</p>")
	write(t, filepath.Join(place, "Two", "project.json"), "{}")
	write(t, filepath.Join(place, ".old copies", "Three", "project.json"), "{}")
	write(t, filepath.Join(elsewhere, "Four", "project.json"), "{}")
	ctx := context.Background()
	for name, try := range map[string][2]string{
		"onto another":             {one, filepath.Join(place, "Two")},
		"out of the listed places": {one, filepath.Join(elsewhere, "One")},
		"from outside them":        {filepath.Join(elsewhere, "Four"), filepath.Join(place, "Four")},
		"a listed place itself":    {place, filepath.Join(elsewhere, "Projects")},
		"into a kept folder":       {one, filepath.Join(place, ".old copies", "One")},
		"a kept folder":            {filepath.Join(place, ".old copies", "Three"), filepath.Join(place, "Three")},
		"into itself":              {one, filepath.Join(one, "Inside")},
		"one that isn't there":     {filepath.Join(place, "None"), filepath.Join(place, "Some")},
	} {
		if _, err := h.moveOnDisk(ctx, try[0], try[1]); err == nil {
			t.Errorf("%s: it was moved", name)
		}
	}
	open = true
	_, err := h.moveOnDisk(ctx, one, filepath.Join(place, "Folder", "One"))
	var held Held
	if !errors.As(err, &held) || held.By != "Premiere" {
		t.Errorf("with Premiere open: %v", err)
	}
	if got := reads(t, filepath.Join(one, "Edit", "One.xml")); !strings.Contains(got, filepath.Join(one, "a.mp4")) {
		t.Error("a refused move changed a file")
	}
	if _, err := os.Stat(filepath.Join(place, "Folder")); err == nil {
		t.Error("a refused move made a folder")
	}
}

// On Windows a folder with a file open in it can't be renamed. The answer is then Held, and nothing has changed: the
// folder is where it was, its timeline says what it said, and no folder was made for it to go into.
func TestAFolderWithAFileOpenWaits(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to rename what is open")
	}
	h, _ := newHub(t, suite.Windows)
	was := premiereOpen
	premiereOpen = func() bool { return false }
	t.Cleanup(func() { premiereOpen = was })
	place := filepath.Join(t.TempDir(), "Projects")
	if err := suite.ChangeShootFolders(h.Dir, place, ""); err != nil {
		t.Fatal(err)
	}
	one := filepath.Join(place, "One")
	clip := filepath.Join(one, "1 Intro", "Take", "C1.MP4")
	write(t, clip, "footage")
	edit := filepath.Join(one, "Edit", "One.xml")
	write(t, edit, "<p>"+clip+"</p>")
	other := filepath.Join(place, "Two", "Edit", "Two.xml")
	write(t, other, "<p>"+clip+"</p>")
	playing, err := os.Open(clip)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	to := filepath.Join(place, "The show", "One")
	_, err = h.moveOnDisk(ctx, one, to)
	var held Held
	if !errors.As(err, &held) {
		playing.Close()
		t.Fatalf("with a clip open: %v", err)
	}
	if reads(t, edit) != "<p>"+clip+"</p>" || reads(t, other) != "<p>"+clip+"</p>" {
		t.Error("a move that had to wait changed a file")
	}
	if _, err := os.Stat(to); err == nil {
		t.Error("a move that had to wait left something at the new place")
	}
	left, _ := os.ReadDir(filepath.Join(h.Dir, "moved"))
	if len(left) > 0 {
		t.Error("a move that had to wait left old files kept")
	}
	// Once it is let go, the same move goes through
	playing.Close()
	if _, err := h.moveOnDisk(ctx, one, to); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(to, "1 Intro", "Take", "C1.MP4")
	if reads(t, filepath.Join(to, "Edit", "One.xml")) != "<p>"+moved+"</p>" || reads(t, other) != "<p>"+moved+"</p>" {
		t.Error("after the clip was let go the timelines don't follow")
	}
}
