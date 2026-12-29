package projects

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Folders, and what can be moved between them. A project or a folder is in one folder, or in none. Each folder also remembers
// the order its things were put in by hand. A recording can be in more than one part: its footage is kept once all the same, so
// the second and any later place are only listed here (Also). Nothing in this file touches a file of the person's.

const (
	maxFolders = 500
	maxDeep    = 6 // folders in folders. On disk the search for projects stops at eight
)

var ErrInside = errors.New("a folder can't go inside itself, or so deep")

// Folder is one on the Projects page, and on every page that lists things by project.
type Folder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created int64  `json:"created"`
	// The one page it was made on, such as "scripts". It shows only there until a project goes in it.
	For string `json:"for,omitempty"`
	// Out of the lists. What was in it has marks of its own, and one that comes back has its folder back with it.
	Archived bool  `json:"archived,omitempty"`
	Deleted  int64 `json:"deleted,omitempty"`
}

// Pages is what a folder can be made for alone.
var Pages = []string{"scripts", "looks", "sounds"}

func (f Folder) out() bool { return f.Archived || f.Deleted > 0 }

// Also is one more place that a recording is in. With no part, it is in the project and waits for one.
type Also struct {
	Recording string `json:"recording"`
	Project   string `json:"project"`
	Part      string `json:"part,omitempty"`
}

func (a Also) key() string { return a.Recording + "/" + a.Project + "/" + a.Part }

// at says whether this is the place known by an id, a part's or a project's.
func (a Also) at(id string) bool {
	return id != "" && (a.Part == id || a.Part == "" && a.Project == id)
}

func (b *book) folder(id string) *Folder {
	i := slices.IndexFunc(b.folders, func(f Folder) bool { return f.ID == id })
	if i < 0 {
		return nil
	}
	return &b.folders[i]
}

// parent is the folder something is in, or "".
func (b *book) parent(id string) string {
	if up := b.in[id]; up != "" && b.folder(up) != nil {
		return up
	}
	return ""
}

// path is the folders something is in, the nearest first.
func (b *book) path(id string) []string {
	out := []string{}
	for up := b.parent(id); up != "" && !slices.Contains(out, up); up = b.parent(up) {
		out = append(out, up)
	}
	return out
}

// untangle takes a folder out of itself. Two machines can each have put one of two folders in the other. It comes out the same on both.
func (b *book) untangle() {
	ids := []string{}
	for _, f := range b.folders {
		ids = append(ids, f.ID)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if slices.Contains(b.path(id), id) {
			delete(b.in, id)
		}
	}
}

// inside is every project and folder under a folder, however deep.
func (b *book) inside(id string) (folders, projects []string) {
	for _, f := range b.folders {
		if slices.Contains(b.path(f.ID), id) {
			folders = append(folders, f.ID)
		}
	}
	for _, p := range b.projects {
		if slices.Contains(b.path(p.ID), id) {
			projects = append(projects, p.ID)
		}
	}
	return folders, projects
}

// listed says whether a folder is in the lists: it is, or something that came back is in it.
func (b *book) listed(f Folder) bool {
	if !f.out() {
		return true
	}
	_, in := b.inside(f.ID)
	return slices.ContainsFunc(in, func(id string) bool { p := b.kept(id); return !p.Archived && p.Deleted == 0 })
}

// order is what is in a folder, as it was put by hand. What has come since is after it, so nothing that was placed moves.
// Where nothing was placed yet, the newest is at the top.
func (b *book) order(folder string) []string {
	made := map[string]int64{}
	for _, f := range b.folders {
		if b.parent(f.ID) == folder {
			made[f.ID] = f.Created
		}
	}
	for _, p := range b.projects {
		if p.Deleted == 0 && b.parent(p.ID) == folder {
			made[p.ID] = p.Created
		}
	}
	out, placed := []string{}, []string{}
	for _, id := range b.arranged[folder] {
		if _, here := made[id]; here && !slices.Contains(placed, id) {
			placed = append(placed, id)
		}
	}
	for id := range made {
		if !slices.Contains(placed, id) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(x, y string) int { return cmp.Or(cmp.Compare(made[x], made[y]), cmp.Compare(x, y)) })
	if len(placed) == 0 {
		slices.Reverse(out)
	}
	return append(placed, out...)
}

// last keeps something new at the end of where it is. If nothing there was placed by hand yet, all of it is now, as it is shown.
func (b *book) last(id string) {
	folder := b.parent(id)
	if !slices.ContainsFunc(b.arranged[folder], func(x string) bool {
		return x != id && b.parent(x) == folder && (b.folder(x) != nil || b.kept(x) != nil)
	}) {
		b.lay([]string{id}, folder, "")
	}
}

