package projects

import (
	"encoding/json"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// two is a laptop, and a Pi whose clock is three days behind.
func two(t *testing.T) (laptop, pi Store) {
	t.Helper()
	now := time.Now()
	clock := func(behind time.Duration) func() time.Time {
		return func() time.Time { now = now.Add(time.Second); return now.Add(-behind) }
	}
	return Store{t.TempDir(), clock(0)}, Store{t.TempDir(), clock(72 * time.Hour)}
}

// meet is what the hubs do. The first one asks.
func meet(t *testing.T, a, b Store) {
	t.Helper()
	told := func(from, to Store) {
		s, err := from.Share()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(s) // as it goes over the network
		var got Shared
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if err := to.Meet(got); err != nil {
			t.Fatal(err)
		}
	}
	told(a, b)
	told(b, a)
	x, _ := a.Share()
	y, _ := b.Share()
	if plainly(x) != plainly(y) {
		t.Fatalf("they differ after meeting:\n%s\n%s", plainly(x), plainly(y))
	}
}

func names(t *testing.T, s Store) string {
	t.Helper()
	v, err := s.Look(nil)
	if err != nil {
		t.Fatal(err)
	}
	out := ""
	for _, p := range v.Projects {
		out += p.Name + ":"
		for _, x := range p.Parts {
			out += " " + x.Name
		}
		out += ";"
	}
	return out
}

func TestTwoMachinesMeet(t *testing.T) {
	laptop, pi := two(t)
	bike, _ := laptop.Add("Bike")
	intro, _ := laptop.AddPart(bike, "Intro", "")
	ride, _ := laptop.AddPart(bike, "Ride", "")
	bag, _ := pi.Add("Bag")
	meet(t, laptop, pi)
	if got := names(t, pi); got != "Bike: Intro Ride;Bag:;" {
		t.Fatal(got)
	}

	// Apart, each changes something different.
	name, first := "Hello", 0
	pi.EditPart(bike, intro, Edit{Name: &name})
	pi.AddPart(bike, "Verdict", "")
	laptop.EditPart(bike, ride, Edit{To: &first})
	laptop.Rename(bike, "Bike review")
	laptop.Mark("project", bag, Deleted, nil)
	meet(t, pi, laptop)
	if got := names(t, laptop); got != "Bike review: Ride Hello Verdict;" {
		t.Error("nothing either did is lost:", got)
	}
	// One puts it away, and it is away on both. Brought back on the other, it is back on both.
	pi.Archive(bike, true)
	meet(t, laptop, pi)
	if v, _ := laptop.Look(nil); !v.Projects[0].Archived {
		t.Error("put away on the Pi, it is put away on the laptop")
	}
	laptop.Archive(bike, false)
	meet(t, pi, laptop)
	if v, _ := pi.Look(nil); v.Projects[0].Archived {
		t.Error("brought back on the laptop, it is back on the Pi")
	}
	// The Pi changes the name last, though its clock says otherwise.
	pi.Rename(bike, "The bike")
	meet(t, laptop, pi)
	if got := names(t, laptop); got != "The bike: Ride Hello Verdict;" {
		t.Error("the later name wins:", got)
	}
	meet(t, laptop, pi)
	if got := names(t, pi); got != "The bike: Ride Hello Verdict;" {
		t.Error("what was removed stays away:", got)
	}
}

func TestFilmingOnTheOtherMachine(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	laptop, pi := Store{t.TempDir(), clock}, Store{t.TempDir(), clock}
	bike, _ := laptop.Add("Bike")
	ride, _ := laptop.AddPart(bike, "Ride", "")
	laptop.Film(bike, ride)
	meet(t, laptop, pi)
	shoot := shoots.Shoot{ID: "x", Name: "Untitled", Started: now.UnixMilli() + 1000}
	if v, err := pi.Look([]shoots.Shoot{shoot}); err != nil || len(v.Projects[0].Parts[0].Recordings) != 1 {
		t.Fatal("chosen on the laptop, filmed on the Pi:", v, err)
	}
	meet(t, laptop, pi)
	v, _ := laptop.Look(nil)
	if r := v.Projects[0].Parts[0].Recordings; len(r) != 1 || r[0].Here || r[0].Name != "Untitled" {
		t.Error("the laptop knows it was filmed, and that it isn't here:", r)
	}
}

func TestTheLastPartChosenIsFilming(t *testing.T) {
	laptop, pi := two(t)
	bike, _ := laptop.Add("Bike")
	intro, _ := laptop.AddPart(bike, "Intro", "")
	ride, _ := laptop.AddPart(bike, "Ride", "")
	laptop.Film(bike, intro)
	meet(t, laptop, pi)
	pi.Film(bike, ride) // three days ago, by the Pi's clock
	meet(t, laptop, pi)
	b, _ := laptop.read()
	open := []string{}
	for _, w := range b.windows {
		if w.To == 0 {
			open = append(open, w.Part)
		} else if w.To <= w.From {
			t.Error("it ended before it began:", w)
		}
	}
	if len(open) != 1 || open[0] != ride {
		t.Error("the ride is being filmed, not", open)
	}
}

func TestAnEditStaysOnItsMachine(t *testing.T) {
	laptop, pi := two(t)
	bike, _ := laptop.Add("Bike")
	meet(t, laptop, pi)
	laptop.Started(bike, Made{Folder: "/home/me", File: "Bike.xml"}, true)
	pi.Rename(bike, "Bike review")
	meet(t, pi, laptop)
	mine, _ := laptop.Look(nil)
	theirs, _ := pi.Look(nil)
	if mine.Projects[0].Edit == nil || mine.Projects[0].Name != "Bike review" || theirs.Projects[0].Edit != nil {
		t.Error(mine, theirs)
	}
}

// Whatever two machines do apart, in any order, they agree after they meet.
func TestTheyAlwaysAgree(t *testing.T) {
	for seed := range int64(150) {
		r := rand.New(rand.NewSource(seed))
		laptop, pi := two(t)
		for range 40 {
			s := []Store{laptop, pi}[r.Intn(2)]
			b, err := s.read()
			if err != nil {
				t.Fatal(err)
			}
			project, part, to := "", "", r.Intn(4)
			if len(b.projects) > 0 {
				p := b.projects[r.Intn(len(b.projects))]
				if project = p.ID; len(p.Parts) > 0 {
					part = p.Parts[r.Intn(len(p.Parts))].ID
				}
			}
			name := string(rune('a' + r.Intn(26)))
			switch r.Intn(12) {
			case 0:
				s.Add(name)
			case 1, 2, 3:
				s.AddPart(project, name, "")
			case 4:
				s.Rename(project, name)
			case 5:
				s.EditPart(project, part, Edit{Name: &name})
			case 6:
				s.EditPart(project, part, Edit{To: &to})
			case 7:
				s.Mark("part", part, []string{Deleted, Archived, ""}[r.Intn(3)], nil)
			case 8:
				if r.Intn(4) == 0 {
					s.Mark("project", project, []string{Deleted, ""}[r.Intn(2)], nil)
				}
			case 9:
				s.Film(project, part)
			case 10:
				s.Put(shoots.Shoot{ID: name, Name: name}, project, part)
				if to == 0 {
					s.Mark("recording", name, []string{Deleted, Archived, ""}[r.Intn(3)], nil)
				}
			case 11:
				meet(t, s, []Store{pi, laptop}[r.Intn(2)])
			}
		}
		meet(t, laptop, pi)
	}
}

func TestWhatIsNotTakenIn(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	id, _ := s.Add("Bike")
	before, _ := os.ReadFile(s.path())
	far := time.Now().AddDate(50, 0, 0).UnixMilli()
	for what, bad := range map[string]Shared{
		"a newer version":   {Version: 2},
		"no name":           {Version: 1, Projects: []Project{{ID: "a"}}},
		"no id":             {Version: 1, Projects: []Project{{Name: "a"}}},
		"the same id twice": {Version: 1, Projects: []Project{{ID: "a", Name: "a"}, {ID: "a", Name: "b"}}},
		"an unknown kind":   {Version: 1, Projects: []Project{{ID: "a", Name: "a", Parts: []Part{{ID: "b", Name: "b", Kind: "x"}}}}},
		"a time far ahead":  {Version: 1, Changed: map[string]int64{"project/" + id: far}},
	} {
		if s.Meet(bad) == nil {
			t.Error("it took", what)
		}
	}
	// Nothing new, so the file isn't written again.
	mine, _ := s.Share()
	if err := s.Meet(mine); err != nil {
		t.Error(err)
	}
	if after, _ := os.ReadFile(s.path()); string(after) != string(before) {
		t.Error("the file changed")
	}
}

// older is what a Studio from before looks gives back.
func older(t *testing.T, s Store) Shared {
	t.Helper()
	x, err := s.Share()
	if err != nil {
		t.Fatal(err)
	}
	x.Knows = nil
	for _, p := range x.Projects {
		for i := range p.Parts {
			p.Parts[i].Look = nil
		}
	}
	return x
}

func TestALookOutlivesAnOlderStudio(t *testing.T) {
	laptop, pi := two(t)
	film, _ := laptop.Add("The Last Shot")
	script := &Script{Title: "Storm", Filename: "storm.md", Source: "local"}
	storm, err := laptop.AddPart(film, "The storm", "", Edit{Script: script, Look: &Scene{ID: "l3", Name: "Thunderstorm"}})
	if err != nil {
		t.Fatal(err)
	}
	look := func(s Store) *Scene {
		t.Helper()
		p, _, err := s.Order(film)
		if err != nil {
			t.Fatal(err)
		}
		return p.Parts[0].Look
	}
	if err := laptop.Meet(older(t, laptop)); err != nil {
		t.Fatal(err)
	}
	if look(laptop) == nil {
		t.Fatal("given back unchanged, the look is gone")
	}
	// The older one changes the part later
	if err := pi.Meet(older(t, laptop)); err != nil {
		t.Fatal(err)
	}
	name := "The big storm"
	if err := pi.EditPart(film, storm, Edit{Name: &name}); err != nil {
		t.Fatal(err)
	}
	if err := laptop.Meet(older(t, pi)); err != nil {
		t.Fatal(err)
	}
	if look(laptop) == nil || names(t, laptop) != "The Last Shot: The big storm;" {
		t.Fatalf("its new name comes, and the look stays: %v %s", look(laptop), names(t, laptop))
	}
	meet(t, laptop, pi) // the other one is updated
	if look(pi) == nil {
		t.Error("the look comes to it too")
	}
	// Taken off on one that knows of looks, it stays off
	if err := pi.EditPart(film, storm, Edit{Look: &Scene{}}); err != nil {
		t.Fatal(err)
	}
	meet(t, laptop, pi)
	if look(laptop) != nil {
		t.Error("taken off, it came back")
	}
	if err := laptop.Meet(older(t, laptop)); err != nil || look(laptop) != nil {
		t.Error("an older one brought it back", err)
	}
}

func TestTheBinOnTwoMachines(t *testing.T) {
	laptop, pi := two(t)
	bike, _ := laptop.Add("Bike")
	intro, _ := laptop.AddPart(bike, "Intro", "")
	laptop.Put(shoots.Shoot{ID: "r1", Name: "Ride"}, bike, intro)
	meet(t, laptop, pi)
	pi.Mark("project", bike, Deleted, nil)
	meet(t, laptop, pi)
	if a, _ := laptop.Away(); len(a) != 1 || a[0].State != Deleted || len(a[0].Recordings) != 1 || names(t, laptop) != "" {
		t.Fatalf("deleted on the Pi, it is in the bin on both: %+v", a)
	}
	// A Studio from before the bin gives everything back without the marks, as last changed at the same time
	old, err := laptop.Share()
	if err != nil {
		t.Fatal(err)
	}
	old.Projects[0].Deleted = 0
	if err := laptop.Meet(old); err != nil {
		t.Fatal(err)
	}
	if a, _ := laptop.Away(); len(a) != 1 {
		t.Error("an older Studio on the other machine takes nothing out of the bin")
	}
	laptop.Mark("project", bike, "", nil)
	meet(t, laptop, pi)
	if a, _ := pi.Away(); len(a) != 0 || names(t, pi) != "Bike: Intro;" {
		t.Errorf("restored on the laptop, it is back on both: %+v", a)
	}
	if v, _ := pi.Look(nil); len(v.Projects[0].Parts[0].Recordings) != 1 {
		t.Error("with its recording")
	}
}
