package hub

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const oneRecording = `{"recordings":[{"stamp":"s2","name":"Tea","takes":3},{"stamp":"s1","name":"Facts","takes":3}]}`

func last(asked *[]string) string {
	if len(*asked) == 0 {
		return ""
	}
	return (*asked)[len(*asked)-1]
}

func TestAnAICorrectsATake(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Look)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording,
		"/assist/do": `{"recording":"s2","changed":[{"line":4,"take":1,"at":1.2,"ends":3.4}],"undo":"0001","edit_behind":true}`})
	said, ok := use(t, h, key, "correct_recording", `{"how":"fit"}`)
	if !ok || last(asked) != `/assist/do {"do":"correct","how":"fit","recording":"s2"}` {
		t.Fatal(said, *asked)
	}
	contains(t, "what changed, how to undo it, and what comes next", said, `"line":4`, `"undo":"correction|s2|0001"`, "work_on_session")
	for args, want := range map[string]string{
		`{"session":"s1","how":"fit","lines":[4,5]}`:               `"lines":[4,5],"recording":"s1"`,
		`{"session":"s1","how":"times","line":4,"end":3.5}`:        `"end":3.5,"how":"times","line":4,"recording":"s1","run":"","start":null`,
		`{"session":"s1","how":"split","line":4,"at":2.5,"to":5}`:  `"at":2.5,"do":"correct","how":"split","line":4,"recording":"s1","to":5`,
		`{"session":"s1","how":"join","line":4,"reads":[1,2]}`:     `"how":"join","line":4,"recording":"s1","takes":[1,2]`,
		`{"session":"s1","how":"good_as_it_is","lines":[4]}`:       `"again":false,"do":"correct","how":"flag","lines":[4]`,
		`{"session":"s1","how":"leave_out","lines":[6,7]}`:         `{"do":"correct","how":"leave_out","lines":[6,7],"recording":"s1"}`,
		`{"session":"s1","how":"put_back","line":6}`:               `{"do":"correct","how":"put_back","lines":[6],"recording":"s1"}`,
		`{"session":"s1","how":"read_again","line":4}`:             `"again":true,"do":"correct","how":"flag","lines":[4]`,
		`{"session":"s1","how":"cut","line":4,"from":2,"until":3}`: `"do":"correct","from":2,"how":"cut","line":4,"recording":"s1","until":3`,
		`{"session":"s1","how":"repeats"}`:                         `{"do":"correct","how":"repeats","recording":"s1"}`,
	} {
		if said, ok := use(t, h, key, "correct_recording", args); !ok || !strings.Contains(last(asked), want) {
			t.Error(args, said, last(asked))
		}
	}
	before := len(*asked)
	for args, why := range map[string]string{`{"how":"times","line":4}`: "Give the start", `{"how":"split","line":4}`: "where to split", `{"how":"join","line":4,"reads":[1]}`: "which two",
		`{"how":"cut","line":4,"from":1}`: "until where", `{"how":"times","end":2}`: "which line", `{"how":"guess","line":1}`: "Pick fit"} {
		if said, ok := use(t, h, key, "correct_recording", args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
	for _, tool := range []string{"correct_recording", "play_recording", "clean_sound"} {
		if said, ok := use(t, h, looker, tool, `{"how":"fit","what":"read","do":"clean"}`); ok {
			t.Error("one that only looks could use", tool, said)
		}
	}
	if len(*asked) != before {
		t.Error("nothing is sent of what is refused:", *asked)
	}
	if said, ok := use(t, h, key, "undo_delete", `{"undo":"correction|s2|0001"}`); !ok || last(asked) != `/assist/do {"do":"correct","how":"undo","recording":"s2","undo":"0001"}` {
		t.Error(said, last(asked))
	}

	pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording, "/assist/do": `409 {"error":"No such command"}`})
	if said, ok := use(t, h, key, "correct_recording", `{"how":"fit"}`); ok || !strings.Contains(said, "0.33.0") {
		t.Error("an older PiPrompter:", said)
	}
}

func TestAnAISeesWhatWasCutWrong(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording, "/assist/recording/s2": `{"recording":"s2","lines":[
		{"line":1,"takes":1},{"line":2,"takes":1,"cut_wrong":{"lost":["tea"]},"check":"The take leaves out words"},
		{"line":3,"takes":0,"cut_wrong":{"kept":false},"check":"It was read, but no take was kept of it"},{"line":4,"takes":0}]}`})
	said, _ := use(t, h, key, "check_recording", `{}`)
	contains(t, "a line that was read isn't called unread", said, `"lines_cut_wrong":[2,3]`, `"lines_with_no_read":[4]`, `"lines_with_nothing_wrong":1`, "correct_recording with fit")
}

