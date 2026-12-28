package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const readingNow = `{"doing":"reading","sound":{"on":true,"seconds":4.2,"file":"/x/run_01.wav"},"script":{"title":"Facts","filename":"Facts.md","line":2},"screens":[{"right_script":true}],"problems":[]}`

func TestAnAIStartsAProjectThatStudioHas(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	// With no prompter open, it is made here
	said, ok := use(t, h, key, "add_project", `{"name":"Pizza"}`)
	var got struct{ Project string }
	json.Unmarshal([]byte(said), &got)
	if _, _, err := h.running().Order(got.Project); !ok || err != nil {
		t.Fatal(said, err)
	}
	if said, ok := use(t, h, key, "add_project", `{"name":"pizza"}`); ok || !strings.Contains(said, got.Project) {
		t.Error("a second one of the same name isn't made, and it says which there is:", said)
	}
	// PiPrompter's own id does as well as Studio's, and only one is ever given out
	pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[{"id":"pp1","name":"Pizza","studio":"` + got.Project + `","archived":true}],
		"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved","project":"pp1"}]}`})
	if said, ok := use(t, h, key, "add_part", `{"project":"pp1","name":"Voice","kind":"voiceover","day":"2026-12-28","filename":"Facts.md"}`); !ok || !strings.Contains(said, `"Facts.md"`) {
		t.Fatal(said)
	}
	p, _, _ := h.running().Order(got.Project)
	if len(p.Parts) != 1 || p.Parts[0].Kind != projects.Voiceover || p.Parts[0].Day != "2026-12-28" || p.Parts[0].Script == nil {
		t.Errorf("%+v", p.Parts)
	}
	said, _ = use(t, h, key, "list_scripts", `{}`)
	contains(t, "one id", said, `"id":"`+got.Project+`"`, `"archived":true`, `"project":"`+got.Project+`"`)
	if strings.Contains(said, "pp1") {
		t.Error("the prompter's own id isn't given out:", said)
	}
}

func TestAnAIChangesAPart(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	id := made(t, h, "/api/projects", `{"name":"Pizza"}`)
	one, two := made(t, h, "/api/projects/"+id+"/parts", `{"name":"One"}`), made(t, h, "/api/projects/"+id+"/parts", `{"name":"Two"}`)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[],"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved"}],"title":"New","filename":"New.md","source":"saved"}`})
	at := `{"project":"` + id + `","part":"` + two + `"`
	for _, args := range []string{`,"kind":"voiceover","name":"Voice","position":1,"day":"2026-12-28"}`} {
		if said, ok := use(t, h, key, "update_part", at+args); !ok {
			t.Fatal(said)
		}
	}
	for args, why := range map[string]string{`}`: "Say what to change", `,"day":"tomorrow"}`: "2026-12-31", `,"kind":"dance"}`: "wasn't understood"} {
		if said, ok := use(t, h, key, "update_part", at+args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
	part := func() projects.Part {
		p, _, err := h.running().Order(id)
		if err != nil {
			t.Fatal(err)
		}
		return p.Parts[0]
	}
	if p := part(); p.ID != two || p.Name != "Voice" || p.Kind != projects.Voiceover || p.Day != "2026-12-28" {
		t.Errorf("%+v", p)
	}
	if said, ok := use(t, h, key, "set_part_script", at+`,"filename":"Facts.md"}`); !ok || part().Script == nil || part().Script.Title != "Facts" {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "set_part_script", at+`,"filename":"Nope.md"}`); ok || part().Script.Title != "Facts" {
		t.Error("a script that isn't there:", said)
	}
	if said, ok := use(t, h, key, "set_part_script", at+`,"script_text":"Pizza was made in Naples."}`); !ok || part().Script.Filename != "New.md" {
		t.Error("written and attached in one go:", said)
	}
	contains(t, "it is called after the part", strings.Join(*asked, " "), `/scripts {"name":"Voice","project":"","text":"Pizza was made in Naples."}`)
	if said, ok := use(t, h, key, "set_part_script", at+`,"remove":true}`); !ok || part().Script != nil {
		t.Error(said)
	}

	// Deleting waits for the person, and can be undone
	for tool, args := range map[string]string{"remove_part": `{"project":"` + id + `","part":"` + one + `"}`, "delete_project": `{"project":"` + id + `"}`} {
		said, ok := use(t, h, key, tool, args)
		if _, _, err := h.running().Order(id); !ok || !strings.Contains(said, waiting) || err != nil {
			t.Fatal(tool, said, err)
		}
		var ask struct{ Request string }
		json.Unmarshal([]byte(said), &ask)
		does(t, h, "/api/requests/"+ask.Request, `{"yes":true}`, 200)
		said, _ = use(t, h, key, "check_request", `{"request":"`+ask.Request+`"}`)
		var done struct{ Result struct{ Undo string } }
		json.Unmarshal([]byte(said), &done)
		if said, ok := use(t, h, key, "undo_delete", `{"undo":"`+done.Result.Undo+`"}`); !ok {
			t.Error(tool, said)
		}
		if p, _, err := h.running().Order(id); err != nil || len(p.Parts) != 2 {
			t.Error(tool, "isn't back:", p, err)
		}
	}
}

func TestAnAISeesWhatIsReallyRecorded(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.Record), connectAI(t, h, connect.Look)
	line := func(n, more string) string { return `{"line":` + n + `,"sound":{"problems":[]}` + more + `}` }
	asked := pretendApp(t, h, "piprompter", map[string]string{"/assist": readingNow, "/assist/sound": `{"microphone":"USB mic","level":{"peak":-12}}`,
		"/recordings":          `{"recordings":[{"stamp":"s1","name":"Facts","takes":3}]}`,
		"/assist/recording/s1": `{"recording":"s1","lines":[` + line("1", "") + `,` + line("2", `,"read_again":true,"why":"A word was missed"`) + `,` + line("3", `,"takes":0`) + `],"read_again":[2]}`,
		"/assist/do":           `{"lines":1,"filename":"Facts.md","source":"saved","before":"b.md","sound":{"on":true}}`,
		"/assist/look":         `{"text_size":60}`,
		"/control":             `{"told":"Reading","sound":{"on":true,"file":"/x/run_01.wav"},"warnings":["No camera is connected, so this is sound only"]}`,
		"/scripts/open":        `{}`,
		"/scripts":             `{"projects":[],"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved"}]}`,
	})
	for tool, want := range map[string]string{"recording_status": `"seconds":4.2`, "audio_status": "USB mic", "check_recording": `"lines_with_no_read":[3],"lines_with_nothing_wrong":1`} {
		if said, ok := use(t, h, looker, tool, `{}`); !ok || !strings.Contains(said, want) {
			t.Error(tool, said)
		}
	}
	if said, _ := use(t, h, key, "check_recording", `{"session":"s1","all_lines":true}`); strings.Count(said, `"line":`) != 3 {
		t.Error("every line when asked:", said)
	}
	for tool, args := range map[string]string{"redo_line": `{"lines":[2]}`, "clear_prompter": `{}`, "set_microphone": `{"microphone":2}`, "prompter_settings": `{"text_size":60}`,
		"update_script": `{"filename":"Facts.md","text":"New"}`, "delete_script": `{"filename":"Facts.md"}`, "open_page": `{"page":"home"}`} {
		if said, ok := use(t, h, looker, tool, args); ok {
			t.Error("one that only looks could use", tool, said)
		}
		if said, ok := use(t, h, key, tool, args); !ok || tool == "delete_script" != strings.Contains(said, waiting) {
			t.Error(tool, said)
		}
	}
	contains(t, "what PiPrompter was asked", strings.Join(*asked, " | "), `"do":"redo"`, `"lines":[2]`, `"do":"clear"`, `"mic":2`, `/assist/look {"text_size":60}`, `"do":"edit_script"`)
	if strings.Contains(strings.Join(*asked, ""), "delete_script") {
		t.Error("nothing is deleted before the yes")
	}
	said, _ := use(t, h, key, "control_prompter", `{"do":"start"}`)
	contains(t, "a start says what came of it", said, `"on":true`, "No camera is connected")
	if g := h.going(); g == nil || g.Page != "prompter" {
		t.Error("Studio's window turns to the prompter")
	}
	said, _ = use(t, h, key, "show_script", `{"filename":"Facts.md","source":"saved"}`)
	contains(t, "what is on the screen", said, `"right_script":true`, `"line":2`)
}

