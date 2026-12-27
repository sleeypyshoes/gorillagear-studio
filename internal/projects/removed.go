package projects

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What is removed from a running order is kept here first, so that it can be put back. The recordings themselves are never touched.
const (
	removedFile = "removed-projects.json"
	maxRemoved  = 50
)

// Removed is a project as it was, or one part of it, with the recordings that were in it.
type Removed struct {
	ID      string           `json:"id"`
	At      int64            `json:"at"`
	Project Project          `json:"project"`
	Part    string           `json:"part,omitempty"` // only this part of it was removed
	Windows []Window         `json:"windows"`
	Placed  map[string]Place `json:"recordings"`
}

func (b *book) removed(p Project, part string, now time.Time) Removed {
	r := Removed{ID: newID(), At: now.UnixMilli(), Project: p, Part: part, Placed: map[string]Place{}}
	r.Project.Parts = slices.Clone(p.Parts)
	for _, w := range b.windows {
		if w.Project == p.ID && (part == "" || w.Part == part) {
			r.Windows = append(r.Windows, w)
		}
	}
	for id, at := range b.placed {
		if at.Part != "" && at.Project == p.ID && (part == "" || at.Part == part) {
			r.Placed[id] = at
		}
	}
	return r
}

func (s Store) changeRemoved(do func(list []Removed) []Removed) error {
	return suite.ChangeShared(filepath.Join(s.Dir, removedFile), func(f map[string]json.RawMessage) error {
		var list []Removed
		if raw, ok := f["removed"]; ok {
			if err := json.Unmarshal(raw, &list); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(do(list))
		f["removed"] = raw
		return err
	})
}

func (s Store) keep(r Removed) error {
	return s.changeRemoved(func(list []Removed) []Removed {
		list = append(list, r)
		return list[max(0, len(list)-maxRemoved):]
	})
}

// Removed is what can be put back, the last one first.
func (s Store) Removed() ([]Removed, error) {
	var out []Removed
	err := s.changeRemoved(func(list []Removed) []Removed { out = slices.Clone(list); return list })
	slices.Reverse(out)
	return out, err
}

// PutBack undoes a removal: the project, or the part, is where it was, with its recordings, but for any that has been given
// another place since.
func (s Store) PutBack(id string) (Removed, error) {
	list, err := s.Removed()
	if err != nil {
		return Removed{}, err
	}
	i := slices.IndexFunc(list, func(r Removed) bool { return r.ID == id })
	if i < 0 {
		return Removed{}, ErrGone
	}
	r := list[i]
	err = s.change(func(b *book) error {
		p, err := b.project(r.Project.ID)
		switch {
		case r.Part == "" && err == nil:
			return nil // it is there already
		case r.Part == "":
			if len(b.projects) >= maxProjects {
				return ErrFull
			}
			b.projects = append(b.projects, r.Project)
			slices.SortStableFunc(b.projects, func(x, y Project) int { return int(min(1, max(-1, x.Created-y.Created))) })
		case err != nil:
			return err
		default:
			at := slices.IndexFunc(r.Project.Parts, func(x Part) bool { return x.ID == r.Part })
			if at < 0 || slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == r.Part }) {
				return nil
			}
			p.Parts = slices.Insert(p.Parts, min(at, len(p.Parts)), r.Project.Parts[at])
		}
		for _, w := range r.Windows {
			if w.To == 0 { // it isn't being filmed again just because it is back
				w.To = max(w.From+1, min(r.At, w.ends()))
			}
			b.windows = append(b.windows, w)
		}
		for rec, place := range r.Placed {
			if _, moved := b.placed[rec]; !moved {
				b.placed[rec] = place
			}
		}
		return nil
	})
	if err != nil {
		return Removed{}, err
	}
	return r, s.changeRemoved(func(list []Removed) []Removed {
		return slices.DeleteFunc(list, func(x Removed) bool { return x.ID == id })
	})
}
