package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIWithAnOldListOfToolsReachesTheNewOnes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Look)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording, "/assist/do": `{"recording":"s2","changed":[]}`})
	said, _ := use(t, h, key, "studio_status", `{}`)
	contains(t, "every tool is named", said, `"correct_recording"`, `"play_recording"`, "use_tool")
	said, ok := use(t, h, key, "use_tool", `{"tool":"correct_recording","explain":true}`)
	if contains(t, "what it takes", said, "repeats", "session"); !ok || len(*asked) != 0 {
		t.Error("to explain it is not to run it", *asked)
	}
	if said, ok := use(t, h, key, "use_tool", `{"tool":"correct_recording","arguments":{"how":"repeats"}}`); !ok || !strings.Contains(last(asked), `"how":"repeats"`) {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "use_tool", `{"tool":"correct_recording","arguments":{"how":"guess","line":1}}`); ok || !strings.Contains(said, "Pick fit") {
		t.Error("what it refuses is said:", said)
	}
	before := len(*asked)
	for who, tool := range map[string]string{key: "fly", looker: "correct_recording"} {
		if said, ok := use(t, h, who, "use_tool", `{"tool":"`+tool+`","arguments":{"how":"repeats"}}`); ok {
			t.Error("it goes no further than the AI may:", said)
		}
	}
	if _, ok := use(t, h, key, "use_tool", `{"tool":"use_tool"}`); ok || len(*asked) != before {
		t.Error("it can't use itself")
	}
}

func TestAnAIChangesASetting(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, asks, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Do), connectAI(t, h, connect.Look)
	const theirs = `{"settings":[{"id":"said","where":"Prompter","name":"What was said","does":"Shows the words heard.","value":false},
		{"id":"upload","where":"After filming","name":"Upload","does":"Sends it to Drive.","value":"ask","can_send_things_out":true}],"not_here":"Its PIN."}`
	asked := pretendApp(t, h, "piprompter", map[string]string{settingsPath: theirs})
	said, _ := use(t, h, looker, "list_settings", `{}`)
	contains(t, "both lists", said, `"id":"said"`, `"id":"colours"`, "Its PIN.", "linking machines")
	said, _ = use(t, h, looker, "list_settings", `{"find":"What said"}`)
	if contains(t, "found", said, `"id":"said"`); strings.Contains(said, `"id":"colours"`) {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "change_setting", `{"setting":"colours","value":"dark"}`); !ok || h.theme() != "dark" || !strings.Contains(said, `"was":`) {
		t.Error(said, h.theme())
	}
	if said, ok := use(t, h, key, "change_setting", `{"setting":"hire_links","value":false}`); !ok || !h.snapshot().NoHire {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "change_setting", `{"setting":"premiere_year","value":2026}`); !ok || suite.Premiere(h.Dir) != 2026 {
		t.Error(said)
	}
	for args, why := range map[string]string{`{"setting":"colours","value":"pink"}`: "no colour theme", `{"setting":"hire_links","value":"no"}`: "choices", `{"setting":"premiere_year","value":1.5}`: "choices", `{"setting":"pin","value":""}`: "no setting"} {
		if said, ok := use(t, h, key, "change_setting", args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
	if len(*asked) != 0 {
		t.Error("the prompter was asked to change something:", *asked)
	}
	if _, ok := use(t, h, key, "change_setting", `{"setting":"said","value":true}`); !ok || last(asked) != settingsPath+` {"id":"said","value":true}` {
		t.Error(*asked)
	}
	before := len(*asked)
	if said, _ := use(t, h, asks, "change_setting", `{"setting":"upload","value":"always"}`); !strings.Contains(said, waiting) || len(*asked) != before {
		t.Error("what can send something out waits for a yes, for an AI that asks first:", said)
	}
	if said, ok := use(t, h, looker, "change_setting", `{"setting":"said","value":true}`); ok {
		t.Error("one that only looks changed a setting:", said)
	}

	h, _ = newHub(t, suite.Windows)
	key = connectAI(t, h, connect.All)
	pretendApp(t, h, "piprompter", map[string]string{})
	said, ok := use(t, h, key, "list_settings", `{}`)
	if contains(t, "an older PiPrompter", said, "0.37.0", `"id":"colours"`); !ok {
		t.Error(said)
	}
}

func TestAnAIIsToldToSayNothingWhileItRecords(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	for sound, quiet := range map[string]bool{`{"on":true}`: true, `{"on":false}`: false} {
		pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording, "/control": `{"told":"Started","sound":` + sound + `}`, "/assist/do": `{"lines":1,"sound":` + sound + `}`})
		for tool, args := range map[string]string{"control_prompter": `{"do":"start"}`, "redo_line": `{"lines":[1]}`} {
			if said, _ := use(t, h, key, tool, args); strings.Contains(said, "never read it out") != quiet {
				t.Error(tool, sound, said)
			}
		}
	}
}

