package hub

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// Each timeline gets subtitles in its own time, and none that show already from a timeline inside it.
func TestSubtitlesThatComeWithAnEdit(t *testing.T) {
	all := []premiere.Timeline{
		{ID: "theirs", Name: "Something else", Length: 60},
		{ID: "whole", Name: "Whole", Length: 60}, {ID: "cut", Name: "Storm - Auto cut", Length: 20},
		{ID: "sync", Name: "Storm - Everything in sync", Length: 90}, {ID: "angles", Name: "Storm multicam", Length: 90},
	}
	on := map[string][]premiere.Clip{
		"theirs": {{Media: "voice", End: 60}},
		"whole": {
			{Source: "Storm - Auto cut", Start: 30, End: 50},
			{Source: "Storm - Auto cut", Start: 30, End: 50, Video: true},
			{Media: "outro", Start: 50, End: 60, Track: 1},
		},
		"cut": {
			{Source: "Storm - Everything in sync", Start: 0, End: 10, In: 20},
			{Source: "Storm - Everything in sync", Start: 10, End: 20, In: 50},
			{Source: "Storm multicam", Start: 0, End: 20, In: 20, Video: true},
		},
		"sync":   {{Media: "voice", End: 90}, {Media: "camera", End: 90, Video: true}},
		"angles": {{Media: "camera", End: 90, Video: true}},
	}
	word := func(text string, at float64) shoots.Line {
		return shoots.Line{Text: text, Start: at, End: at + 1, Words: []shoots.Word{{Text: text, Start: at, End: at + 1}}}
	}
	said := func(media string) []shoots.Line {
		return map[string][]shoots.Line{
			"voice": {word("One.", 22), word("Um,", 25), word("Gone.", 40), word("Two.", 55)}, "camera": {word("Wrong.", 22)}, "outro": {word("Bye.", 3)},
		}[media]
	}
	read := func(id string) ([]premiere.Clip, error) { return on[id], nil }
	got, err := captionsFor(all[1:], all, read, said)
	if err != nil {
		t.Fatal(err)
	}
	type line struct {
		text string
		at   float64
	}
	want := map[string][]line{"sync": {{"One.", 22}, {"Gone.", 40}, {"Two.", 55}}, "cut": {{"One.", 2}, {"Two.", 15}}, "whole": {{"Bye.", 53}}, "angles": {}}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for _, c := range got {
		lines := want[c.timeline.ID]
		if len(c.lines) != len(lines) {
			t.Fatal(c)
		}
		for i, l := range lines {
			if c.lines[i].Text != l.text || c.lines[i].Start != l.at {
				t.Error(c.timeline.ID, c.lines[i], "not", l)
			}
		}
		if c.inside != (c.timeline.ID == "whole") {
			t.Error(c.timeline.ID, "inside:", c.inside)
		}
	}

	// A line with no times for its words, cut in the middle, is left out and counted
	on["sync"][0].Media = "script"
	got, err = captionsFor(all[2:4], all, read, func(string) []shoots.Line { return []shoots.Line{{Text: "Half of this is gone", Start: 26, End: 34}} })
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range got {
		if c.timeline.ID == "cut" && (c.unsure != 1 || len(c.lines) != 0) {
			t.Error(c)
		}
	}

	// One inside itself comes to an end
	on["cut"] = append(on["cut"], premiere.Clip{Source: "Whole", End: 20, Video: true})
	if _, err := captionsFor(all[1:], all, read, said); err != nil {
		t.Error(err)
	}
}

// Only a project that nobody has saved, or has open, gets subtitles by itself.
func TestAShootsProjectAsItWasMade(t *testing.T) {
	dir := t.TempDir()
	project, xml := filepath.Join(dir, "Premiere", "Storm.prproj"), filepath.Join(dir, "XML", "Storm multicam.xml")
	put := func(path string, at time.Time) {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(path, at, at)
	}
	made := time.Now().Add(-time.Hour)
	put(project, made)
	if justMade(project, dir) {
		t.Error("nothing says when it was made")
	}
	put(xml, made.Add(-5*time.Second))
	put(filepath.Join(dir, "XML", "Storm - Premiere.xml"), made.Add(20*time.Minute)) // made again by another app
	if !justMade(project, dir) {
		t.Error("as it was made")
	}
	lock := filepath.Join(dir, "Premiere", "Storm.prlock")
	put(lock, made)
	if justMade(project, dir) {
		t.Error("it is open")
	}
	os.Remove(lock)
	put(project, made.Add(10*time.Minute))
	if justMade(project, dir) {
		t.Error("somebody saved it")
	}
}
