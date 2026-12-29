package projects

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// tree is the folders and projects as the page draws them: "Show(Series(One Two) Shorts()) Loose".
func (d *desk) tree() string {
	d.Helper()
	v := d.look()
	type x struct {
		id, name string
		at       int
		folder   bool
	}
	in := map[string][]x{}
	for _, f := range v.Folders {
		in[f.In] = append(in[f.In], x{f.ID, f.Name, f.At, true})
	}
	for _, p := range v.Projects {
		if !p.Archived {
			in[p.In] = append(in[p.In], x{p.ID, p.Name, p.At, false})
		}
	}
	var say func(string) string
	say = func(id string) string {
		slices.SortFunc(in[id], func(a, b x) int { return a.at - b.at })
		out := []string{}
		for _, t := range in[id] {
			if t.folder {
				t.name += "(" + say(t.id) + ")"
			}
			out = append(out, t.name)
		}
		return strings.Join(out, " ")
	}
	return say("")
}

func newDesk(t *testing.T) *desk {
	d := bikeReview(t)
	d.Store = Store{t.TempDir(), nil}
	return d
}

func TestProjectsInFolders(t *testing.T) {
	d := newDesk(t)
	one, two := d.id(d.Add("One")), d.id(d.Add("Two"))
	d.want(d.tree(), "One Two") // something new goes at the end, so nothing moves
	show := d.id(d.AddFolder("Show", "", ""))
	series := d.id(d.AddFolder("Series", show, ""))
	d.ok(d.Arrange([]string{one, two}, series, ""))
	d.want(d.tree(), "Show(Series(One Two))")
	d.ok(d.Arrange([]string{two}, series, one))
	d.want(d.tree(), "Show(Series(Two One))")
	three := d.id(d.AddIn("Three", series))
	d.want(d.tree(), "Show(Series(Two One Three))")
	d.ok(d.Arrange([]string{three}, "", show))
	d.want(d.tree(), "Three Show(Series(Two One))")
	d.ok(d.RenameFolder(series, "  Series   two "))
	d.want(d.tree(), "Three Show(Series two(Two One))")
	for _, err := range []error{d.Arrange([]string{show}, series, ""), d.Arrange([]string{show}, show, "")} {
		if !errors.Is(err, ErrInside) {
			t.Error("a folder in itself:", err)
		}
	}
	if err := d.Arrange([]string{one}, "nowhere", ""); !errors.Is(err, ErrGone) {
		t.Error(err)
	}
	at := series
	for i := 0; i < maxDeep-2; i++ {
		at = d.id(d.AddFolder("Deeper", at, ""))
	}
	if _, err := d.AddFolder("Too deep", at, ""); !errors.Is(err, ErrInside) {
		t.Error("seven deep:", err)
	}
}

func TestAFolderForOnePage(t *testing.T) {
	d := newDesk(t)
	f := d.id(d.AddFolder("Openers", "", "scripts"))
	if v := d.look(); v.Folders[0].For != "scripts" {
		t.Error(v.Folders)
	}
	d.id(d.AddIn("One", f))
	if v := d.look(); v.Folders[0].For != "" {
		t.Error("with a project in it, it is on every page:", v.Folders)
	}
	if _, err := d.AddFolder("X", "", "kitchens"); err == nil {
		t.Error("there is no such page")
	}
}

func TestMovingAPartToAnotherProject(t *testing.T) {
	d := newDesk(t)
	from, to := d.id(d.Add("From")), d.id(d.Add("To"))
	a, b := d.id(d.AddPart(from, "A", "")), d.id(d.AddPart(from, "B", ""))
	c := d.id(d.AddPart(to, "C", ""))
	take := filmed("r1", "Take", time.Now())
	d.ok(d.Put(take, from, a))
	d.Film(from, a)
	d.ok(d.MovePart(a, to, c))
	v := d.look(take)
	d.want(order(v), "A r1, C")
	if r := v.Projects[0].Parts[0].Recordings; len(r) != 1 || v.Filming == nil || v.Filming.Project != to {
		t.Error("its recording and its filming go with it:", r, v.Filming)
	}
	d.ok(d.MovePart(c, to, a))
	d.want(order(d.look(take)), "C, A r1")
	if err := d.MovePart(b, "nowhere", ""); !errors.Is(err, ErrGone) {
		t.Error(err)
	}
}

