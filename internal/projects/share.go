package projects

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
)

// Two machines can keep the same running orders. Each has all of them, so
// either works by itself. Each thing in them (a name, a part, the order, where
// a recording belongs) has the time it last changed, and so does each thing
// taken away. When the machines meet, the later change to each thing wins.

// forgetAfter is how long it's remembered that something was taken away. A
// machine that was away for longer could bring it back.
const forgetAfter = 400 * 24 * time.Hour

var ErrShared = errors.New("the other machine's running orders weren't understood")

// Shared is what one machine tells the other. Edits aren't in it: their files
// are on the machine that made them.
type Shared struct {
	Version    int              `json:"version"`
	Projects   []Project        `json:"projects"`
	Windows    []Window         `json:"windows"`
	Recordings map[string]Place `json:"recordings"`
	Changed    map[string]int64 `json:"changed"`
	// The folders, what is in each, in which order, and the recordings that are in more than one part
	Folders  []Folder                `json:"folders,omitempty"`
	In       map[string]string       `json:"in,omitempty"`
	Arranged map[string][]string     `json:"arranged,omitempty"`
	Also     map[string]Also         `json:"also,omitempty"`
	Behaves  map[string]behave.Rules `json:"behaves,omitempty"`
	// What a part can have, for a Studio that came later: one from before 0.25.0 doesn't say, and gives a part back without its look.
	Knows []string `json:"knows,omitempty"`
}

const (
	knowsLooks   = "look"
	knowsFolders = "folders"
	knowsBehaves = "behaves"
)

// Each of these changes by itself, so that a folder renamed here and a project put in it there are both kept.
type (
	insideOf string
	arranged []string
)

// ofFolders says whether a thing is one that a Studio from before folders keeps the time of but not the thing.
func ofFolders(key string) bool {
	kind, _, _ := strings.Cut(key, "/")
	return slices.Contains([]string{"folder", "in", "arranged", "also"}, kind)
}

type sharedPart struct {
	Project string
	Part    Part
}

type sharedName struct {
	Name     string
	Created  int64
	Archived bool
	Deleted  int64
}

func (w Window) key() string { return "window/" + strconv.FormatInt(w.From, 10) + "/" + w.Part }

func (b *book) sortWindows() {
	slices.SortFunc(b.windows, func(x, y Window) int { return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.Part, y.Part)) })
}

// onlyOne leaves one part being filmed: the one chosen last, on either machine.
func (b *book) onlyOne() {
	last := -1
	for i, w := range b.windows {
		if w.To == 0 && (last < 0 || b.changed[w.key()] >= b.changed[b.windows[last].key()]) {
			last = i
		}
	}
	for i := range b.windows {
		if w := &b.windows[i]; w.To == 0 && i != last {
			w.To = max(w.From+1, min(b.windows[last].From, w.ends()))
		}
	}
}

// things is a book taken apart into what can change by itself.
func (b *book) things() map[string]any {
	t := map[string]any{}
	for _, p := range b.projects {
		order := []string{}
		for _, part := range p.Parts {
			order = append(order, part.ID)
			t["part/"+part.ID] = sharedPart{p.ID, part}
		}
		t["project/"+p.ID] = sharedName{p.Name, p.Created, p.Archived, p.Deleted}
		t["order/"+p.ID] = order
	}
	for _, w := range b.windows {
		t[w.key()] = w
	}
	for id, p := range b.placed {
		t["recording/"+id] = p
	}
	for _, f := range b.folders {
		t["folder/"+f.ID] = f
	}
	for id, folder := range b.in {
		t["in/"+id] = insideOf(folder)
	}
	for id, order := range b.arranged {
		t["arranged/"+id] = arranged(order)
	}
	for key, a := range b.also {
		t["also/"+key] = a
	}
	for id, r := range b.behaves {
		t[behaveKey+id] = r
	}
	return t
}

// stamp gives the time to everything that isn't as it was. It is always later
// than any time before it, whatever this machine's clock says: a Pi that has
// been off can be days behind.
func (b *book) stamp(was map[string]any, now time.Time) {
	at := now.UnixMilli()
	for _, t := range b.changed {
		at = max(at, t+1)
	}
	is := b.things()
	for key, v := range is {
		if old, had := was[key]; !had || !reflect.DeepEqual(old, v) {
			b.changed[key] = at
		}
	}
	for key := range was {
		if _, still := is[key]; !still {
			b.changed[key] = at
		}
	}
	b.tidy(is, now)
}

