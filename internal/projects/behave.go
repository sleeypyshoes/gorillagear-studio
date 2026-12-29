package projects

import (
	"maps"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
)

// How an AI is to behave while it works on a project, where that differs from the usual.

const behaveKey = "behave/"

// Behaves is the projects that have their own rules, by id. Those in the recycle bin or the Archive aren't in it.
func (s Store) Behaves() (rules map[string]behave.Rules, names map[string]string, err error) {
	b, err := s.read()
	if err != nil {
		return nil, nil, err
	}
	rules, names = map[string]behave.Rules{}, map[string]string{}
	for _, p := range b.projects {
		if r, ok := b.behaves[p.ID]; ok && p.Deleted == 0 && !p.Archived {
			rules[p.ID], names[p.ID] = r, p.Name
		}
	}
	return rules, names, nil
}

// Behave is one project's own rules, and its name.
func (s Store) Behave(id string) (behave.Rules, string, error) {
	b, err := s.read()
	if err != nil {
		return behave.Rules{}, "", err
	}
	p, err := b.project(id)
	if err != nil {
		return behave.Rules{}, "", err
	}
	return b.behaves[id], p.Name, nil
}

// SetBehave changes them. With nothing left in them, the usual ones count again.
func (s Store) SetBehave(id string, do func(*behave.Rules)) (now behave.Rules, err error) {
	err = s.change(func(b *book) error {
		if _, err := b.project(id); err != nil {
			return err
		}
		r := b.behaves[id]
		do(&r)
		if now, err = r.Clean(); err != nil {
			return err
		}
		if now == (behave.Rules{}) {
			delete(b.behaves, id)
		} else {
			b.behaves[id] = now
		}
		return nil
	})
	return now, err
}

// FilmingNow is the project whose part is being filmed, or "".
func (s Store) FilmingNow() string {
	b, err := s.read()
	if err != nil {
		return ""
	}
	for _, w := range b.windows {
		if w.To == 0 && s.now().UnixMilli() < w.ends() {
			return w.Project
		}
	}
	return ""
}

// onlyTheirs leaves out the rules of projects that are gone for good.
func (b *book) onlyTheirs() {
	maps.DeleteFunc(b.behaves, func(id string, _ behave.Rules) bool { return b.kept(id) == nil })
}

func ofBehaves(key string) bool { return strings.HasPrefix(key, behaveKey) }
