// Package shoots reads shoot folders. It never writes to them: only the queue
// may change jobs.json.
package shoots

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// How a shoot is getting on.
const (
	Filmed  = "filmed"  // no queue yet
	Queued  = "queued"  // steps left, none running
	Start   = "start"   // waiting for the person to start it
	Upload  = "upload"  // waiting for the person to upload it
	Working = "working" // a step is running
	Ready   = "ready"   // finished
	Check   = "check"   // finished, with notes or a step that failed
	Stopped = "stopped" // a step failed
	CutOff  = "cutoff"  // the machine went off part way
	Newer   = "newer"   // made by a newer version
	Damaged = "damaged" // jobs.json can't be read
)

const maxShoots = 50

type Shoot struct {
	// The hub's own handle for this recording. It comes from the recording's own id, so it stays the same when its
	// folder is moved or renamed; only a folder with no id of its own (clips with no shoot.json) is known by its place.
	Key      string   `json:"key"`
	Was      string   `json:"-"` // the handle its place alone gives: what Key was before, still answered to
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Started  int64    `json:"started"`
	Status   string   `json:"status"`
	Machine  string   `json:"machine,omitempty"` // the one doing the work
	Changed  int64    `json:"changed,omitempty"` // when jobs.json last moved
	Updated  bool     `json:"updated,omitempty"` // jobs.json says so itself
	Moving   bool     `json:"moving,omitempty"`  // seen to change while the hub was watching
	Steps    []Step   `json:"steps"`
	Notes    []string `json:"notes"`
	Devices  []Device `json:"devices"`
	Takes    []Take   `json:"takes"`
	HasEdit  bool     `json:"has_edit"`
	Import   string   `json:"import,omitempty"` // the edit is a Premiere project with nothing in it yet: the timeline to bring in
	BackedUp int64    `json:"-"`                // when every file of it was found in the Drive, or 0
	Clips    int      `json:"clips,omitempty"`  // only for footage nobody made a shoot.json for
	// Who was in it and what came of each one's recording, for an interview by link.
	Interview *interview.About `json:"interview,omitempty"`
	For       For              `json:"-"` // the part of a running order it was filmed for, if it says

	Dir  string `json:"-"`
	Edit string `json:"-"`
}

// For is a part of a running order, by the ids it has there.
type For struct {
	Project string `json:"project"`
	Part    string `json:"part"`
}

type Step struct {
	Step     string  `json:"step"`
	App      string  `json:"app"`
	State    string  `json:"state"`
	Progress float64 `json:"progress,omitempty"`
	Held     bool    `json:"held,omitempty"` // waiting, until the person presses something
}

type Device struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Take holds what the timeline needs from a take log, in milliseconds.
type Take struct {
	ID      string   `json:"id"`
	Start   int64    `json:"start"`
	End     int64    `json:"end"`
	Cameras []string `json:"cameras"`
	Cuts    []Cut    `json:"cuts"`
}

type Cut struct {
	Camera string `json:"camera"`
	At     int64  `json:"at"`
}

type stamp struct {
	TS int64 `json:"ts"`
}

// Lister reads shoot folders, and reads one again only when it has changed, so
// a long history costs a Pi very little.
type Lister struct {
	mu      sync.Mutex
	seen    map[string]cached
	watched map[string]watched
	footage map[string]footage
	Now     func() time.Time // for tests
}

func (l *Lister) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

type cached struct {
	stamp string
	shoot Shoot
	ok    bool
}

// List returns the latest shoots in the given folders, newest first.
func (l *Lister) List(roots []string) []Shoot {
	found := l.All(roots)
	return found[:min(len(found), maxShoots)]
}

// All returns every shoot in the given folders, newest first.
func (l *Lister) All(roots []string) []Shoot {
	l.mu.Lock()
	defer l.mu.Unlock()
	found, seen := []Shoot{}, map[string]cached{}
	for _, root := range homes(roots) {
		entries, _ := os.ReadDir(root)
		for _, e := range entries {
			dir := filepath.Join(root, e.Name())
			if _, done := seen[dir]; done || !e.IsDir() {
				continue
			}
			// Before it is read, so that a change made meanwhile is seen the next time
			c := cached{stamp: stampOf(dir)}
			if old, ok := l.seen[dir]; ok && old.stamp == c.stamp {
				c = old
			} else {
				c.shoot, c.ok = read(dir)
			}
			seen[dir] = c
			if c.ok {
				found = append(found, c.shoot)
			}
		}
	}
	l.seen = seen
	slices.SortStableFunc(found, func(a, b Shoot) int { return cmp.Compare(b.Started, a.Started) })
	// A copy of a recording's folder has the same id: the first keeps the handle, and a copy is known by its place
	taken := map[string]bool{}
	for i := range found {
		if taken[found[i].Key] {
			found[i].Key = found[i].Was
		}
		taken[found[i].Key] = true
	}
	for i := range found {
		l.watch(&found[i], l.now())
	}
	return found
}