func (b *book) tidy(is map[string]any, now time.Time) {
	maps.DeleteFunc(b.changed, func(key string, at int64) bool {
		_, still := is[key]
		return !still && at < now.Add(-forgetAfter).UnixMilli()
	})
}

// Share is what the other machine should know.
func (s Store) Share() (Shared, error) {
	b, err := s.read()
	if err != nil {
		return Shared{}, err
	}
	for i := range b.projects {
		b.projects[i].Edit = nil
	}
	return Shared{Version: 1, Projects: append([]Project{}, b.projects...), Windows: append([]Window{}, b.windows...), Recordings: b.placed, Changed: b.changed,
		Folders: b.folders, In: b.in, Arranged: b.arranged, Also: b.also, Behaves: b.behaves, Knows: []string{knowsLooks, knowsFolders, knowsBehaves}}, nil
}

// Meet takes in what the other machine knows. The file is only written if that changes something.
func (s Store) Meet(theirs Shared) error {
	other, err := theirs.book(s.now())
	if err != nil {
		return err
	}
	mine, err := s.read()
	if err != nil {
		return err
	}
	if !slices.Contains(theirs.Knows, knowsLooks) {
		other.lendLooks(mine)
	}
	if !slices.Contains(theirs.Knows, knowsFolders) {
		maps.DeleteFunc(other.changed, func(key string, _ int64) bool { return ofFolders(key) })
	}
	if !slices.Contains(theirs.Knows, knowsBehaves) {
		maps.DeleteFunc(other.changed, func(key string, _ int64) bool { return ofBehaves(key) })
	}
	if both, err := mine.join(other, s.now()); err != nil || same(both, mine) {
		return err
	}
	return s.update(func(b *book) error {
		both, err := b.join(other, s.now())
		if err == nil {
			*b = both
		}
		return err
	})
}

// lendLooks puts back the looks that an older Studio left out of a part it changed. It can't have taken one off, only
// put a scene in its place.
func (b *book) lendLooks(mine book) {
	for i := range b.projects {
		p := &b.projects[i]
		old := mine.kept(p.ID)
		if old == nil {
			continue
		}
		for n := range p.Parts {
			part := &p.Parts[n]
			at := slices.IndexFunc(old.Parts, func(x Part) bool { return x.ID == part.ID })
			if at >= 0 && part.Look == nil && part.Scene == nil && b.changed["part/"+part.ID] >= mine.changed["part/"+part.ID] {
				part.Look = old.Parts[at].Look
			}
		}
	}
}

func same(a, b book) bool {
	return reflect.DeepEqual(a.things(), b.things()) && maps.Equal(a.changed, b.changed)
}

// book checks what came from the other machine as if a person had typed it in.
func (s Shared) book(now time.Time) (book, error) {
	b := book{projects: s.Projects, windows: s.Windows, placed: s.Recordings, changed: s.Changed, folders: s.Folders, in: s.In, arranged: s.Arranged, also: s.Also, behaves: s.Behaves}
	b.roomForFolders()
	if s.Version != 1 {
		return b, ErrShared
	}
	if b.placed == nil {
		b.placed = map[string]Place{}
	}
	if b.changed == nil {
		b.changed = map[string]int64{}
	}
	ids := map[string]bool{"": true}
	fresh := func(id string) bool { was := ids[id]; ids[id] = true; return !was }
	named := func(name string) bool { n, err := named(name); return err == nil && n == name }
	for _, f := range b.folders {
		if !fresh(f.ID) || !named(f.Name) {
			return b, ErrShared
		}
	}
	for key, a := range b.also {
		if key != a.key() {
			return b, ErrShared
		}
	}
	for _, p := range b.projects {
		if !fresh(p.ID) || !named(p.Name) {
			return b, ErrShared
		}
		for _, x := range p.Parts {
			if !fresh(x.ID) || !named(x.Name) || !knownKind(x.Kind) {
				return b, ErrShared
			}
			if _, err := time.Parse(dayFormat, x.Day); err != nil && x.Day != "" {
				return b, ErrShared
			}
		}
	}
	for _, r := range b.behaves {
		if clean, err := r.Clean(); err != nil || clean != r {
			return b, ErrShared
		}
	}
	for _, at := range b.changed {
		if at < 0 || at > now.AddDate(20, 0, 0).UnixMilli() { // nothing could be later than that
			return b, ErrShared
		}
	}
	return b, nil
}

