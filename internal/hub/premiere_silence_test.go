package hub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestWhyPremiereIsSilent(t *testing.T) {
	home, was, open := t.TempDir(), premiereRuns, false
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	premiereRuns = func() bool { return open }
	t.Cleanup(func() { premiereRuns = was })
	silent := premiere.Failed("Premiere Pro is not running its MCP connector (no heartbeat).")
	says := func(ai, person string) {
		t.Helper()
		if got := premiereSays(silent).Error(); !strings.HasPrefix(got, ai) {
			t.Error(got)
		}
		if got := editorProblem(silent).Error(); !strings.HasPrefix(got, person) {
			t.Error(got)
		}
	}
	says("Premiere is closed. premiere_open_edit starts it", "Premiere is closed. Open it")
	open = true
	says("Premiere is open, but Studio can't see into it", "Premiere is open, but Studio can’t see into it")
	beat := filepath.Join(home, ".gorillagear-premiere", "bridge-heartbeat.json")
	if err := os.MkdirAll(filepath.Dir(beat), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(beat, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	says("Premiere is open, but it didn't answer. A message box", "Premiere is open but isn’t answering. Look for a message")
}

// With editing in Premiere switched off, only the program can be started: open_edit has to say so.
func TestOpenEditSaysWhatItDid(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	h.whereIs = onlyThese("premiere")
	key := connectAI(t, h, connect.Do)
	id, _ := aProject(t, h, "piprompter - Premiere.xml", "Footage/Wide/C0001.MP4", "Audio/Intro - Sound 1 Original.wav")
	does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	said, ok := use(t, h, key, "open_edit", `{"project":"`+id+`","in":"premiere"}`)
	if !ok || len(d.started) != 1 {
		t.Fatal(said, d.started)
	}
	contains(t, "what it did", said, `Premiere Pro was started, but this edit isn't open in it`, `edit_open_in_it`, "File, Import")
	if said, ok = use(t, h, key, "open_app", `{"app":"premiere"}`); ok || !strings.Contains(said, "open_edit with in set to premiere") {
		t.Error(said)
	}
}
