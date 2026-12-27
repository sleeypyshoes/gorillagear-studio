package projects

import (
	"encoding/json"
	"path/filepath"
	"slices"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Until 0.23.0, what was removed from a running order was kept here so that it could be put back. It is in the recycle bin now
// (bin.go), and this is only read, to put back what was removed before.
const removedFile = "removed-projects.json"

// Removed is a project as it was, or one part of it, with the recordings that were in it.
type Removed struct {
	ID      string           `json:"id"`
	At      int64            `json:"at"`
	Project Project          `json:"project"`
	Part    string           `json:"part,omitempty"` // only this part of it was removed
	Windows []Window         `json:"windows"`
	Placed  map[string]Place `json:"recordings"`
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
			if b.full() {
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
