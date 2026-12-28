package hub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	inView    = `{"doing":"reading","screens":[{"reading_view":true,"in_view":true}]}`
	notInView = `{"doing":"reading","screens":[{"reading_view":true,"in_view":false},{"reading_view":false,"in_view":true}]}`
)

// windowSays has a window on this machine turn as it is told, and say what is then on it.
func windowSays(t *testing.T, h *Hub, on string) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
				ask(h, here, "GET", "/api/state?on="+on, "")
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
}

func TestAnAIOnlySaysItIsShowingOnceItIs(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	said, ok := use(t, h, key, "open_page", `{"page":"cameras"}`)
	if !ok || !strings.Contains(said, `"showing":false`) || !strings.Contains(said, "Don't tell the person") || len(d.pages) != 1 {
		t.Fatal("nobody has said that it is there:", said, d.pages)
	}
	if said, ok := use(t, h, key, "open_page", `{"page":"moon"}`); ok || !strings.Contains(said, "Pick one of") {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "open_page", `{"page":"settings","settings":"moon"}`); ok || !strings.Contains(said, "accounts") {
		t.Error(said)
	}
	h.turnsIn = 3 * time.Second
	windowSays(t, h, "settings.prompter")
	if said, _ := use(t, h, key, "open_page", `{"page":"settings"}`); !strings.Contains(said, `"showing":true`) {
		t.Error("any place in Settings is Settings:", said)
	}
	if said, _ := use(t, h, key, "open_page", `{"page":"settings","settings":"prompter","setting":"Voice control"}`); !strings.Contains(said, `"showing":true`) {
		t.Error(said)
	}
	if g := h.going(); g == nil || g.Set != "prompter" || g.Find != "Voice control" {
		t.Error("where the window is told to go:", g)
	}
}

func TestTheScriptIsShowingWhenThePrompterSaysSo(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	h.turnsIn = 600 * time.Millisecond
	windowSays(t, h, "prompter.prompter")
	pretendApp(t, h, "piprompter", map[string]string{"/assist": notInView})
	if said, _ := use(t, h, key, "open_page", `{"page":"prompter"}`); !strings.Contains(said, `"showing":false`) {
		t.Error("the page is there, but not the script:", said)
	}
	if said, _ := use(t, h, key, "open_page", `{"page":"remote"}`); !strings.Contains(said, `"showing":false`) {
		t.Error("the remote is another screen:", said)
	}
	pretendApp(t, h, "piprompter", map[string]string{"/assist": `{"doing":"stopped","screens":[]}`})
	if said, _ := use(t, h, key, "open_page", `{"page":"prompter"}`); !strings.Contains(said, `"showing":true`) || !strings.Contains(said, `"script_in_view":false`) {
		t.Error("with nobody reading, its front page is the prompter too:", said)
	}
	pretendApp(t, h, "piprompter", map[string]string{"/assist": inView})
	if said, _ := use(t, h, key, "open_page", `{"page":"prompter"}`); !strings.Contains(said, `"showing":true`) {
		t.Error(said)
	}
	if g := h.going(); g == nil || g.Way != "prompter" {
		t.Error("from the remote, it turns to the prompter:", g)
	}
}

func TestTheScriptComesIntoViewWhenAReadBegins(t *testing.T) {
	busy := `{"id":"piprompter","version":"1.0","busy":["prompting"]}`
	for answer, turns := range map[string]bool{notInView: true, inView: false} {
		h, _ := newHub(t, suite.Windows)
		pretendApp(t, h, "piprompter", map[string]string{"/api/ping": busy, "/assist": answer})
		ask(h, phone, "GET", "/api/state", "")
		if h.windows.reading {
			t.Error("only a window on the machine itself counts")
		}
		ask(h, here, "GET", "/api/state?on=home", "")
		time.Sleep(300 * time.Millisecond)
		if g := h.going(); (g != nil && g.Way == "prompter") != turns {
			t.Error(answer, g)
		}
		h.turn(screens["home"]) // somebody looks elsewhere in the middle of it: they are left alone
		ask(h, here, "GET", "/api/state?on=home", "")
		time.Sleep(100 * time.Millisecond)
		if h.going().Page != "home" {
			t.Error("it turned a second time")
		}
	}
}

