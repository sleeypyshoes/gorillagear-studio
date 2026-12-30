// Package projects keeps the running orders. A project is one video: its parts
// in order, and which recordings belong to each part. It is all in one file in
// the shared folder. Nothing here opens, moves or deletes a shoot.
package projects

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
	"github.com/sleeypyshoes/gorillagear-studio/internal/moving"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// How a part is filmed.
const (
	ToCamera  = "camera"
	Freestyle = "freestyle"
	Interview = "interview"
	Voiceover = "voiceover" // read from the prompter, for its sound alone
)

// Kinds is every way there is.
var Kinds = []string{ToCamera, Voiceover, Freestyle, Interview}

const (
	fileName    = "running-orders.json"
	maxProjects = 200
	maxParts    = 200
	maxKept     = 1000 // of either, with what is in the recycle bin
	maxWindows  = 300
	maxName     = 80
	dayFormat   = "2006-01-02"
	// A day's filming ends at four in the morning, so a late night counts as the day it began.
	nightEnds = 4 * time.Hour
)

var (
	ErrGone = errors.New("that isn't there any more")
	ErrName = errors.New("it needs a name")
	ErrKind = errors.New("that isn't a way to film a part")
	ErrDay  = errors.New("that isn't a day")
	ErrFull = errors.New("there's no room for another")
)

type Project struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created int64  `json:"created"`
	Parts   []Part `json:"parts"`
	Edit    *Made  `json:"edit,omitempty"`
	// Put away in the Archive: out of the list of projects in every app, with nothing in it changed.
	Archived bool `json:"archived,omitempty"`
	// When it went in the recycle bin, or 0. See bin.go.
	Deleted int64 `json:"deleted,omitempty"`
}

// Made is the edit that was last started: where its file is, and which
// recordings the person already has in it.
type Made struct {
	At         int64    `json:"at"`
	Folder     string   `json:"folder"`
	File       string   `json:"file"`
	Recordings []string `json:"recordings"`
	SoundOnly  bool     `json:"sound_only,omitempty"`
	Session    string   `json:"session,omitempty"`  // the same for a sound editor, beside File
	Premiere   string   `json:"premiere,omitempty"` // a finished Premiere project of it, beside File
	Added      bool     `json:"added,omitempty"`    // only what was filmed since the edit before
}

type Part struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Day    string  `json:"day,omitempty"`    // when it's planned for, such as 2026-12-27
	Script *Script `json:"script,omitempty"` // one of PiPrompter's
	Scene  *Scene  `json:"scene,omitempty"`  // one of Multicam's
	Look   *Scene  `json:"look,omitempty"`   // or only its lights: one of Multicam's looks, never beside a scene

	Archived bool  `json:"archived,omitempty"`
	Deleted  int64 `json:"deleted,omitempty"`
}

// Scene is how the lights, the moving kit and the live camera should be. Multicam keeps it. The name is for when it can't be asked.
type Scene struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Script is where PiPrompter keeps it. Its words are never kept here.
type Script struct {
	Title    string `json:"title"`
	Filename string `json:"filename"`
	Source   string `json:"source"`
}

// Window is a time when a part was being filmed. To is 0 while it still is.
type Window struct {
	Project string `json:"project"`
	Part    string `json:"part"`
	From    int64  `json:"from"`
	To      int64  `json:"to,omitempty"`
}

// Place is where one recording belongs. With no part, it was taken out by hand,
// and stays out until someone says otherwise.
type Place struct {
	Project string `json:"project,omitempty"`
	Part    string `json:"part,omitempty"`
	// In the Archive. It was called "set aside" at first, and still is in the file, so that those moved there by themselves.
	Archived bool  `json:"aside,omitempty"`
	Deleted  int64 `json:"deleted,omitempty"`
	// Kept for when its drive isn't plugged in.
	Name    string `json:"name,omitempty"`
	Started int64  `json:"started,omitempty"`
}

type book struct {
	projects []Project
	windows  []Window
	placed   map[string]Place // by the shoot's id
	folders  []Folder
	in       map[string]string       // which folder a project or a folder is in, by its id
	arranged map[string][]string     // the order that things in a folder were put in by hand, by the folder's id
	also     map[string]Also         // the second and later places of a recording
	behaves  map[string]behave.Rules // how an AI is to behave in a project that has its own rules
	changed  map[string]int64        // when each thing in it last changed, for the other machine
}