func TestAnAIPlaysARecording(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording, "/assist/do": `{"playing":true,"line":4}`})
	for args, want := range map[string]string{`{"what":"read"}`: `{"do":"play","recording":"s2","what":"read"}`, `{"what":"line","session":"s1","line":4,"read":2}`: `{"do":"play","line":4,"recording":"s1","take":2,"what":"line"}`,
		`{"what":"pause"}`: `{"do":"play","what":"pause"}`} {
		if said, ok := use(t, h, key, "play_recording", args); !ok || last(asked) != "/assist/do "+want {
			t.Error(args, said, last(asked))
		}
	}
	if said, ok := use(t, h, key, "play_recording", `{"what":"stop"}`); !ok || last(asked) != `/assist/do {"do":"play","what":"stop"}` {
		t.Error("an older PiPrompter stops as it did:", said, last(asked))
	}
	asked = pretendApp(t, h, "piprompter", map[string]string{"/sound/stop": `{"stopped":true}`})
	if said, ok := use(t, h, key, "play_recording", `{"what":"stop"}`); !ok || !strings.Contains(said, `"stopped":true`) || last(asked) != "/sound/stop {}" {
		t.Error("stop is for all that plays:", said, last(asked))
	}
}

func TestAnAICleansTheSound(t *testing.T) {
	sound := func(more string) string {
		return `{"used":"raw","edit":"raw","oldEdit":false,"runs":[{"have":{"raw":{"gain":1}}}],"stages":{"clean":{"state":"running","asked":true,"progress":0.4},"enhance":{"state":"waiting"}},` + more + `}`
	}
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	answers := map[string]string{"/recordings": oneRecording, "/recording-sound/s2": sound(`"off":false,"enhance":{"key":true,"service":"Auphonic","minutes":3}`), "/recording-sound/s2/credit": `{"key":true,"needs":3,"left":60,"enough":true,"problem":""}`}
	asked := pretendApp(t, h, "piprompter", answers)
	said, ok := use(t, h, key, "clean_sound", `{"do":"look"}`)
	if !ok || len(*asked) != 0 {
		t.Fatal(said, *asked)
	}
	contains(t, "in the words an AI is given", said, `"uses":"original"`, `"versions":["original"]`, `"cleaning":{"progress":0.4,"state":"running"}`, "about 3 minutes of Auphonic credit")
	if strings.Contains(said, `"better_sound"`) {
		t.Error("what nobody asked for isn't told of as waiting:", said)
	}
	if said, ok := use(t, h, key, "clean_sound", `{"do":"clean"}`); !ok || last(asked) != `/recording-sound/s2 {"do":"again"}` {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "clean_sound", `{"do":"use","version":"original"}`); !ok || last(asked) != `/recording-sound/s2 {"do":"keep","kind":"raw"}` {
		t.Error(said, *asked)
	}
	// It goes to the internet and costs credit, so one that has to ask does
	if said, ok := use(t, h, key, "clean_sound", `{"do":"better"}`); !ok || !strings.Contains(said, waiting) || len(*asked) != 2 {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, connectAI(t, h, connect.All), "clean_sound", `{"do":"better"}`); !ok || last(asked) != `/recording-sound/s2 {"do":"enhance"}` {
		t.Error("asking is the yes:", said, *asked)
	}
	for more, tried := range map[string][3]string{
		`"off":true,"enhance":{"key":false}`:                      {"clean", "switched off", ""},
		`"off":false,"enhance":{"key":false}`:                     {"better", "own key", ""},
		`"off":false,"enhance":{"key":true,"service":"Auphonic"}`: {"better", "isn't that much left", `{"key":true,"needs":30,"left":2,"enough":false,"problem":""}`},
	} {
		answers["/recording-sound/s2"], answers["/recording-sound/s2/credit"] = sound(more), tried[2]
		asked := pretendApp(t, h, "piprompter", answers)
		if said, ok := use(t, h, connectAI(t, h, connect.All), "clean_sound", `{"do":"`+tried[0]+`"}`); ok || !strings.Contains(said, tried[1]) || len(*asked) != 0 {
			t.Error(more, said, *asked)
		}
	}
}

