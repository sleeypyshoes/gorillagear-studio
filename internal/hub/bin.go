package hub

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// One Archive and one recycle bin for the whole suite. Studio keeps the marks for projects, parts and recordings (internal/projects/bin.go).
// PiPrompter keeps scripts and what only it knows of, and Multicam the looks and scenes: this puts all three together. Deleting moves and
// removes no file. "Delete permanently" does, on this machine only, and PiPrompter does it, as it knows which files the apps put there.

const binFile = "bin.json"

// thing is something that can be archived, deleted, restored or deleted permanently. App is who keeps it: "" for Studio.
type thing struct {
	Kind string `json:"kind"` // "project", "part", "recording", "script", "look", "scene" or "clip" (one camera's clip out of a recording)
	App  string `json:"app"`
	ID   string `json:"id"`
}

func (t thing) key() string { return t.Kind + "/" + t.ID }

// Kept is something in the Archive or the recycle bin, as the page shows it.
type Kept struct {
	thing
	Name       string `json:"name"`
	State      string `json:"state"` // "archived", "deleted", or "prompter": a project that is only in PiPrompter's list
	At         int64  `json:"at"`
	In         string `json:"in,omitempty"` // the project it is from
	Recordings int    `json:"recordings"`
	Scripts    int    `json:"scripts,omitempty"`
	Parts      int    `json:"parts,omitempty"`
	Sizes
}

// Sizes is what the recordings of something come to on this machine.
type Sizes struct {
	Here    int   `json:"here"` // how many of them are here
	Seconds int64 `json:"seconds"`
	Bytes   int64 `json:"bytes"`
	Only    int   `json:"only"` // how many aren't known to be on Google Drive
}

// Goes is what goes with something, said before it does.
type Goes struct {
	Name       string   `json:"name"`
	Projects   int      `json:"projects,omitempty"` // a folder's
	Recordings int      `json:"recordings"`
	Scripts    []string `json:"scripts"`
	Sizes
	Doing []string `json:"doing,omitempty"` // what is being done for its recordings now: "Pizza Facts: its edit is being made (40% done)"
	Busy  string   `json:"busy,omitempty"`  // why it can't be deleted at all just now, in a sentence
}

type clip struct {
	Stamp   string `json:"stamp"`
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	Seconds int64  `json:"seconds"`
	Drive   bool   `json:"drive"`
	Now     bool   `json:"recording"` // it is being recorded this moment
	Doing   string `json:"doing"`     // "Its edit is being made (40% done)"
	Busy    bool   `json:"busy"`      // either of them, or in a PiPrompter that doesn't say which, any work queued for it
}

// hold says what is being done for a recording, and why that stops it being deleted, if it does.
func (g *Goes) hold(c clip) {
	switch {
	case c.Now:
		g.Busy = "“" + c.Name + "” is being recorded now. Stop the recording first."
	case c.Doing != "":
		g.Doing = append(g.Doing, c.Name+": "+strings.ToLower(c.Doing[:1])+c.Doing[1:])
	case c.Busy:
		g.Busy = cmp.Or(g.Busy, "“"+c.Name+"” still has work waiting in PiPrompter, and this version of it can't say what. Update PiPrompter, then try again.")
	}
}

func (s *Sizes) add(c clip) {
	s.Here++
	s.Bytes += c.Bytes
	s.Seconds += c.Seconds
	if !c.Drive {
		s.Only++
	}
}

func (h *Hub) binRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/bin", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.binned(r.Context())
		answer(w, v, projectProblem(err))
	})
	mux.HandleFunc("POST /api/bin/about", func(w http.ResponseWriter, r *http.Request) {
		var ask thing
		err := body(r, &ask)
		var v Goes
		if err == nil {
			v, err = h.goes(r.Context(), ask)
		}
		answer(w, v, plainRefusal(projectProblem(err)))
	})
	// {do: "archive", "delete", "restore", "forever", "empty" or "clear", kind, app, id}: "empty" is the recycle bin and
	// "clear" the Archive, both for good. The page has asked the person first
	mux.HandleFunc("POST /api/bin", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Do string `json:"do"`
			thing
		}
		err := body(r, &ask)
		var v any
		if err == nil {
			v, err = h.binDo(r.Context(), ask.Do, ask.thing)
		}
		answer(w, v, plainRefusal(projectProblem(err)))
	})
	mux.HandleFunc("POST /api/projects/found/dismiss", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			ID string `json:"id"`
		}
		err := body(r, &ask)
		if err == nil {
			err = h.dismiss(ask.ID)
		}
		answer(w, struct{}{}, projectProblem(err))
	})
	// PiPrompter asks here when somebody deletes or restores one of these in front of the camera
	for path, kind := range map[string]string{"recordings": "recording", "projects": "project"} {
		mux.HandleFunc("POST /api/"+path+"/{id}/bin", func(w http.ResponseWriter, r *http.Request) {
			var ask struct {
				Do string `json:"do"`
			}
			err := body(r, &ask)
			if err == nil {
				_, err = h.put(r.Context(), ask.Do, thing{Kind: kind, ID: r.PathValue("id")})
			}
			answer(w, struct{}{}, plainRefusal(projectProblem(err)))
		})
	}
}

