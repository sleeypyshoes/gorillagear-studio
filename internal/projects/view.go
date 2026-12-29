package projects

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

const maxLoose = 100

// View is everything the page shows.
type View struct {
	Projects []Shown       `json:"projects"`
	Folders  []ShownFolder `json:"folders"`
	Filming  *Window       `json:"filming"` // the part being filmed now, or null
	Loose    []Loose       `json:"loose"`   // recordings with no part
	Archive  []Away        `json:"archive"` // parts and recordings put away by themselves. Projects say so themselves
	Today    string        `json:"today"`
}

// ShownFolder is a folder, the one it is in, and where in there the person put it.
type ShownFolder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created int64  `json:"created"`
	In      string `json:"in,omitempty"`
	At      int    `json:"at"`
	For     string `json:"for,omitempty"` // the one page it shows on, if it isn't for all
}

type Shown struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Parts    []ShownPart `json:"parts"`
	Edit     *Made       `json:"edit"`               // the last one started, or null
	Archived bool        `json:"archived,omitempty"` // put away: shown only in the Archive
	Created  int64       `json:"created"`
	In       string      `json:"in,omitempty"`    // the folder it is in
	At       int         `json:"at"`              // and its place there, as the person put it
	Loose    []Recording `json:"loose,omitempty"` // what is in it and in no part yet
}

type ShownPart struct {
	Part
	Recordings []Recording `json:"recordings"`
}

type Recording struct {
	ID      string     `json:"id"`
	Key     string     `json:"key,omitempty"` // for opening it
	Name    string     `json:"name"`
	Started int64      `json:"started"`
	Day     string     `json:"day"`
	Takes   int        `json:"takes"`
	Cameras int        `json:"cameras"`
	Clips   int        `json:"clips,omitempty"`
	Status  string     `json:"status,omitempty"` // as a shoot's, or nothing if it isn't here
	HasEdit bool       `json:"has_edit"`
	Here    bool       `json:"here"`             // its folder can be read right now
	New     bool       `json:"new"`              // it came after the edit was started
	Got     shoots.Got `json:"got"`              // its clips, its sync and its copies
	Places  int        `json:"places,omitempty"` // how many parts it is in, if more than one
}

type Loose struct {
	Recording
	Older bool   `json:"older"` // from before any of the projects, so it isn't asked about
	Guess *Guess `json:"guess"`
}

// Guess is where a recording probably belongs, and why.
type Guess struct {
	Project string `json:"project"`
	Part    string `json:"part"`
	Why     string `json:"why"` // "name", "script", "day" or "words"
}

// Look puts new recordings where they were being filmed, and returns the lot.
func (s Store) Look(found []shoots.Shoot) (View, error) {
	list := make([]shoots.Shoot, 0, len(found))
	seen := map[string]bool{}
	for _, x := range found { // the same shoot can be in two folders
		if !seen[ID(x)] {
			seen[ID(x)] = true
			list = append(list, x)
		}
	}
	b, err := s.read()
	if err != nil {
		return View{}, err
	}
	if b.settle(list) {
		// Something new came in. Do it again on the file itself, so it stays put.
		if err := s.change(func(kept *book) error { kept.settle(list); b = *kept; return nil }); err != nil {
			return View{}, err
		}
	}
	return b.view(list, s.now()), nil
}

func recording(s shoots.Shoot) Recording {
	cameras := 0
	for _, d := range s.Devices {
		if d.Kind == "camera" {
			cameras++
		}
	}
	return Recording{ID: ID(s), Key: s.Key, Name: s.Name, Started: s.Started, Day: Day(s.Started), Takes: len(s.Takes), Cameras: cameras,
		Status: s.Status, HasEdit: s.HasEdit, Clips: s.Clips, Here: true, Got: s.Got()}
}

