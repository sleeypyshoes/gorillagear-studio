package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What AnySync left in a folder is found, and one day's is never taken for another's.
func TestWhatAnySyncMadeForPremiere(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	a := asker{h, connect.AI{ID: "one", Name: "Claude"}}
	day := filepath.Join(t.TempDir(), "Swipe Right")
	in := func(parts ...string) string { return filepath.Join(append([]string{day}, parts...)...) }
	write(t, in("FX30", "C0001.MP4"), "x")
	refused := func(what, want string) {
		t.Helper()
		if got, err := a.madeBy(what); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v %v", what, got, err)
		}
	}
	finds := func(what, project, xml string) {
		t.Helper()
		if got, err := a.madeBy(what); err != nil || got.project != project || got.xml != xml || got.dir != day {
			t.Errorf("%s: %+v %v", what, got, err)
		}
	}
	refused(day, "hasn't made any timelines")

	// Only the timelines: the project is to be made, and the files for other programs are left out
	one := in("SYNCS", "XML", "Day 1.xml")
	for _, f := range []string{one, in("SYNCS", "XML", "Day 1 multicam.xml"), in("SYNCS", "XML", "Day 1 cuts for Resolve.xml"), in("SYNCS", "XML", "Day 1.fcpxml")} {
		write(t, f, "<xmeml/>")
	}
	finds(day, in("Premiere", "Day 1.prproj"), one)

	// A project with something in it is taken before a newer one. One that can't be read isn't said to be empty
	write(t, in("Premiere", "Day 1 2.prproj"), "an edit")
	long := time.Now().Add(-time.Hour)
	os.Chtimes(in("Premiere", "Day 1 2.prproj"), long, long)
	finds(day, in("Premiere", "Day 1 2.prproj"), one)

	// Two days in one folder: each by its file, and "Day 2" isn't a second "Day"
	two := in("SYNCS", "XML", "Day 2.xml")
	write(t, two, "<xmeml/>")
	refused(day, "more than one")
	finds(two, in("Premiere", "Day 2.prproj"), two)
	finds(one, in("Premiere", "Day 1 2.prproj"), one)
	finds(in("Premiere", "Day 1 2.prproj"), in("Premiere", "Day 1 2.prproj"), one)

	refused(in("FX30", "C0001.MP4"), "isn't a Premiere project")
	write(t, in("notes", "Mine.xml"), "x")
	refused(in("notes", "Mine.xml"), "isn't one of AnySync's")
	own := filepath.Join(h.Dir, "a", "Mine.prproj")
	write(t, own, "x")
	refused(own, "isn't in a folder of footage")
}

// With editing in Premiere off there is no such tool, and an AI that may only look never has it.
func TestWhoMayOpenASync(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	for _, can := range []string{connect.Look, connect.Do} {
		for _, tool := range h.premiereTools(connect.AI{Can: can}) {
			if tool.Name == "premiere_open_sync" {
				t.Error("it is there for", can)
			}
		}
	}
	path, _ := json.Marshal(t.TempDir())
	if said, ok := use(t, h, connectAI(t, h, connect.Do), "premiere_open_sync", `{"shoot":`+string(path)+`}`); ok {
		t.Error(said)
	}
}