func TestAnAIDeletesAProjectThatIsOnlyOnThePrompter(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[{"id":"pp1","name":"script","studio":""}],"scripts":[]}`,
		"/bin/about": `{"recordings":{"s1":{"stamp":"s1","name":"Old","bytes":2500000000,"seconds":120,"drive":false}},"scripts":["A.md","B.md"]}`, "/bin": `{"id":"pp1"}`})
	args := `{"project":"pp1"}`
	did := func() string { return strings.Join(binAsked(*asked), " ") }
	said, ok := use(t, h, key, "delete_project", args)
	contains(t, "what would go", said, "“script”", "1 recording (2 minutes) and 2 scripts", "may be the only copy", `"deleted":false`)
	if !ok || did() != "" {
		t.Fatal("nothing goes before a yes:", said, *asked)
	}
	said, ok = use(t, h, key, "delete_project", `{"project":"pp1","code":"`+codeIn(t, said)+`"}`)
	if !ok || did() != `/bin {"do":"delete","id":"pp1","kind":"project"}` {
		t.Fatal(said, *asked)
	}
	contains(t, "how to undo it", said, `"undo":"bin|piprompter|project|pp1"`)
	if said, ok := use(t, h, key, "undo_delete", `{"undo":"bin|piprompter|project|pp1"}`); !ok || last(asked) != `/bin {"do":"restore","id":"pp1","kind":"project"}` {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "delete_project", `{"project":"nope"}`); ok {
		t.Error("one that is nowhere:", said)
	}
}

func TestAScriptThatIsNotHere(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	id := made(t, h, "/api/projects", `{"name":"Pizza"}`)
	list := func(files ...string) string {
		all := []map[string]string{}
		for _, f := range files {
			all = append(all, map[string]string{"title": f, "filename": f, "source": "saved", "project": "pp1"})
		}
		data, _ := json.Marshal(all)
		return `{"projects":[{"id":"pp1","name":"Pizza","studio":"` + id + `"}],"scripts":` + string(data) + `}`
	}
	pretendApp(t, h, "piprompter", map[string]string{"/scripts": list("One.md", "Two.md")})
	if said, ok := use(t, h, key, "add_part", `{"project":"`+id+`","name":"Voice","filename":"One.md"}`); !ok {
		t.Fatal(said)
	}
	if said, _ := use(t, h, key, "list_projects", `{}`); strings.Contains(said, `"missing"`) {
		t.Error("a script that is here:", said)
	}
	pretendApp(t, h, "piprompter", map[string]string{"/scripts": list("Two.md")})
	said, _ := use(t, h, key, "list_projects", `{}`)
	contains(t, "a script that isn't", said, `"missing":true`, "This script isn't on "+h.Machine)
}

func TestTheConnectorSaysWhyNobodyIsLetIn(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	call := func() (int, string) {
		return ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "Authorization", "Bearer "+key)
	}
	does(t, h, "/api/connector/switch", `{"on":false}`, 200)
	if code, body := call(); code != 403 || !strings.Contains(body, "The connector is off") {
		t.Error(code, body)
	}
	write(t, filepath.Join(h.Dir, "connector.json"), `{"on":tr`)
	if code, body := call(); code != 503 || !strings.Contains(body, "hasn't been switched off") {
		t.Error("one that can't be read isn't one that is off:", code, body)
	}
}

func TestAnAIIsToldWhereAFreestyleEnds(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	pretendApp(t, h, "piprompter", map[string]string{"/recordings": oneRecording,
		"/assist/recording/s2": `{"recording":"s2","lines":[{"line":1,"takes":1},{"line":2,"takes":1}],"ending":{"lines":[2],"says":"I'm done now."}}`,
		"/assist/recording/s1": `{"recording":"s1","lines":[{"line":1,"takes":1}],"ending":null}`})
	said, ok := use(t, h, key, "check_recording", `{}`)
	if !ok {
		t.Fatal(said)
	}
	contains(t, "the lines, and what can be done", said, `"lines":[2]`, "leave_out")
	if said, ok := use(t, h, key, "check_recording", `{"session":"s1"}`); !ok || strings.Contains(said, "leave_out") {
		t.Error("nothing to leave out:", said)
	}
}

func TestSubtitlesHaveNoUms(t *testing.T) {
	line := shoots.Line{Text: "Um, I like, uh, umbrellas.", Words: []shoots.Word{{Text: "Um,", Start: 0, End: 1}, {Text: "I", Start: 1, End: 2}, {Text: "like,", Start: 2, End: 3}, {Text: "uh,", Start: 3, End: 4}, {Text: "umbrellas.", Start: 4, End: 5}}}
	got := withoutUms(line)
	if got.Text != "I like, umbrellas." || len(got.Words) != 3 || got.Words[2].Start != 4 {
		t.Error(got)
	}
	if len(line.Words) != 5 || line.Words[0].Text != "Um," {
		t.Error("the line itself was changed:", line)
	}
	if got := withoutUms(shoots.Line{Text: "Erm..."}); got.Text != "" {
		t.Error(got)
	}
}