// Store is the shared folder's running orders.
type Store struct {
	Dir string
	Now func() time.Time // for tests
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Store) path() string { return filepath.Join(s.Dir, fileName) }

func (b *book) from(f map[string]json.RawMessage) error {
	b.placed = map[string]Place{}
	for key, into := range b.fields() {
		if raw, ok := f[key]; ok && json.Unmarshal(raw, into) != nil {
			return errors.New(fileName + " can't be read")
		}
	}
	if b.placed == nil {
		b.placed = map[string]Place{}
	}
	if b.changed == nil {
		b.changed = map[string]int64{}
	}
	b.roomForFolders()
	return nil
}

// fields is what the file has, and where each goes.
func (b *book) fields() map[string]any {
	return map[string]any{"projects": &b.projects, "windows": &b.windows, "recordings": &b.placed, "changed": &b.changed,
		"folders": &b.folders, "in": &b.in, "arranged": &b.arranged, "also": &b.also, "behaves": &b.behaves}
}

func (b *book) roomForFolders() {
	if b.in == nil {
		b.in = map[string]string{}
	}
	if b.arranged == nil {
		b.arranged = map[string][]string{}
	}
	if b.also == nil {
		b.also = map[string]Also{}
	}
	if b.behaves == nil {
		b.behaves = map[string]behave.Rules{}
	}
}

func (s Store) read() (book, error) {
	var b book
	fields := map[string]json.RawMessage{}
	f, err := os.Open(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return b, b.from(fields)
	}
	if err != nil {
		return b, errors.New(fileName + " can't be read")
	}
	defer f.Close()
	if err := suite.ReadJSON(f, &fields); err != nil {
		return b, errors.New(fileName + " " + err.Error())
	}
	version := 1
	if raw, ok := fields["version"]; ok && json.Unmarshal(raw, &version) != nil || version > 1 {
		return b, errors.New(fileName + " was made by a newer version")
	}
	return b, b.from(fields)
}

// change is for what happens on this machine. It notes what changed, and when.
func (s Store) change(do func(*book) error) error {
	return s.update(func(b *book) error {
		was := b.things()
		if err := do(b); err != nil {
			return err
		}
		b.sortWindows()
		if extra := len(b.windows) - maxWindows; extra > 0 {
			b.windows = b.windows[extra:]
		}
		b.onlyTheirs()
		b.stamp(was, s.now())
		return nil
	})
}

// update reads the file, changes it and saves it, while nobody else can.
func (s Store) update(do func(*book) error) error {
	return suite.ChangeShared(s.path(), func(f map[string]json.RawMessage) error {
		var b book
		if err := b.from(f); err != nil {
			return err
		}
		if err := do(&b); err != nil {
			return err
		}
		for key, v := range b.fields() {
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			f[key] = raw
		}
		return nil
	})
}

func newID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func named(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > maxName {
		name = strings.TrimSpace(string(r[:maxName]))
	}
	if name == "" {
		return "", ErrName
	}
	return name, nil
}

// kept is a project that is in the list, in the Archive or in the recycle bin.
func (b *book) kept(id string) *Project {
	i := slices.IndexFunc(b.projects, func(p Project) bool { return p.ID == id })
	if i < 0 {
		return nil
	}
	return &b.projects[i]
}

// project is one that isn't in the recycle bin.
func (b *book) project(id string) (*Project, error) {
	p := b.kept(id)
	if p == nil || p.Deleted > 0 {
		return nil, ErrGone
	}
	return p, nil
}

// part is one that isn't in the recycle bin, nor is its project.
func (b *book) part(project, id string) (*Project, int, error) {
	p, err := b.project(project)
	if err != nil {
		return nil, 0, err
	}
	i := slices.IndexFunc(p.Parts, func(x Part) bool { return x.ID == id && x.Deleted == 0 })
	if i < 0 {
		return nil, 0, ErrGone
	}
	return p, i, nil
}

// full says whether there is no room for one more project. Those in the recycle bin don't count.
func (b *book) full() bool {
	n := 0
	for _, p := range b.projects {
		if p.Deleted == 0 {
			n++
		}
	}
	return n >= maxProjects || len(b.projects) >= maxKept
}

// out says whether a part is out of the running order: archived, or in the recycle bin.
func (p Part) out() bool { return p.Archived || p.Deleted > 0 }

