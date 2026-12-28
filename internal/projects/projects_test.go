package projects

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// at is a time on Saturday 26 December 2026, or a day or more after it.
func at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, 26+day, hour, minute, 0, 0, time.Local)
}

func filmed(id, name string, when time.Time) shoots.Shoot {
	return shoots.Shoot{ID: id, Key: "key-" + id, Name: name, Started: when.UnixMilli()}
}

type desk struct {
	*testing.T
	Store
	now  time.Time
	bike string
	part map[string]string
}

// bikeReview is one video with four parts.
func bikeReview(t *testing.T) *desk {
	d := &desk{T: t, now: at(0, 9, 0), part: map[string]string{}}
	d.Store = Store{Dir: t.TempDir(), Now: func() time.Time { return d.now }}
	d.bike = d.id(d.Add("Bike review"))
	for _, name := range []string{"Intro", "The bike", "First ride", "Verdict"} {
		d.part[name] = d.id(d.AddPart(d.bike, name, ""))
	}
	return d
}

func (d *desk) id(id string, err error) string { d.Helper(); d.ok(err); return id }

func (d *desk) ok(err error) {
	d.Helper()
	if err != nil {
		d.Fatal(err)
	}
}

func (d *desk) look(list ...shoots.Shoot) View {
	d.Helper()
	v, err := d.Look(list)
	d.ok(err)
	return v
}

