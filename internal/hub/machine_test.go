package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// linkedWithKey is a PC linked to a Pi with the Pi's PIN.
func linkedWithKey(t *testing.T) (pc, pi *Hub) {
	t.Helper()
	pi, _ = newHub(t, suite.Pi)
	pc, _ = newHub(t, suite.Windows)
	write(t, filepath.Join(pc.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	if err := suite.SetPIN(pi.Dir, "2468"); err != nil {
		t.Fatal(err)
	}
	if err := suite.RequirePIN(pi.Dir, true); err != nil {
		t.Fatal(err)
	}
	if err := pi.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pi.Close)
	if code, text := ask(pc, here, "POST", "/api/settings", `{"link":"127.0.0.1:`+strconv.Itoa(pi.Port())+`","link_pin":"2468"}`); code != 200 {
		t.Fatal(text)
	}
	return pc, pi
}

func TestAnAIRunsTheLinkedMachine(t *testing.T) {
	pc, pi := linkedWithKey(t)
	key := connectAI(t, pc, connect.All)
	onPC := pretendApp(t, pc, "piprompter", map[string]string{"/control": `{"done":"pc"}`, "/recordings": `{"recordings":[]}`, "/jobs": `{}`})
	onPi := pretendApp(t, pi, "piprompter", map[string]string{"/control": `{"done":"pi"}`, "/jobs": `{}`, "/assist": `{"doing":"stopped"}`,
		"/recordings": `{"recordings":[{"stamp":"s1","name":"New script 2","takes":1}]}`})
	pretendApp(t, pi, "multicam", map[string]string{"/api/state": `{"cameras":[{"id":"a","name":"Wide","enabled":true}]}`, "/snapshot/a.jpg": "\xff\xd8picture"})

	// Every tool says it can take a machine, but for the ones that are about both
	_, body := ask(pc, here, "POST", "/mcp", list, "Authorization", "Bearer "+key)
	var got struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema struct {
					Properties map[string]struct{ Description string }
				}
			}
		}
	}
	json.Unmarshal([]byte(body), &got)
	if len(got.Result.Tools) < 50 {
		t.Fatal(body)
	}
	for _, tool := range got.Result.Tools {
		m, has := tool.InputSchema.Properties["machine"]
		if tool.Name == anyTool { // it goes in what that tool is given
			continue
		}
		if has == between[tool.Name] || has && !strings.Contains(m.Description, "studio-windows") {
			t.Errorf("%s: machine %v %q", tool.Name, has, m.Description)
		}
	}

	// Left out it is this machine, and every answer says which it was
	said, ok := use(t, pc, key, "control_prompter", `{"do":"pause"}`)
	if contains(t, "here", said, `"done":"pc"`, `"machine":"studio-windows"`); !ok || len(*onPi) != 0 {
		t.Error("it went to the wrong machine", *onPi)
	}
	for _, name := range []string{"studio-pi", "Studio-Pi.local", "pi"} {
		*onPi = nil
		said, ok = use(t, pc, key, "control_prompter", `{"do":"pause","machine":"`+name+`"}`)
		if contains(t, "there", said, `"done":"pi"`, `"machine":"studio-pi"`); !ok || strings.Join(*onPi, "") != `/control {"do":"pause"}` {
			t.Errorf("%s: %v %v", name, ok, *onPi)
		}
	}
	if len(*onPC) != 1 {
		t.Error("something for the Pi was done on the PC", *onPC)
	}
	said, _ = use(t, pc, key, "list_sessions", `{"machine":"studio-pi"}`)
	contains(t, "its recordings", said, "New script 2", `"machine":"studio-pi"`)
	said, _ = use(t, pc, key, "studio_status", `{}`)
	contains(t, "both", said, `"machine":"studio-pi"`, "give its name as the machine")

	// What it refuses, it refuses there
	if said, ok := use(t, pc, key, "redo_line", `{"machine":"studio-pi"}`); ok || !strings.Contains(said, "studio-pi") {
		t.Error(ok, said)
	}
	if said, ok := use(t, pc, key, "control_prompter", `{"do":"pause","machine":"attic"}`); ok || !strings.Contains(said, "no machine called “attic”") {
		t.Error(ok, said)
	}
	if said, ok := use(t, pc, key, "control_prompter", `{"do":"pause","machine":3}`); ok {
		t.Error("a number as a machine:", said)
	}
	if len(*onPC) != 1 {
		t.Error("something meant for elsewhere was done on the PC", *onPC)
	}

	// Pictures come over, once the Pi itself allows them
	if said, ok := use(t, pc, key, "look_at_cameras", `{"machine":"studio-pi"}`); ok || !strings.Contains(said, "See through the cameras") {
		t.Error("the Pi's own switch wasn't asked", said)
	}
	pi.connections().SetSees(true)
	_, body = ask(pc, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"look_at_cameras","arguments":{"machine":"studio-pi"}}}`, "Authorization", "Bearer "+key)
	contains(t, "a picture", body, `"mimeType":"image/jpeg"`, "studio-pi")

	// Both machines say what was done
	_, log := ask(pc, here, "GET", "/api/connector", "")
	contains(t, "the PC's list", log, "Run the prompter, on studio-pi")
	_, log = ask(pi, here, "GET", "/api/connector", "")
	contains(t, "the Pi's list", log, "Claude on studio-windows")

	// Switched off: nothing is done in its place
	before := len(*onPC)
	pi.Close()
	said, ok = use(t, pc, key, "control_prompter", `{"do":"start","machine":"studio-pi"}`)
	if contains(t, "off", said, "studio-pi can't be reached", "nothing was done on studio-windows"); ok || len(*onPC) != before {
		t.Error("the PC did it", ok, *onPC)
	}
	said, _ = use(t, pc, key, "studio_status", `{}`)
	contains(t, "off, in the status", said, `"machine":"studio-pi"`, "problem")
	if said, ok := use(t, pc, key, "send_script", `{"filename":"x.md"}`); ok {
		t.Error("sent to a machine that is off", said)
	}
}

func TestWhatAnAIMayDoThere(t *testing.T) {
	pc, pi := linkedWithKey(t)
	onPi := pretendApp(t, pi, "piprompter", map[string]string{"/control": `{"ok":true}`})
	// One that only looks still only looks
	if said, ok := use(t, pc, connectAI(t, pc, connect.Look), "control_prompter", `{"do":"start","machine":"studio-pi"}`); ok || len(*onPi) != 0 {
		t.Error(said)
	}
	// One that has to ask is asked for there, and the yes can come from either
	key := connectAI(t, pc, connect.Do)
	said, ok := use(t, pc, key, "control_prompter", `{"do":"start","machine":"studio-pi"}`)
	var asked struct{ Request, Next string }
	json.Unmarshal([]byte(said), &asked)
	if !ok || asked.Request == "" || !strings.Contains(asked.Next, "machine “studio-pi”") || len(*onPi) != 0 {
		t.Fatal(said)
	}
	if list := pi.asked.waiting(); len(list) != 1 || list[0].Always || list[0].By != "Claude on studio-windows" {
		t.Errorf("asked as %+v", list)
	}
	if code, text := ask(pc, here, "POST", "/api/requests/"+asked.Request, `{"yes":true,"machine":"other"}`); code != 200 {
		t.Fatal(text)
	}
	said, _ = use(t, pc, key, "check_request", `{"request":"`+asked.Request+`","machine":"studio-pi"}`)
	if contains(t, "done", said, `"state":"done"`); len(*onPi) != 1 {
		t.Error(*onPi)
	}

	// The door is only for a machine that signed in with the PIN, also with the PIN off
	run := `{"tool":"control_prompter","args":{"do":"start"},"by":{"id":"x","name":"x","can":"all"}}`
	for _, on := range []bool{true, false} {
		suite.RequirePIN(pi.Dir, on)
		for _, from := range []string{phone, here} {
			for _, where := range []string{runPath, scriptPath} {
				if code, _ := ask(pi, from, "POST", where, run); code != 401 {
					t.Errorf("PIN %v, from %s to %s: %d", on, from, where, code)
				}
			}
		}
	}
	token := suite.CookieName + "=" + pc.snapshot().LinkToken
	if code, _ := ask(pi, phone, "POST", runPath, strings.Replace(run, `"all"`, `"anything"`, 1), "Cookie", token); code != 400 {
		t.Error("made up what it may do", code)
	}
	if code, _ := ask(pi, phone, "POST", scriptPath, `{"filename":"a.md","text":"x","by":{"can":"look"}}`, "Cookie", token); code != 403 {
		t.Error("one that only looks could send a script", code)
	}
	if len(*onPi) != 1 {
		t.Error("something got through", *onPi)
	}
	// and the link without its sign-in says what to do
	pc.mu.Lock()
	pc.settings.LinkToken = ""
	pc.mu.Unlock()
	if said, ok := use(t, pc, key, "list_scripts", `{"machine":"studio-pi"}`); ok || !strings.Contains(said, "has to know studio-windows first") {
		t.Error(ok, said)
	}
}

// An older Studio there has nothing to run tools with.
func TestAnOlderStudioThere(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	old := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ping" {
			io.WriteString(w, `{"id":"hub","version":"0.20.0","machine":"autocue","machine_kind":"pi"}`)
			return
		}
		w.WriteHeader(404)
	}))
	defer old.Close()
	pc.settings.Link = old.URL
	said, ok := use(t, pc, connectAI(t, pc, connect.All), "recording_status", `{"machine":"autocue"}`)
	if contains(t, "too old", said, "Studio on autocue is 0.20.0", "Update it there"); ok {
		t.Error("it said it worked")
	}
}

// pretendScripts is a prompter that really keeps the scripts it is given.
func pretendScripts(t *testing.T, h *Hub, has map[string]string, projects string) *sync.Map {
	t.Helper()
	kept := &sync.Map{}
	for k, v := range has {
		kept.Store(k, v)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var sent map[string]any
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &sent)
		str := func(k string) string { v, _ := sent[k].(string); return v }
		out := map[string]any{}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/ping":
			out = map[string]any{"id": "piprompter", "version": "9.0", "busy": []string{}}
		case "GET /scripts":
			all := []any{}
			kept.Range(func(k, _ any) bool {
				if strings.HasPrefix(k.(string), "saved ") || k == "on screen" {
					return true
				}
				all = append(all, map[string]any{"title": strings.TrimSuffix(k.(string), ".md"), "filename": k, "source": "saved", "project": "p1", "edited": 1700000000})
				return true
			})
			var ps any
			json.Unmarshal([]byte(projects), &ps)
			out = map[string]any{"scripts": all, "projects": ps}
		case "GET /scripts/download":
			words, ok := kept.Load(r.URL.Query().Get("filename"))
			if !ok {
				http.Error(w, "No such script", http.StatusNotFound)
				return
			}
			io.WriteString(w, words.(string))
			return
		case "POST /scripts/open":
			if _, ok := kept.Load(str("filename")); !ok {
				w.WriteHeader(http.StatusNotFound)
				io.WriteString(w, `{"error":"No such script"}`)
				return
			}
			kept.Store("on screen", str("filename"))
			out = map[string]any{"ok": true}
		case "POST /scripts":
			name := str("name") + ".md"
			if f := str("folder"); f != "" {
				name = f + "/" + name
			}
			kept.Store(name, str("text"))
			kept.Store("saved "+name, string(data)) // how it was asked for
			out = map[string]any{"filename": name, "source": "saved", "title": str("name")}
		case "POST /assist/do":
			kept.Store(str("filename"), str("text"))
			kept.Store("saved "+str("filename"), string(data))
			out = map[string]any{"filename": str("filename"), "source": "saved", "before": "b1"}
		}
		json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(s.Close)
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"id":"piprompter","name":"PiPrompter","kind":"app","launch":[],"serves":{"port":`+s.URL[strings.LastIndex(s.URL, ":")+1:]+`,"page":"/"}}`)
	h.forgetApps()
	return kept
}