// shown is the parts in the running order.
func (p Project) shown() []Part {
	return slices.DeleteFunc(append([]Part{}, p.Parts...), Part.out)
}

// ---- Changing the running order

func (s Store) Add(name string) (id string, err error) { return s.AddIn(name, "") }

// AddIn is Add for one that is in a folder.
func (s Store) AddIn(name, folder string) (id string, err error) {
	if name, err = named(name); err != nil {
		return "", err
	}
	id = newID()
	return id, s.change(func(b *book) error {
		if b.full() {
			return ErrFull
		}
		b.projects = append(b.projects, Project{ID: id, Name: name, Created: b.newest(s.now().UnixMilli()), Parts: []Part{}})
		if err := b.into(id, folder); err != nil {
			return err
		}
		b.last(id)
		return nil
	})
}

var borrowedID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// Unknown says which of the project folders found on this machine are of projects that aren't in the list and never
// were: carried here on a drive, or fetched from a machine that isn't linked. One that was removed here isn't offered again.
func (s Store) Unknown(found []shoots.Found) ([]shoots.Found, error) {
	b, err := s.read()
	if err != nil {
		return nil, err
	}
	out := []shoots.Found{}
	if len(found) == 0 {
		return out, nil
	}
	removed, _ := s.Removed()
	for _, f := range found {
		_, was := b.changed["project/"+f.ID]
		was = was || slices.ContainsFunc(removed, func(r Removed) bool { return r.Part == "" && r.Project.ID == f.ID })
		if b.kept(f.ID) == nil && !was && borrowedID.MatchString(f.ID) {
			out = append(out, f)
		}
	}
	return out, nil
}

// Adopt puts a project found in its own folder in the list, with the ids its folders have, so that the recordings in
// them (which say the same ids) fall into their parts. One that is in the list already is left as it is.
func (s Store) Adopt(f shoots.Found) error {
	name, err := named(f.Name)
	if err != nil {
		return err
	}
	if !borrowedID.MatchString(f.ID) {
		return ErrGone
	}
	return s.change(func(b *book) error {
		if b.kept(f.ID) != nil {
			return nil
		}
		if b.full() {
			return ErrFull
		}
		p := Project{ID: f.ID, Name: name, Created: b.newest(s.now().UnixMilli()), Parts: []Part{}}
		for _, part := range f.Parts {
			pname, err := named(part.Name)
			taken := slices.ContainsFunc(b.projects, func(o Project) bool {
				return slices.ContainsFunc(o.Parts, func(x Part) bool { return x.ID == part.ID })
			}) || slices.ContainsFunc(p.Parts, func(x Part) bool { return x.ID == part.ID })
			if err != nil || !borrowedID.MatchString(part.ID) || taken || len(p.Parts) >= maxParts {
				continue
			}
			p.Parts = append(p.Parts, Part{ID: part.ID, Name: pname, Kind: ToCamera})
		}
		b.projects = append(b.projects, p)
		b.last(p.ID)
		return nil
	})
}

func (s Store) Rename(id, name string) error {
	name, err := named(name)
	if err != nil {
		return err
	}
	return s.change(func(b *book) error {
		p, err := b.project(id)
		if err == nil {
			p.Name = name
		}
		return err
	})
}

// Archive puts a project away, out of the list in every app, or brings it back. Nothing in it changes.
func (s Store) Archive(id string, away bool) error {
	return s.change(func(b *book) error {
		p, err := b.project(id)
		if err == nil {
			p.Archived = away
		}
		return err
	})
}

// Started notes that an edit was made. Unless it is a fresh one, it adds to the last.
func (s Store) Started(id string, m Made, fresh bool) error {
	return s.change(func(b *book) error {
		p, err := b.project(id)
		if err != nil {
			return err
		}
		if p.Edit != nil && !fresh {
			m.Recordings = append(slices.Clone(p.Edit.Recordings), m.Recordings...)
		}
		m.At = s.now().UnixMilli()
		p.Edit = &m
		return nil
	})
}

// Moved has each project's last edit point into the folder to where it pointed into the folder from.
func (s Store) Moved(from, to string) error {
	return s.change(func(b *book) error {
		for i := range b.projects {
			if e := b.projects[i].Edit; e != nil {
				m := *e
				m.Folder, _ = moving.Under(m.Folder, from, to)
				m.File, _ = moving.Under(m.File, from, to)
				m.Session, _ = moving.Under(m.Session, from, to)
				m.Premiere, _ = moving.Under(m.Premiere, from, to)
				b.projects[i].Edit = &m
			}
		}
		return nil
	})
}