// One window is enough: an AI uses the one that is open, and says which it was.
func TestAnAIUsesTheWindowThatIsOpen(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	h.turnsIn = 400 * time.Millisecond
	page := func(more string) string {
		said, ok := use(t, h, key, "open_page", `{"page":"podcast"`+more+`}`)
		if !ok {
			t.Fatal(said)
		}
		return said
	}
	is := func(how string, own string) {
		if code, text := ask(h, here, "POST", "/api/window", `{"window":"a","is":"`+how+`","own":`+own+`}`); code != 200 {
			t.Fatal(code, text)
		}
	}

	// In a browser, in another tab: only the person can go to it, and it waits for them
	is("hidden", "false")
	if said := page(""); len(d.pages) != 0 || !strings.Contains(said, "in a browser") || !strings.Contains(said, `"showing":false`) || h.goTo.waits != browserWaits {
		t.Error(said, d.pages)
	}
	if said := page(`,"new_window":true`); len(d.pages) != 1 || !strings.Contains(said, `"window":"new"`) {
		t.Error(said, d.pages)
	}
	// Studio's own, minimised: brought back
	is("hidden", "true")
	if said := page(""); len(d.pages) != 2 || !strings.Contains(said, "opened again") {
		t.Error(said, d.pages)
	}
	// Closed: a new one
	is("closed", "true")
	if said := page(""); len(d.pages) != 3 || !strings.Contains(said, `"window":"new"`) {
		t.Error(said, d.pages)
	}
	// Closed without a word, just before
	ask(h, here, "GET", "/api/state?on=home&window=b", "")
	if said := page(""); len(d.pages) != 4 || !strings.Contains(said, `"window":"new"`) {
		t.Error(said, d.pages)
	}
	// Another device's window isn't on this machine
	ask(h, phone, "GET", "/api/state?on=podcast&window=c", "")
	h.windows.is("b", "closed", false)
	if seen, own, browser := h.windows.there(); seen || own || browser {
		t.Error("a phone counted as a window here")
	}
	// In view: it turns, and nothing opens
	windowSays(t, h, "podcast&window=d")
	time.Sleep(50 * time.Millisecond)
	if said := page(""); len(d.pages) != 4 || !strings.Contains(said, `"showing":true`) || !strings.Contains(said, "open already") {
		t.Error(said, d.pages)
	}
}

// A window that is behind another, or is from before the hub was started again, comes to the front as it is.
func TestTheWindowComesToTheFront(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	h.turnsIn = time.Second
	fronted, answers := 0, true
	h.bringPage = func(_, title string, browsers bool) bool {
		fronted++
		if answers {
			go ask(h, here, "GET", "/api/state?on=podcast&window=a&own=1", "")
		}
		return title == pageTitle && !browsers
	}
	page := func() string {
		said, _ := use(t, h, key, "open_page", `{"page":"podcast"}`)
		return said
	}
	if said := page(); fronted != 1 || len(d.pages) != 0 || !strings.Contains(said, "brought to the front") || !strings.Contains(said, `"showing":true`) {
		t.Error("one this hub hasn't heard from:", said, d.pages)
	}
	ask(h, here, "POST", "/api/window", `{"window":"a","is":"hidden","own":true}`)
	if said := page(); fronted != 2 || len(d.pages) != 0 || !strings.Contains(said, "brought to the front") {
		t.Error("one behind another:", said, d.pages)
	}
	if err := h.Show(nil); err != nil || fronted != 3 || len(d.pages) != 0 {
		t.Error("Studio started a second time:", err, fronted, d.pages)
	}
	ask(h, here, "POST", "/api/window", `{"window":"a","is":"hidden","own":true}`)
	answers = false // it isn't Studio after all, or it is stuck
	if said := page(); len(d.pages) != 1 || !strings.Contains(said, "closed and opened again") {
		t.Error("one that doesn't answer:", said, d.pages)
	}
}

// open_app has one window too: the app's page in Studio's.
func TestAnAppOpensInStudiosWindow(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	pretendApp(t, h, "multicam", nil)
	entry := filepath.Join(h.Dir, "apps", "multicam.json")
	old, _ := os.ReadFile(entry)
	write(t, entry, strings.Replace(string(old), `"kind":"app"`, `"kind":"app","window":{"desktop":true,"none":true}`, 1))
	h.forgetApps()
	windowSays(t, h, "cameras")
	h.turnsIn = 2 * time.Second
	ask(h, here, "GET", "/api/state?on=home&window=a&own=1", "")
	said, ok := use(t, h, key, "open_app", `{"app":"multicam"}`)
	if !ok || !strings.Contains(said, `"showing":true`) || !strings.Contains(said, "open already") || len(d.pages)+len(d.started) != 0 {
		t.Error(said, d.pages, d.started)
	}
	if said, ok := use(t, h, key, "open_app", `{"app":"multicam","own_window":true}`); !ok || len(d.pages)+len(d.started) != 1 {
		t.Error("in one of its own, if asked:", said, d.pages, d.started)
	}
}
