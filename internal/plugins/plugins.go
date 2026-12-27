// Package plugins keeps the plug-ins on this machine and the on and off
// switches for them and for each app's built-in features.
package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Plugin is a plug-in's suite-app.json.
type Plugin struct {
	Suite   int            `json:"suite"`
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	What    string         `json:"what,omitempty"`
	Kind    string         `json:"kind"`
	Type    string         `json:"type"` // pack, page or kit here; steps and services are installed by hand
	By      string         `json:"by,omitempty"`
	Version string         `json:"version"`
	For     []string       `json:"for"`
	Uses    map[string]int `json:"uses,omitempty"`
	Pack    map[string]any `json:"pack,omitempty"`
	Kit     *Kit           `json:"kit,omitempty"`
}

// Added is a plug-in on this machine.
type Added struct {
	Plugin
	On bool `json:"on"`
	// It was on, but now wants something the person hasn't agreed to.
	AsksMore bool `json:"asks_more"`
	// Why it can't be switched on, if it can't.
	Refused string `json:"refused,omitempty"`
	// What to tell the AI, if it's one of the person's own that won't work.
	Fix   string   `json:"fix,omitempty"`
	Mine  bool     `json:"mine"`
	Wants []string `json:"wants"`
}

// switches is what the hub reads from switches.json. A plug-in with no entry is
// off, and a feature with no entry is at its default.
type switches struct {
	Version  int                        `json:"version"`
	Plugins  map[string]bool            `json:"plugins"`
	Allowed  map[string][]string        `json:"allowed"`
	Features map[string]map[string]bool `json:"features"`
}

// Store is the shared Studio folder.
type Store struct{ Dir string }