func TestSendingScriptsAndAProject(t *testing.T) {
	pc, pi := linkedWithKey(t)
	key := connectAI(t, pc, connect.All)
	id := made(t, pc, "/api/projects", `{"name":"Potato history"}`)
	knows := `[{"id":"p1","name":"Potato history","studio":"` + id + `"}]`
	pretendScripts(t, pc, map[string]string{"Intro.md": "Hello\r\nthere", "Food/Chips.md": "Chips are good"}, knows)
	there := pretendScripts(t, pi, map[string]string{"Intro.md": "Hello\nthere\n"}, knows)
	has := func(name string) any { v, _ := there.Load(name); return v }
	for _, part := range []string{`"name":"Intro","filename":"Intro.md"`, `"name":"Chips","filename":"Food/Chips.md","kind":"voiceover","day":"2026-12-31"`} {
		if said, ok := use(t, pc, key, "add_part", `{"project":"`+id+`",`+part+`}`); !ok {
			t.Fatal(said)
		}
	}
	said, ok := use(t, pc, key, "send_project", `{"project":"`+id+`"}`)
	if contains(t, "sent", said, `"sent_to":"studio-pi"`, `"parts":2`, scriptNew, scriptSame, "Recordings and edits stay"); !ok || has("Food/Chips.md") != "Chips are good" || has("Intro.md") != "Hello\nthere\n" {
		t.Error(ok, has("Food/Chips.md"), has("Intro.md"))
	}
	said, _ = use(t, pc, key, "list_projects", `{"machine":"studio-pi"}`)
	contains(t, "the order there", said, "Potato history", `"kind":"voiceover"`, "2026-12-31", `"filename":"Food/Chips.md"`)

	// Another script of the same name there is left alone until the person says otherwise
	there.Store("Intro.md", "Something else")
	said, ok = use(t, pc, key, "send_script", `{"filename":"Intro.md"}`)
	if contains(t, "differs", said, scriptDiffers, "Tell the person"); !ok || has("Intro.md") != "Something else" {
		t.Error("it was replaced", has("Intro.md"))
	}
	said, _ = use(t, pc, key, "send_script", `{"filename":"Intro.md","replace":true}`)
	if contains(t, "replaced", said, scriptReplaced, `"undo_there":"on|studio-pi|script|b1|Intro.md|"`); has("Intro.md") != "Hello\r\nthere" {
		t.Error(has("Intro.md"))
	}
	if said, ok := use(t, pc, key, "send_script", `{"filename":"nope.md"}`); ok || !strings.Contains(said, "no script with that filename") {
		t.Error(ok, said)
	}
	if said, ok := use(t, pc, key, "send_project", `{"project":"nope"}`); ok {
		t.Error(said)
	}

	// A script on the Pi comes to the PC as it is, with its project and its date, and nothing is retyped
	onPC := pretendScripts(t, pc, map[string]string{"Intro.md": "Hello\r\nthere"}, knows)
	got := func(name string) string { v, _ := onPC.Load(name); s, _ := v.(string); return s }
	sentAs := func(name string) string { v, _ := there.Load("saved " + name); s, _ := v.(string); return s }
	there.Store("Food/Outro.md", "Good\nnight — “é”\n")
	from := `","from":"studio-pi"`
	said, ok = use(t, pc, key, "copy_script", `{"filename":"Food/Outro.md`+from+`}`)
	if contains(t, "copied", said, `"state":"copied"`, `"copied_from":"studio-pi"`, `"last_edited":"2023-11-14T22:13:20Z"`); !ok || got("Food/Outro.md") != "Good\nnight — “é”\n" {
		t.Error(ok, got("Food/Outro.md"))
	}
	contains(t, "how it was saved", got("saved Food/Outro.md"), `"edited":1700000000`, `"project":"p1"`, `"folder":"Food"`, `"name":"Outro"`)
	if said, _ := use(t, pc, key, "copy_script", `{"filename":"Food/Outro.md`+from+`}`); !strings.Contains(said, "here already, with the same words") {
		t.Error(said)
	}
	there.Store("Intro.md", "The Pi's own words")
	said, ok = use(t, pc, key, "copy_script", `{"filename":"Intro.md`+from+`}`)
	if contains(t, "differs here", said, "not copied: one of that name is here", "Tell the person"); !ok || got("Intro.md") != "Hello\r\nthere" {
		t.Error("it was replaced", got("Intro.md"))
	}
	said, _ = use(t, pc, key, "copy_script", `{"filename":"Intro.md`+from+`,"replace":true}`)
	if contains(t, "replaced here", said, "replaced the one here", `"undo":"on|`+pc.Machine+`|script|b1|Intro.md|"`); got("Intro.md") != "The Pi's own words" {
		t.Error(got("Intro.md"))
	}
	contains(t, "the date goes with new words", got("saved Intro.md"), `"edited":1700000000`)
	// From the machine the AI is connected to it is send_script, and the date goes along
	onPC.Store("New.md", "Fresh")
	said, ok = use(t, pc, key, "copy_script", `{"filename":"New.md","from":"`+pc.Machine+`"}`)
	if contains(t, "sent", said, `"sent_to":"studio-pi"`, scriptNew); !ok || has("New.md") != "Fresh" || !strings.Contains(sentAs("New.md"), `"edited":1700000000`) {
		t.Error(ok, has("New.md"), sentAs("New.md"))
	}
	for args, why := range map[string]string{`{"filename":"nope.md` + from + `}`: "no script with that filename", `{"filename":"Intro.md","from":"the moon"}`: "no machine called"} {
		if said, ok := use(t, pc, key, "copy_script", args); ok || !strings.Contains(said, why) {
			t.Error(args, ok, said)
		}
	}
	if code, _ := ask(pi, phone, "POST", givePath, `{"filename":"Intro.md","by":{"id":"x","name":"x","can":"all"}}`); code != 401 {
		t.Error("anyone could take a script", code)
	}

	// The Pi sends nothing back by itself: it isn't linked from its side
	if said, ok := use(t, pi, connectAI(t, pi, connect.All), "send_script", `{"filename":"Intro.md"}`); ok || !strings.Contains(said, "No other machine is linked") {
		t.Error(ok, said)
	}
}