func (b *book) forget(gone func(project, part string) bool) {
	b.windows = slices.DeleteFunc(b.windows, func(w Window) bool { return gone(w.Project, w.Part) })
	for id, p := range b.placed {
		if p.Part != "" && gone(p.Project, p.Part) {
			delete(b.placed, id)
		}
	}
	for key, a := range b.also {
		if a.Part != "" && gone(a.Project, a.Part) {
			delete(b.also, key)
		}
	}
}

// AddPart puts a part at the end, or where with says, with whatever else with says of it.
func (s Store) AddPart(project, name, kind string, with ...Edit) (id string, err error) {
	if name, err = named(name); err != nil {
		return "", err
	}
	if kind == "" {
		kind = ToCamera
	}
	if !knownKind(kind) {
		return "", ErrKind
	}
	id = newID()
	return id, s.change(func(b *book) error {
		p, err := b.project(project)
		if err != nil {
			return err
		}
		if len(p.shown()) >= maxParts || len(p.Parts) >= maxKept {
			return ErrFull
		}
		p.Parts = append(p.Parts, Part{ID: id, Name: name, Kind: kind})
		for _, e := range with {
			if err := b.edit(project, id, e); err != nil {
				return err
			}
		}
		return nil
	})
}

func knownKind(k string) bool { return slices.Contains(Kinds, k) }

// Edit is what to change about a part. Anything left nil stays as it is.
type Edit struct {
	Name   *string `json:"name"`
	Kind   *string `json:"kind"`
	Day    *string `json:"day"`    // "" for no day
	Script *Script `json:"script"` // with no filename, no script
	Scene  *Scene  `json:"scene"`  // with no id, no scene. One takes the place of a look
	Look   *Scene  `json:"look"`   // the same, in place of a scene
	To     *int    `json:"to"`     // its new place in the order, from 0
}

func (s Store) EditPart(project, id string, e Edit) error {
	return s.change(func(b *book) error { return b.edit(project, id, e) })
}

func (b *book) edit(project, id string, e Edit) error {
	p, i, err := b.part(project, id)
	if err != nil {
		return err
	}
	part := p.Parts[i]
	if e.Name != nil {
		if part.Name, err = named(*e.Name); err != nil {
			return err
		}
	}
	if e.Kind != nil {
		if !knownKind(*e.Kind) {
			return ErrKind
		}
		part.Kind = *e.Kind
	}
	if e.Day != nil {
		if _, err := time.Parse(dayFormat, *e.Day); err != nil && *e.Day != "" {
			return ErrDay
		}
		part.Day = *e.Day
	}
	if e.Script != nil {
		if part.Script = e.Script; e.Script.Filename == "" {
			part.Script = nil
		}
	}
	if e.Scene != nil {
		if part.Scene = e.Scene; e.Scene.ID == "" {
			part.Scene = nil
		} else {
			part.Look = nil
		}
	}
	if e.Look != nil {
		if part.Look = e.Look; e.Look.ID == "" {
			part.Look = nil
		} else {
			part.Scene = nil
		}
	}
	p.Parts[i] = part
	if e.To != nil {
		// Its place is among those that are shown. The others stay behind the one they are behind.
		p.Parts = slices.Delete(p.Parts, i, i+1)
		to, before := len(p.Parts), max(0, *e.To)
		for at, x := range p.Parts {
			if !x.out() {
				if before == 0 {
					to = at
					break
				}
				before--
			}
		}
		p.Parts = slices.Insert(p.Parts, to, part)
	}
	return nil
}

// ---- Filming

// Film says which part is being filmed from now on. It ends the one before. One in the Archive is back out of it.
func (s Store) Film(project, part string) (Part, error) {
	var found Part
	err := s.change(func(b *book) error {
		p, i, err := b.part(project, part)
		if err != nil {
			return err
		}
		p.Parts[i].Archived = false
		found = p.Parts[i]
		b.stop(s.now())
		b.windows = append(b.windows, Window{Project: project, Part: part, From: s.now().UnixMilli()})
		return nil
	})
	return found, err
}