// placeKey is the handle a folder's place gives it.
func placeKey(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:8])
}

// Is says whether key is this recording's handle, or the one its place gave it before handles followed the recording.
func (s Shoot) Is(key string) bool { return key != "" && (s.Key == key || s.Was == key) }

// stampOf changes whenever something does that read goes by. The edits and timelines are in it by name, as AnySync
// adds them without a word in shoot.json or jobs.json. A folder's own time isn't enough: two changes can share one.
func stampOf(dir string) string {
	var b strings.Builder
	b.WriteString(changed(filepath.Join(dir, "shoot.json")) + changed(filepath.Join(dir, "jobs.json")))
	add := func(in string, files []fs.DirEntry) {
		for _, file := range files {
			if info, err := file.Info(); err == nil {
				fmt.Fprintf(&b, "%q %d.%d;", filepath.Join(in, file.Name()), info.ModTime().UnixNano(), info.Size())
			}
		}
	}
	for _, folder := range append(slices.Clone(editorFolders), XML...) {
		in := filepath.Join(dir, filepath.FromSlash(folder))
		files, _ := os.ReadDir(in)
		add(in, files)
	}
	if project, name := cutName(dir); name != "" {
		for _, folder := range editorFolders {
			in := filepath.Join(project, folder)
			add(in, cutsNamed(in, name, timelineFiles))
		}
	}
	return b.String()
}

func changed(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "-"
	}
	return fmt.Sprintf("%d.%d;", info.ModTime().UnixNano(), info.Size())
}

func readIn(root *os.Root, name string, v any) (fs.FileInfo, error) {
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("is not a file")
	}
	return info, suite.ReadJSON(f, v)
}

func read(dir string) (Shoot, bool) {
	// Everything goes through root, which refuses a path that leads outside.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Shoot{}, false
	}
	defer root.Close()

	var file struct {
		Format    string           `json:"format"`
		Version   int              `json:"version"`
		ID        string           `json:"id"`
		Name      string           `json:"name"`
		Started   stamp            `json:"started"`
		For       For              `json:"for"`
		Interview *interview.About `json:"interview"`
		Devices   []Device         `json:"devices"`
		Takes     []struct {
			ID  string `json:"id"`
			Log string `json:"log"`
		} `json:"takes"`
	}
	if _, err := readIn(root, "shoot.json", &file); err != nil || file.Format != "shoot" {
		return Shoot{}, false
	}
	s := Shoot{Key: placeKey(dir), Was: placeKey(dir), ID: file.ID, Name: file.Name, Started: file.Started.TS, For: file.For, Interview: file.Interview, Dir: dir,
		Steps: []Step{}, Notes: []string{}, Devices: []Device{}, Takes: []Take{}}
	if file.ID != "" {
		sum := sha256.Sum256([]byte("shoot\x00" + file.ID))
		s.Key = hex.EncodeToString(sum[:8])
	}
	if s.Name == "" {
		s.Name = filepath.Base(dir)
	}
	if file.Version > 1 {
		s.Status = Newer
		return s, true
	}
	s.Devices = append(s.Devices, file.Devices...)
	names := map[string]string{} // what the takes call their cameras
	for _, t := range file.Takes {
		if take, ok := readTake(root, t.ID, t.Log, names); ok {
			s.Takes = append(s.Takes, take)
		}
	}
	pair(s.Devices, s.Takes, names)
	readJobs(root, &s)
	s.Edit = findEdit(root, dir)
	s.HasEdit = s.Edit != ""
	s.Import = toImport(s.Edit, Timelines(dir))
	return s, true
}

// watch notices a step that says running but isn't being saved any more, as
// after a power cut. The queue saves at least once a minute. Clocks differ
// between machines, so only the hub's own watching counts, not the time in the
// file.
func (l *Lister) watch(s *Shoot, now time.Time) {
	if s.Status != Working || !s.Updated {
		delete(l.watched, s.Dir)
		return
	}
	w, ok := l.watched[s.Dir]
	if !ok || w.value != s.Changed {
		w = watched{value: s.Changed, since: now, moved: ok}
		if l.watched == nil {
			l.watched = map[string]watched{}
		}
		l.watched[s.Dir] = w
	}
	s.Moving = w.moved
	if now.Sub(w.since) >= 5*time.Minute {
		s.Status = CutOff
	}
}

