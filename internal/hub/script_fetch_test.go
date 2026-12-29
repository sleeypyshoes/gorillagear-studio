package hub

import (
	"net/url"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A shared project's part names a script that is only on the linked machine. Reading it or putting it on the prompter fetches it.
func TestAScriptOnTheLinkedMachineIsFetchedWhenItIsOpened(t *testing.T) {
	pc, pi := linkedWithKey(t)
	id := made(t, pc, "/api/projects", `{"name":"Potato history"}`)
	knows := `[{"id":"p1","name":"Potato history","studio":"` + id + `"}]`
	onPC := pretendScripts(t, pc, map[string]string{"Mine.md": "My own words"}, knows)
	there := pretendScripts(t, pi, map[string]string{"Intro.md": "Hello\nthere\n", "Food/Chips.md": "Chips are good", "Mine.md": "The Pi's words"}, knows)
	got := func(name string) string { v, _ := onPC.Load(name); s, _ := v.(string); return s }
	words := func(name string) (int, string) {
		return ask(pc, here, "GET", "/api/scripts/words?"+url.Values{"filename": {name}, "source": {"saved"}}.Encode(), "")
	}

	// Its words, as the part's page asks for them
	code, text := words("Intro.md")
	if contains(t, "its words", text, `Hello\nthere`); code != 200 || got("Intro.md") != "Hello\nthere\n" {
		t.Error(code, text, got("Intro.md"))
	}
	contains(t, "how it was saved", got("saved Intro.md"), `"edited":1700000000`, `"project":"p1"`, `"name":"Intro"`)

	// On the prompter, folder and all
	if code, text := ask(pc, here, "POST", "/api/scripts/read", `{"filename":"Food/Chips.md","source":"saved"}`); code != 200 || got("Food/Chips.md") != "Chips are good" || got("on screen") != "Food/Chips.md" {
		t.Error(code, text, got("Food/Chips.md"), got("on screen"))
	}

	// One that is here is never fetched over
	if code, text := words("Mine.md"); code != 200 || !strings.Contains(text, "My own words") || got("Mine.md") != "My own words" {
		t.Error(code, text, got("Mine.md"))
	}

	// On neither machine
	if code, text := words("Gone.md"); code == 200 || !strings.Contains(text, "isn't on "+pc.Machine+" or on studio-pi") {
		t.Error(code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/scripts/read", `{"filename":"Gone.md","source":"saved"}`); code == 200 || !strings.Contains(text, "or on studio-pi") {
		t.Error(code, text)
	}

	// The machine that has it is off: it is named, and nothing is made up here
	there.Store("Outro.md", "Good night")
	pi.Close()
	code, text = words("Outro.md")
	if code == 200 || !strings.Contains(text, "studio-pi can't be reached") || !strings.Contains(text, "Turn studio-pi on") || got("Outro.md") != "" {
		t.Error(code, text, got("Outro.md"))
	}
}

// With no linked machine there is nowhere to fetch it from, and the person is told so plainly.
func TestAMissingScriptWithNoLinkedMachine(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	pretendScripts(t, pc, map[string]string{"Mine.md": "My own words"}, `[]`)
	code, text := ask(pc, here, "POST", "/api/scripts/read", `{"filename":"Gone.md","source":"saved"}`)
	if code == 200 || !strings.Contains(text, "isn't on "+pc.Machine) || !strings.Contains(text, "Choose another script") {
		t.Error(code, text)
	}
}