// ---- What is kept for this machine alone

type ownBin struct {
	Gone      map[string]int64 `json:"gone"`      // deleted permanently here, by kind and id. The other machine may have it still
	Dismissed map[string]int64 `json:"dismissed"` // project folders that aren't to be offered
}

func (h *Hub) ownBin() (ownBin, error) {
	b := ownBin{map[string]int64{}, map[string]int64{}}
	data, err := os.ReadFile(filepath.Join(h.Dir, binFile))
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &b)
	}
	return b, err
}

func (h *Hub) changeOwnBin(do func(*ownBin)) error {
	return suite.ChangeShared(filepath.Join(h.Dir, binFile), func(f map[string]json.RawMessage) error {
		b := ownBin{map[string]int64{}, map[string]int64{}}
		for key, into := range map[string]*map[string]int64{"gone": &b.Gone, "dismissed": &b.Dismissed} {
			if raw, ok := f[key]; ok {
				if err := json.Unmarshal(raw, into); err != nil {
					return err
				}
			}
		}
		do(&b)
		for key, v := range map[string]map[string]int64{"gone": b.Gone, "dismissed": b.Dismissed} {
			f[key], _ = json.Marshal(v)
		}
		return nil
	})
}

func (h *Hub) dismiss(id string) error {
	found, err := h.foundProjects()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(found, func(f shoots.Found) bool { return f.ID == id }) {
		return projects.ErrGone
	}
	return h.changeOwnBin(func(b *ownBin) { b.Dismissed[id] = time.Now().UnixMilli() })
}

// foundProjects is the projects in a folder here that aren't in the list, never were, and haven't been dismissed.
func (h *Hub) foundProjects() ([]shoots.Found, error) {
	found, err := h.running().Unknown(shoots.ProjectFolders(suite.ShootFolders(h.Dir)))
	if err != nil || len(found) == 0 {
		return found, err
	}
	own, err := h.ownBin()
	return slices.DeleteFunc(found, func(f shoots.Found) bool { return own.Dismissed[f.ID] > 0 }), err
}

// listed is the shoots on this machine but for those that are archived or deleted.
func (h *Hub) listed() []shoots.Shoot {
	list := h.lister.List(suite.ShootFolders(h.Dir))
	hidden, err := h.running().Hidden()
	if err != nil || len(hidden) == 0 {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), func(s shoots.Shoot) bool { return hidden[projects.ID(s)] != "" })
}

// ---- What is in them

// Bin is the Archive and the recycle bin.
type Bin struct {
	Items []Kept   `json:"items"` // the last one first
	Free  uint64   `json:"free"`
	Total uint64   `json:"total"`
	Not   []string `json:"not"` // which apps couldn't be asked, and why
}

type theirBin struct {
	Items []struct {
		Kept
		Drive bool `json:"drive"`
	} `json:"items"`
	Own []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Archived bool   `json:"archived"`
	} `json:"only_here"`
}

