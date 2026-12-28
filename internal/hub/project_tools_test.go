package hub

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIRunsAProject(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	key := connectAI(t, h, connect.Do)
	does := func(tool, args string) string {
		t.Helper()
		said, ok := use(t, h, key, tool, args)
		if !ok {
			t.Fatalf("%s %s: %s", tool, args, said)
		}
		return said
	}
	refused := func(tool, args, why string) {
		t.Helper()
		if said, ok := use(t, h, key, tool, args); ok || !strings.Contains(said, why) {
			t.Errorf("%s %s: wanted a refusal with %q, got %v %s", tool, args, why, ok, said)
		}
	}
	id := made(t, h, "/api/projects", `{"name":"Potato history"}`)
	var part struct{ Part string }
	json.Unmarshal([]byte(does("add_part", `{"project":"`+id+`","name":"Intro"}`)), &part)
	var famine struct{ Part string }
	json.Unmarshal([]byte(does("add_part", `{"project":"`+id+`","name":"The famine","kind":"freestyle"}`)), &famine)
	if part.Part == "" || famine.Part == "" {
		t.Fatal("each part comes back with its id")
	}
	refused("add_part", `{"project":"nope","name":"x"}`, "isn't in the running order any more")
	refused("add_part", `{"project":"`+id+`","name":" "}`, "name")
	other := made(t, h, "/api/projects", `{"name":"No parts"}`)
	refused("make_edit", `{"project":"`+other+`"}`, "has no parts yet")
	if err := h.running().Mark("project", other, projects.Deleted, nil); err != nil {
		t.Fatal(err)
	}
	contains(t, "the order", does("list_projects", `{}`), `"name":"Potato history"`, `"name":"Intro"`, `"kind":"freestyle"`, `"filming":null`, `"found_in_folders":[]`)

	// Film this, with no prompter open: the part is still the one being filmed
	contains(t, "filming", does("film_part", `{"project":"`+id+`","part":"`+famine.Part+`"}`), `"filming":true`, "Nothing is recording")
	contains(t, "now", does("list_projects", `{}`), `"filming":{"project":"`+id+`","part":"`+famine.Part+`"`)
	does("film_part", `{"project":"`+id+`","part":""}`)
	contains(t, "finished", does("list_projects", `{}`), `"filming":null`)
	refused("film_part", `{"project":"`+id+`","part":"nope"}`, "isn't in the running order any more")

	// a recording with no part is sorted, moved and set aside
	write(t, filepath.Join(folder, "A recording", "shoot.json"), `{"format":"shoot","version":1,"id":"rec1","name":"Spuds","started":{"ts":1}}`)
	write(t, filepath.Join(folder, "A recording", "XML", "x synced.xml"), `<xmeml><project><children><sequence id="s"><duration>250</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`)
	contains(t, "loose", does("list_projects", `{}`), `"no_part_yet":[{`, `"id":"rec1"`, `"camera_takes":0`)
	refused("place_recording", `{"recording":"rec1"}`, "Say which project and part")
	does("place_recording", `{"recording":"rec1","project":"`+id+`","part":"`+part.Part+`"}`)
	contains(t, "sorted", does("list_projects", `{}`), `"no_part_yet":[]`, `"id":"rec1"`)
	refused("place_recording", `{"recording":"rec1","project":"`+id+`","part":"nope"}`, "isn't in the running order any more")

	// Ready to edit
	edit := does("make_edit", `{"project":"`+id+`"}`)
	contains(t, "the edit", edit, "Potato history.xml")
	refused("make_edit", `{"project":"nope"}`, "isn't in the running order any more")

	// the Archive
	contains(t, "away", does("archive_project", `{"project":"`+id+`","away":true}`), `"archived":true`)
	contains(t, "listed as put away", does("list_projects", `{}`), `"archived":true`)
	does("archive_project", `{"project":"`+id+`","away":false}`)

	// a project carried here on a drive
	potato := filepath.Join(folder, "Chips today")
	write(t, filepath.Join(potato, "project.json"), `{"format":"project","version":1,"id":"chips1","name":"Chips today"}`)
	write(t, filepath.Join(potato, "1 Frying", "part.json"), `{"format":"part","version":1,"project":"chips1","id":"cf1","name":"Frying"}`)
	contains(t, "found", does("list_projects", `{}`), `"found_in_folders":[{"id":"chips1","name":"Chips today"`)
	refused("add_found_project", `{"project":"nope"}`, "No project with that id")
	contains(t, "added", does("add_found_project", `{"project":"chips1"}`), `"project":"chips1"`, `"parts":1`)
	contains(t, "in the list", does("list_projects", `{}`), `"found_in_folders":[]`, `"name":"Frying"`)

	_, log := ask(h, here, "GET", "/api/connector", "")
	contains(t, "what the person sees it did", log, "Add the part “Intro” to “Potato history”", "Make the edit of “Potato history”", "Put “Potato history” in the Archive", "Add “Chips today”, found in a folder")
}

