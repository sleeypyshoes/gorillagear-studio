package hub

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// moved waits for a move to end and gives what the page would show.
func moved(t *testing.T, h *Hub) Moves {
	t.Helper()
	for range 400 {
		if v := h.moves(); !v.Now.Running {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the move never ended")
	return Moves{}
}

func TestProjectsGoToWhereTheyAreKept(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	open := false
	was := premiereOpen
	premiereOpen = func() bool { return open }
	t.Cleanup(func() { premiereOpen = was })
	old := filepath.Join(t.TempDir(), "takes", "Projects")
	place := filepath.Join(t.TempDir(), "Videos", "GORILLAGEAR Studio")
	if err := suite.ChangeShootFolders(h.Dir, old, ""); err != nil {
		t.Fatal(err)
	}
	id := made(t, h, "/api/projects", `{"name":"The Last Shot"}`)
	folder, err := h.projectFolder(id)
	if err != nil || filepath.Dir(folder) != old {
		t.Fatal(folder, err)
	}
	clip := filepath.Join(folder, "1 Warm evening", "take", "Footage", "C0001.MP4")
	xml := filepath.Join(folder, "1 Warm evening", "take", "XML", "Synced.xml")
	os.MkdirAll(filepath.Dir(clip), 0o755)
	os.MkdirAll(filepath.Dir(xml), 0o755)
	os.WriteFile(clip, []byte{0, 1, 2, 3}, 0o644)
	os.WriteFile(xml, []byte(`<xmeml><pathurl>file://localhost`+spaced(clip)+`</pathurl></xmeml>`), 0o644)
	if err := h.running().Started(id, madeEdit(folder), true); err != nil {
		t.Fatal(err)
	}

	// Nothing moves until a place is chosen, and only the machine itself may ask
	if code, text := ask(h, here, "POST", "/api/projects/move", `{}`); code != 409 || !strings.Contains(text, "Choose where projects are kept") {
		t.Error(code, text)
	}
	os.MkdirAll(place, 0o755)
	if err := suite.SetProjectsPlace(h.Dir, place); err != nil {
		t.Fatal(err)
	}
	ask(h, here, "POST", "/api/settings", `{"open_to_network":true}`)
	if code, _ := ask(h, phone, "POST", "/api/projects/move", `{}`); code != 403 {
		t.Error("another device moved the projects", code)
	}
	if v := h.moves(); len(v.Waiting) != 1 || v.Waiting[0].ID != id || v.Waiting[0].Folder != folder || len(v.Moved) != 0 {
		t.Fatalf("%+v", v)
	}
	// Not with Premiere open: it would go on saving to the old folder
	open = true
	if code, text := ask(h, here, "POST", "/api/projects/move", `{}`); code != 409 || !strings.Contains(text, "Close Premiere") || !suite.Exists(folder) {
		t.Error(code, text)
	}
	open = false

	if code, text := ask(h, here, "POST", "/api/projects/move", `{}`); code != 200 {
		t.Fatal(code, text)
	}
	v := moved(t, h)
	to := filepath.Join(place, "The Last Shot")
	if len(v.Now.Failed) != 0 || len(v.Now.Moved) != 1 || len(v.Waiting) != 0 || len(v.Moved) != 1 {
		t.Fatalf("%+v", v)
	}
	m := v.Moved[0]
	if m.To != to || m.From != folder || m.Old != filepath.Join(old, oldCopies, "The Last Shot") || m.Links != 1 || m.Files != 3 {
		t.Errorf("%+v", m)
	}
	// The project is in one place only, its timeline points at the copy, and the old folder is whole and untouched
	if now, _ := h.projectFolder(id); now != to || suite.Exists(folder) {
		t.Error(now)
	}
	if text, _ := os.ReadFile(filepath.Join(to, "1 Warm evening", "take", "XML", "Synced.xml")); !strings.Contains(string(text), "<pathurl>file://localhost"+spaced(filepath.Join(to, "1 Warm evening", "take", "Footage", "C0001.MP4"))+"</pathurl>") {
		t.Errorf("%s", text)
	}
	if text, _ := os.ReadFile(filepath.Join(m.Old, "1 Warm evening", "take", "XML", "Synced.xml")); !strings.Contains(string(text), spaced(clip)) {
		t.Errorf("the old copy was changed: %s", text)
	}
	look, _ := h.running().Look(nil)
	if e := look.Projects[0].Edit; e == nil || e.Folder != filepath.Join(to, "Edit") || e.File != filepath.Join(to, "Edit", "The Last Shot.xml") {
		t.Errorf("%+v", e)
	}
	if code, text := ask(h, here, "POST", "/api/projects/move", `{}`); code != 409 || !strings.Contains(text, "already in") {
		t.Error(code, text)
	}

	// Put it back: the old folder is where it was, and the copy is kept
	if code, text := ask(h, here, "POST", "/api/projects/"+id+"/back", `{}`); code != 200 {
		t.Fatal(code, text)
	}
	if now, _ := h.projectFolder(id); now != folder || !suite.Exists(filepath.Dir(clip)) || suite.Exists(to) || !suite.Exists(filepath.Join(place, oldCopies, "The Last Shot", "1 Warm evening", "take", "XML")) {
		t.Error(now)
	}
	look, _ = h.running().Look(nil)
	if e := look.Projects[0].Edit; e == nil || e.File != filepath.Join(folder, "Edit", "The Last Shot.xml") {
		t.Errorf("%+v", e)
	}
	if v := h.moves(); len(v.Moved) != 0 || len(v.Waiting) != 1 {
		t.Errorf("%+v", v)
	}
	if code, _ := ask(h, here, "POST", "/api/projects/"+id+"/back", `{}`); code != 404 {
		t.Error(code)
	}
}

func TestAMoveThatCantBeFinishedLeavesTheProjectAlone(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	was := premiereOpen
	premiereOpen = func() bool { return false }
	t.Cleanup(func() { premiereOpen = was })
	old, place := filepath.Join(t.TempDir(), "Projects"), filepath.Join(t.TempDir(), "GORILLAGEAR Studio")
	os.MkdirAll(place, 0o755)
	suite.ChangeShootFolders(h.Dir, old, "")
	id := made(t, h, "/api/projects", `{"name":"Packed"}`)
	folder, _ := h.projectFolder(id)
	suite.SetProjectsPlace(h.Dir, place)
	// A Premiere project that names the folder where it can't be changed: the whole project stays
	wide := []byte{}
	for _, r := range folder + `\clip.mp4 and some more to make it long enough` {
		wide = append(wide, byte(r), 0)
	}
	os.WriteFile(filepath.Join(folder, "Packed.prproj"), gz(`<PremiereData><Prefs Encoding="base64">`+b64(wide)+`</Prefs></PremiereData>`), 0o644)
	if code, text := ask(h, here, "POST", "/api/projects/move", `{"projects":["`+id+`"]}`); code != 200 {
		t.Fatal(code, text)
	}
	v := moved(t, h)
	if len(v.Now.Failed) != 1 || !strings.Contains(v.Now.Failed[0].Why, "can't be changed safely") || len(v.Waiting) != 1 || len(v.Moved) != 0 {
		t.Fatalf("%+v", v)
	}
	left, _ := os.ReadDir(place)
	if now, _ := h.projectFolder(id); now != folder || len(left) != 0 || suite.Exists(filepath.Join(old, oldCopies)) {
		t.Error(now, left)
	}
	data, _ := json.Marshal(v)
	if !strings.Contains(string(data), `"waiting":[{"id":"`+id) {
		t.Errorf("%s", data)
	}
}

func madeEdit(folder string) projects.Made {
	return projects.Made{Folder: filepath.Join(folder, "Edit"), File: filepath.Join(folder, "Edit", "The Last Shot.xml")}
}

func gz(text string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write([]byte(text))
	z.Close()
	return b.Bytes()
}

func b64(data []byte) string { return base64.StdEncoding.EncodeToString(data) }

// spaced is a path as a timeline's address writes it.
func spaced(path string) string { return strings.ReplaceAll(filepath.ToSlash(path), " ", "%20") }