func (h *Hub) binned(ctx context.Context) (Bin, error) {
	v := Bin{Items: []Kept{}, Not: []string{}}
	if folders := suite.ShootFolders(h.Dir); len(folders) > 0 {
		v.Free, v.Total, _ = suite.Space(folders[0])
	}
	away, err := h.running().Away()
	if err != nil {
		return v, err
	}
	own, err := h.ownBin()
	if err != nil {
		return v, err
	}
	names := h.namesHere()
	ids := []string{}
	for _, a := range away {
		ids = append(ids, a.Recordings...)
	}
	about, _ := h.clips(ctx, object{"recordings": ids})
	for _, a := range away {
		k := Kept{thing: thing{Kind: a.Kind, ID: a.ID}, Name: a.Name, State: a.State, At: a.At, In: a.In, Recordings: len(a.Recordings), Parts: a.Parts}
		if a.State == projects.Deleted && own.Gone[k.key()] >= a.At {
			continue
		}
		if a.Kind == "recording" {
			k.Name = cmp.Or(names[a.ID], a.Name, "A recording")
		}
		for _, id := range a.Recordings {
			if c, ok := about.Recordings[id]; ok {
				k.add(c)
			} else if _, here := names[id]; here {
				k.add(clip{}) // PiPrompter is closed, or it was copied in by hand: here, with no other copy known of
			}
		}
		v.Items = append(v.Items, k)
	}
	apps := h.Apps(ctx)
	if a, _ := find(apps, thePrompter); a.Installed {
		var theirs theirBin
		if err := h.app(ctx, thePrompter, "GET", "/bin", nil, &theirs); err != nil {
			v.Not = append(v.Not, "Scripts aren’t shown. "+plainRefusal(err).Error())
		}
		for _, k := range theirs.Items {
			k.App = thePrompter
			if k.Kind == "recording" {
				k.Recordings, k.Here = 1, 1
			}
			if k.Here = max(k.Here, k.Recordings); !k.Drive {
				k.Only = k.Recordings
			}
			if k.Kind == "clip" {
				k.Here, k.Only = 1, 1 // nobody knows whether the camera's card still has it
			}
			v.Items = append(v.Items, k.Kept)
		}
		for _, p := range theirs.Own {
			state := "prompter"
			if p.Archived {
				state = projects.Archived
			}
			k := Kept{thing: thing{"project", thePrompter, p.ID}, Name: p.Name, State: state}
			if p.Archived { // it can be deleted from here, so what is in it is said
				its, _ := h.clips(ctx, object{"projects": []string{p.ID}})
				k.Recordings, k.Scripts = len(its.Recordings), len(its.Scripts)
				for _, c := range its.Recordings {
					k.add(c)
				}
			}
			v.Items = append(v.Items, k)
		}
	}
	if a, _ := find(apps, cameras); a.Installed {
		var got removedSetups
		if err := h.app(ctx, cameras, "GET", "/api/removed", nil, &got); err != nil {
			v.Not = append(v.Not, "Looks and scenes aren’t shown. "+plainRefusal(err).Error())
		}
		for _, x := range got.Removed {
			v.Items = append(v.Items, Kept{thing: thing{x.Kind, cameras, x.ID}, Name: x.Name, State: cmp.Or(x.State, projects.Deleted), At: x.At, In: x.Project})
		}
	}
	slices.SortStableFunc(v.Items, func(a, b Kept) int { return cmp.Compare(b.At, a.At) })
	return v, nil
}

type aboutClips struct {
	Recordings map[string]clip `json:"recordings"`
	Scripts    []string        `json:"scripts"`
}

// clips asks PiPrompter about recordings, by either id: the room each takes here and whether it is on Google Drive.
func (h *Hub) clips(ctx context.Context, ask object) (aboutClips, error) {
	var got aboutClips
	err := h.app(ctx, thePrompter, "POST", "/bin/about", ask, &got)
	return got, err
}

// goes is what would go with something. With PiPrompter closed it can't say how long or how big the recordings are.
func (h *Hub) goes(ctx context.Context, t thing) (Goes, error) {
	v, ask := Goes{Scripts: []string{}}, object{}
	switch {
	case t.App == thePrompter && t.Kind == "project":
		theirs := h.theirProjects(ctx)
		i := slices.IndexFunc(theirs, func(p theirProject) bool { return p.ID == t.ID })
		if i < 0 {
			return h.goesFromBin(ctx, t)
		}
		v.Name = theirs[i].Name
		ask["projects"] = []string{t.ID}
	case t.App == thePrompter && t.Kind == "recording":
		ask["recordings"] = []string{t.ID}
	case t.App != "" || t.Kind == "script":
		return h.goesFromBin(ctx, t)
	default:
		a, err := h.running().Would(t.Kind, t.ID)
		if err != nil {
			s, ok := h.shootOf(t.ID)
			if t.Kind != "recording" || !ok {
				return v, err
			}
			a = projects.Away{Name: s.Name, Recordings: []string{t.ID}}
		}
		v.Name, v.Recordings = a.Name, len(a.Recordings)
		if s, ok := h.shootOf(t.ID); ok && t.Kind == "recording" {
			v.Name = s.Name
		}
		ask["recordings"] = a.Recordings
		switch {
		case t.Kind == "project":
			ask["projects"] = []string{t.ID}
		case a.Script != nil:
			ask["parts"] = []object{{"id": t.ID, "script": a.Script}}
		}
	}
	about, err := h.clips(ctx, ask)
	if t.App != "" {
		if err != nil {
			return v, err
		}
		v.Recordings = len(about.Recordings)
	} else if asked, _ := ask["recordings"].([]string); len(asked) > 0 {
		names := h.namesHere()
		for _, id := range asked {
			_, known := about.Recordings[id]
			if _, here := names[id]; here && !known {
				v.add(clip{})
			}
		}
	}
	for _, c := range about.Recordings {
		v.add(c)
		v.hold(c)
		if t.Kind == "recording" {
			v.Name = cmp.Or(v.Name, c.Name)
		}
	}
	if about.Scripts != nil {
		v.Scripts = about.Scripts
	}
	return v, nil
}