type watched struct {
	value int64
	since time.Time
	moved bool // it has changed since the hub started watching
}

func readTake(root *os.Root, id, log string, names map[string]string) (Take, bool) {
	t := Take{ID: id, Cameras: []string{}, Cuts: []Cut{}}
	if log == "" {
		return t, false
	}
	var file struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
		Started stamp  `json:"started"`
		Ended   stamp  `json:"ended"`
		Cameras []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"cameras"`
		Events []struct {
			Kind   string `json:"kind"`
			Camera string `json:"camera_id"`
			TS     int64  `json:"ts"`
		} `json:"events"`
	}
	if _, err := readIn(root, log, &file); err != nil || file.Format != "take" || file.Version > 1 {
		return t, false
	}
	t.Start, t.End = file.Started.TS, file.Ended.TS
	if t.End <= t.Start {
		return t, false // still recording, or it was cut short
	}
	for _, c := range file.Cameras {
		t.Cameras = append(t.Cameras, c.ID)
		names[c.ID] = c.Name
	}
	for _, e := range file.Events {
		if e.Kind == "switch" && e.TS >= t.Start && e.TS < t.End {
			t.Cuts = append(t.Cuts, Cut{e.Camera, e.TS})
		}
	}
	slices.SortStableFunc(t.Cuts, func(a, b Cut) int { return cmp.Compare(a.At, b.At) })
	return t, true
}

func readJobs(root *os.Root, s *Shoot) {
	var file struct {
		Version int      `json:"version"`
		Machine string   `json:"machine"`
		Updated int64    `json:"updated"`
		Backed  int64    `json:"backed_up"`
		Steps   []Step   `json:"steps"`
		Notes   []string `json:"notes"`
	}
	info, err := readIn(root, "jobs.json", &file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.Status = Filmed
		return
	case err != nil:
		s.Status = Damaged
		return
	case file.Version > 1:
		s.Status = Newer
		return
	}
	s.BackedUp = file.Backed
	s.Machine, s.Changed = file.Machine, info.ModTime().UnixMilli()
	if s.Updated = file.Updated > 0; s.Updated {
		s.Changed = file.Updated
	}
	s.Steps = append(s.Steps, file.Steps...)
	s.Notes = append(s.Notes, file.Notes...)
	s.Status = status(s.Steps, len(s.Notes) > 0)
}

func status(steps []Step, notes bool) string {
	var running, failed, passed bool
	var next *Step // the first one still to do
	for i, st := range steps {
		switch st.State {
		case "running":
			running = true
		case "failed":
			failed, passed = true, false
		case "done":
			passed = failed // the queue carried on without the one that failed
		case "skipped":
		default:
			if next == nil {
				next = &steps[i]
			}
		}
	}
	held := next != nil && next.State == "waiting" && next.Held
	switch {
	case len(steps) == 0:
		return Filmed
	case running:
		return Working
	case held && next.Step == "deliver":
		return Upload
	case held:
		return Start
	case next != nil:
		return Queued
	case failed && !passed: // a queue that gives up marks the rest as skipped
		return Stopped
	case notes || failed:
		return Check
	}
	return Ready
}

// Editor projects an app may have made, best first. Only these types are ever
// opened, so a stray program in a shoot folder can't be started from the hub.
var edits = []struct{ folder, ext string }{
	{"Premiere", ".prproj"}, {"DaVinci Resolve", ".drp"}, {"Final Cut Pro", ".fcpxml"}, {"Final Cut Pro", ".fcpxmld"},
}

func findEdit(root *os.Root, dir string) string {
	var newest string
	var when time.Time
	empty := false // the newest so far has nothing in it
	for _, e := range edits {
		var files []fs.DirEntry
		if f, err := root.Open(e.folder); err == nil {
			files, _ = f.ReadDir(-1)
			f.Close()
		}
		look := func(in string, file fs.DirEntry) {
			info, err := file.Info()
			if err != nil || info.Mode()&fs.ModeSymlink != 0 || !strings.EqualFold(filepath.Ext(file.Name()), e.ext) || strings.HasPrefix(file.Name(), ".") {
				return
			}
			// AnySync can leave an empty project beside the finished one: any with something in it comes first
			path := filepath.Join(in, file.Name())
			bare := e.ext == ".prproj" && blank(path)
			if newest == "" || empty && !bare || empty == bare && info.ModTime().After(when) {
				newest, when, empty = path, info.ModTime(), bare
			}
		}
		for _, file := range files {
			look(filepath.Join(dir, e.folder), file)
		}
		// Filmed for a part of a project: its cut is in that editor's folder at the top of the project's folder
		in, its := partCuts(dir, e.folder, []string{e.ext})
		for _, file := range its {
			look(in, file)
		}
		if newest != "" {
			return newest
		}
	}
	// A voiceover has no project for an editor: its edit is the timeline Audition opens
	if f, err := root.Open("XML"); err == nil {
		defer f.Close()
		files, _ := f.ReadDir(-1)
		for _, file := range files {
			if file.Type().IsRegular() && strings.HasSuffix(strings.ToLower(file.Name()), " - audition.xml") {
				return filepath.Join(dir, "XML", file.Name())
			}
		}
	}
	return ""
}

// cutName is the name AnySync gave a recording's cut in its project's folder, and that folder: "1 Warm evening", or
// "1 Warm evening take 2" for the part's second recording. It is "" for a recording with its cut inside it. The name is
// taken only if it is the part's folder's own, so that a note carried from elsewhere names nobody else's files.
func cutName(dir string) (project, name string) {
	var said struct {
		Format string `json:"format"`
		Name   string `json:"name"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "Misc", "AnySync", "cut.json"))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &said) != nil || said.Format != "cut" {
		return "", ""
	}
	part := filepath.Dir(filepath.Clean(dir))
	base := filepath.Base(part)
	rest, more := strings.CutPrefix(said.Name, base+" take ")
	if said.Name != base && (!more || rest == "" || len(rest) > 3 || strings.Trim(rest, "0123456789") != "") {
		return "", ""
	}
	// The part has to belong to the project it is in, as AnySync asks before it writes there
	var whole struct{ Format, ID string }
	var one struct{ Format, Project string }
	project = Above(part)
	if raw, err := os.ReadFile(filepath.Join(project, "project.json")); err != nil || json.Unmarshal(raw, &whole) != nil {
		return "", ""
	}
	if raw, err := os.ReadFile(filepath.Join(part, "part.json")); err != nil || json.Unmarshal(raw, &one) != nil {
		return "", ""
	}
	if whole.Format != "project" || one.Format != "part" || whole.ID == "" || one.Project != whole.ID {
		return "", ""
	}
	return project, said.Name
}