var idRule = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}\.[a-z0-9][a-z0-9-]{0,48}$`)

func (s Store) folder(id string) string { return filepath.Join(s.Dir, "plugins", id) }
func (s Store) switchFile() string      { return filepath.Join(s.Dir, "switches.json") }

func load(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return suite.ReadJSON(f, v)
}

func (s Store) switches() switches {
	var w switches
	if load(s.switchFile(), &w) != nil || w.Version > 1 {
		return switches{} // unknown, so nothing is on
	}
	return w
}

// set changes one entry in one part of switches.json, and keeps the rest. A
// nil value removes the entry.
func (s Store) set(entries ...entry) error {
	return suite.ChangeShared(s.switchFile(), func(f map[string]json.RawMessage) (err error) {
		for _, e := range entries {
			part := map[string]json.RawMessage{}
			if raw, ok := f[e.part]; ok && json.Unmarshal(raw, &part) != nil {
				return errors.New("switches.json can't be read, so it wasn't changed")
			}
			if part == nil {
				part = map[string]json.RawMessage{}
			}
			value := e.value
			if e.under != "" {
				inner := map[string]json.RawMessage{}
				if raw, ok := part[e.id]; ok && json.Unmarshal(raw, &inner) != nil {
					return errors.New("switches.json can't be read, so it wasn't changed")
				}
				if inner[e.under], err = json.Marshal(value); err != nil {
					return err
				}
				value = inner
			}
			if value == nil {
				delete(part, e.id)
			} else if part[e.id], err = json.Marshal(value); err != nil {
				return err
			}
			if f[e.part], err = json.Marshal(part); err != nil {
				return err
			}
		}
		return nil
	})
}

type entry struct {
	part, id, under string
	value           any
}

// uses is what the person agrees to. For kit it is worked out from what the plug-in says it controls and how it is reached, so
// that a change to either asks again. Multicam works out the same words, and connects nothing that isn't agreed to.
func (p Plugin) uses() []string {
	list := append([]string{}, slices.Sorted(maps.Keys(p.Uses))...)
	if p.Kit != nil {
		list = append(list, p.Kit.uses()...)
	}
	return list
}

// Folder is where plug-ins are kept.
func (s Store) Folder() string { return filepath.Join(s.Dir, "plugins") }

// open reads a plug-in's folder. An agent can save one there by itself, so it
// gets the same checks as a pasted answer.
func (s Store) open(id string) (d Draft, err error) {
	switch err := load(filepath.Join(s.folder(id), "suite-app.json"), &d.Plugin); {
	case errors.Is(err, fs.ErrNotExist):
		return d, errors.New("its suite-app.json is missing")
	case err != nil:
		return d, errors.New("its suite-app.json isn't valid JSON")
	case d.ID != id:
		return d, fmt.Errorf("the id in its suite-app.json must be the same as its folder's name, %s", id)
	}
	if err := d.Check(); err != nil || d.Type == "pack" {
		return d, err
	}
	if d.Type == "kit" {
		code, err := readText(filepath.Join(s.folder(id), codeFile))
		if err != nil {
			return d, err
		}
		d.Code = code
		return d, kit.Check(code)
	}
	if d.HTML, err = readText(filepath.Join(s.folder(id), "index.html")); err != nil {
		return d, err
	}
	return d, checkPage(d.HTML)
}

func readText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", errors.New("its " + filepath.Base(path) + " is missing")
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAnswer+1))
	if err != nil || len(data) > maxAnswer {
		return "", errors.New("its " + filepath.Base(path) + " is larger than 1 MB")
	}
	return string(data), nil
}

// Draft gives one that is already here, to try it.
func (s Store) Draft(id string) (Draft, error) {
	if !s.has(id) {
		return Draft{}, fs.ErrNotExist
	}
	return s.open(id)
}

// List gives every plug-in on this machine, by name.
func (s Store) List() []Added {
	w := s.switches()
	found := []Added{}
	folders, _ := os.ReadDir(s.Folder())
	for _, folder := range folders {
		id := folder.Name()
		if !folder.IsDir() || !idRule.MatchString(id) {
			continue
		}
		mine := strings.HasPrefix(id, "mine.")
		d, err := s.open(id)
		if err != nil {
			// The person's own is shown with what is wrong, so it can be put right.
			if mine {
				broken := Plugin{ID: id, Name: strings.TrimPrefix(id, "mine."), For: []string{}}
				found = append(found, Added{Plugin: broken, Mine: true, Wants: []string{}, Refused: "It won't work yet: " + err.Error(), Fix: Fix(err)})
			}
			continue
		}
		a := Added{Plugin: d.Plugin}
		a.Mine, a.Wants = mine, a.WantList()
		agreed := !slices.ContainsFunc(a.uses(), func(use string) bool { return !slices.Contains(w.Allowed[a.ID], use) })
		// The words being spoken are the most private thing a page is told.
		// There is no trusted list yet, so only the person's own may have them.
		if _, hears := a.Uses["captions"]; hears && !a.Mine {
			a.Refused = "It wants the words you say. Only trusted plug-ins and ones you made can have those"
			agreed = false
		}
		a.On, a.AsksMore = w.Plugins[a.ID] && agreed, w.Plugins[a.ID] && !agreed
		found = append(found, a)
	}
	slices.SortFunc(found, func(a, b Added) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return found
}

// Feature says whether a built-in feature is on.
func (s Store) Feature(app, id string, usual bool) bool {
	if on, set := s.switches().Features[app][id]; set {
		return on
	}
	return usual
}

// Switch turns a plug-in on or off. Turning it on agrees to what it asks for.
func (s Store) Switch(id string, on bool) error {
	list := s.List()
	i := slices.IndexFunc(list, func(a Added) bool { return a.ID == id })
	if i < 0 {
		return fs.ErrNotExist
	}
	if !on {
		return s.set(entry{part: "plugins", id: id, value: false})
	}
	if list[i].Refused != "" {
		return errors.New(list[i].Refused)
	}
	return s.set(entry{part: "allowed", id: id, value: list[i].uses()}, entry{part: "plugins", id: id, value: true})
}

// Settle switches off any plug-in that now asks for more than was agreed to,
// so the apps see it as off too.
func (s Store) Settle() error {
	for _, a := range s.List() {
		if a.AsksMore {
			if err := s.set(entry{part: "plugins", id: a.ID, value: false}); err != nil {
				return err
			}
		}
	}
	return nil
}

// SwitchFeature turns a built-in feature on or off. Its settings are kept.
func (s Store) SwitchFeature(app, id string, on bool) error {
	return s.set(entry{part: "features", id: app, under: id, value: on})
}

func (s Store) has(id string) bool {
	return idRule.MatchString(id) && slices.ContainsFunc(s.List(), func(a Added) bool { return a.ID == id })
}

// Save adds a plug-in the person made, switched on. The switch is written last,
// so a power cut can't leave half of one switched on.
func (s Store) Save(d Draft) error {
	if err := s.write(d); err != nil {
		return err
	}
	return s.Switch(d.ID, true)
}

// Keep adds a plug-in from the person's other machine, switched off: what it may do is agreed to on each machine. One that is
// here already is left as it is.
func (s Store) Keep(d Draft) error {
	if _, err := os.Stat(s.folder(d.ID)); err == nil || !idRule.MatchString(d.ID) {
		return nil
	}
	if err := s.set(entry{part: "plugins", id: d.ID, value: false}); err != nil {
		return err
	}
	return s.write(d)
}

func (s Store) write(d Draft) error {
	if err := d.Check(); err != nil {
		return err
	}
	dir := s.folder(d.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, text := range map[string]string{"index.html": d.HTML, codeFile: d.Code} {
		if text != "" {
			if err := suite.WriteFile(filepath.Join(dir, name), []byte(text)); err != nil {
				return err
			}
		}
	}
	return suite.WriteJSON(filepath.Join(dir, "suite-app.json"), d.Plugin)
}

// Remove deletes a plug-in's own folder and its switch.
func (s Store) Remove(id string) error {
	if !s.has(id) {
		return fs.ErrNotExist
	}
	if err := s.set(entry{part: "plugins", id: id}, entry{part: "allowed", id: id}); err != nil {
		return err
	}
	return os.RemoveAll(s.folder(id))
}