func (d *desk) where(id string) string {
	d.Helper()
	b, err := d.read()
	d.ok(err)
	out := []string{}
	for _, a := range b.spots(id) {
		p := b.kept(a.Project)
		name := p.Name
		for _, x := range p.Parts {
			if x.ID == a.Part {
				name += "/" + x.Name
			}
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func TestARecordingInTwoPlaces(t *testing.T) {
	d := newDesk(t)
	p1, p2 := d.id(d.Add("P")), d.id(d.Add("Q"))
	a, b := d.id(d.AddPart(p1, "A", "")), d.id(d.AddPart(p2, "B", ""))
	take := filmed("r1", "Take", time.Now())
	d.ok(d.CopyRecording("r1", p1, a, &Place{Name: "Take"}))
	d.want(d.where("r1"), "P/A")
	d.ok(d.CopyRecording("r1", p2, b, nil))
	d.ok(d.CopyRecording("r1", p2, b, nil)) // twice is once
	d.want(d.where("r1"), "P/A Q/B")
	v := d.look(take)
	if len(v.Loose) != 0 || v.Projects[0].Parts[0].Recordings[0].Places != 2 || v.Projects[1].Parts[0].Recordings[0].Places != 2 {
		t.Errorf("%+v", v)
	}
	// Deleting the first project leaves the footage that the second lists
	if w, err := d.Would("project", p1); err != nil || len(w.Recordings) != 0 {
		t.Error("the recording doesn't go with it:", w, err)
	}
	d.mark("project", p1, Deleted)
	if h, _ := d.Hidden(); len(h) != 0 {
		t.Error("nothing is hidden:", h)
	}
	if w, _ := d.Would("project", p2); len(w.Recordings) != 1 {
		t.Error("it goes with the last one it is in:", w)
	}
	d.mark("project", p1, "")
	// Moving it out of one place leaves it in the other
	d.ok(d.PutFrom("r1", b, p2, "", nil))
	d.want(d.where("r1"), "P/A Q")
	if v := d.look(take); len(v.Projects[0].Loose) != 1 || len(v.Loose) != 0 {
		t.Errorf("in the project, with no part yet: %+v", v)
	}
	d.ok(d.PutFrom("r1", a, "", "", nil))
	d.want(d.where("r1"), "Q")
	d.ok(d.PutFrom("r1", p2, "", "", nil))
	d.want(d.where("r1"), "")
	if v := d.look(take); len(v.Loose) != 1 {
		t.Error("and then it is one to sort")
	}
}

func TestCopies(t *testing.T) {
	d := newDesk(t)
	show := d.id(d.AddFolder("Show", "", ""))
	p := d.id(d.AddIn("One", show))
	a := d.id(d.AddPart(p, "A", ""))
	d.ok(d.Put(filmed("r1", "Take", time.Now()), p, a))
	d.id(d.Copy(p, show, ""))
	d.want(d.tree(), "Show(One One copy)")
	d.want(d.where("r1"), "One copy/A One/A")
	d.id(d.Copy(show, "", ""))
	d.want(d.tree(), "Show(One One copy) Show copy(One One copy)")
	d.id(d.CopyPart(a, p, ""))
	d.want(d.where("r1"), "One copy/A One copy/A One/A One/A") // the part beside it is for filming the same again
	if _, err := d.Copy(show, show, ""); !errors.Is(err, ErrInside) {
		t.Error(err)
	}
	d.want(free("A", []string{"A", "A copy"}), "A copy 2")
	if n := []rune(free(strings.Repeat("é", maxName), []string{strings.Repeat("é", maxName)})); len(n) > maxName {
		t.Error("too long:", len(n))
	}
}

func TestDeletingAFolder(t *testing.T) {
	d := newDesk(t)
	show := d.id(d.AddFolder("Show", "", ""))
	in := d.id(d.AddFolder("In", show, ""))
	one, two := d.id(d.AddIn("One", in)), d.id(d.AddIn("Two", show))
	d.ok(d.Archive(two, true))
	done, err := d.MarkFolder(show, Deleted, nil)
	d.ok(err)
	if !slices.Equal(done, []string{one}) {
		t.Error("what was archived stays in the Archive:", done)
	}
	d.want(d.tree(), "")
	d.mark("project", one, "") // from the bin, by itself
	d.want(d.tree(), "Show(In(One))")
	done, err = d.MarkFolder(show, Deleted, nil)
	d.ok(err)
	_, err = d.MarkFolder(show, "", done)
	d.ok(err)
	d.want(d.tree(), "Show(In(One))")
}

func TestFoldersOnTwoMachines(t *testing.T) {
	laptop, pi := two(t)
	on := func(s Store) *desk { return &desk{T: t, Store: s} }
	l, p := on(laptop), on(pi)
	one := l.id(l.Add("One"))
	x, y := l.id(l.AddFolder("X", "", "")), l.id(l.AddFolder("Y", "", ""))
	meet(t, laptop, pi)
	p.ok(p.Arrange([]string{one}, x, ""))
	l.ok(l.RenameFolder(x, "Show"))
	meet(t, laptop, pi)
	l.want(l.tree(), "Y() Show(One)")
	// Each put in the other at the same time: one of them stays out
	l.ok(l.Arrange([]string{x}, y, ""))
	p.ok(p.Arrange([]string{y}, x, ""))
	meet(t, laptop, pi)
	if a, b := l.tree(), p.tree(); a != b || !strings.Contains(a, "One") || !strings.Contains(a, "Y(") {
		t.Error(a, "/", b)
	}
	meet(t, laptop, pi)
}

// before is a Studio that knows nothing of folders: it keeps the times of things it was never told of.
func TestAMachineFromBeforeFolders(t *testing.T) {
	laptop, pi := two(t)
	l := &desk{T: t, Store: laptop}
	show := l.id(l.AddFolder("Show", "", ""))
	one := l.id(l.AddIn("One", show))
	a := l.id(l.AddPart(one, "A", ""))
	l.ok(l.CopyRecording("r1", one, a, &Place{Name: "Take"}))
	l.ok(l.CopyRecording("r1", one, "", nil))
	was := l.where("r1")
	s, _ := laptop.Share()
	s.Folders, s.In, s.Arranged, s.Also = nil, nil, nil, nil
	for key := range s.Changed {
		if ofFolders(key) {
			s.Changed[key] += 1e6
		}
	}
	s.Knows = []string{knowsLooks}
	l.ok(pi.Meet(s))
	l.ok(pi.Rename(one, "One, renamed"))
	back, _ := pi.Share()
	back.Folders, back.In, back.Arranged, back.Also, back.Knows = nil, nil, nil, nil, []string{knowsLooks}
	l.ok(laptop.Meet(back))
	l.want(l.tree(), "Show(One, renamed)")
	l.want(l.where("r1"), strings.ReplaceAll(was, "One", "One, renamed"))
}

// Projects from before there was an order are shown newest first. The first new thing after that leaves them where they were.
func TestNewThingsGoAtTheEnd(t *testing.T) {
	d := newDesk(t)
	os.WriteFile(filepath.Join(d.Dir, fileName), []byte(`{"version":1,"projects":[{"id":"a","name":"Older","created":5,"parts":[]},{"id":"b","name":"Newer","created":6,"parts":[]}]}`), 0o600)
	d.want(d.tree(), "Newer Older")
	d.id(d.Add("New"))
	d.id(d.AddFolder("Folder", "", ""))
	d.want(d.tree(), "Newer Older New Folder()")
	d.id(d.Add("Last"))
	d.want(d.tree(), "Newer Older New Folder() Last")
}

func TestAFileWithNoFolders(t *testing.T) {
	d := newDesk(t)
	os.WriteFile(filepath.Join(d.Dir, fileName), []byte(`{"version":1,"projects":[{"id":"p","name":"Old","created":5,"parts":[]}]}`), 0o600)
	d.want(d.tree(), "Old")
	d.id(d.AddFolder("New", "", ""))
	var f map[string]json.RawMessage
	data, _ := os.ReadFile(filepath.Join(d.Dir, fileName))
	d.ok(json.Unmarshal(data, &f))
	d.want(d.tree(), "Old New()")
}