const footageWaiting = `{"list":{"rows":[{"state":"unmatched","name":"C0031.MP4","about":"Osmo, 2 min","dev":"sda1","id":"abc"},{"state":"safe","name":"C0001.MP4"}]},
	"older":[{"key":"1-2","about":"Today, 14:02 to 14:31, 7 clips"}],"for":[{"to":"part:x:p2","name":"Potato history: 2. The famine"}],"ask":{"key":"k","say":"Clips that are in no session: what are they for?"}}`

func TestAnAIAnswersWhatFootageIsFor(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/footage": footageWaiting, "/footage/clip": `{}`, "/delivery": `{"auto":false,"destination":"drive"}`})
	said, _ := use(t, h, key, "list_projects", `{}`)
	contains(t, "what is waiting", said, `"footage_to_place"`, `"shootings":[{"key":"1-2"`, `"clips":[{"about":"Osmo, 2 min","clip":"abc","device":"sda1","name":"C0031.MP4"}]`, `"to":"part:x:p2"`)
	if strings.Contains(said, "C0001") {
		t.Error("a clip that has its place isn't offered")
	}
	if said, ok := use(t, h, key, "place_footage", `{"to":"part:x:nope","shooting":"1-2"}`); ok || !strings.Contains(said, "isn't one of the choices") {
		t.Error("a place that wasn't offered is refused:", said)
	}
	if said, ok := use(t, h, key, "place_footage", `{"to":"part:x:p2"}`); ok || !strings.Contains(said, "shooting's key, or a clip's") {
		t.Error("it has to say which clips:", said)
	}
	if said, ok := use(t, h, key, "place_footage", `{"to":"part:x:p2","shooting":"1-2"}`); !ok || !strings.Contains(said, `"copying":true`) {
		t.Fatal("with no upload to follow it is done at once:", said)
	}
	if said, ok := use(t, h, key, "place_footage", `{"to":"part:x:p2","device":"sda1","clip":"abc"}`); !ok {
		t.Fatal(said)
	}
	if got := strings.Join(*asked, " | "); got != `/footage/clip {"do":"bring","key":"1-2","to":"part:x:p2"} | /footage/clip {"dev":"sda1","do":"pick","id":"abc","to":"part:x:p2"}` {
		t.Errorf("what PiPrompter was asked: %s", got)
	}

	// With After filming set to upload by itself, it waits for the person's yes, and nothing is copied meanwhile
	uploads := pretendApp(t, h, "piprompter", map[string]string{"/footage": footageWaiting, "/footage/clip": `{}`, "/delivery": `{"auto":true,"destination":"drive"}`})
	said, ok := use(t, h, key, "place_footage", `{"to":"part:x:p2","shooting":"1-2"}`)
	if !ok || !strings.Contains(said, `"state":"waiting for the person"`) || len(*uploads) != 0 {
		t.Errorf("it waits: %s, asked %v", said, *uploads)
	}

	// One that only looks sees what waits, and can't answer
	looker := connectAI(t, h, connect.Look)
	if said, ok := use(t, h, looker, "list_projects", `{}`); !ok || !strings.Contains(said, "footage_to_place") {
		t.Error("it can see:", said)
	}
	for _, tool := range []string{"add_part", "film_part", "place_recording", "make_edit", "archive_project", "add_found_project", "place_footage"} {
		if said, ok := use(t, h, looker, tool, `{}`); ok {
			t.Error("one that only looks could use", tool, said)
		}
	}
}