// join puts two books together. It comes out the same whichever is which, apart
// from the edits, which are this machine's own.
func (b *book) join(other book, now time.Time) (book, error) {
	mine, theirs := b.things(), other.things()
	both := book{placed: map[string]Place{}, changed: maps.Clone(b.changed)}
	both.roomForFolders()
	if both.changed == nil {
		both.changed = map[string]int64{}
	}
	for key, at := range other.changed {
		both.changed[key] = max(at, both.changed[key])
	}
	keys := map[string]bool{}
	for _, m := range []map[string]any{mine, theirs} {
		for key := range m {
			keys[key] = true
		}
	}
	names, orders, parts := map[string]sharedName{}, map[string][]string{}, map[string]map[string]Part{}
	for key := range keys {
		v, ok := later(mine[key], theirs[key], b.changed[key], other.changed[key])
		if !ok {
			continue
		}
		kind, id, _ := strings.Cut(key, "/")
		switch v := v.(type) {
		case sharedName:
			names[id] = v
		case []string:
			orders[id] = v
		case sharedPart:
			if parts[v.Project] == nil {
				parts[v.Project] = map[string]Part{}
			}
			parts[v.Project][id] = v.Part
		case Window:
			both.windows = append(both.windows, v)
		case Folder:
			both.folders = append(both.folders, v)
		case insideOf:
			both.in[id] = string(v)
		case arranged:
			both.arranged[id] = v
		case Also:
			both.also[id] = v
		case behave.Rules:
			both.behaves[id] = v
		case Place:
			if kind == "recording" {
				both.placed[id] = v
			}
		}
	}
	for id, n := range names {
		p := Project{ID: id, Name: n.Name, Created: n.Created, Parts: []Part{}, Archived: n.Archived, Deleted: n.Deleted}
		if old := b.kept(id); old != nil {
			p.Edit = old.Edit
		}
		for _, part := range orders[id] {
			if x, ok := parts[id][part]; ok {
				p.Parts = append(p.Parts, x)
				delete(parts[id], part)
			}
		}
		// Parts that the later order had not heard of go at the end.
		for _, part := range slices.Sorted(maps.Keys(parts[id])) {
			p.Parts = append(p.Parts, parts[id][part])
		}
		if len(p.Parts) > maxKept || len(p.shown()) > maxParts {
			return both, ErrFull
		}
		both.projects = append(both.projects, p)
	}
	if len(both.folders) > 2*maxFolders {
		return both, ErrFull
	}
	slices.SortFunc(both.folders, func(x, y Folder) int { return cmp.Or(cmp.Compare(x.Created, y.Created), cmp.Compare(x.ID, y.ID)) })
	both.untangle()
	// Two full lists can only be put together with the bin counted apart
	if live := slices.DeleteFunc(slices.Clone(both.projects), func(p Project) bool { return p.Deleted > 0 }); len(live) > maxProjects || len(both.projects) > maxKept {
		return both, ErrFull
	}
	slices.SortFunc(both.projects, func(x, y Project) int { return cmp.Or(cmp.Compare(x.Created, y.Created), cmp.Compare(x.ID, y.ID)) })
	both.sortWindows()
	both.forget(func(project, part string) bool {
		p := both.kept(project)
		return p == nil || !slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == part })
	})
	both.onlyTheirs()
	both.onlyOne()
	both.tidy(both.things(), now)
	return both, nil
}

// later picks one of two, either of which may be missing. It says false if the
// thing was taken away.
func later(mine, theirs any, a, b int64) (any, bool) {
	if a == b { // as on both, or neither has a time, so nobody took it away
		if mine == nil {
			return theirs, true
		}
		// An older Studio gives it back without what it doesn't know, such as the mark of the recycle bin, or a part's look
		if theirs != nil && (away(theirs) && !away(mine) || away(theirs) == away(mine) && fuller(theirs, mine)) {
			return theirs, true
		}
		return mine, true
	}
	if a > b {
		return mine, mine != nil
	}
	return theirs, theirs != nil
}

// away says whether something is archived or in the recycle bin.
func away(v any) bool {
	switch v := v.(type) {
	case sharedName:
		return v.Archived || v.Deleted > 0
	case sharedPart:
		return v.Part.out()
	case Folder:
		return v.out()
	case Place:
		return v.Archived || v.Deleted > 0
	}
	return false
}

// fuller says whether a has more in it than b. Of two that are as full it is always the same one, on either machine.
func fuller(a, b any) bool {
	x, y := plainly(a), plainly(b)
	return cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)) > 0
}

func plainly(v any) string {
	text, _ := json.Marshal(v)
	return string(text)
}