// order is the parts of the newest project, each with its recordings.
func order(v View) string {
	var out []string
	for _, p := range v.Projects[0].Parts {
		s := p.Name
		for _, r := range p.Recordings {
			s += " " + r.ID
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func (d *desk) want(got, want string) {
	d.Helper()
	if got != want {
		d.Errorf("got  %s\nwant %s", got, want)
	}
}

func loose(v View) string {
	var out []string
	for _, l := range v.Loose {
		out = append(out, l.ID)
	}
	return strings.Join(out, " ")
}

func TestTheOrder(t *testing.T) {
	d := bikeReview(t)
	to := func(part string, i int) { d.Helper(); d.ok(d.EditPart(d.bike, d.part[part], Edit{To: &i})) }
	to("Verdict", 0)
	d.want(order(d.look()), "Verdict, Intro, The bike, First ride")
	to("Verdict", 99)
	to("Intro", 1)
	d.want(order(d.look()), "The bike, Intro, First ride, Verdict")

	name, kind, day := "  The\n first   ride ", Freestyle, "2026-12-27"
	d.ok(d.EditPart(d.bike, d.part["First ride"], Edit{Name: &name, Kind: &kind, Day: &day, Script: &Script{Title: "Ride", Filename: "Ride.md", Source: "saved"}}))
	p := d.look().Projects[0].Parts[2]
	if p.Name != "The first ride" || p.Kind != kind || p.Day != day || p.Script == nil {
		t.Errorf("not kept: %+v", p)
	}
	none := ""
	d.ok(d.EditPart(d.bike, p.ID, Edit{Day: &none, Script: &Script{}}))
	if p = d.look().Projects[0].Parts[2]; p.Day != "" || p.Script != nil || p.Name != "The first ride" {
		t.Errorf("the day and script should be gone, and nothing else: %+v", p)
	}
}

func TestWhatIsRefused(t *testing.T) {
	d := bikeReview(t)
	blank, odd := " \n", "sideways"
	for _, c := range []struct {
		what string
		err  error
		want error
	}{
		{"no name", func() error { _, err := d.Add(blank); return err }(), ErrName},
		{"a part with no name", d.EditPart(d.bike, d.part["Intro"], Edit{Name: &blank}), ErrName},
		{"an unknown kind", d.EditPart(d.bike, d.part["Intro"], Edit{Kind: &odd}), ErrKind},
		{"not a day", d.EditPart(d.bike, d.part["Intro"], Edit{Day: &odd}), ErrDay},
		{"no such part", d.EditPart(d.bike, "x", Edit{}), ErrGone},
		{"filming no such part", func() error { _, err := d.Film(d.bike, "x"); return err }(), ErrGone},
		{"placing in no such part", d.Put(filmed("a", "A", d.now), d.bike, "x"), ErrGone},
		{"moving an unknown recording", d.Move("nobody", d.bike, d.part["Intro"]), ErrGone},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s: got %v, want %v", c.what, c.err, c.want)
		}
	}
	long, err := d.Add(strings.Repeat("é", 200))
	d.ok(err)
	if p := d.look().Projects[0]; p.ID != long || len([]rune(p.Name)) != maxName {
		t.Errorf("a long name should be cut to %d letters, got %d", maxName, len([]rune(p.Name)))
	}
}

// What is filmed after "Film this" goes in that part, until they finish or go on to another.
func TestFilmingAPart(t *testing.T) {
	d := bikeReview(t)
	film := func(part string) { d.Helper(); _, err := d.Film(d.bike, d.part[part]); d.ok(err) }
	film("Intro")
	d.now = at(0, 10, 0)
	film("Verdict") // ends the intro
	if v := d.look(); v.Filming == nil || v.Filming.Part != d.part["Verdict"] {
		t.Fatalf("the verdict should be being filmed: %+v", v.Filming)
	}
	d.now = at(0, 11, 0)
	d.ok(d.Finish())
	if d.look().Filming != nil {
		t.Error("still filming after they finished")
	}
	before, first, second, after := filmed("before", "x", at(0, 8, 59)), filmed("first", "x", at(0, 9, 30)), filmed("second", "x", at(0, 10, 0)), filmed("after", "x", at(0, 11, 0))
	// The recordings only turn up now, as when a session is saved at its end
	v := d.look(after, second, first, before)
	d.want(order(v), "Intro first, The bike, First ride, Verdict second")
	d.want(loose(v), "after before")

	// Taken out by hand, it stays out
	d.ok(d.Put(first, "", ""))
	d.want(order(d.look(after, second, first, before)), "Intro, The bike, First ride, Verdict second")
	// and one that was moved stays where it was put
	d.ok(d.Put(second, d.bike, d.part["Intro"]))
	d.want(order(d.look(after, second, first, before)), "Intro second, The bike, First ride, Verdict")
}

func TestForgettingToFinish(t *testing.T) {
	d := bikeReview(t)
	d.now = at(0, 21, 0)
	_, err := d.Film(d.bike, d.part["Intro"])
	d.ok(err)
	late, next := filmed("late", "x", at(1, 1, 30)), filmed("next", "x", at(1, 9, 0))
	d.now = at(1, 9, 30)
	v := d.look(next, late)
	d.want(order(v), "Intro late, The bike, First ride, Verdict")
	d.want(loose(v), "next")
	if v.Filming != nil {
		t.Error("the next morning it should have stopped by itself")
	}
	if v.Loose[0].Day != "2026-12-27" || v.Projects[0].Parts[0].Recordings[0].Day != "2026-12-26" {
		t.Error("a late night should count as the day it began")
	}
}

func TestGuessing(t *testing.T) {
	d := bikeReview(t)
	set := func(part, day string) { d.Helper(); d.ok(d.EditPart(d.bike, d.part[part], Edit{Day: &day})) }
	set("First ride", "2026-12-27")
	set("Verdict", "2026-12-27")
	d.ok(d.EditPart(d.bike, d.part["The bike"], Edit{Script: &Script{Title: "Why I bought it", Filename: "b.md", Source: "saved"}}))
	names := map[string]string{}
	for name, id := range d.part {
		names[id] = name
	}
	guess := func(s shoots.Shoot) string {
		d.Helper()
		if g := d.look(s).Loose[0].Guess; g != nil {
			return names[g.Part] + ", " + g.Why
		}
		return "none"
	}
	d.want(guess(filmed("a", "intro!", at(0, 10, 0))), "Intro, name")
	d.want(guess(filmed("a", "Bike review: Verdict", at(0, 10, 0))), "Verdict, name")
	d.want(guess(filmed("a", "Verdict again", at(0, 10, 0))), "Verdict, name")
	d.want(guess(filmed("a", "Why I bought it", at(0, 10, 0))), "The bike, script")
	d.want(guess(filmed("a", "Untitled", at(0, 10, 0))), "none")
	d.want(guess(filmed("a", "Introduction", at(0, 10, 0))), "none")
	d.want(guess(filmed("a", "Untitled", at(1, 10, 0))), "First ride, day")
	d.want(guess(filmed("a", "Untitled", at(2, 3, 0))), "First ride, day")

	// Once the first ride is filmed, that day's next one is the verdict
	ride := filmed("ride", "x", at(1, 8, 0))
	d.ok(d.Put(ride, d.bike, d.part["First ride"]))
	if g := d.look(filmed("a", "Untitled", at(1, 12, 0)), ride).Loose[0].Guess; g == nil || g.Part != d.part["Verdict"] {
		t.Errorf("got %+v", g)
	}

	// Two videos with an intro: nothing is guessed, unless the name or the day settles it
	bag := d.id(d.Add("Camera bag"))
	other := d.id(d.AddPart(bag, "Intro", ""))
	names[other] = "Bag intro"
	d.want(guess(filmed("a", "Intro", at(0, 10, 0))), "none")
	d.want(guess(filmed("a", "Camera bag intro", at(0, 10, 0))), "Bag intro, name")
	day := "2026-12-28"
	d.ok(d.EditPart(bag, other, Edit{Day: &day}))
	d.want(guess(filmed("a", "Intro", at(2, 10, 0))), "Bag intro, name")
}

func TestWhatNeedsSorting(t *testing.T) {
	d := bikeReview(t)
	old, oldIntro, today, not := filmed("old", "Holiday", at(-3, 10, 0)), filmed("oldintro", "Intro", at(-3, 11, 0)), filmed("today", "Untitled", at(0, 8, 0)), filmed("not", "Test", at(0, 8, 5))
	d.ok(d.Mark("recording", "not", Archived, &not))
	v := d.look(not, today, oldIntro, old)
	for _, l := range v.Loose {
		if l.Older != (l.ID == "old") || l.ID == "not" {
			t.Errorf("%s: older %v", l.ID, l.Older)
		}
	}
	if len(v.Loose) != 3 || len(v.Archive) != 1 || v.Archive[0].Name != "Test" || v.Archive[0].State != Archived {
		t.Errorf("one that is archived isn't one to sort: %+v", v)
	}
}

func TestADriveThatIsNotPluggedIn(t *testing.T) {
	d := bikeReview(t)
	s := filmed("a", "Opening", at(0, 10, 0))
	d.ok(d.Put(s, d.bike, d.part["Intro"]))
	r := d.look().Projects[0].Parts[0].Recordings
	if len(r) != 1 || r[0].Here || r[0].Name != "Opening" || r[0].Day != "2026-12-26" {
		t.Fatalf("it should still be listed: %+v", r)
	}
	d.ok(d.Move("a", d.bike, d.part["Verdict"]))
	d.want(order(d.look()), "Intro, The bike, First ride, Verdict a")
	d.want(order(d.look(s, s)), "Intro, The bike, First ride, Verdict a") // and it isn't counted twice
}

func TestARecordingWhosePartIsGone(t *testing.T) {
	d := bikeReview(t)
	a := filmed("a", "x", at(0, 9, 10))
	d.ok(d.Put(a, d.bike, d.part["Verdict"]))
	d.ok(d.change(func(b *book) error { b.projects = nil; return nil })) // lost, not deleted: its place still names the part
	d.want(loose(d.look(a)), "a")
}

func TestTakingAPartAway(t *testing.T) {
	d := bikeReview(t)
	a, b := filmed("a", "x", at(0, 9, 10)), filmed("b", "x", at(0, 10, 0))
	_, err := d.Film(d.bike, d.part["Intro"])
	d.ok(err)
	d.ok(d.Put(b, d.bike, d.part["Verdict"]))
	d.look(a, b)
	d.ok(d.Mark("part", d.part["Intro"], Deleted, nil))
	v := d.look(a, b)
	d.want(order(v), "The bike, First ride, Verdict b")
	d.want(loose(v), "") // its recording went with it
	if v.Filming != nil {
		t.Error("a part that's gone can't be being filmed")
	}
	d.ok(d.Mark("project", d.bike, Deleted, nil))
	if v = d.look(a, b); len(v.Projects) != 0 || loose(v) != "" {
		t.Errorf("both recordings should have gone with it: %+v", v)
	}
}

func TestTheArchive(t *testing.T) {
	d := bikeReview(t)
	intro := filmed("a", "Intro", at(0, 10, 0))
	if v := d.look(intro); v.Projects[0].Archived || v.Loose[0].Guess == nil {
		t.Fatalf("a project starts in the list, and is guessed for: %+v", v)
	}
	d.ok(d.Archive(d.bike, true))
	v := d.look(intro)
	if p := v.Projects[0]; !p.Archived || len(p.Parts) != 4 || p.Name != "Bike review" {
		t.Errorf("put away, with nothing in it changed: %+v", p)
	}
	if g := v.Loose[0].Guess; g != nil {
		t.Errorf("nothing new is guessed for a project that is put away: %+v", g)
	}
	d.ok(d.Archive(d.bike, false))
	if v := d.look(intro); v.Projects[0].Archived || v.Loose[0].Guess == nil {
		t.Error("brought back, it is as it was")
	}
	if d.Archive("nope", true) == nil {
		t.Error("a project that isn't there can't be put away")
	}
}

func TestAProjectFoundInItsFolder(t *testing.T) {
	d := bikeReview(t)
	potato := shoots.Found{ID: "potato1", Name: " Potato  history ", Parts: []shoots.FoundPart{{ID: "pf1", Name: "Intro", Number: 1}, {ID: "pf2", Name: "The famine", Number: 2},
		{ID: "pf2", Name: "Twice", Number: 3}, {ID: "../x", Name: "Bad id"}, {ID: d.part["Intro"], Name: "Another project's part"}, {ID: "pf4", Name: " "}}}
	mine := shoots.Found{ID: d.bike, Name: "Bike review"}
	bad := shoots.Found{ID: "no/such id", Name: "Bad"}
	unknown, err := d.Unknown([]shoots.Found{potato, mine, bad})
	d.ok(err)
	if len(unknown) != 1 || unknown[0].ID != "potato1" {
		t.Fatalf("only the one that isn't in the list is offered: %+v", unknown)
	}
	d.now = d.now.Add(time.Minute)
	d.ok(d.Adopt(potato))
	famine := filmed("f", "The famine", at(0, 8, 0))
	famine.For.Project, famine.For.Part = "potato1", "pf2"
	v := d.look(famine)
	if len(v.Projects) != 2 || v.Projects[0].ID != "potato1" || v.Projects[0].Name != "Potato history" {
		t.Fatalf("it is in the list under its own id, the newest: %+v", v.Projects)
	}
	d.want(order(v), "Intro, The famine f")
	d.want(loose(v), "")
	if unknown, _ := d.Unknown([]shoots.Found{potato}); len(unknown) != 0 {
		t.Error("once it is in the list it isn't offered")
	}
	d.ok(d.Adopt(shoots.Found{ID: "potato1", Name: "Again"}))
	if v := d.look(famine); len(v.Projects) != 2 || v.Projects[0].Name != "Potato history" {
		t.Error("adding it twice changes nothing")
	}
	d.ok(d.Mark("project", "potato1", Deleted, nil))
	if unknown, _ := d.Unknown([]shoots.Found{potato}); len(unknown) != 0 {
		t.Error("one that was deleted here isn't offered again")
	}
	if d.Adopt(bad) == nil || d.Adopt(shoots.Found{ID: "ok", Name: " "}) == nil {
		t.Error("an id that can't be one, or no name, is refused")
	}
}

func TestTheFile(t *testing.T) {
	d := bikeReview(t)
	path := filepath.Join(d.Dir, fileName)
	d.look(filmed("a", "x", at(0, 10, 0)))
	before, _ := os.ReadFile(path)
	d.look(filmed("a", "x", at(0, 10, 0)))
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("looking changed the file with nothing new to keep")
	}
	os.WriteFile(path, []byte(strings.Replace(string(before), "{", `{"later":7,`, 1)), 0o644)
	d.ok(d.Rename(d.bike, "Bike"))
	if after, _ := os.ReadFile(path); !strings.Contains(string(after), `"later": 7`) {
		t.Error("something it doesn't know was dropped")
	}
	for _, bad := range []string{"{", `{"version":2}`, `{"projects":7}`} {
		os.WriteFile(path, []byte(bad), 0o644)
		_, looked := d.Look(nil)
		if looked == nil || d.Rename(d.bike, "x") == nil {
			t.Errorf("%s should be refused", bad)
		}
		if after, _ := os.ReadFile(path); string(after) != bad {
			t.Errorf("%s was written over", bad)
		}
	}
}

func TestClipsCopiedByHand(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	id, _ := s.Add("Bike review")
	part, _ := s.AddPart(id, "Ride", "")
	if _, err := s.Film(id, part); err != nil {
		t.Fatal(err)
	}
	clips := shoots.Shoot{Key: "folder", Name: "Helmet", Started: time.Now().UnixMilli() + 1000, Status: shoots.Footage, Clips: 2}
	v, err := s.Look([]shoots.Shoot{clips})
	if err != nil || len(v.Loose) != 1 || v.Loose[0].Clips != 2 {
		t.Fatal("they are never placed unasked:", v, err)
	}
	if err := s.Put(clips, id, part); err != nil {
		t.Fatal(err)
	}
	// Then an app makes a shoot of the folder, which gives it a name of its own.
	clips.ID, clips.Clips, clips.Status = "shoot", 0, shoots.Ready
	v, err = s.Look([]shoots.Shoot{clips})
	if err != nil || len(v.Projects[0].Parts[0].Recordings) != 1 || v.Projects[0].Parts[0].Recordings[0].ID != "shoot" {
		t.Error("it stays in its part, once:", v, err)
	}
}

func TestARecordingSaysWhichPartItIsFor(t *testing.T) {
	d := bikeReview(t)
	if _, err := d.Film(d.bike, d.part["Intro"]); err != nil {
		t.Fatal(err)
	}
	says := func(id, project, part string) shoots.Shoot {
		s := filmed(id, "Untitled", at(0, 9, 5))
		s.For = shoots.For{Project: project, Part: part}
		return s
	}
	list := []shoots.Shoot{says("ride", d.bike, d.part["First ride"]), says("elsewhere", "nobody", "knows"), filmed("silent", "Untitled", at(0, 9, 5))}
	v, err := d.Look(list)
	if err != nil {
		t.Fatal(err)
	}
	in := map[string]string{}
	for _, p := range v.Projects[0].Parts {
		for _, r := range p.Recordings {
			in[r.ID] = p.Name
		}
	}
	if len(in) != 2 || in["ride"] != "First ride" || in["silent"] != "Intro" {
		t.Error("what it says comes before the time, which is only for one that says nothing:", in)
	}
	if len(v.Loose) != 1 || v.Loose[0].ID != "elsewhere" {
		t.Error("one for a part that isn't known here waits to be sorted:", v.Loose)
	}
	// Moved by hand, it stays moved.
	if err := d.Put(list[0], d.bike, d.part["Verdict"]); err != nil {
		t.Fatal(err)
	}
	if v, _ = d.Look(list); len(v.Projects[0].Parts[3].Recordings) != 1 {
		t.Error("it went back to the part it says")
	}
}