// partCuts gives the files in one editor's folder at the top of a recording's project that are that recording's: the
// cut by its name, or that with a number, which a later sync adds in place of writing over an edit. The folder is
// shared by every part, so nothing else in it is this recording's.
func partCuts(dir, folder string, exts []string) (in string, its []fs.DirEntry) {
	project, name := cutName(dir)
	if name == "" {
		return "", nil
	}
	in = filepath.Join(project, folder)
	return in, cutsNamed(in, name, exts)
}

func cutsNamed(in, name string, exts []string) (its []fs.DirEntry) {
	all, _ := os.ReadDir(in)
	for _, file := range all {
		ext := filepath.Ext(file.Name())
		stem := strings.TrimSuffix(file.Name(), ext)
		rest, numbered := strings.CutPrefix(stem, name+" ")
		if !slices.ContainsFunc(exts, func(e string) bool { return strings.EqualFold(e, ext) }) || file.IsDir() {
			continue
		}
		if stem == name || numbered && rest != "" && strings.Trim(rest, "0123456789") == "" {
			its = append(its, file)
		}
	}
	return its
}

// XML is where the timelines are: a shoot's own folder, or the one AnySync makes
// in a folder that has no shoot.json.
var XML = []string{"XML", "SYNCS/XML"}

var (
	editorFolders = []string{"Premiere", "DaVinci Resolve", "Final Cut Pro"}
	timelineFiles = []string{".prproj", ".drp", ".fcpxml", ".fcpxmld", ".xml"}
)

// Timelines lists the files in a shoot that an editing program opens, by their
// full paths.
func Timelines(dir string) []string {
	const most = 40
	found := []string{}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return found
	}
	defer root.Close()
	for _, folder := range append(slices.Clone(editorFolders), XML...) {
		f, err := root.Open(filepath.FromSlash(folder))
		if err != nil {
			continue
		}
		files, _ := f.ReadDir(-1)
		f.Close()
		for _, file := range files {
			switch strings.ToLower(filepath.Ext(file.Name())) {
			case ".prproj", ".drp", ".fcpxml", ".fcpxmld", ".xml":
				if file.Type()&fs.ModeSymlink == 0 && !strings.HasPrefix(file.Name(), ".") {
					found = append(found, filepath.Join(dir, folder, file.Name()))
				}
			}
		}
	}
	for _, folder := range editorFolders {
		in, its := partCuts(dir, folder, timelineFiles)
		for _, file := range its {
			if file.Type()&fs.ModeSymlink == 0 {
				found = append(found, filepath.Join(in, file.Name()))
			}
		}
	}
	slices.Sort(found)
	return found[:min(len(found), most)]
}
