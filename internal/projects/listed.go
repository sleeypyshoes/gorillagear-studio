package projects

import (
	"errors"
	"slices"
	"strings"
)

// Scripts and looks are kept by the apps that make them. Studio only remembers which folder each was put in, and in what order,
// under a name of its own: "script:saved/Intro.md". Which project a script is in, PiPrompter says. For a look, it is here.

var listedOn = map[string]string{"script": "scripts", "look": "looks"} // what can be listed, and the page it is on

var ErrListed = errors.New("that can't be put in a folder")

func listedName(kind, id string) string { return kind + ":" + id }

// Listed is where the things of one kind are.
type Listed struct {
	In    map[string]string   // the folder or project each is in, by its id. Not there for none
	Order map[string][]string // the order they were put in by hand, by the folder or project
}

// Listed gives the places of the scripts or the looks. One whose folder or project is out of the lists is in none until that is back.
func (s Store) Listed(kind string) (Listed, error) {
	v := Listed{In: map[string]string{}, Order: map[string][]string{}}
	b, err := s.read()
	if err != nil {
		return v, err
	}
	for name, at := range b.in {
		id, ok := strings.CutPrefix(name, listedName(kind, ""))
		if !ok {
			continue
		}
		if f := b.folder(at); f != nil && !b.listed(*f) {
			continue
		} else if p := b.kept(at); f == nil && (p == nil || p.Archived || p.Deleted > 0) {
			continue
		}
		v.In[id] = at
	}
	for name, ids := range b.arranged {
		if at, ok := strings.CutPrefix(name, listedName(kind, "")); ok {
			v.Order[at] = ids
		}
	}
	return v, nil
}

// List puts scripts or looks in a folder or a project, or in none, before one that is there or at the end. Now is what is there
// already, in the order it is shown in. With elsewhere, the app that has them remembers the project, and only the order is kept here.
func (s Store) List(kind string, ids []string, to, before string, now []string, elsewhere bool) error {
	page, ok := listedOn[kind]
	if !ok {
		return ErrListed
	}
	return s.change(func(b *book) error {
		f, p := b.folder(to), b.kept(to)
		if to != "" && f == nil && (p == nil || p.Deleted > 0) {
			return ErrGone
		}
		for _, id := range ids {
			if to == "" || f == nil && elsewhere {
				delete(b.in, listedName(kind, id))
			} else {
				b.in[listedName(kind, id)] = to
			}
		}
		if f != nil {
			for _, up := range append([]string{to}, b.path(to)...) {
				at := b.folder(up)
				at.Archived, at.Deleted = false, 0
				if at.For != page {
					at.For = "" // something of another page is in it now
				}
			}
		}
		rest := slices.DeleteFunc(slices.Clone(now), func(id string) bool { return slices.Contains(ids, id) })
		i := slices.Index(rest, before)
		if i < 0 {
			i = len(rest)
		}
		b.arranged[listedName(kind, to)] = slices.Insert(rest, i, ids...)
		return nil
	})
}

// Relist follows a script or a look that is known by another id now.
func (s Store) Relist(kind, was, now string) error {
	return s.change(func(b *book) error {
		if at, ok := b.in[listedName(kind, was)]; ok {
			delete(b.in, listedName(kind, was))
			b.in[listedName(kind, now)] = at
		}
		for name, ids := range b.arranged {
			if i := slices.Index(ids, was); i >= 0 && strings.HasPrefix(name, listedName(kind, "")) {
				ids = slices.Clone(ids)
				ids[i] = now
				b.arranged[name] = ids
			}
		}
		return nil
	})
}