func TestAskingIsTheYes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/control": `{"told":"Reading"}`, "/scripts": `{"projects":[],"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved"}]}`})
	said, _ := use(t, h, key, "control_prompter", `{"do":"start"}`)
	var ask struct{ Request string }
	json.Unmarshal([]byte(said), &ask)
	contains(t, "it says how to stop being asked", said, "Always do what I ask")
	does(t, h, "/api/requests/"+ask.Request, `{"yes":true,"always":true}`, 200)
	if said, ok := use(t, h, key, "control_prompter", `{"do":"start"}`); !ok || strings.Contains(said, waiting) || len(*asked) != 2 {
		t.Error("the next one isn't asked about:", said, *asked)
	}
	// Nor anything else, and that once is enough for all of it
	if said, _ := use(t, h, key, "after_filming", `{"mode":"automatic"}`); strings.Contains(said, waiting) {
		t.Error(said)
	}
	// Recording without asking, from before, stays only that
	if said, _ := use(t, h, connectAI(t, h, connect.Record), "after_filming", `{"mode":"automatic"}`); !strings.Contains(said, waiting) {
		t.Error(said)
	}
}

func TestSeeingThroughTheCameras(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	pretendApp(t, h, "multicam", map[string]string{"/api/state": `{"cameras":[{"id":"wide","name":"Wide","enabled":true,"state":{"colour":{"log":true,"lut":"S-Log3 (built in)","text":"In log: S-Log3"}}},{"id":"top","name":"Top","enabled":true},{"id":"off","name":"Off","enabled":false}]}`,
		"/snapshot/wide.jpg": "\xff\xd8a picture"})
	if said, ok := use(t, h, key, "look_at_cameras", `{}`); ok || !strings.Contains(said, "See through the cameras") {
		t.Fatal("it is off until the person switches it on:", said)
	}
	does(t, h, "/api/connector/switch", `{"sees":true}`, 200)
	_, body := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look_at_cameras","arguments":{}}}`, "Authorization", "Bearer "+key)
	contains(t, "a picture and what it is of", body, `"type":"image"`, `"mimeType":"image/jpeg"`, `"data":"/9hhIHBpY3R1cmU="`, `Wide`, "It has no picture now", "In log: S-Log3", "The viewing LUT S-Log3 (built in)")
	_, plain := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look_at_cameras","arguments":{"camera":"wide","as_recorded":true}}}`, "Authorization", "Bearer "+key)
	contains(t, "as it is recorded", plain, `"type":"image"`, "No viewing LUT")
	if strings.Contains(body, `"Off"`) {
		t.Error("one that is switched off isn't asked:", body)
	}
	if said, ok := use(t, h, key, "look_at_cameras", `{"camera":"nope"}`); ok {
		t.Error(said)
	}
}
