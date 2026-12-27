package projects

import (
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

func TestWhatWasRemovedIsPutBack(t *testing.T) {
	d := bikeReview(t)
	_, err := d.Film(d.bike, d.part["The bike"])
	d.ok(err)
	ride := filmed("r1", "Ride", d.now)
	_, err = d.Look([]shoots.Shoot{ride})
	d.ok(err)

	in := func(part string) int {
		v, err := d.Look([]shoots.Shoot{ride})
		d.ok(err)
		for _, p := range v.Projects {
			for _, x := range p.Parts {
				if x.Name == part {
					return len(x.Recordings)
				}
			}
		}
		return -1
	}
	d.ok(d.RemovePart(d.bike, d.part["The bike"]))
	if in("The bike") != -1 {
		t.Fatal("it is still there")
	}
	d.now = at(0, 10, 0)
	// Another part is being filmed when it comes back, and goes on being filmed
	_, err = d.Film(d.bike, d.part["Verdict"])
	d.ok(err)
	last, err := d.Removed()
	d.ok(err)
	_, err = d.PutBack(last[0].ID)
	d.ok(err)
	p, filming, err := d.Order(d.bike)
	d.ok(err)
	if p.Parts[1].Name != "The bike" || len(p.Parts) != 4 || filming != d.part["Verdict"] || in("The bike") != 1 {
		t.Errorf("it is back in its place with its recording: %+v, filming %s", p.Parts, filming)
	}
	if _, err := d.PutBack(last[0].ID); err != ErrGone {
		t.Error("once is enough:", err)
	}

	d.ok(d.Remove(d.bike))
	last, _ = d.Removed()
	_, err = d.PutBack(last[0].ID)
	d.ok(err)
	if p, _, err = d.Order(d.bike); err != nil || len(p.Parts) != 4 || in("The bike") != 1 {
		t.Error("the whole project is back:", p, err)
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