// Order is one project, and which of its parts is being filmed, if any is.
func (s Store) Order(id string) (Project, string, error) {
	b, err := s.read()
	if err != nil {
		return Project{}, "", err
	}
	p, err := b.project(id)
	if err != nil {
		return Project{}, "", err
	}
	now, seen := s.now().UnixMilli(), *p
	seen.Parts = p.shown()
	for _, w := range slices.Backward(b.windows) {
		if w.Project == id && w.From <= now && now < w.ends() {
			return seen, w.Part, nil
		}
	}
	return seen, "", nil
}

func (s Store) Finish() error {
	return s.change(func(b *book) error { b.stop(s.now()); return nil })
}

func (b *book) stop(now time.Time) {
	for i := range b.windows {
		if b.windows[i].To == 0 {
			b.windows[i].To = max(b.windows[i].From+1, min(now.UnixMilli(), b.windows[i].ends()))
		}
	}
}

// ends is when it stops counting: when they finished, or that night if they forgot to say.
func (w Window) ends() int64 {
	if w.To > 0 {
		return w.To
	}
	began := time.UnixMilli(w.From).Add(-nightEnds)
	return time.Date(began.Year(), began.Month(), began.Day()+1, int(nightEnds/time.Hour), 0, 0, 0, time.Local).UnixMilli()
}

// Ends is when it stops counting, at the latest.
func (w Window) Ends() int64 { return w.ends() }

// Day is the day something was filmed on.
func Day(ts int64) string { return time.UnixMilli(ts).Add(-nightEnds).Format(dayFormat) }

// ---- Where recordings belong

// Put says where a recording belongs. With no part it belongs nowhere. It is out of the Archive and the recycle bin then.
func (s Store) Put(shoot shoots.Shoot, project, part string) error {
	return s.change(func(b *book) error {
		return b.put(ID(shoot), Place{Project: project, Part: part, Name: shoot.Name, Started: shoot.Started})
	})
}

// Move is Put for a recording that isn't here now, such as on an unplugged drive.
func (s Store) Move(id, project, part string) error {
	return s.change(func(b *book) error {
		old, known := b.placed[id]
		if !known {
			return ErrGone
		}
		return b.put(id, Place{Project: project, Part: part, Name: old.Name, Started: old.Started})
	})
}

func (b *book) put(id string, p Place) error {
	if p.Part == "" {
		p.Project = "" // with a project and no part, it is PutFrom that is meant
	} else if _, _, err := b.part(p.Project, p.Part); err != nil {
		return err
	}
	if p.Part == "" {
		for key, a := range b.also { // it belongs nowhere then
			if a.Recording == id {
				delete(b.also, key)
			}
		}
	}
	delete(b.also, Also{id, p.Project, p.Part}.key())
	b.placed[id] = p
	return nil
}

// ID is what a shoot is known by, on any machine and in any folder.
func ID(s shoots.Shoot) string {
	if s.ID != "" {
		return s.ID
	}
	return s.Key
}

// during finds the part that was being filmed when a shoot began.
func (b *book) during(s shoots.Shoot) (Window, bool) {
	for _, w := range slices.Backward(b.windows) {
		if s.Started >= w.From && s.Started < w.ends() {
			return w, true
		}
	}
	return Window{}, false
}

// settle puts new recordings in the part they say they are for, or else the one being filmed when they began. It says whether any were.
func (b *book) settle(list []shoots.Shoot) bool {
	moved := false
	for _, s := range list {
		if _, done := b.placed[ID(s)]; done {
			continue
		}
		place := s.Was // what it was known by as a folder of clips
		if place == "" {
			place = s.Key
		}
		if p, was := b.placed[place]; was {
			// It was a folder of clips when it was placed, and has a shoot.json now.
			delete(b.placed, place)
			b.placed[ID(s)] = p
			moved = true
			continue
		}
		if s.Clips > 0 {
			continue // the times of copied clips aren't sure enough to place it unasked
		}
		if s.For.Part != "" {
			// It says so itself, whatever the clocks say. If that part isn't known here, it may be once the other machine is met.
			if _, _, err := b.part(s.For.Project, s.For.Part); err == nil {
				b.placed[ID(s)] = Place{Project: s.For.Project, Part: s.For.Part, Name: s.Name, Started: s.Started}
				moved = true
			}
			continue
		}
		if w, ok := b.during(s); ok {
			b.placed[ID(s)] = Place{Project: w.Project, Part: w.Part, Name: s.Name, Started: s.Started}
			moved = true
		}
	}
	return moved
}
