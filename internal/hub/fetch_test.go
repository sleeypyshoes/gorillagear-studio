package hub

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A project is fetched from the linked machine: Studio here asks its own
// PiPrompter to take it from the PiPrompter there.
func TestFetchAProjectFromTheLinkedMachine(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	pi, _ := newHub(t, suite.Pi)
	for _, h := range []*Hub{pc, pi} {
		write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	}
	if err := pi.Listen(0); err != nil {
		t.Fatal(err)
	}
	defer pi.Close()
	id := made(t, pc, "/api/projects", `{"name":"Potato history"}`)

	// With no machine linked there is nothing to fetch from
	if code, text := ask(pc, here, "POST", "/api/projects/"+id+"/fetch", `{}`); code != 404 || !strings.Contains(text, "No other machine is linked") {
		t.Errorf("unlinked: %d %s", code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/settings", `{"link":"127.0.0.1:`+strconv.Itoa(pi.Port())+`"}`); code != 200 {
		t.Fatal(text)
	}
	if code, text := ask(pc, here, "POST", "/api/projects/nope/fetch", `{}`); code != 404 || !strings.Contains(text, "isn't in the running order") {
		t.Errorf("a project that isn't there: %d %s", code, text)
	}
	// Prompter has to be open there, and here
	if code, text := ask(pc, here, "POST", "/api/projects/"+id+"/fetch", `{}`); code != 409 || !strings.Contains(text, "Prompter isn't o") {
		t.Errorf("no prompter there: %d %s", code, text)
	}
	theirs := pretendApp(t, pi, "piprompter", map[string]string{})
	if code, text := ask(pc, here, "POST", "/api/projects/"+id+"/fetch", `{}`); code != 409 || !strings.Contains(text, "isn't") {
		t.Errorf("no prompter here: %d %s", code, text)
	}
	mine := pretendApp(t, pc, "piprompter", map[string]string{"/fetch": `{"going":true,"project":"` + id + `","done":10,"total":40,"rate":5,"said":"Fetching ...","error":"","recordings":0,"scripts":0}`})
	code, text := ask(pc, here, "POST", "/api/projects/"+id+"/fetch", `{}`)
	if code != 200 || !strings.Contains(text, `"going":true`) || !strings.Contains(text, `"total":40`) {
		t.Fatalf("fetch: %d %s", code, text)
	}
	there, _ := find(pi.Apps(t.Context()), "piprompter")
	want := `/fetch {"from":"http://127.0.0.1:` + strconv.Itoa(there.Port) + `","project":"` + id + `"}`
	if got := strings.Join(*mine, " | "); got != want {
		t.Errorf("this machine's prompter was asked %s, want %s", got, want)
	}
	if len(*theirs) != 0 {
		t.Errorf("nothing is asked of the prompter there by Studio: %v", *theirs)
	}
	if code, text := ask(pc, here, "GET", "/api/projects/fetch", ""); code != 200 || !strings.Contains(text, `"done":10`) {
		t.Errorf("how far: %d %s", code, text)
	}

	// An AI can press it too, and ask how far it is; one that only looks can't
	key := connectAI(t, pc, connect.Do)
	if said, ok := use(t, pc, key, "fetch_project", `{"project":"`+id+`"}`); !ok || !strings.Contains(said, `"going":true`) {
		t.Errorf("the AI fetches: %v %s", ok, said)
	}
	if said, ok := use(t, pc, key, "fetch_project", `{}`); !ok || !strings.Contains(said, `"done":10`) {
		t.Errorf("the AI asks how far: %v %s", ok, said)
	}
	if said, ok := use(t, pc, key, "fetch_project", `{"project":"nope"}`); ok || !strings.Contains(said, "isn't in the running order") {
		t.Errorf("a project that isn't there: %v %s", ok, said)
	}
	if said, ok := use(t, pc, connectAI(t, pc, connect.Look), "fetch_project", `{"project":"`+id+`"}`); ok {
		t.Error("one that only looks could fetch:", said)
	}
	if len(*mine) != 2 {
		t.Errorf("asked %d times, want 2: %v", len(*mine), *mine)
	}

	// What this machine's prompter refuses is said in its own words
	pretendApp(t, pc, "piprompter", map[string]string{"/fetch": `409 {"error":"A project is being fetched already"}`})
	if code, text := ask(pc, here, "POST", "/api/projects/"+id+"/fetch", `{}`); code != 409 || !strings.Contains(text, "A project is being fetched already") {
		t.Errorf("refused: %d %s", code, text)
	}
}

// A shoot is fetched from a device that isn't the linked machine, such as a
// tablet that was out on location: Studio asks its own PiPrompter to find it,
// say what it has, and take it over.
func TestFetchAShootFromAnotherDevice(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(pc.Dir, "security.json"), `{"version":1,"pin_required":false}`)

	// Without Prompter here there is nothing to fetch with
	if code, text := ask(pc, here, "GET", "/api/fetch/devices", ""); code == 200 {
		t.Errorf("no prompter here: %d %s", code, text)
	}
	tablet := "http://192.168.1.20:8000"
	mine := pretendApp(t, pc, "piprompter", map[string]string{
		"/fetch/others": `{"others":[{"address":"` + tablet + `","name":"iPad","kind":"ios"}]}`,
		"/fetch/there":  `{"from":"` + tablet + `","projects":[{"id":"s1","name":"Potato history","finished":0,"unfinished":2}],"loose":{"finished":0,"unfinished":1},"bytes":4200}`,
		"/fetch":        `{"going":true,"project":"s1","done":0,"total":4200,"rate":0,"said":"Asking the other machine ...","error":"","recordings":0,"scripts":0,"taken":0}`})
	if code, text := ask(pc, here, "GET", "/api/fetch/devices", ""); code != 200 || !strings.Contains(text, `"name":"iPad"`) || !strings.Contains(text, tablet) {
		t.Errorf("devices: %d %s", code, text)
	}
	if code, text := ask(pc, here, "GET", "/api/fetch/there?from="+tablet, ""); code != 200 || !strings.Contains(text, `"unfinished":2`) || !strings.Contains(text, `"bytes":4200`) {
		t.Errorf("what is there: %d %s", code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/fetch/device", `{"project":"s1"}`); code != 400 || !strings.Contains(text, "Which device?") {
		t.Errorf("no device: %d %s", code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/fetch/device", `{"from":"`+tablet+`","project":"s1"}`); code != 200 || !strings.Contains(text, `"going":true`) {
		t.Errorf("one project: %d %s", code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/fetch/device", `{"from":"`+tablet+`"}`); code != 200 || !strings.Contains(text, `"going":true`) {
		t.Errorf("everything: %d %s", code, text)
	}
	want := `/fetch {"from":"` + tablet + `","project":"s1"} | /fetch {"all":true,"from":"` + tablet + `"}`
	if got := strings.Join(*mine, " | "); got != want {
		t.Errorf("this machine's prompter was asked %s, want %s", got, want)
	}

	// An AI can do the same; one that only looks can't
	key := connectAI(t, pc, connect.Do)
	if said, ok := use(t, pc, key, "fetch_from_device", `{}`); !ok || !strings.Contains(said, `"name":"iPad"`) {
		t.Errorf("the AI lists devices: %v %s", ok, said)
	}
	if said, ok := use(t, pc, key, "fetch_from_device", `{"device":"`+tablet+`"}`); !ok || !strings.Contains(said, `"unfinished":2`) {
		t.Errorf("the AI asks what is there: %v %s", ok, said)
	}
	if said, ok := use(t, pc, key, "fetch_from_device", `{"device":"`+tablet+`","everything":true}`); !ok || !strings.Contains(said, `"going":true`) {
		t.Errorf("the AI fetches: %v %s", ok, said)
	}
	if len(*mine) != 3 {
		t.Errorf("asked %d times, want 3: %v", len(*mine), *mine)
	}
	if said, ok := use(t, pc, connectAI(t, pc, connect.Look), "fetch_from_device", `{"device":"`+tablet+`","everything":true}`); ok {
		t.Error("one that only looks could fetch:", said)
	}

	// What this machine's prompter says is wrong is said in its own words
	pretendApp(t, pc, "piprompter", map[string]string{"/fetch/there": `409 {"error":"That isn't the address of a machine on this network"}`})
	if code, text := ask(pc, here, "GET", "/api/fetch/there?from=http://example.com", ""); code != 409 || !strings.Contains(text, "isn't the address of a machine on this network") {
		t.Errorf("refused: %d %s", code, text)
	}
}
