package shoots

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTheScriptsSpelling(t *testing.T) {
	for _, c := range []struct {
		script, heard, want string
		brokeOff            bool
	}{
		{"One night, one lighthouse, one camera.", "one nine one lie as one camera", "One night, one lighthouse, one camera.", false},
		{"And that's when the storm hit.", "and thats when the storm here", "And that's when the storm hit.", false},
		{"And there it was, standing on the bottom step.", "and there was standing on the bottom step", "And there it was, standing on the bottom step.", false},
		{"Empty.", "empty", "Empty.", false},
		{"It was 2026 – a good year.", "it was twenty twenty six a good year", "It was 2026 – a good year.", false},
		{"", "just talking", "just talking", false},
		{"The keeper went down the stairs.", "sorry can we start again please", "sorry can we start again please", false},
		{"The keeper went down the stairs to the door.", "the keeper went down", "The keeper went down", false},                           // the rest wasn't said
		{"The keeper went down the stairs.", "the keeper went down the", "The keeper went down the", true},                                // nor was the last word
		{"The keeper went down.", "the keeper who was very old indeed went down", "The keeper who was very old indeed went down.", false}, // more was
	} {
		words := []Word{}
		for i, w := range strings.Fields(c.heard) {
			words = append(words, Word{w, float64(i), float64(i) + 0.8})
		}
		got := spelt(c.script, words, c.brokeOff)
		said := []string{}
		last := -1.0
		for _, w := range got {
			said = append(said, w.Text)
			if w.Start < last || w.End <= w.Start {
				t.Errorf("%q: times out of order: %v", c.script, got)
			}
			last = w.Start
		}
		if text := strings.Join(said, " "); text != c.want {
			t.Errorf("%q heard as %q became %q", c.script, c.heard, text)
		}
	}
}

// From a real shoot: a short line whose sound was never kept by itself, and one that was cut again by hand.
func TestEveryLineOnce(t *testing.T) {
	shoot := t.TempDir()
	write(t, filepath.Join(shoot, "shoot.json"), `{}`)
	write(t, filepath.Join(shoot, "Misc", "Session", "lines_1.jsonl"), strings.Join([]string{
		`{"id":3,"at":1035.3,"sentence":2,"text":"Lightning tore the sky.","duration":1.92,"words":[["lightning",0,900],["toward",900,1200],["the",1200,1300],["sky",1300,1900]],"audioLead":-0.23,"master":"a/run.wav","masterAt":7.926}`,
		`{"id":5,"at":1042.2,"sentence":4,"text":"I saw the stairs.","duration":2.04,"words":[["i",0,300],["saw",300,800],["the",800,1000],["stairs",1000,2000]],"audioLead":0.12,"master":"a/run.wav","masterAt":14.35}`,
		`{"id":6,"at":1042.74,"sentence":5,"text":"Empty.","duration":0.51,"words":[["empty",0,510]],"audio":""}`,
		`{"id":11,"at":1035.31,"sentence":2,"text":"Lightning tore the sky.","duration":1.92,"rating":"good","words":[["lightning",0,900],["toward",900,1200],["the",1200,1300],["sky",1300,1900]],"audioLead":0,"byHand":true,"master":"a/run.wav","masterAt":7.68}`,
	}, "\n"))
	got := []string{}
	lines := Said(filepath.Join(shoot, "run.wav"))
	for _, l := range lines {
		got = append(got, l.Text+l.Note)
	}
	if want := []string{"Lightning tore the sky.good", "I saw the stairs.", "Empty."}; !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if e := lines[2]; e.Start < 16.4 || e.End > 17.2 {
		t.Error("it was said after the stairs:", e.Start, e.End)
	}
}
