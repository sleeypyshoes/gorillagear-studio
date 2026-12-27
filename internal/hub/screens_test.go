package hub

import (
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