// newest is the time for something made now: later than all there is, even if the other machine's clock is ahead.
func (b *book) newest(now int64) int64 {
	for _, p := range b.projects {
		now = max(now, p.Created+1)
	}
	for _, f := range b.folders {
		now = max(now, f.Created+1)
	}
	return now
}

func (s Store) AddFolder(name, in, page string) (id string, err error) {
	if name, err = named(name); err != nil {
		return "", err
	}
	if page != "" && !slices.Contains(Pages, page) {
		return "", ErrKind
	}
	id = newID()
	return id, s.change(func(b *book) error {
		if len(b.folders) >= maxFolders {
			return ErrFull
		}
		b.folders = append(b.folders, Folder{ID: id, Name: name, Created: b.newest(s.now().UnixMilli()), For: page})
		if err := b.into(id, in); err != nil {
			return err
		}
		b.last(id)
		return nil
	})
}

func (s Store) RenameFolder(id, name string) error {
	name, err := named(name)
	if err != nil {
		return err
	}
	return s.change(func(b *book) error {
		f := b.folder(id)
		if f == nil {
			return ErrGone
		}
		f.Name = name
		return nil
	})
}

// into puts a project or a folder in a folder, or in none.
func (b *book) into(id, folder string) error {
	f := b.folder(id)
	if p := b.kept(id); f == nil && (p == nil || p.Deleted > 0) {
		return ErrGone
	}
	if folder == "" {
		delete(b.in, id)
		return nil
	}
	if b.folder(folder) == nil {
		return ErrGone
	}
	up := append([]string{folder}, b.path(folder)...)
	if f != nil {
		if slices.Contains(up, id) {
			return ErrInside
		}
		under, _ := b.inside(id)
		deep := 1
		for _, x := range under {
			deep = max(deep, 2+slices.Index(b.path(x), id))
		}
		if len(up)+deep > maxDeep {
			return ErrInside
		}
	}
	_, with := b.inside(id)
	for _, x := range up { // a folder that something goes in is in the lists again, and one with a project in it is on every page
		at := b.folder(x)
		at.Archived, at.Deleted = false, 0
		if f == nil || len(with) > 0 {
			at.For = ""
		}
	}
	b.in[id] = folder
	return nil
}

// Arrange puts projects and folders in a folder (or in none), before one that is there, or at the end.
func (s Store) Arrange(ids []string, folder, before string) error {
	return s.change(func(b *book) error {
		for _, id := range ids {
			if err := b.into(id, folder); err != nil {
				return err
			}
		}
		b.lay(ids, folder, before)
		return nil
	})
}

func (b *book) lay(ids []string, folder, before string) {
	rest := slices.DeleteFunc(b.order(folder), func(id string) bool { return slices.Contains(ids, id) })
	at := slices.Index(rest, before)
	if at < 0 {
		at = len(rest)
	}
	b.arranged[folder] = slices.Insert(rest, at, ids...)
}

// ---- Parts

// MovePart puts a part before another in its own project or a different one, or at the end. Its recordings go with it.
func (s Store) MovePart(id, project, before string) error {
	return s.change(func(b *book) error {
		to, err := b.project(project)
		if err != nil {
			return err
		}
		from, i, err := b.home(id)
		if err != nil {
			return err
		}
		if from.ID != to.ID && (len(to.shown()) >= maxParts || len(to.Parts) >= maxKept) {
			return ErrFull
		}
		part := from.Parts[i]
		from.Parts = slices.Delete(slices.Clone(from.Parts), i, i+1)
		to.insert(part, before)
		if from.ID == to.ID {
			return nil
		}
		for i := range b.windows {
			if b.windows[i].Part == id {
				b.windows[i].Project = project
			}
		}
		for rec, p := range b.placed {
			if p.Part == id {
				p.Project = project
				b.placed[rec] = p
			}
		}
		for key, a := range b.also {
			if a.Part == id {
				delete(b.also, key)
				a.Project = project
				b.also[a.key()] = a
			}
		}
		return nil
	})
}

// home is where a part is that isn't in the recycle bin.
func (b *book) home(part string) (*Project, int, error) {
	for _, p := range b.projects {
		if of, i, err := b.part(p.ID, part); err == nil {
			return of, i, nil
		}
	}
	return nil, 0, ErrGone
}

func (p *Project) insert(part Part, before string) {
	at := slices.IndexFunc(p.Parts, func(x Part) bool { return x.ID == before })
	if at < 0 {
		at = len(p.Parts)
	}
	p.Parts = slices.Insert(slices.Clone(p.Parts), at, part)
}

