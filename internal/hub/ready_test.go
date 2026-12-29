package hub

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	asleepNow  = `{"doing":"stopped","script":{"title":"Facts"},"screens":[{"right_script":true,"reading_view":false,"in_view":false,"awake":false}]}`
	frontNow   = `{"doing":"stopped","script":{"title":"Facts"},"screens":[{"right_script":true,"reading_view":false,"in_view":true,"awake":true}]}`
	upNow      = `{"doing":"stopped","script":{"title":"Facts"},"screens":[{"right_script":true,"reading_view":true,"in_view":true,"awake":true}]}`
	readingOff = `{"doing":"reading","script":{"title":"Facts"},"screens":[{"right_script":true,"reading_view":true,"in_view":false,"awake":false}]}`
)

// closedApp is one that is installed and closed. It opens when Studio starts it, if it does.
func closedApp(t *testing.T, h *Hub, id string, opens bool, answers map[string]string) (asked *[]string, starts *int) {
	t.Helper()
	asked = pretendApp(t, h, id, answers)
	file := filepath.Join(h.Dir, "apps", id+".json")
	open, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(h.Dir, id+".exe")
	write(t, program, "")
	open = []byte(strings.Replace(string(open), `"launch":[]`, `"launch":[`+strconv.Quote(program)+`]`, 1))
	at := strings.Index(string(open), `"port":`)
	end := at + strings.Index(string(open)[at:], ",")
	write(t, file, string(open)[:at]+`"port":1`+string(open)[end:])
	h.forgetApps()
	h.opensIn, starts = 2, new(int)
	was := h.start
	h.start = func(name string, args ...string) error {
		if name == program {
			*starts++
			if opens {
				write(t, file, string(open))
			}
		}
		return was(name, args...)
	}
	return asked, starts
}

func TestAToolOpensTheAppItNeeds(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	_, starts := closedApp(t, h, "multicam", true, map[string]string{"/api/lights": `{"lights":[],"looks":[{"id":"l1","name":"Dawn"}]}`, "/api/scenes": `{}`, "/api/kit": `{}`})

	if use(t, h, key, "studio_status", `{}`); *starts != 0 {
		t.Error("looking at how things are opened an app")
	}
	said, ok := use(t, h, key, "studio_kit", `{}`)
	if !ok || !strings.Contains(said, "Dawn") || *starts != 1 || !strings.Contains(strings.Join(d.started, " "), "--no-window") {
		t.Fatal(said, *starts, d.started)
	}
	if use(t, h, key, "studio_kit", `{}`); *starts != 1 {
		t.Error("it was started again")
	}
	if !h.seen.inUse() {
		t.Error("it would be closed again while the AI is at work")
	}
	h.seen.ai = time.Now().Add(-aiIdleAfter)
	if h.seen.inUse() {
		t.Error("it would never be closed")
	}
}

func TestAnAppThatTakesItsTime(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	_, starts := closedApp(t, h, "multicam", false, map[string]string{})
	for range 2 {
		said, ok := use(t, h, key, "studio_kit", `{}`)
		if ok {
			t.Error(said)
		}
		contains(t, "what to tell the person", said, "is being opened now", "again in a few seconds")
	}
	if *starts != 1 {
		t.Error("one that is on its way was started again:", *starts)
	}
	// What Studio does by itself opens nothing
	h.tried = nil
	if err := h.app(t.Context(), "multicam", "GET", "/api/lights", nil, nil); err == nil || !strings.Contains(err.Error(), "isn't open") || *starts != 1 {
		t.Error(err, *starts)
	}
}

func TestAReadWaitsForAScreen(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	answers := map[string]string{"/assist": asleepNow, "/control": `{"told":"Reading","sound":{"on":true}}`}
	asked := pretendApp(t, h, "piprompter", answers)

	said, ok := use(t, h, key, "control_prompter", `{"do":"start"}`)
	if ok || len(*asked) != 0 {
		t.Fatal("it started with nothing to read from:", said, *asked)
	}
	contains(t, "why", said, "wasn't started", "nothing is recording", "asleep", "no_screen")
	if len(d.started)+len(d.pages) == 0 {
		t.Error("Studio didn't try to bring the prompter up")
	}
	for _, args := range []string{`{"do":"top"}`} {
		if said, ok := use(t, h, key, "control_prompter", args); ok {
			t.Error(args, said)
		}
	}
	if said, ok := use(t, h, key, "redo_line", `{"lines":[2]}`); ok || !strings.Contains(said, "wasn't started") {
		t.Error("lines read again:", said)
	}

	// The person says that they need no screen, or no script is read
	for _, args := range []string{`{"do":"start","no_screen":true}`, `{"do":"freestyle"}`} {
		if said, ok := use(t, h, key, "control_prompter", args); !ok || strings.Contains(said, "reader_can_see_it") {
			t.Error(args, said)
		}
	}
	// The prompter's own page is in front: the script comes up on it as the read starts
	answers["/assist"] = frontNow
	if said, ok := use(t, h, key, "control_prompter", `{"do":"start"}`); !ok {
		t.Error(said)
	}
	// Somebody's screen went dark just then
	answers["/assist"] = readingOff
	said, _ = use(t, h, key, "control_prompter", `{"do":"start"}`)
	contains(t, "a warning", said, `"reader_can_see_it":false`, "stop with control_prompter")
}

func TestReadyMeansItCanBeSeen(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	answers := map[string]string{"/assist": asleepNow, "/scripts/open": `{}`, "/assist/do": `{}`}
	asked := pretendApp(t, h, "piprompter", answers)
	show := func() string {
		said, _ := use(t, h, key, "show_script", `{"filename":"Facts.md","source":"saved"}`)
		return said
	}

	contains(t, "asleep", show(), `"reader_can_see_it":false`, "asleep", "open_page")
	if strings.Contains(strings.Join(*asked, ""), "bring_up") {
		t.Error("no screen is there to bring it up on")
	}
	answers["/assist"] = frontNow
	contains(t, "on the front page", show(), `"reader_can_see_it":false`, "own page")
	contains(t, "it was asked to come up", strings.Join(*asked, " "), `/assist/do {"do":"bring_up"}`)
	answers["/assist"] = upNow
	contains(t, "up", show(), `"reader_can_see_it":true`)
}
