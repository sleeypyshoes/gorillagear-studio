package projects

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What a Studio from before the recycle bin removed can still be put back.
func TestWhatWasRemovedBefore(t *testing.T) {
	d := bikeReview(t)
	d.ok(suite.ChangeShared(filepath.Join(d.Dir, removedFile), func(f map[string]json.RawMessage) error {
		f["removed"] = json.RawMessage(`[
			{"id":"one","at":5,"project":{"id":"waffles","name":"Waffles","created":1,"parts":[{"id":"w1","name":"Batter","kind":"camera"}]},
			 "windows":[{"project":"waffles","part":"w1","from":3}],"recordings":{"r1":{"project":"waffles","part":"w1","name":"Mix"}}},
			{"id":"two","at":6,"part":"gone","project":{"id":"` + d.bike + `","name":"Bike review","created":1,"parts":[{"id":"gone","name":"Brakes","kind":"camera"}]},"windows":[],"recordings":{}}]`)
		return nil
	}))
	if unknown, _ := d.Unknown([]shoots.Found{{ID: "waffles", Name: "Waffles"}}); len(unknown) != 0 {
		t.Error("its folder isn't offered as one that was found")
	}
	for _, id := range []string{"one", "two"} {
		_, err := d.PutBack(id)
		d.ok(err)
	}
	v := d.look()
	d.want(order(View{Projects: v.Projects[1:]}), "Batter r1")
	d.want(order(v), "Brakes, Intro, The bike, First ride, Verdict")
	if _, err := d.PutBack("one"); err != ErrGone || v.Filming != nil {
		t.Error("once is enough, and nothing is being filmed because of it:", err)
	}
}

func TestAVoiceoverIsAKindOfPart(t *testing.T) {
	d := bikeReview(t)
	day := "2026-12-27"
	id := d.id(d.AddPart(d.bike, "Voice", Voiceover, Edit{Day: &day, Script: &Script{Title: "Facts", Filename: "Facts.md", Source: "saved"}}))
	p, _, err := d.Order(d.bike)
	d.ok(err)
	if x := p.Parts[4]; x.ID != id || x.Kind != Voiceover || x.Day != day || x.Script == nil {
		t.Errorf("%+v", x)
	}
	bad := "tomorrow"
	if _, err := d.AddPart(d.bike, "Not added", "", Edit{Day: &bad}); err != ErrDay {
		t.Error(err)
	}
	if p, _, _ = d.Order(d.bike); len(p.Parts) != 5 {
		t.Error("a part that couldn't be all it should isn't added at all")
	}
}