// ---- Recordings, in one place or more

// spots is every place a recording is in, the first being its own.
func (b *book) spots(id string) []Also {
	out := []Also{}
	if p := b.placed[id]; p.Project != "" {
		out = append(out, Also{id, p.Project, p.Part})
	}
	more := []Also{}
	for _, a := range b.also {
		if a.Recording == id {
			more = append(more, a)
		}
	}
	slices.SortFunc(more, func(x, y Also) int { return strings.Compare(x.key(), y.key()) })
	return append(out, more...)
}

// there says whether a place is in the lists: neither the project nor the part is out of them.
func (b *book) there(a Also) bool {
	p := b.kept(a.Project)
	if p == nil || p.Deleted > 0 {
		return false
	}
	return a.Part == "" || slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == a.Part && !x.out() })
}

// elsewhere says whether a recording can be seen in another place than this one.
func (b *book) elsewhere(a Also) bool {
	return slices.ContainsFunc(b.spots(a.Recording), func(x Also) bool { return x != a && b.there(x) })
}

// takeOut takes a recording out of one of its places: from is a part's id or a project's, "" for its own place.
func (b *book) takeOut(id, from string) {
	for key, a := range b.also {
		if a.Recording == id && a.at(from) {
			delete(b.also, key)
			return
		}
	}
	p, known := b.placed[id]
	if !known {
		return
	}
	p.Project, p.Part = "", ""
	if more := b.spots(id); len(more) > 0 { // the next one is its own place from now on
		for _, a := range more {
			if a.Project != "" && b.also[a.key()] == a {
				p.Project, p.Part = a.Project, a.Part
				delete(b.also, a.key())
				break
			}
		}
	}
	b.placed[id] = p
}

// PutFrom moves a recording from one of its places to another: a part, a project with no part yet, or neither.
func (s Store) PutFrom(id, from, project, part string, shoot *Place) error {
	return s.change(func(b *book) error {
		to := Also{id, project, part}
		if err := b.fits(to); err != nil {
			return err
		}
		old, known := b.placed[id]
		if !known && shoot == nil {
			return ErrGone
		}
		if shoot != nil {
			old.Name, old.Started = shoot.Name, shoot.Started
		}
		old.Archived, old.Deleted = false, 0
		b.placed[id] = old
		second := from != "" && slices.ContainsFunc(b.spots(id), func(a Also) bool { return b.also[a.key()] == a && a.at(from) })
		if project == "" || second {
			b.takeOut(id, from)
			if project == "" || slices.Contains(b.spots(id), to) {
				return nil
			}
			b.also[to.key()] = to
			return nil
		}
		delete(b.also, to.key())
		old.Project, old.Part = project, part
		b.placed[id] = old
		return nil
	})
}

func (b *book) fits(to Also) error {
	switch {
	case to.Part != "":
		_, _, err := b.part(to.Project, to.Part)
		return err
	case to.Project != "":
		_, err := b.project(to.Project)
		return err
	}
	return nil
}

// ---- Copies

// CopyRecording lists a recording in one more place. Its footage is still kept once.
func (s Store) CopyRecording(id, project, part string, shoot *Place) error {
	return s.change(func(b *book) error {
		to := Also{id, project, part}
		if err := b.fits(to); err != nil {
			return err
		}
		if project == "" {
			return ErrGone
		}
		p, known := b.placed[id]
		if !known && shoot == nil {
			return ErrGone
		}
		if shoot != nil {
			p.Name, p.Started = shoot.Name, shoot.Started
		}
		if len(b.spots(id)) == 0 {
			p.Project, p.Part = project, part
		}
		b.placed[id] = p
		b.list(to)
		return nil
	})
}

func (b *book) list(to Also) {
	if !slices.Contains(b.spots(to.Recording), to) {
		b.also[to.key()] = to
	}
}

// free is a name that nothing beside it has: "Verdict", then "Verdict copy" and "Verdict copy 2".
func free(name string, taken []string) string {
	for n, base := 1, name; slices.Contains(taken, name); n++ {
		end := " copy"
		if n > 1 {
			end = fmt.Sprintf(" copy %d", n)
		}
		r := []rune(base)
		name = strings.TrimSpace(string(r[:min(len(r), maxName-len(end))])) + end
	}
	return name
}

