package hub

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func folderMade(t *testing.T, h *Hub, name, in string) string {
	t.Helper()
	id, err := h.running().AddFolder(name, in, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// The folders on the page are the folders on disk: a project put in a folder goes into it with its timeline still
// right, a renamed folder is renamed, and taking the project out again puts everything back.
func TestTheFilesFollowTheFoldersOnThePage(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	was := premiereOpen
	open := false
	premiereOpen = func() bool { return open }
	t.Cleanup(func() { premiereOpen = was })
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	place := filepath.Join(t.TempDir(), "Projects")
	if err := os.MkdirAll(place, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := suite.ChangeShootFolders(h.Dir, place, ""); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first := made(t, h, "/api/projects", `{"name":"Episode one"}`)
	folder, err := h.projectFolder(first)
	if err != nil || folder != filepath.Join(place, "Episode one") {
		t.Fatal(folder, err)
	}
	clip := filepath.Join(folder, "1 Intro", "Take", "C1.MP4")
	write(t, clip, "footage")
	write(t, filepath.Join(folder, "Edit", "Episode one.xml"), "<p>"+clip+"</p>")
	// Somebody's own folder, made by hand, with a project in it: never touched
	write(t, filepath.Join(place, "By hand", "Mine", "project.json"), `{"format":"project","version":1,"id":"hand"}`)

	show := folderMade(t, h, "The show", "")
	series := folderMade(t, h, "Series: one?", show)
	if held, failed := h.followNow(ctx); held != "" || len(failed) > 0 || suite.Exists(filepath.Join(place, "The show")) {
		t.Fatal("an empty folder of the page was made on disk", held, failed)
	}

	// With Premiere open the page changes and the files wait
	if err := h.running().Arrange([]string{first}, series, ""); err != nil {
		t.Fatal(err)
	}
	open = true
	if held, _ := h.followNow(ctx); held != "Premiere" || !isThere(clip) {
		t.Fatal("the files didn't wait for Premiere", held)
	}
	open = false
	if held, failed := h.followNow(ctx); held != "" || len(failed) > 0 {
		t.Fatal(held, failed)
	}
	now := filepath.Join(place, "The show", "Series one", "Episode one")
	moved := filepath.Join(now, "1 Intro", "Take", "C1.MP4")
	if got := reads(t, filepath.Join(now, "Edit", "Episode one.xml")); got != "<p>"+moved+"</p>" || reads(t, moved) != "footage" {
		t.Fatal("the edit says", got)
	}
	if again, _ := h.projectFolder(first); again != now {
		t.Error("the project's folder is said to be", again)
	}
	if !strings.Contains(reads(t, filepath.Join(place, "The show", "folder.json")), show) {
		t.Error("the folder on disk doesn't say which folder of the page it is")
	}

	// A new project made in the folder gets its folder there from the start
	second := made(t, h, "/api/projects", `{"name":"Episode two"}`)
	if err := h.running().Arrange([]string{second}, series, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := h.projectFolder(second); err != nil || got != filepath.Join(place, "The show", "Series one", "Episode two") {
		t.Error(got, err)
	}

	// Renamed on the page, and done twice over: nothing more moves the second time
	if err := h.running().RenameFolder(show, "The big show"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if held, failed := h.followNow(ctx); held != "" || len(failed) > 0 {
			t.Fatal(held, failed)
		}
	}
	moved = filepath.Join(place, "The big show", "Series one", "Episode one", "1 Intro", "Take", "C1.MP4")
	if got := reads(t, filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(moved))), "Edit", "Episode one.xml")); got != "<p>"+moved+"</p>" {
		t.Error("after the rename the edit says", got)
	}
	if suite.Exists(filepath.Join(place, "The show")) || suite.Exists(filepath.Join(place, "The big show 2")) {
		t.Error("the old name is still there, or a second folder was made")
	}

	// Out of the folder again, which is what Undo does: back where it was, as it was
	if err := h.running().Arrange([]string{first}, "", ""); err != nil {
		t.Fatal(err)
	}
	if held, failed := h.followNow(ctx); held != "" || len(failed) > 0 {
		t.Fatal(held, failed)
	}
	if got := reads(t, filepath.Join(folder, "Edit", "Episode one.xml")); got != "<p>"+clip+"</p>" || reads(t, clip) != "footage" {
		t.Error("after taking it out the edit says", got)
	}
	if !isThere(filepath.Join(place, "By hand", "Mine", "project.json")) {
		t.Error("a project in a folder made by hand was moved")
	}

	// Open its folder, for a folder: on the machine itself only
	if code, text := ask(h, here, "POST", "/api/folders/"+series+"/folder", `{}`); code != 200 {
		t.Error(code, text)
	}
}
