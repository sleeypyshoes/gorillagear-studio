package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A project's folder is made in the place that was chosen, found again by its id, and shown on the machine it is on.
func TestAProjectsOwnFolder(t *testing.T) {
	h, did := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	old := filepath.Join(t.TempDir(), "takes", "Projects")
	place := filepath.Join(t.TempDir(), "Videos", "GORILLAGEAR Studio")
	for _, f := range []string{old, filepath.Dir(place)} {
		if err := os.MkdirAll(f, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := suite.ChangeShootFolders(h.Dir, old, ""); err != nil {
		t.Fatal(err)
	}
	first := made(t, h, "/api/projects", `{"name":"Potato: history?"}`)

	// With no place chosen it goes where the prompter keeps its projects, and says which project it is as the prompter does
	folder, err := h.projectFolder(first)
	if err != nil || folder != filepath.Join(old, "Potato history") {
		t.Fatal(folder, err)
	}
	var said map[string]any
	data, _ := os.ReadFile(filepath.Join(folder, "project.json"))
	if json.Unmarshal(data, &said); said["format"] != "project" || said["id"] != first || said["name"] != "Potato: history?" || said["version"] != 1.0 {
		t.Error(string(data))
	}

	// A place is chosen: a folder that isn't there yet is made, and nothing that is there moves
	if code, text := ask(h, here, "POST", "/api/settings", `{"open_to_network":true}`); code != 200 {
		t.Fatal(code, text)
	}
	if code, text := ask(h, phone, "POST", "/api/settings", `{"projects":`+quoted(place)+`}`); code != 403 {
		t.Error("another device chose where projects are kept", code, text)
	}
	if code, text := ask(h, here, "POST", "/api/settings", `{"projects":`+quoted(place)+`}`); code != 409 || suite.ProjectsPlace(h.Dir) != "" {
		t.Error("a place was chosen that an older prompter wouldn't look in", code, text)
	}
	prompterKnows(t, h)
	if code, text := ask(h, here, "POST", "/api/settings", `{"projects":`+quoted(place)+`}`); code != 200 {
		t.Fatal(code, text)
	}
	if suite.ProjectsPlace(h.Dir) != place || !slices.Contains(suite.ShootFolders(h.Dir), place) || !slices.Contains(suite.ShootFolders(h.Dir), old) {
		t.Error(suite.ProjectsPlace(h.Dir), suite.ShootFolders(h.Dir))
	}
	if again, _ := h.projectFolder(first); again != folder {
		t.Error("the first project's folder moved", again)
	}
	second := made(t, h, "/api/projects", `{"name":"potato history"}`)
	third := made(t, h, "/api/projects", `{"name":"Potato history"}`)
	two, _ := h.projectFolder(second)
	three, _ := h.projectFolder(third)
	if two != filepath.Join(place, "potato history") || three != filepath.Join(place, "Potato history 2") {
		t.Error("two projects of one name share a folder", two, three)
	}
	if again, _ := h.projectFolder(second); again != two {
		t.Error("made twice", again)
	}
	if _, err := h.projectFolder("nope"); err == nil {
		t.Error("a folder for no project")
	}
	if _, text := ask(h, here, "GET", "/api/state", ""); !strings.Contains(text, `"projects":`+quoted(place)) {
		t.Error("Settings doesn't say where", text)
	}
	if code, _ := ask(h, here, "POST", "/api/settings", `{"projects":"somewhere/else"}`); code != 400 {
		t.Error("a place that is no whole path", code)
	}

	// The page is told where each is kept, and Open folder shows it: only on the machine itself
	if _, text := ask(h, here, "GET", "/api/projects", ""); !strings.Contains(text, quoted(first)+":"+quoted(folder)) {
		t.Error(text)
	}
	if _, text := ask(h, phone, "GET", "/api/projects", ""); strings.Contains(text, "takes") || !strings.Contains(text, `"kept":{}`) {
		t.Error("another device is told where files are", text)
	}
	if code, _ := ask(h, here, "POST", "/api/projects/"+second+"/folder", "{}"); code != 200 || !slices.Contains(did.files, two) {
		t.Error(code, did.files)
	}
	if code, _ := ask(h, phone, "POST", "/api/projects/"+second+"/folder", "{}"); code != 409 {
		t.Error("opened from another device", code)
	}
	if code, _ := ask(h, here, "POST", "/api/projects/nope/folder", "{}"); code != 404 {
		t.Error(code)
	}

	// An AI is told where it is, and can leave it shut
	key := connectAI(t, h, connect.All)
	said2, ok := use(t, h, key, "open_project_folder", `{"project":"`+first+`","show":false}`)
	if contains(t, "where", said2, `"shown":false`, strings.Trim(quoted(folder), `"`)); !ok {
		t.Error(said2)
	}
	n := len(did.files)
	if said, ok := use(t, h, key, "open_project_folder", `{"project":"`+first+`"}`); !ok || !strings.Contains(said, `"shown":true`) || len(did.files) != n+1 {
		t.Error(said, did.files)
	}
	if said, ok := use(t, h, key, "open_project_folder", `{"project":"nope"}`); ok {
		t.Error(said)
	}
}

func quoted(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// On a computer, projects go somewhere easy to find unless that folder is one a program keeps sending to the cloud.
func TestTheEasyPlaceForProjects(t *testing.T) {
	home := t.TempDir()
	for kind, want := range map[string]string{suite.Windows: filepath.Join(home, "Videos", studioFolder), suite.Mac: filepath.Join(home, "Movies", studioFolder), suite.Pi: ""} {
		if got := easyPlace(kind, home); got != want {
			t.Errorf("%s: %q, not %q", kind, got, want)
		}
	}
	if got := easyPlace(suite.Windows, filepath.Join(home, "OneDrive")); got != "" {
		t.Error("projects would be recorded into OneDrive", got)
	}
	if got := easyPlace(suite.Windows, ""); got != "" {
		t.Error(got)
	}

	h, _ := newHub(t, suite.Windows)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if h.ProjectsSomewhereEasy(); suite.ProjectsPlace(h.Dir) != "" {
		t.Fatal("a place was chosen before the prompter said it looks there")
	}
	prompterKnows(t, h)
	h.ProjectsSomewhereEasy()
	place := suite.ProjectsPlace(h.Dir)
	if place != filepath.Join(home, "Videos", studioFolder) || !suite.Exists(place) {
		t.Fatal(place)
	}
	// Once somebody has chosen, it is left alone
	other := t.TempDir()
	if err := suite.SetProjectsPlace(h.Dir, other); err != nil {
		t.Fatal(err)
	}
	if h.ProjectsSomewhereEasy(); suite.ProjectsPlace(h.Dir) != other {
		t.Error("the choice was changed", suite.ProjectsPlace(h.Dir))
	}
	pi, _ := newHub(t, suite.Pi)
	if pi.ProjectsSomewhereEasy(); suite.ProjectsPlace(pi.Dir) != "" {
		t.Error("a Pi's projects were moved off its drive")
	}
}

// prompterKnows leaves the line a prompter writes once it looks for projects in the place chosen in Studio.
func prompterKnows(t *testing.T, h *Hub) {
	t.Helper()
	path := filepath.Join(h.Dir, "shoots.json")
	said := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &said)
	}
	said["projects_known"] = true
	data, _ := json.Marshal(said)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// With nowhere to keep projects, one that was filmed before they had folders keeps to the folder its edits are in.
func TestAProjectWithOnlyItsEdits(t *testing.T) {
	h, _ := newHub(t, suite.Linux)
	id := made(t, h, "/api/projects", `{"name":"The race"}`)
	if folder, err := h.projectFolder(id); err == nil {
		t.Error("a folder from nowhere", folder)
	}
	edits, book := t.TempDir(), filepath.Join(h.Dir, "running-orders.json")
	data, _ := os.ReadFile(book)
	var kept map[string]any
	if err := json.Unmarshal(data, &kept); err != nil {
		t.Fatal(err)
	}
	kept["projects"].([]any)[0].(map[string]any)["edit"] = map[string]any{"at": 1, "folder": edits, "file": "a.xml", "recordings": []string{}}
	data, _ = json.Marshal(kept)
	write(t, book, string(data))
	if folder, err := h.projectFolder(id); err != nil || folder != edits {
		t.Error(folder, err)
	}
}
