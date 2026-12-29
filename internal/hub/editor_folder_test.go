package hub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Each editor has a folder of its own at the top of a project's folder (Suhail, 29 Dec 2026). A project that already
// has its Premiere project at the top keeps it there.
func TestEachEditorHasItsOwnFolder(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	place := filepath.Join(t.TempDir(), "Projects")
	if err := os.MkdirAll(place, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := suite.ChangeShootFolders(h.Dir, place, ""); err != nil {
		t.Fatal(err)
	}
	shown := func(id string) (string, error) {
		p, err := h.shownProject(id)
		if err != nil {
			return "", err
		}
		return h.premiereFile(p)
	}
	fresh := made(t, h, "/api/projects", `{"name":"The Last Shot"}`)
	folder := filepath.Join(place, "The Last Shot")
	if file, err := shown(fresh); err != nil || file != filepath.Join(folder, "Premiere", "The Last Shot.prproj") || !suite.Exists(filepath.Join(folder, "Premiere")) {
		t.Fatal(file, err)
	}
	// Made before: its project is at the top, and stays the one
	older := made(t, h, "/api/projects", `{"name":"Potato history"}`)
	was := filepath.Join(place, "Potato history", "Potato history.prproj")
	write(t, filepath.Join(place, "Potato history", "project.json"), `{"format":"project","version":1,"id":"`+older+`"}`)
	write(t, was, "x")
	if file, err := shown(older); err != nil || file != was || suite.Exists(filepath.Join(place, "Potato history", "Premiere")) {
		t.Error(file, err)
	}

	// What Studio makes for a cut goes with its own files, and finished videos stay at the top
	file := filepath.Join(folder, "Premiere", "The Last Shot.prproj")
	if got := subtitlesFolder(file); got != filepath.Join(folder, ownFiles, "Subtitles") {
		t.Error(got)
	}
	if got, err := h.finishedFolder(edits.Edit{File: file}); err != nil || got != filepath.Join(folder, "Finished") {
		t.Error(got, err)
	}
	// A recording's own Premiere project, in a folder that happens to be called Premiere, is left as it was
	own := filepath.Join(place, "The Last Shot", "1 Intro", "Take", "Premiere", "Take.prproj")
	write(t, own, "x")
	if got := subtitlesFolder(own); got != filepath.Join(filepath.Dir(own), "Subtitles") {
		t.Error(got)
	}
	// A timeline brought into Resolve by hand is put in Resolve's folder, and the one Studio made stays
	joined := filepath.Join(folder, "Edit", "The Last Shot.xml")
	write(t, joined, "<xmeml/>")
	if got := h.forEditor("resolve", joined); got != filepath.Join(folder, "DaVinci Resolve", "The Last Shot.xml") || reads(t, got) != "<xmeml/>" || !isThere(joined) {
		t.Error(got)
	}
	loose := filepath.Join(place, "edits", "Loose", "Loose.xml")
	write(t, loose, "<xmeml/>")
	if got := h.forEditor("resolve", loose) + h.forEditor("premiere", joined) + h.forEditor("reaper", joined); got != "" {
		t.Error("a copy was made where none belongs:", got)
	}
	// None of these is taken for a part's folder with recordings in it
	for _, f := range shoots.Folders([]string{place}) {
		if base := filepath.Base(f); base == "Premiere" || base == "DaVinci Resolve" || base == ownFiles || base == "Finished" {
			t.Error(f, "is looked in for recordings")
		}
	}
	if _, err := editorFolder(folder, "avid"); err == nil {
		t.Error("a folder was made for an editor Studio doesn't know")
	}
}