// An undo goes back to the machine it came from, whatever the AI says about the machine.
func TestAnUndoFindsItsMachine(t *testing.T) {
	pc, pi := linkedWithKey(t)
	key := connectAI(t, pc, connect.All)
	answers := map[string]string{"/assist/do": `{"filename":"Intro.md","source":"saved","before":"b1"}`}
	onPC, onPi := pretendApp(t, pc, "piprompter", answers), pretendApp(t, pi, "piprompter", answers)
	undo := func(machine string) string {
		t.Helper()
		said, _ := use(t, pc, key, "update_script", `{"filename":"Intro.md","text":"New"`+machine+`}`)
		var got struct{ Undo string }
		json.Unmarshal([]byte(said), &got)
		*onPC, *onPi = nil, nil
		return got.Undo
	}
	there, mine := undo(`,"machine":"studio-pi"`), undo("")
	for _, c := range []struct {
		undo, machine string
		on, off       *[]string
	}{{there, "", onPi, onPC}, {there, `,"machine":"studio-windows"`, onPi, onPC}, {mine, "", onPC, onPi}, {mine, `,"machine":"studio-pi"`, onPC, onPi}, {"script|b1|Intro.md|", "", onPC, onPi}} {
		*onPC, *onPi = nil, nil
		if said, ok := use(t, pc, key, "undo_delete", `{"undo":"`+c.undo+`"`+c.machine+`}`); !ok || len(*c.on) != 1 || len(*c.off) != 0 {
			t.Errorf("%+v: %v %s, PC %v, Pi %v", c, ok, said, *onPC, *onPi)
		}
	}
	// With the link gone it isn't tried here
	pc.mu.Lock()
	pc.settings.Link = ""
	pc.mu.Unlock()
	*onPC = nil
	if said, ok := use(t, pc, key, "undo_delete", `{"undo":"`+there+`"}`); ok || !strings.Contains(said, "studio-pi") || len(*onPC) != 0 {
		t.Error(ok, said, *onPC)
	}
}