func (b *book) view(list []shoots.Shoot, now time.Time) View {
	v := View{Projects: []Shown{}, Folders: []ShownFolder{}, Loose: []Loose{}, Archive: []Away{}, Today: Day(now.UnixMilli())}
	in, here, there := map[string][]Recording{}, map[string]bool{}, map[string]bool{}
	for _, p := range b.projects {
		there[p.ID] = true
		for _, part := range p.Parts {
			there[part.ID] = true
		}
	}
	put := func(id string, r Recording) {
		spots := b.spots(id)
		if b.placed[id].out() {
			return
		}
		for _, a := range spots {
			if b.there(a) {
				r.Places++
			}
		}
		if r.Places == 1 {
			r.Places = 0
		}
		for _, a := range spots {
			in[cmp.Or(a.Part, a.Project)] = append(in[cmp.Or(a.Part, a.Project)], r)
		}
	}
	places := map[string]int{}
	for _, f := range append([]Folder{{}}, b.folders...) {
		for i, id := range b.order(f.ID) {
			places[id] = i
		}
	}
	for _, f := range b.folders {
		if b.listed(f) {
			v.Folders = append(v.Folders, ShownFolder{f.ID, f.Name, f.Created, b.parent(f.ID), places[f.ID], f.For})
		}
	}
	for _, s := range list {
		here[ID(s)] = true
		put(ID(s), recording(s))
	}
	for id, p := range b.placed {
		if !here[id] {
			put(id, Recording{ID: id, Name: p.Name, Started: p.Started, Day: Day(p.Started)})
		}
	}
	for _, a := range b.away() {
		if a.State == Archived && a.Kind != "project" {
			v.Archive = append(v.Archive, a)
		}
	}
	for _, p := range b.projects {
		if p.Deleted > 0 {
			continue
		}
		shown := Shown{ID: p.ID, Name: p.Name, Parts: []ShownPart{}, Edit: p.Edit, Archived: p.Archived,
			Created: p.Created, In: b.parent(p.ID), At: places[p.ID]}
		its := func(home string) []Recording {
			recs := append([]Recording{}, in[home]...)
			slices.SortFunc(recs, func(x, y Recording) int {
				return cmp.Or(cmp.Compare(x.Started, y.Started), cmp.Compare(x.ID, y.ID))
			})
			for i := range recs {
				recs[i].New = p.Edit != nil && !slices.Contains(p.Edit.Recordings, recs[i].ID)
			}
			return recs
		}
		shown.Loose = its(p.ID)
		for _, part := range p.shown() {
			shown.Parts = append(shown.Parts, ShownPart{part, its(part.ID)})
		}
		v.Projects = append(v.Projects, shown)
	}
	slices.Reverse(v.Projects) // newest first
	for _, w := range b.windows {
		if w.To == 0 && now.UnixMilli() < w.ends() {
			v.Filming = &w
		}
	}
	first := ""
	for _, p := range b.projects {
		if d := Day(p.Created); first == "" || d < first {
			first = d
		}
	}
	for _, s := range list {
		p := b.placed[ID(s)]
		if p.out() || slices.ContainsFunc(b.spots(ID(s)), func(a Also) bool { return there[cmp.Or(a.Part, a.Project)] }) || len(v.Loose) == maxLoose { // one whose part is gone has none
			continue
		}
		l := Loose{Recording: recording(s), Guess: v.guess(s)}
		l.Older = l.Guess == nil && (first == "" || l.Day < first)
		v.Loose = append(v.Loose, l)
	}
	return v
}

// ---- Guessing, with nothing but names and days

// plain is a name as a list of its words, with a space each side.
func plain(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	return " " + strings.Join(words, " ") + " "
}

type candidate struct {
	Guess
	named  bool // the recording's name holds the project's as well
	filmed bool
	day    bool
}

// guess gives a place only when the names or the days settle it.
func (v View) guess(s shoots.Shoot) *Guess {
	name, day := plain(s.Name), Day(s.Started)
	var same, within, planned []candidate
	for _, p := range v.Projects {
		if p.Archived {
			continue // put away: nothing new is for it
		}
		for _, part := range p.Parts {
			c := candidate{Guess: Guess{p.ID, part.ID, "name"}, filmed: len(part.Recordings) > 0, day: part.Day == day}
			c.named = strings.Contains(name, plain(p.Name))
			called := plain(part.Name)
			switch {
			case len(called) > 2 && (name == called || name == plain(p.Name+" "+part.Name)):
				same = append(same, c)
			case part.Script != nil && len(plain(part.Script.Title)) > 2 && name == plain(part.Script.Title):
				c.Why = "script"
				same = append(same, c)
			case len(called) > 5 && strings.Contains(name, called):
				within = append(within, c)
			}
			if c.day {
				c.Why = "day"
				planned = append(planned, c)
			}
		}
	}
	for _, list := range [][]candidate{same, within, planned} {
		if c := settled(list); c != nil {
			return c
		}
	}
	return nil
}

const (
	fits   = 0.4 // how much of what was said has to be in a part's script for it to be that part
	strays = 0.1 // under this it was read from something else
)

// Hear betters the guesses by what was said: for a recording, how much of it is in the script of each part that has one, 0 to
// 1. The part that much of it was read from is the one, whatever the name and the day say. And a guess that only the day
// spoke for goes, if something else was said than that part's script.
func (v *View) Hear(said map[string]map[string]float64) {
	loose := slices.Clone(v.Loose)
	for i, l := range loose {
		heard := said[l.ID]
		if len(heard) == 0 {
			continue
		}
		var best *Guess
		most, next := 0.0, 0.0
		for _, p := range v.Projects {
			for _, part := range p.Parts {
				switch share, has := heard[part.ID]; {
				case !has || p.Archived:
				case share > most:
					best, most, next = &Guess{p.ID, part.ID, "words"}, share, most
				case share > next:
					next = share
				}
			}
		}
		if most >= fits && most >= 2*next { // one script on two parts: the words can't say which
			loose[i].Guess = best
			continue
		}
		if g := l.Guess; g != nil && g.Why == "day" {
			if share, has := heard[g.Part]; has && share < strays {
				loose[i].Guess = nil
			}
		}
	}
	v.Loose = loose
}

func settled(list []candidate) *Guess {
	for _, better := range []func(candidate) bool{func(c candidate) bool { return c.named }, func(c candidate) bool { return c.day }} {
		if some := keep(list, better); len(some) > 0 {
			list = some
		}
	}
	if len(list) == 0 {
		return nil
	}
	for _, c := range list {
		if c.Project != list[0].Project {
			return nil // it could be either video
		}
	}
	// Several parts of one video: they're filmed in order, more often than not.
	if left := keep(list, func(c candidate) bool { return !c.filmed }); len(left) > 0 {
		list = left
	}
	return &list[0].Guess
}

func keep(list []candidate, want func(candidate) bool) []candidate {
	var kept []candidate
	for _, c := range list {
		if want(c) {
			kept = append(kept, c)
		}
	}
	return kept
}