func TestARecordingWithNoPartIsKnownByItsWords(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	key := connectAI(t, h, connect.Look)
	id := made(t, h, "/api/projects", `{"name":"Tea"}`)
	part := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Kettles"}`)
	ask(h, here, "POST", "/api/projects/"+id+"/parts/"+part, `{"script":{"title":"Kettles","filename":"Kettles.md","source":""}}`)
	shoot := filepath.Join(folder, "A recording")
	write(t, filepath.Join(shoot, "shoot.json"), `{"format":"shoot","version":1,"id":"rec1","name":"Untitled","started":{"ts":1}}`)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": `{"recordings":[]}`,
		"/jobs":   `{"jobs":[{"stamp":"s9","facts":{"shoot":` + strconv.Quote(shoot) + `}}]}`,
		aboutPath: `{"recordings":{"s9":{"seconds":61.5,"words":140,"begins":"A kettle is a simple thing","note":"","fits":{"` + part + `":0.9}}}}`})
	said, _ := use(t, h, key, "list_projects", `{}`)
	contains(t, "what it is of", said, `"begins":"A kettle is a simple thing"`, `"seconds":61.5`, `"why":"words"`, `"part":"`+part+`"`)
	if !strings.Contains(last(asked), `"listen":true,"recordings":["s9"],"scripts":[{"filename":"Kettles.md","key":"`+part+`"`) {
		t.Error(*asked)
	}
	// The page has it a moment later, and never has the words made out by being looked at
	for i := 0; ; i++ {
		if _, body := ask(h, here, "GET", "/api/projects", ""); strings.Contains(body, `"why":"words"`) {
			break
		}
		if i > 100 {
			t.Fatal("the page never had the better guess")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(last(asked), `"listen":false`) {
		t.Error(last(asked))
	}
}

func TestWhatCameWithAnUpdateIsNamed(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Look)
	if said, _ := use(t, h, key, "studio_status", `{}`); strings.Contains(said, "new_tools") {
		t.Error("the first time, nothing is new:", said)
	}
	// As if the last Studio had neither of these
	path := filepath.Join(h.Dir, toolsFile)
	var since map[string]int64
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &since) != nil {
		t.Fatal(err, string(data))
	}
	delete(since, "play_recording")
	delete(since, "list_settings")
	if err := suite.WriteJSON(path, since); err != nil {
		t.Fatal(err)
	}
	for range 2 { // and it is still new the second time
		said, _ := use(t, h, key, "studio_status", `{}`)
		contains(t, "what came", said, `"new_tools":{"list_settings":`, `"play_recording":"`, "use_tool runs it")
	}
	if said, _ := use(t, h, looker, "studio_status", `{}`); !strings.Contains(said, `"new_tools":{"list_settings":`) || strings.Contains(said, `"play_recording":"`) {
		t.Error("only those it may use:", said)
	}
	if fresh := h.newTools(time.Now().Add(newFor + time.Hour)); len(fresh) != 0 {
		t.Error("a week later they aren't new:", fresh)
	}
}