func (h *Hub) goesFromBin(ctx context.Context, t thing) (Goes, error) {
	list, err := h.binned(ctx)
	if err != nil {
		return Goes{}, err
	}
	for _, k := range list.Items {
		if k.thing == t {
			return Goes{Name: k.Name, Recordings: k.Recordings, Scripts: make([]string, k.Scripts), Sizes: k.Sizes}, nil
		}
	}
	return Goes{Scripts: []string{}}, projects.ErrGone
}

// namesHere is the recordings whose folder is on this machine, by id.
func (h *Hub) namesHere() map[string]string {
	names := map[string]string{}
	for _, s := range h.recordings() {
		names[projects.ID(s)] = s.Name
	}
	return names
}

func (h *Hub) shootOf(id string) (shoots.Shoot, bool) {
	list := h.recordings()
	i := slices.IndexFunc(list, func(s shoots.Shoot) bool { return projects.ID(s) == id })
	if i < 0 {
		return shoots.Shoot{}, false
	}
	return list[i], true
}

// inside is what goes with something, in words: "6 recordings (48 minutes) and 3 scripts". "" for nothing.
func (g Goes) inside() string {
	parts := []string{}
	if n := g.Recordings; n > 0 {
		s := plural(n, "recording")
		if g.Seconds > 0 {
			s += " (" + long(g.Seconds) + ")"
		}
		parts = append(parts, s)
	}
	if n := len(g.Scripts); n > 0 {
		parts = append(parts, plural(n, "script"))
	}
	return strings.Join(parts, " and ")
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func long(seconds int64) string {
	if seconds < 60 {
		return plural(int(seconds), "second")
	}
	return plural(int((seconds+30)/60), "minute")
}

// ---- Doing it

// binDo does what a person said on the page.
func (h *Hub) binDo(ctx context.Context, do string, t thing) (any, error) {
	switch do {
	case "forever":
		return h.forever(ctx, t)
	case "empty":
		return h.emptyOut(ctx, projects.Deleted)
	case "clear":
		return h.emptyOut(ctx, projects.Archived)
	}
	back, err := h.put(ctx, do, t)
	return struct {
		Back thing `json:"back"` // what to restore it by
	}{back}, err
}

// put archives, deletes or restores something. It gives what it is known by from then on.
func (h *Hub) put(ctx context.Context, do string, t thing) (thing, error) {
	to, ok := map[string]string{"archive": projects.Archived, "delete": projects.Deleted, "restore": ""}[do]
	if !ok {
		return t, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	switch t.App {
	case thePrompter:
		var got struct {
			ID string `json:"id"`
		}
		err := h.app(ctx, thePrompter, "POST", "/bin", object{"do": do, "kind": t.Kind, "id": t.ID}, &got)
		if t.Kind == "script" && do != "restore" {
			t.ID = cmp.Or(got.ID, t.ID)
		}
		return t, err
	case cameras:
		return h.putSetup(ctx, do, t)
	case "":
	default:
		return t, projects.ErrGone
	}
	var shoot *shoots.Shoot
	if s, ok := h.shootOf(t.ID); ok && t.Kind == "recording" {
		shoot = &s
	}
	if to != "" {
		if err := h.inUse(ctx, do, t); err != nil {
			return t, err
		}
	}
	err := h.running().Mark(t.Kind, t.ID, to, shoot)
	h.orderChanged(err)
	return t, err
}

// inUse refuses for something that is being recorded. Work on a recording never stops it being deleted: PiPrompter stops
// that, and carries on with it if the recording is restored. It does stop it being archived, as it would then never be done:
// those of an archived project are, as they are still listed in PiPrompter.
func (h *Hub) inUse(ctx context.Context, do string, t thing) error {
	v, err := h.running().Look(nil)
	if err != nil {
		return err
	}
	if f := v.Filming; f != nil && (t.Kind == "project" && f.Project == t.ID || t.Kind == "part" && f.Part == t.ID) {
		if err := h.quiet(ctx); err != nil {
			return problem(http.StatusConflict, "It's being recorded now. Stop the recording first.")
		}
	}
	g, err := h.goes(ctx, t)
	switch {
	case err != nil:
		return nil
	case g.Busy != "":
		return problem(http.StatusConflict, "%s", g.Busy)
	case do == "archive" && t.Kind != "project" && len(g.Doing) > 0:
		return problem(http.StatusConflict, "%s. Archive it when that's done.", strings.Join(g.Doing, ". "))
	}
	return nil
}

// putSetup is put for a look or a scene, which has another id once it is deleted.
func (h *Hub) putSetup(ctx context.Context, do string, t thing) (thing, error) {
	list, ok := map[string]string{"look": "/api/looks/", "scene": "/api/scenes/"}[t.Kind]
	if !ok {
		return t, projects.ErrGone
	}
	if do == "restore" {
		return t, h.app(ctx, cameras, "POST", "/api/removed/"+url.PathEscape(t.ID)+"/restore", object{}, nil)
	}
	var there removedSetups
	if err := h.app(ctx, cameras, "GET", "/api/removed", nil, &there); err != nil {
		return t, err // an older one would delete it with nothing to restore
	}
	state := map[string]string{"archive": projects.Archived, "delete": projects.Deleted}[do]
	if slices.ContainsFunc(there.Removed, func(x removedSetup) bool { return x.ID == t.ID }) { // from the Archive to the bin, or the other way
		return t, h.app(ctx, cameras, "POST", "/api/removed/"+url.PathEscape(t.ID)+"/state", object{"state": state}, nil)
	}
	var got setupUndo
	err := h.app(ctx, cameras, "DELETE", list+url.PathEscape(t.ID), nil, &got)
	if err == nil && state == projects.Archived {
		if err = h.app(ctx, cameras, "POST", "/api/removed/"+url.PathEscape(got.Undo)+"/state", object{"state": state}, nil); err != nil {
			h.app(ctx, cameras, "POST", "/api/removed/"+url.PathEscape(got.Undo)+"/restore", object{}, nil) // one with no Archive: as it was
			return t, err
		}
	}
	t.ID = cmp.Or(got.Undo, t.ID)
	return t, err
}

type removedSetups struct {
	Removed []removedSetup `json:"removed"`
}

type removedSetup struct {
	ID, Kind, Name, Project, State string
	At                             int64
}

// Gone is what came of deleting something permanently.
type Gone struct {
	Deleted int      `json:"deleted"` // how many things
	Freed   int64    `json:"freed"`
	Left    []string `json:"left"` // folders that something was left in, as it wasn't the apps' own, and what: "D:/Bikes (Premiere/Mine.prproj)"
	Not     []string `json:"not"`  // what couldn't be deleted, and why
}

// forever removes something in the recycle bin from this machine. A linked machine has its own.
func (h *Hub) forever(ctx context.Context, t thing) (Gone, error) {
	v := Gone{Left: []string{}, Not: []string{}}
	took := func(kind, id string) error {
		var got struct {
			Freed  int64    `json:"freed"`
			Left   []string `json:"left"`
			Folder string   `json:"folder"`
		}
		err := h.app(ctx, thePrompter, "POST", "/bin", object{"do": "forever", "kind": kind, "id": id}, &got)
		if v.Freed += got.Freed; err == nil && got.Folder != "" {
			v.Left = append(v.Left, got.Folder+some(got.Left))
		}
		return err
	}
	var err error
	switch t.App {
	case thePrompter:
		err = took(t.Kind, t.ID)
	case cameras:
		err = h.app(ctx, cameras, "DELETE", "/api/removed/"+url.PathEscape(t.ID), nil, nil)
	case "":
		err = h.studioForever(ctx, t, &v, took)
	default:
		err = projects.ErrGone
	}
	if err == nil {
		v.Deleted = 1
	}
	return v, err
}

func (h *Hub) studioForever(ctx context.Context, t thing, v *Gone, took func(kind, id string) error) error {
	away, err := h.running().Away()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(away, func(a projects.Away) bool { return a.Kind == t.Kind && a.ID == t.ID && a.State == projects.Deleted })
	if i < 0 {
		return problem(http.StatusConflict, "It isn't in the recycle bin.")
	}
	a := away[i]
	prompter, _ := find(h.Apps(ctx), thePrompter)
	if bare := t.Kind == "part" && a.Script == nil && len(a.Recordings) == 0; prompter.Installed && !bare {
		// It is told first, as it only removes what it knows is deleted
		h.tellPrompter(ctx)
		about, err := h.clips(ctx, object{"recordings": a.Recordings})
		if err != nil {
			return err
		}
		for _, id := range a.Recordings {
			if _, here := about.Recordings[id]; here {
				if err := took("recording", id); err != nil {
					return err
				}
			} else if s, ok := h.shootOf(id); ok {
				v.Left = append(v.Left, s.Dir) // copied here by hand, so it is the person's own
			}
		}
		if t.Kind != "recording" {
			if err := took(t.Kind, t.ID); err != nil && !strings.Contains(err.Error(), "isn't in the recycle bin") {
				return err
			}
		}
	} else {
		for _, id := range a.Recordings {
			if s, ok := h.shootOf(id); ok {
				v.Left = append(v.Left, s.Dir)
			}
		}
	}
	return h.changeOwnBin(func(b *ownBin) { b.Gone[t.key()] = max(a.At, time.Now().UnixMilli()) })
}

// some is the first few files that were left in a folder: " (Premiere/Mine.prproj, notes.txt and 3 more)".
func some(files []string) string {
	const say = 3
	switch n := len(files); {
	case n == 0:
		return ""
	case n > say:
		return fmt.Sprintf(" (%s and %d more)", strings.Join(files[:say], ", "), n-say)
	}
	return " (" + strings.Join(files, ", ") + ")"
}

// clearOut removes something from this machine for good, from the recycle bin or straight from the Archive.
func (h *Hub) clearOut(ctx context.Context, k Kept) (Gone, error) {
	t := k.thing
	if k.State == projects.Archived {
		var err error
		if t, err = h.put(ctx, "delete", t); err != nil {
			return Gone{Left: []string{}, Not: []string{}}, err
		}
	}
	return h.forever(ctx, t)
}

// emptyOut deletes everything in the recycle bin or the Archive permanently, and goes on past what can't be.
func (h *Hub) emptyOut(ctx context.Context, state string) (Gone, error) {
	all := Gone{Left: []string{}, Not: []string{}}
	list, err := h.binned(ctx)
	if err != nil {
		return all, err
	}
	for _, k := range slices.Backward(list.Items) { // the oldest first
		if k.State != state {
			continue
		}
		v, err := h.clearOut(ctx, k)
		all.add(k, v, err)
	}
	return all, nil
}

func (g *Gone) add(k Kept, v Gone, err error) {
	g.Freed += v.Freed
	g.Left = append(g.Left, v.Left...)
	if g.Deleted += v.Deleted; err != nil {
		g.Not = append(g.Not, k.Name+": "+plainRefusal(projectProblem(err)).Error())
	}
}

// theirRecording is a recording by any id an AI may have for it: Studio's own, or the prompter's.
func (h *Hub) theirRecording(ctx context.Context, id string) (thing, error) {
	if s, ok := h.shootOf(id); ok {
		return thing{Kind: "recording", ID: projects.ID(s)}, nil
	}
	for dir, stamp := range h.stamps(ctx) {
		if stamp == id {
			for _, s := range h.recordings() {
				if filepath.Clean(s.Dir) == dir {
					return thing{Kind: "recording", ID: projects.ID(s)}, nil
				}
			}
		}
	}
	about, err := h.clips(ctx, object{"recordings": []string{id}})
	if err != nil {
		return thing{}, err
	}
	if len(about.Recordings) == 0 {
		if _, err := h.running().Would("recording", id); err == nil {
			return thing{Kind: "recording", ID: id}, nil // its drive isn't plugged in
		}
		return thing{}, mcp.Refusal("There's no recording with the id " + short(id, 60) + ". list_projects and list_sessions give them.")
	}
	return thing{"recording", thePrompter, id}, nil
}