// CopyPart makes another of a part, before one in the project or at the end. In a different project it has the same
// recordings. Beside itself it has none, as it is for filming the same again.
func (s Store) CopyPart(id, project, before string) (made string, err error) {
	made = newID()
	return made, s.change(func(b *book) error {
		to, err := b.project(project)
		if err != nil {
			return err
		}
		from, i, err := b.home(id)
		if err != nil {
			return err
		}
		if len(to.shown()) >= maxParts || len(to.Parts) >= maxKept {
			return ErrFull
		}
		part, names := from.Parts[i], []string{}
		for _, x := range to.shown() {
			names = append(names, x.Name)
		}
		part.ID, part.Name, part.Archived = made, free(part.Name, names), false
		if from.ID != to.ID {
			b.sameRecordings(func(a Also) bool { return a.Part == id }, Also{Project: project, Part: made})
		}
		to.insert(part, before)
		return nil
	})
}

func (b *book) sameRecordings(in func(Also) bool, to Also) {
	for id, p := range b.placed {
		if !p.out() && slices.ContainsFunc(b.spots(id), in) {
			to.Recording = id
			b.list(to)
		}
	}
}

// Copy makes another of a project, or of a folder with everything in it, in a folder. The recordings are the same ones.
func (s Store) Copy(id, folder, before string) (made string, err error) {
	return made, s.change(func(b *book) error {
		if folder != "" && (folder == id || slices.Contains(b.path(folder), id)) {
			return ErrInside
		}
		if made, err = b.copy(id, folder, s.now().UnixMilli()); err != nil {
			return err
		}
		b.lay([]string{made}, folder, before)
		return nil
	})
}

func (b *book) copy(id, folder string, now int64) (string, error) {
	names := []string{}
	for _, x := range b.order(folder) {
		if f := b.folder(x); f != nil {
			names = append(names, f.Name)
		} else {
			names = append(names, b.kept(x).Name)
		}
	}
	made := newID()
	if f := b.folder(id); f != nil {
		if len(b.folders) >= maxFolders {
			return "", ErrFull
		}
		its := slices.DeleteFunc(b.order(id), func(x string) bool {
			if f := b.folder(x); f != nil {
				return !b.listed(*f)
			}
			return b.kept(x).Archived
		})
		b.folders = append(b.folders, Folder{ID: made, Name: free(f.Name, names), Created: b.newest(now), For: f.For})
		if err := b.into(made, folder); err != nil {
			return "", err
		}
		in := []string{}
		for _, x := range its {
			one, err := b.copy(x, made, now)
			if err != nil {
				return "", err
			}
			in = append(in, one)
		}
		b.arranged[made] = in
		return made, nil
	}
	p, err := b.project(id)
	if err != nil {
		return "", err
	}
	if b.full() {
		return "", ErrFull
	}
	was := *p
	twin := Project{ID: made, Name: free(was.Name, names), Created: b.newest(now), Parts: []Part{}}
	b.sameRecordings(func(a Also) bool { return a.Project == id && a.Part == "" }, Also{Project: made})
	for _, part := range was.shown() {
		old := part.ID
		part.ID = newID()
		twin.Parts = append(twin.Parts, part)
		b.sameRecordings(func(a Also) bool { return a.Part == old }, Also{Project: made, Part: part.ID})
	}
	b.projects = append(b.projects, twin)
	if r, ok := b.behaves[id]; ok {
		b.behaves[made] = r
	}
	return made, b.into(made, folder)
}

// ---- Out of the lists, and back

// Under is the projects that go with a folder: those in it, however deep, that are in the lists.
func (s Store) Under(id string) (Folder, []string, error) {
	b, err := s.read()
	if err != nil {
		return Folder{}, nil, err
	}
	f := b.folder(id)
	if f == nil {
		return Folder{}, nil, ErrGone
	}
	return *f, b.live(id), nil
}

func (b *book) live(folder string) []string {
	_, in := b.inside(folder)
	return slices.DeleteFunc(in, func(id string) bool { p := b.kept(id); return p.Archived || p.Deleted > 0 })
}

// MarkFolder archives or deletes a folder with the projects in it, which are then in the Archive or the recycle bin each by
// itself. With "" it brings the folder back, and those of its projects that are named. It gives the projects it did it to.
func (s Store) MarkFolder(id, to string, back []string) (done []string, err error) {
	return done, s.change(func(b *book) error {
		if b.folder(id) == nil {
			return ErrGone
		}
		at := s.now().UnixMilli()
		folders, _ := b.inside(id)
		if done = b.live(id); to == "" {
			done = back
		}
		for _, x := range append(folders, id) {
			f := b.folder(x)
			if to != "" && f.out() {
				continue // it was out before
			}
			f.Archived, f.Deleted = to == Archived, 0
			if to == Deleted {
				f.Deleted = at
			}
		}
		for _, p := range done {
			if err := b.mark("project", p, to, at, nil); err != nil {
				return err
			}
		}
		b.stopHidden(at)
		return nil
	})
}
