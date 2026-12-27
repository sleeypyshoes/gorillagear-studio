package projects

import (
	"slices"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// away says what is out of the lists, the last one first.
func (d *desk) away() string {
	d.Helper()
	list, err := d.Away()
	d.ok(err)
	out := ""
	for _, a := range list {
		out += a.State + " " + a.Kind + " " + a.Name
		for _, r := range a.Recordings {
			if a.Kind != "recording" {
				out += " " + r
			}
		}
		out += ";"
	}
	return out
}

func (d *desk) mark(kind, id, to string) {
	d.Helper()
	d.now = d.now.Add(1e9)
	d.ok(d.Mark(kind, id, to, nil))
}

func TestAProjectTakesWhatIsInItAndBringsItBack(t *testing.T) {
	d := bikeReview(t)
	a, b, c := filmed("a", "A", at(0, 9, 0)), filmed("b", "B", at(0, 9, 1)), filmed("c", "C", at(0, 9, 2))
	d.ok(d.Put(a, d.bike, d.part["Intro"]))
	d.ok(d.Put(b, d.bike, d.part["Verdict"]))
	d.ok(d.Put(c, d.bike, d.part["Verdict"]))
	d.mark("recording", "c", Deleted) // by itself, before
	_, err := d.Film(d.bike, d.part["Verdict"])
	d.ok(err)
	was := d.look(a, b, c)
	would, err := d.Would("project", d.bike)
	d.ok(err)
	if len(would.Recordings) != 2 || would.Parts != 4 || order(d.look(a, b, c)) != order(was) {
		t.Errorf("what would go is said, and nothing has gone: %+v", would)
	}

	d.mark("project", d.bike, Deleted)
	d.want(d.away(), "deleted project Bike review a b;deleted recording C;")
	v := d.look(a, b, c)
	if len(v.Projects) != 0 || loose(v) != "" || v.Filming != nil {
		t.Errorf("nothing of it is left in the lists: %+v", v)
	}
	if hidden, _ := d.Hidden(); len(hidden) != 3 || hidden["a"] != Deleted || hidden["c"] != Deleted {
		t.Errorf("each of its recordings is out: %v", hidden)
	}
	if d.Rename(d.bike, "x") != ErrGone || d.Archive(d.bike, true) != ErrGone {
		t.Error("in the bin it can't be changed")
	}
	if unknown, _ := d.Unknown([]shoots.Found{{ID: d.bike, Name: "Bike review"}}); len(unknown) != 0 {
		t.Error("its folder isn't offered as one that was found")
	}
	d.mark("project", d.bike, "")
	d.want(order(d.look(a, b, c)), "Intro a, The bike, First ride, Verdict b")
	d.want(d.away(), "deleted recording C;")
}

func TestAPartOutOfTheOrder(t *testing.T) {
	d := bikeReview(t)
	d.ok(d.Put(filmed("a", "A", at(0, 9, 0)), d.bike, d.part["The bike"]))
	for _, to := range []string{Archived, Deleted} {
		d.mark("part", d.part["The bike"], to)
		d.want(order(d.look()), "Intro, First ride, Verdict")
		d.want(d.away(), to+" part The bike a;")
		if v := d.look(); (len(v.Archive) == 1) != (to == Archived) {
			t.Errorf("%s: the page's Archive has %+v", to, v.Archive)
		}
		if hidden, _ := d.Hidden(); hidden["a"] != to {
			t.Errorf("its recording is out with it: %v", hidden)
		}
	}
	// The order is changed among those that are shown
	last := 2
	d.ok(d.EditPart(d.bike, d.part["Intro"], Edit{To: &last}))
	d.want(order(d.look()), "First ride, Verdict, Intro")
	first := 0
	d.ok(d.EditPart(d.bike, d.part["Verdict"], Edit{To: &first}))
	d.want(order(d.look()), "Verdict, First ride, Intro")
	p, _, err := d.Order(d.bike)
	d.ok(err)
	if len(p.Parts) != 3 {
		t.Errorf("nobody is told of the one that is out: %+v", p.Parts)
	}
	d.mark("part", d.part["The bike"], "")
	if v := d.look(); len(v.Projects[0].Parts) != 4 {
		t.Errorf("it is back: %s", order(v))
	}
	if d.Mark("part", "nope", Deleted, nil) != ErrGone || d.Mark("recording", "nope", Deleted, nil) != ErrGone || d.Mark("lamp", d.bike, Deleted, nil) != ErrGone {
		t.Error("what isn't there can't be deleted")
	}
}

func TestARecordingWhosePartWentMeanwhile(t *testing.T) {
	d := bikeReview(t)
	a := filmed("a", "A", at(0, 9, 0))
	d.ok(d.Put(a, d.bike, d.part["Intro"]))
	d.mark("recording", "a", Archived)
	d.mark("part", d.part["Intro"], Deleted)
	d.mark("recording", "a", "")
	d.want(loose(d.look(a)), "a")
	d.mark("part", d.part["Intro"], "")
	d.want(order(d.look(a)), "Intro, The bike, First ride, Verdict")
	// Never placed, and put away straight from the list to sort
	b := filmed("b", "B", at(0, 9, 5))
	d.ok(d.Mark("recording", "b", Deleted, &b))
	d.want(loose(d.look(a, b)), "a")
	d.ok(d.Put(b, d.bike, d.part["Intro"]))
	d.want(d.away(), "")
}

func TestWhatIsInTheBinTakesNoRoom(t *testing.T) {
	d := bikeReview(t)
	ids := []string{}
	for range maxProjects - 1 {
		ids = append(ids, d.id(d.Add("x")))
	}
	if _, err := d.Add("one more"); err != ErrFull {
		t.Fatal(err)
	}
	d.mark("project", ids[0], Deleted)
	d.id(d.Add("one more"))
	if err := d.Mark("project", ids[0], "", nil); err != ErrFull {
		t.Error("there is no room for it to come back to:", err)
	}
	if list, _ := d.Away(); !slices.ContainsFunc(list, func(a Away) bool { return a.ID == ids[0] && a.State == Deleted }) {
		t.Error("so it stays in the bin")
	}
}
