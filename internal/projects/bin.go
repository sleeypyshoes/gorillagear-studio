package projects

import (
	"cmp"
	"slices"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// The Archive and the recycle bin. A project, a part or a recording that goes in either stays in the running orders, exactly
// as it was, with only a mark on it, so it comes back as it was. What is in a project or a part has no mark of its own: it is
// out of the lists because that is, and comes back with it. The marks are shared with a linked machine like any other change.
// Nothing here touches a file.

// The two ways to be out of the lists. "" is in them.
const (
	Archived = "archived"
	Deleted  = "deleted"
)

// Away is something in the Archive or the recycle bin.
type Away struct {
	Kind       string   `json:"kind"` // "project", "part" or "recording"
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	State      string   `json:"state"`
	At         int64    `json:"at"`                // when it was put there
	In         string   `json:"in,omitempty"`      // the name of the project it is from
	Project    string   `json:"project,omitempty"` // and its id
	Script     *Script  `json:"-"`                 // a part's
	Recordings []string `json:"recordings"`        // what is out with it, or itself
	Parts      int      `json:"parts,omitempty"`
}

func state(archived bool, deleted int64) string {
	switch {
	case deleted > 0:
		return Deleted
	case archived:
		return Archived
	}
	return ""
}

func (p Place) out() bool { return p.Archived || p.Deleted > 0 }

// away is everything that is out of the lists by itself, the last one first.
func (b *book) away() []Away {
	in := map[string][]string{} // a part's recordings that have no mark of their own
	for id, p := range b.placed {
		if p.Part != "" && !p.out() {
			in[p.Part] = append(in[p.Part], id)
		}
	}
	out, names := []Away{}, map[string]string{}
	for _, p := range b.projects {
		if p.Deleted == 0 {
			names[p.ID] = p.Name
		}
		its := []string{}
		for _, x := range p.Parts {
			if x.out() {
				if p.Deleted == 0 {
					recs := append([]string{}, in[x.ID]...)
					slices.Sort(recs)
					out = append(out, Away{Kind: "part", ID: x.ID, Name: x.Name, State: state(x.Archived, x.Deleted), At: cmp.Or(x.Deleted, b.changed["part/"+x.ID]),
						In: p.Name, Project: p.ID, Script: x.Script, Recordings: recs})
				}
				continue
			}
			its = append(its, in[x.ID]...)
		}
		if s := state(p.Archived, p.Deleted); s != "" {
			slices.Sort(its)
			out = append(out, Away{Kind: "project", ID: p.ID, Name: p.Name, State: s, At: cmp.Or(p.Deleted, b.changed["project/"+p.ID]), Recordings: its, Parts: len(p.shown())})
		}
	}
	for id, p := range b.placed {
		if p.out() {
			out = append(out, Away{Kind: "recording", ID: id, Name: p.Name, State: state(p.Archived, p.Deleted), At: cmp.Or(p.Deleted, b.changed["recording/"+id]),
				In: names[p.Project], Project: p.Project, Recordings: []string{id}})
		}
	}
	slices.SortFunc(out, func(x, y Away) int { return cmp.Or(cmp.Compare(y.At, x.At), cmp.Compare(x.ID, y.ID)) })
	return out
}

// Away is everything in the Archive and the recycle bin, the last one first.
func (s Store) Away() ([]Away, error) {
	b, err := s.read()
	return b.away(), err
}

// Would is what goes with something if it is archived or deleted.
func (s Store) Would(kind, id string) (Away, error) {
	b, err := s.read()
	if err != nil {
		return Away{}, err
	}
	if err := b.mark(kind, id, Deleted, 1, nil); err != nil {
		return Away{}, err
	}
	for _, a := range b.away() {
		if a.Kind == kind && a.ID == id {
			return a, nil
		}
	}
	return Away{}, ErrGone
}

// Hidden is every recording that is out of the lists, for whichever reason. Those of an archived project are in it still, as it
// can be looked through where it is.
func (s Store) Hidden() (map[string]string, error) {
	b, err := s.read()
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, a := range b.away() {
		for _, id := range a.Recordings {
			if a.Kind != "project" || a.State == Deleted {
				out[id] = a.State
			}
		}
	}
	// One that was put away by itself before its project or its part was deleted is as they are
	for id, p := range b.placed {
		of := b.kept(p.Project)
		if p.Part == "" || of == nil {
			continue
		}
		if of.Deleted > 0 || slices.ContainsFunc(of.Parts, func(x Part) bool { return x.ID == p.Part && x.Deleted > 0 }) {
			out[id] = Deleted
		}
	}
	return out, nil
}

// Mark puts something in the Archive or the recycle bin, or takes it out of either with "". A recording that has no place yet is
// known by its shoot.
func (s Store) Mark(kind, id, to string, shoot *shoots.Shoot) error {
	return s.change(func(b *book) error {
		if err := b.mark(kind, id, to, s.now().UnixMilli(), shoot); err != nil {
			return err
		}
		// Nothing that is out of the lists is being filmed
		for i, w := range b.windows {
			p := b.kept(w.Project)
			if w.To == 0 && p != nil && (p.Archived || p.Deleted > 0 || slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == w.Part && x.out() })) {
				b.windows[i].To = max(w.From+1, min(s.now().UnixMilli(), w.ends()))
			}
		}
		return nil
	})
}

func (b *book) mark(kind, id, to string, at int64, shoot *shoots.Shoot) error {
	archived, deleted := to == Archived, int64(0)
	if to == Deleted {
		deleted = at
	}
	switch kind {
	case "project":
		p := b.kept(id)
		if p == nil {
			return ErrGone
		}
		if p.Deleted > 0 && to != Deleted && b.full() {
			return ErrFull
		}
		if p.Deleted > 0 && to == Deleted {
			return nil // it has been there since before
		}
		p.Archived, p.Deleted = archived, deleted
		return nil
	case "part":
		for i := range b.projects {
			p := &b.projects[i]
			for j := range p.Parts {
				x := &p.Parts[j]
				if x.ID != id || p.Deleted > 0 {
					continue
				}
				if x.out() && to == "" && len(p.shown()) >= maxParts {
					return ErrFull
				}
				if x.Deleted == 0 || to != Deleted {
					x.Archived, x.Deleted = archived, deleted
				}
				return nil
			}
		}
		return ErrGone
	case "recording":
		p, known := b.placed[id]
		if !known {
			if shoot == nil {
				return ErrGone
			}
			p = Place{}
		}
		if shoot != nil {
			p.Name, p.Started = shoot.Name, shoot.Started
		}
		if p.Deleted > 0 && to == Deleted {
			return nil
		}
		p.Archived, p.Deleted = archived, deleted
		if to == "" && p.Part != "" {
			// Its part went in the meantime: it is one to sort then
			if _, _, err := b.part(p.Project, p.Part); err != nil {
				p.Project, p.Part = "", ""
			}
		}
		b.placed[id] = p
		return nil
	}
	return ErrGone
}
