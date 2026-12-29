package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// aProject has one part, with a recording that PiPrompter's own files in internal/timeline/testdata are the edit of.
func aProject(t *testing.T, h *Hub, from string, files ...string) (id, folder string) {
	t.Helper()
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder = t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	id = made(t, h, "/api/projects", `{"name":"Birds"}`)
	part := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	kind := "camera"
	if strings.HasPrefix(from, "voiceover") {
		kind = "mic"
	}
	write(t, filepath.Join(folder, "one", "shoot.json"), `{"format":"shoot","version":1,"id":"one","started":{"ts":1},"devices":[{"id":"a","kind":"`+kind+`","name":"A"}]}`)
	data, err := os.ReadFile(filepath.Join("..", "timeline", "testdata", from))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(folder, "one", "XML", "Intro - Premiere.xml"), string(data))
	for _, f := range files {
		write(t, filepath.Join(folder, "one", filepath.FromSlash(f)), "x")
	}
	does(t, h, "/api/recordings/one/place", `{"project":"`+id+`","part":"`+part+`"}`, 200)
	return id, folder
}

func onlyThese(ids ...string) func(string) string {
	return func(id string) string {
		for _, i := range ids {
			if i == id {
				return "/apps/" + id
			}
		}
		return ""
	}
}

func TestSoundOnlyOpensInTheSoundEditor(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	h.whereIs = onlyThese("audition", "premiere")
	id, folder := aProject(t, h, "voiceover cleaned.xml", "Audio/Facts - Sound 1 Original.wav", "Audio/Facts - Sound 2 Cleaned.wav")
	does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	out := filepath.Join(folder, "Projects", "Birds")
	if s := readText(t, filepath.Join(out, "Birds.sesx")); !strings.Contains(s, "<sesx") {
		t.Error("no session:", s)
	}
	readText(t, filepath.Join(out, "Birds.xml")) // Premiere's is there too
	_, said := ask(h, here, "GET", "/api/projects", "")
	contains(t, "the edit", said, `"sound_only":true`, `"session":"Birds.sesx"`)

	contains(t, "opened", does(t, h, "/api/projects/"+id+"/edit/open", `{}`, 200), `"editor":"Adobe Audition"`, `"opened":true`)
	if len(d.started) != 1 || !strings.HasSuffix(d.started[0], "Birds.sesx") {
		t.Error(d.started)
	}
	contains(t, "premiere", does(t, h, "/api/projects/"+id+"/edit/open", `{"editor":"premiere"}`, 200), "Birds.xml", "File, Import")
	if len(d.files) != 1 || d.files[0] != out {
		t.Error("Premiere can't be given a file, so its folder is shown:", d.files)
	}
	contains(t, "not here", does(t, h, "/api/projects/"+id+"/edit/open", `{"editor":"reaper"}`, 409), "made for another program")
	if code, _ := ask(h, phone, "POST", "/api/projects/"+id+"/edit/open", `{}`); code != 409 {
		t.Error("only on the machine itself:", code)
	}

	// another one is picked, and the next edit is made for it
	does(t, h, "/api/settings", `{"sound_editor":"nope"}`, 400)
	does(t, h, "/api/settings", `{"sound_editor":"reaper"}`, 200)
	does(t, h, "/api/projects/"+id+"/edit", `{"fresh":true}`, 200)
	if s := readText(t, filepath.Join(out, "Birds 2.rpp")); !strings.HasPrefix(s, "<REAPER_PROJECT") {
		t.Error(s)
	}
	contains(t, "not installed", does(t, h, "/api/projects/"+id+"/edit/open", `{}`, 409), "isn't on this machine")
}

func TestAnySyncAsksForTheProjects(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	h.whereIs = onlyThese()
	id, folder := aProject(t, h, "piprompter - Premiere.xml", "Footage/Wide/C0001.MP4", "Footage/Close/C0001.MP4", "Audio/Intro - Sound 1 Original.wav", "Audio/Intro - Sound 2 Cleaned.wav")
	made(t, h, "/api/projects/"+id+"/parts", `{"name":"The end"}`)
	if code, _ := ask(h, phone, "GET", "/api/sync/projects", ""); code != 403 {
		t.Error("it says where the footage is, so only here:", code)
	}
	_, said := ask(h, here, "GET", "/api/sync/projects", "")
	quoted, _ := json.Marshal(filepath.Join(folder, "one"))
	contains(t, "projects", said, `"name":"Birds"`, `"pictures":true`, `"dir":`+string(quoted), `"edited":true`, `{"id":`, `"name":"The end","number":2,"recordings":[]`)

	code, said := ask(h, here, "GET", "/api/sync/projects/"+id, "")
	if code != 200 {
		t.Fatal(said)
	}
	contains(t, "the timeline", said, `"kind":"video"`, `"kind":"audio"`, `"gap":"Not recorded yet"`, `C0001.MP4`)
	if code, _ = ask(h, here, "GET", "/api/sync/projects/nope", ""); code != 404 {
		t.Error(code)
	}

	does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	_, said = ask(h, here, "GET", "/api/projects", "")
	if strings.Contains(said, "sound_only") {
		t.Error("it has pictures:", said)
	}
	contains(t, "sound editor", does(t, h, "/api/projects/"+id+"/edit/open", `{"editor":"audition"}`, 409), "has pictures")
}

func TestOnlyANewEnoughAnySyncShowsAProject(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	for version, ok := range map[string]bool{"0.22.0": false, "0.23.0": true} {
		if got := h.showsInSync([]suite.App{{ID: "anysync", Installed: true, Version: version}}) == nil; got != ok {
			t.Error(version, got)
		}
	}
	if h.showsInSync(nil) == nil {
		t.Error("it isn't here")
	}
}
