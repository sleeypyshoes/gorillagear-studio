package hub

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/postiz"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The Editor page: how an edit is getting on in the person's own app, the
// videos that come out of it, and their words. An AI fills it in as it works
// (editor_tools.go), and so can the person. Nothing here is ever published:
// Premiere makes the files, and the person uploads them, or finishes the drafts
// that were sent to their Postiz (postiz.go).

const (
	editorAt     = "/api/editor"
	seenFor      = 15 * time.Second // how long what is open in Premiere is believed
	eachLook     = 2 * time.Second  // at a video that is being made
	sureAfter    = 15               // looks at a file that has stopped growing, when Media Encoder doesn't say it is done
	lostAfter    = 60               // looks with no word of it at all
	mostLanes    = 16
	mostPiecesIn = 400
	apart        = 0.05 // seconds: pieces closer than this are drawn as one
)

type editing struct {
	busy    atomic.Bool // a change is being made in Premiere right now
	drawing atomic.Bool // the lanes are being read
	redraw  atomic.Bool // and have to be once more
	making  sync.Mutex  // one lot of videos at a time

	bringMu sync.Mutex
	bring   *bringing // the last edit that was opened in Premiere
	// The timelines in shoots' own projects that were given subtitles, by the project's file. Until it is saved they are only in Premiere
	captions map[string][]string

	mu     sync.Mutex
	asking bool
	at     time.Time
	open   openInPremiere
}

// openInPremiere is what was open there when somebody last looked.
type openInPremiere struct {
	Name      string         `json:"name,omitempty"`
	Path      string         `json:"path,omitempty"`
	Problem   string         `json:"problem,omitempty"`
	Looked    bool           `json:"looked"`
	Timelines []openTimeline `json:"timelines,omitempty"`
}

type openTimeline struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

func (s *editing) saw(p premiere.Project, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at, s.asking = time.Now(), false
	s.open = openInPremiere{Looked: true, Name: strings.TrimSuffix(p.Name, ".prproj"), Path: p.Path}
	switch {
	case err != nil:
		s.open.Problem = sentence(premiereSays(err))
	case p.Path == "":
		s.open.Problem = "Open your project in Premiere, or save it if it’s a new one."
	}
	for _, t := range p.Timelines {
		s.open.Timelines = append(s.open.Timelines, openTimeline{t.ID, t.Name, t.Length})
	}
}

// inPremiere says what is open there without waiting for it: Premiere can take
// a while to answer. The next look has the answer.
func (h *Hub) inPremiere() openInPremiere {
	s := &h.edit
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.asking && time.Since(s.at) > seenFor && !s.busy.Load() {
		s.asking = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s.saw(h.premiere.Project(ctx))
		}()
	}
	return s.open
}

type editorState struct {
	Machine  string `json:"machine"`
	Other    bool   `json:"other,omitempty"` // it is the linked machine's
	Premiere struct {
		Installed bool            `json:"installed"`
		On        bool            `json:"on"`
		Open      *openInPremiere `json:"open,omitempty"`
		Edit      *openState      `json:"edit,omitempty"` // of the edit on the page
	} `json:"premiere"`
	Helpers  []editorHelper  `json:"helpers"`
	Projects []editorProject `json:"projects"`
	Edits    []edits.Named   `json:"edits"`
	Now      *edits.Edit     `json:"now"`
	Busy     bool            `json:"busy"`   // something is being changed in Premiere this moment
	Folder   bool            `json:"folder"` // the page can open folders here
	Places   []string        `json:"places"`
	Postiz   postizState     `json:"postiz"`
	At       int64           `json:"at"`
}

type editorHelper struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Can  string `json:"can"`
}

type editorProject struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Parts  int    `json:"parts"`
	Synced bool   `json:"synced"`
}

func (h *Hub) editorState(r *http.Request) editorState {
	st := editorState{Machine: h.Machine, Helpers: []editorHelper{}, Projects: []editorProject{}, Edits: h.edits.List(), Busy: h.edit.busy.Load(),
		Folder: h.showsFolders(r), Places: edits.Places, Postiz: h.postizState(r), At: time.Now().UnixMilli()}
	st.Premiere.Installed, st.Premiere.On = h.premiere.Installed(), h.premiere.On()
	if c, err := h.connections().Settings(); err == nil && c.On {
		for _, a := range c.AIs {
			st.Helpers = append(st.Helpers, editorHelper{a.ID, a.Name, a.Can})
		}
	}
	if e, ok := h.edits.Now(); ok {
		if e.App == edits.Premiere && st.Premiere.On {
			st.Premiere.Edit = h.openState(e)
		}
		// Where things are on this machine is nobody else's business.
		if e.File != "" {
			e.File = filepath.Base(e.File)
		}
		for i := range e.Videos {
			v := &e.Videos[i]
			if v.File != "" {
				v.File = filepath.Base(v.File)
			}
			if v.XML != "" {
				v.XML = filepath.Base(v.XML)
			}
		}
		st.Now = &e
		if e.App != edits.Premiere || e.Helper != "" {
			return st // nothing on the page needs to know what is open there
		}
	} else if v, err := h.running().Look(h.recordings()); err == nil {
		for _, p := range v.Projects {
			if !p.Archived {
				st.Projects = append(st.Projects, editorProject{p.ID, p.Name, len(p.Parts), p.Edit != nil})
			}
		}
	}
	if st.Premiere.On {
		open := h.inPremiere()
		if open.Path != "" {
			open.Path = filepath.Base(open.Path)
		}
		st.Premiere.Open = &open
	}
	return st
}

// editorHere says whether edits are kept on this machine. A Pi with no Premiere
// and no edits shows the linked machine's.
func (h *Hub) editorHere() bool {
	return h.snapshot().Link == "" || h.premiere.Installed() || len(h.edits.List()) > 0
}

type editorAsk struct {
	Do      string      `json:"do"`
	Edit    string      `json:"edit"`
	Video   string      `json:"video"`
	Before  string      `json:"before"` // put it back before this one
	Machine string      `json:"machine"`
	Project string      `json:"project"` // one of Studio's
	Open    bool        `json:"open"`    // or the one open in Premiere
	Name    string      `json:"name"`
	App     string      `json:"app"`
	Helper  string      `json:"helper"`
	Kind    string      `json:"kind"`
	Step    string      `json:"step"`
	On      bool        `json:"on"`
	Post    *edits.Post `json:"post"`

	Timeline string `json:"timeline"`
	Place    string `json:"place"`
	Channel  string `json:"channel"` // of Postiz
}

type editorSaid struct {
	Say    string `json:"say,omitempty"`
	URL    string `json:"url,omitempty"`
	Report bool   `json:"report,omitempty"`
	Video  string `json:"video,omitempty"` // the one that was made
}

func (h *Hub) editorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+editorAt, func(w http.ResponseWriter, r *http.Request) {
		if !h.editorHere() {
			var theirs editorState
			ctx, cancel := context.WithTimeout(r.Context(), linkTimeout)
			defer cancel()
			if err := h.other(ctx, "GET", editorAt, nil, &theirs); err == nil && (theirs.Premiere.Installed || len(theirs.Edits) > 0) {
				theirs.Other, theirs.Folder, theirs.Postiz.Here = true, false, false
				answer(w, theirs, nil)
				return
			}
		}
		answer(w, h.editorState(r), nil)
	})
	mux.HandleFunc("POST "+editorAt, func(w http.ResponseWriter, r *http.Request) {
		var ask editorAsk
		err := body(r, &ask)
		var said editorSaid
		if err == nil && ask.Machine == "other" {
			ask.Machine = ""
			err = h.other(r.Context(), "POST", editorAt, ask, &said)
		} else if err == nil {
			said, err = h.editorDo(r, ask)
		}
		answer(w, said, editorProblem(err))
	})
	mux.HandleFunc("POST "+editorAt+"/postiz", func(w http.ResponseWriter, r *http.Request) {
		err := mayChangeAI(r)
		if err == nil {
			err = h.linkPostiz(r)
		}
		answer(w, struct{}{}, editorProblem(err))
	})
	mux.HandleFunc("GET "+editorAt+"/picture/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !plainID.MatchString(id) || !isThere(h.pictureOf(id)) {
			answer(w, nil, problem(http.StatusNotFound, "There's no picture."))
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeFile(w, r, h.pictureOf(id))
	})
}

var plainID = regexp.MustCompile(`^[a-z0-9]{12}$`)

func (h *Hub) pictureOf(id string) string { return filepath.Join(h.Dir, "editor pictures", id+".jpg") }

// editorProblem puts what went wrong in words for the page.
func editorProblem(err error) error {
	var p edits.Problem
	var known Problem
	var theirs postiz.Problem
	switch {
	case err == nil || errors.As(err, &known):
		return err
	case errors.As(err, &p):
		return problem(http.StatusConflict, "%s", string(p))
	case errors.As(err, &theirs):
		return problem(http.StatusConflict, "%s", string(theirs))
	case errors.Is(err, premiere.ErrLocked):
		return problem(http.StatusConflict, "An earlier change in Premiere went wrong, so nothing more can be done there yet. Ask your AI what happened: it can ask you to carry on.")
	}
	var said premiere.Failed
	if errors.As(err, &said) && said.Quiet() || errors.Is(err, context.DeadlineExceeded) {
		_, why := silence()
		return problem(http.StatusBadGateway, "%s", why)
	}
	if said != "" || errors.Is(err, premiere.ErrStopped) || errors.Is(err, premiere.ErrMissing) || errors.Is(err, premiere.ErrNoNode) {
		return problem(http.StatusBadGateway, "%s", premiereSays(err).Error())
	}
	return saved(err)
}

const answerIn = 20 * time.Second // Premiere, when somebody is waiting for a button

const busyNow = "Something is being changed in Premiere right now. Try again in a minute."

// inPremiereAlone does something in Premiere while nothing else is changed there.
func (h *Hub) inPremiereAlone(ctx context.Context, e edits.Edit, do func(context.Context, premiere.Project) error) error {
	if !h.premiere.On() {
		return edits.Problem("Editing in Premiere is switched off. It’s in Settings, under Accounts and AI.")
	}
	if !h.editing.TryLock() {
		return edits.Problem(busyNow)
	}
	defer h.editing.Unlock()
	if !h.premiere.Running() {
		_, why := silence()
		return edits.Problem(why)
	}
	h.edit.busy.Store(true)
	defer h.edit.busy.Store(false)
	soon, cancel := context.WithTimeout(ctx, answerIn)
	p, err := h.premiere.Project(soon)
	cancel()
	if err != nil {
		return err
	}
	if p.Path == "" || p.Path != e.File {
		return edits.Problem("Open “" + strings.TrimSuffix(filepath.Base(e.File), ".prproj") + "” in Premiere first.")
	}
	return do(ctx, p)
}

func (h *Hub) editorDo(r *http.Request, ask editorAsk) (said editorSaid, err error) {
	now := time.Now()
	switch ask.Do {
	case "start":
		return said, h.editorStart(r.Context(), ask)
	case "show":
		return said, h.edits.Show(ask.Edit)
	}
	e, ok := h.edits.Get(ask.Edit)
	if !ok {
		return said, edits.Problem("That edit isn’t there any more.")
	}
	change := func(do func(*edits.Edit) error) error { return h.edits.Change(e.ID, do) }
	video := func(do func(*edits.Edit, *edits.Video) error) error {
		return change(func(e *edits.Edit) error {
			v := e.Video(ask.Video)
			if v == nil {
				return edits.Problem("That video isn’t on the list any more.")
			}
			return do(e, v)
		})
	}
	v := e.Video(ask.Video)
	switch ask.Do {
	case "pause":
		return said, change(func(e *edits.Edit) error {
			if !e.Paused {
				e.Pause(true)
				e.Did("", "Stopped, to work on it by hand", now)
			}
			return nil
		})
	case "resume":
		err := change(func(e *edits.Edit) error {
			if e.Paused {
				e.Pause(false)
				e.Did("", "Carried on", now)
			}
			return nil
		})
		if err == nil && e.File != "" && h.premiere.On() {
			go h.lookAgain(context.WithoutCancel(r.Context()), e.ID)
		}
		return said, err
	case "look":
		said.Say, err = h.lookAgain(r.Context(), e.ID)
		return said, err
	case "step":
		state := ""
		if ask.On {
			state = edits.Done
		}
		return said, change(func(e *edits.Edit) error { return e.Work(ask.Step, state, "", now) })
	case "ready":
		return said, change(func(e *edits.Edit) error {
			if e.Ready = ask.On; ask.On {
				e.Finish()
			}
			return nil
		})
	case "add":
		name, seconds := ask.Name, 0.0
		if ask.Timeline != "" {
			t, err := h.timelineIn(r.Context(), e, ask.Timeline)
			if err != nil {
				return said, err
			}
			name, seconds = t.Name, t.Length
		}
		err := change(func(e *edits.Edit) error { _, err := e.Add(ask.Kind, name, ask.Timeline, seconds); return err })
		if err == nil && ask.Timeline != "" {
			h.redraw(e.ID)
		}
		return said, err
	case "drop":
		return said, change(func(e *edits.Edit) error { return e.Drop(ask.Video) })
	case "back":
		return said, change(func(e *edits.Edit) error { return e.Back(ask.Video, ask.Before) })
	case "rename":
		return said, change(func(e *edits.Edit) error { return e.Rename(ask.Video, ask.Name) })
	case "another":
		return said, change(func(e *edits.Edit) error {
			n, err := e.Another(ask.Video)
			if err == nil {
				said.Video = n.ID
			}
			return err
		})
	case "play": // its finished file, in whatever plays videos on this machine
		if v == nil || v.File == "" || !isThere(v.File) {
			return said, edits.Problem("Its finished file isn’t here any more. Make it again.")
		}
		if !h.showsFolders(r) {
			return said, problem(http.StatusConflict, "It only plays on the machine it's on.")
		}
		at, err := h.showFolder(v.File)
		said.URL = at.URL
		return said, err
	case "write":
		if ask.Post == nil {
			return said, problem(http.StatusBadRequest, "That wasn't understood.")
		}
		return said, video(func(_ *edits.Edit, v *edits.Video) error { return v.Write(*ask.Post, "", true) })
	case "approve":
		return said, video(func(_ *edits.Edit, v *edits.Video) error {
			if ask.Post != nil { // the words that are on the page: what is approved is what was seen
				if err := v.Write(*ask.Post, "", true); err != nil {
					return err
				}
			}
			return v.Approve(ask.On, now)
		})
	case "posted":
		return said, video(func(_ *edits.Edit, v *edits.Video) error {
			if v.Posted = 0; ask.On {
				v.Posted = now.UnixMilli()
			}
			return nil
		})
	case "premiere":
		if e.App != edits.Premiere {
			return said, edits.Problem("Studio can’t open that app’s projects.")
		}
		_, err := h.bring(bringAsk{project: e.Project, edit: e.ID, again: ask.On}, nil)
		return said, err
	case "make":
		return said, h.makeVideos(e)
	case "channel":
		return said, h.choosePostiz(ask.Place, ask.Channel)
	case "send":
		return said, h.sendDrafts(r.Context(), e, ask.Video)
	case "folder":
		folder, err := h.finishedFolder(e)
		if err != nil {
			return said, err
		}
		if !h.showsFolders(r) {
			return said, problem(http.StatusConflict, "The folder only opens on the machine it's on.")
		}
		at, err := h.showFolder(folder)
		said.URL = at.URL
		return said, err
	case "xml", "open":
		if v == nil || v.Timeline == "" || e.App != edits.Premiere {
			return said, edits.Problem("That one isn’t a timeline in Premiere.")
		}
		if ask.Do == "open" { // Premiere may have to start, so the page is told how it goes
			_, err := h.bring(bringAsk{edit: e.ID, video: v.ID, timeline: v.Timeline}, nil)
			return said, err
		}
		err := h.inPremiereAlone(r.Context(), e, func(ctx context.Context, _ premiere.Project) error {
			said.Report, err = h.writeXML(ctx, e, *v)
			return err
		})
		if err == nil {
			said.Say = "It’s in the project’s Finished folder"
		}
		return said, err
	}
	return said, problem(http.StatusBadRequest, "That wasn't understood.")
}

func (h *Hub) editorStart(ctx context.Context, ask editorAsk) error {
	n := edits.Edit{App: ask.App}
	if ask.Helper != "" {
		c, err := h.connections().Settings()
		if err != nil {
			return err
		}
		for _, a := range c.AIs {
			if a.ID == ask.Helper {
				n.Helper, n.Named = a.ID, a.Name
			}
		}
		if n.Helper == "" {
			return edits.Problem("That AI isn’t connected any more.")
		}
	}
	if ask.App == edits.Premiere && h.premiere.On() {
		if ask.Open {
			p, err := h.premiere.Project(ctx)
			if err != nil {
				return err
			}
			n.File, n.Name = p.Path, strings.TrimSuffix(p.Name, ".prproj")
		}
	}
	if ask.Open && n.File == "" {
		return edits.Problem("No saved project is open in Premiere. Open it first.")
	}
	if ask.Project != "" {
		p, err := h.shownProject(ask.Project)
		if err != nil {
			return err
		}
		n.Project, n.Name = p.ID, p.Name
	}
	_, err := h.edits.Start(n)
	return err
}

func (h *Hub) shownProject(id string) (projects.Shown, error) {
	v, err := h.running().Look(h.recordings())
	if err != nil {
		return projects.Shown{}, projectProblem(err)
	}
	if i := slices.IndexFunc(v.Projects, func(p projects.Shown) bool { return p.ID == id }); i >= 0 {
		return v.Projects[i], nil
	}
	return projects.Shown{}, edits.Problem("That project isn’t there any more.")
}

// timelineIn finds a timeline of the project that this edit is of. An edit that
// was started before the project was opened takes the one that is open now.
func (h *Hub) timelineIn(ctx context.Context, e edits.Edit, id string) (premiere.Timeline, error) {
	p, err := h.premiere.Project(ctx)
	if err != nil {
		return premiere.Timeline{}, err
	}
	if e.File == "" && p.Path != "" {
		if err := h.edits.Change(e.ID, func(e *edits.Edit) error { e.File = p.Path; return nil }); err != nil {
			return premiere.Timeline{}, err
		}
		e.File = p.Path
	}
	i := slices.IndexFunc(p.Timelines, func(t premiere.Timeline) bool { return t.ID == id })
	if i < 0 || p.Path != e.File {
		return premiere.Timeline{}, edits.Problem("That timeline isn’t in the project that’s open in Premiere.")
	}
	return p.Timelines[i], nil
}

// ---- What is in Premiere now

// lookAgain reads the timelines, and says what is different.
func (h *Hub) lookAgain(ctx context.Context, id string) (string, error) {
	e, _ := h.edits.Get(id)
	if e.App != edits.Premiere {
		return "", edits.Problem("Studio can’t see into that app.")
	}
	changed := []string{}
	err := h.inPremiereAlone(ctx, e, func(ctx context.Context, p premiere.Project) error {
		h.edit.saw(p, nil)
		return h.edits.Change(id, func(e *edits.Edit) error {
			for i := range e.Videos {
				v := &e.Videos[i]
				if v.Timeline == "" {
					continue
				}
				n := slices.IndexFunc(p.Timelines, func(t premiere.Timeline) bool { return t.ID == v.Timeline })
				if v.Gone = n < 0; v.Gone {
					changed = append(changed, "“"+v.Name+"” isn’t in the project any more.")
					continue
				}
				t := p.Timelines[n]
				if by := t.Length - v.Seconds; by > apart || by < -apart {
					how := "longer"
					if by < 0 {
						by, how = -by, "shorter"
					}
					changed = append(changed, fmt.Sprintf("“%s” is %s %s now.", v.Name, longWords(by), how))
					v.Seconds = t.Length
					v.Aged()
				}
				if t.Name != "" && t.Name != v.Name && v.Kind == edits.Short {
					v.Name = short(t.Name, 80)
				}
			}
			return nil
		})
	})
	if err != nil {
		return "", err
	}
	h.redraw(id)
	if len(changed) == 0 {
		return "Looked. They’re all as long as they were.", nil
	}
	return "Looked. " + strings.Join(changed, " "), nil
}

// longWords is a length to say: 0.4 seconds, 3 seconds, 2 minutes 5 seconds.
func longWords(s float64) string {
	of := func(n int, what string) string {
		if n != 1 {
			what += "s"
		}
		return fmt.Sprintf("%d %s", n, what)
	}
	whole := int(s + 0.5)
	switch {
	case s < 0.95:
		return fmt.Sprintf("%.1f seconds", s)
	case whole < 60:
		return of(whole, "second")
	case whole%60 == 0:
		return of(whole/60, "minute")
	}
	return of(whole/60, "minute") + " " + of(whole%60, "second")
}

// clock is a time on a timeline: 0:16, 24:10, 1:02:03.
func clock(s float64) string {
	n := int(s + 0.5)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

// redraw reads the long video's timeline again, in its own time.
func (h *Hub) redraw(id string) {
	h.edit.redraw.Store(true)
	if !h.edit.drawing.CompareAndSwap(false, true) {
		return // whoever is at it goes round once more
	}
	go func() {
		defer h.edit.drawing.Store(false)
		for h.edit.redraw.Swap(false) {
			e, ok := h.edits.Get(id)
			v := e.Long()
			if !ok || v == nil || v.Timeline == "" || !h.premiere.On() {
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			tracks, err := h.premiere.Tracks(ctx, v.Timeline, false)
			var p premiere.Project
			if err == nil {
				p, err = h.premiere.Project(ctx)
			}
			cancel()
			if err != nil {
				log.Print("The timeline couldn't be drawn: ", err)
				return
			}
			h.edits.Change(id, func(e *edits.Edit) error { e.Lanes = lanes(tracks, p.Timelines); return nil })
		}
	}()
}

// lanes draws a timeline's tracks from the top down, as Premiere shows them, by the names they have there. Ones with nothing on
// them are left out.
func lanes(tracks []premiere.Track, all []premiere.Timeline) []edits.Lane {
	tracks = slices.DeleteFunc(slices.Clone(tracks), func(t premiere.Track) bool { return len(t.Clips) == 0 })
	slices.SortStableFunc(tracks, func(a, b premiere.Track) int {
		switch {
		case a.Video != b.Video && a.Video:
			return -1
		case a.Video != b.Video:
			return 1
		case a.Video:
			return cmp.Compare(b.Index, a.Index)
		}
		return cmp.Compare(a.Index, b.Index)
	})
	out := []edits.Lane{}
	for _, t := range tracks[:min(len(tracks), mostLanes)] {
		list := slices.Clone(t.Clips)
		slices.SortFunc(list, func(a, b premiere.Clip) int { return cmp.Compare(a.Start, b.Start) })
		l := edits.Lane{Name: fmt.Sprintf("Sound %d", t.Index+1), Kind: "sound"}
		own := strings.TrimSpace(t.Name)
		if t.Video {
			l.Name, l.Kind = fmt.Sprintf("Video %d", t.Index+1), "video"
			if !slices.ContainsFunc(list, func(c premiere.Clip) bool { return !isGraphic(c.Media) || isTimeline(c, all) }) {
				l.Name, l.Kind = "Graphics", "graphics"
			} else if strings.Contains(strings.ToLower(own), "graphic") {
				l.Kind = "graphics" // made elsewhere, so they are files
			}
		}
		if own != "" && !unnamed.MatchString(own) {
			l.Name = own
		}
		for _, c := range list {
			if n := len(l.Pieces); n == mostPiecesIn { // enough to see the shape by
				l.Pieces[n-1][1] = max(l.Pieces[n-1][1], round(c.End))
				continue
			}
			l.Pieces = append(l.Pieces, [2]float64{round(c.Start), round(c.End)})
		}
		out = append(out, l)
	}
	return out
}

// unnamed is what Premiere calls a track that nobody has named.
var unnamed = regexp.MustCompile(`(?i)^(video|audio|v|a)\s*\d+$`)

// isTimeline says whether a clip is another timeline, such as a multicam. Premiere puts the camera before a multicam's name in
// its list of timelines: "First words[1]-Interview - multicam" is "Interview - multicam" on the timeline.
func isTimeline(c premiere.Clip, all []premiere.Timeline) bool {
	plain := func(name string) string {
		if _, after, ok := strings.Cut(name, "]-"); ok {
			return after
		}
		return name
	}
	return c.Media == "" && c.Source != "" && slices.ContainsFunc(all, func(t premiere.Timeline) bool { return plain(t.Name) == plain(c.Source) })
}

func isGraphic(media string) bool {
	switch strings.ToLower(filepath.Ext(media)) {
	case "", ".mogrt", ".prgraphic", ".aegraphic":
		return true
	}
	return false
}

// videoPicture keeps a still of the timeline on screen, for its place in the list.
func (h *Hub) videoPicture(ctx context.Context, at premiere.Place, id, video string, length float64) {
	raw, err := h.premiere.Still(ctx, at, min(4, length/2))
	if err == nil {
		raw, err = smaller(raw)
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(h.pictureOf(video)), 0o700)
	}
	if err == nil {
		err = suite.WriteFile(h.pictureOf(video), raw)
	}
	if err != nil {
		log.Print("There's no picture of a video: ", err)
		return
	}
	h.edits.Change(id, func(e *edits.Edit) error {
		if v := e.Video(video); v != nil {
			v.Picture = time.Now().UnixMilli()
		}
		return nil
	})
}

// longPicture gets a picture of the long video, once the edit is said to be ready.
func (h *Hub) longPicture(id string) {
	e, _ := h.edits.Get(id)
	v := e.Long()
	if v == nil || v.Timeline == "" || e.Paused {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), longest)
	defer cancel()
	err := h.inPremiereAlone(ctx, e, func(ctx context.Context, _ premiere.Project) error {
		at := premiere.Place{Project: e.File, Timeline: v.Timeline}
		if err := h.premiere.Show(ctx, at); err != nil {
			return err
		}
		h.videoPicture(ctx, at, id, v.ID, v.Seconds)
		return nil
	})
	if err != nil {
		log.Print("There's no picture of the long video: ", err)
	}
}

// ---- Files

var notInNames = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

// finishedFolder is where an edit's files go: beside its project in Premiere,
// or beside the timelines Studio made for it.
func (h *Hub) finishedFolder(e edits.Edit) (string, error) {
	beside := ""
	if e.File != "" {
		beside = filepath.Dir(e.File)
		// Finished videos stay at the top of the project's folder, where they are found first
		if top := projectAbove(e.File); top != "" {
			beside = top
		}
	} else if e.Project != "" {
		if p, err := h.shownProject(e.Project); err == nil && p.Edit != nil {
			beside = p.Edit.Folder
		}
	}
	if beside == "" || !suite.Exists(beside) {
		return "", edits.Problem("This edit has no folder on this machine yet.")
	}
	folder := filepath.Join(beside, "Finished")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", edits.Problem("The Finished folder couldn’t be made. Is its drive plugged in?")
	}
	return folder, nil
}

// free is a file's path that nothing is at yet.
func free(folder, name, ending string) string {
	name = strings.TrimRight(strings.TrimSpace(notInNames.ReplaceAllString(name, " ")), ". ")
	if name = strings.Join(strings.Fields(name), " "); name == "" {
		name = "Video"
	}
	if r := []rune(name); len(r) > 80 {
		name = strings.TrimSpace(string(r[:80]))
	}
	for n := 1; ; n++ {
		path := filepath.Join(folder, name+ending)
		if n > 1 {
			path = filepath.Join(folder, fmt.Sprintf("%s %d%s", name, n, ending))
		}
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path
		}
	}
}

// writeXML saves a video's timeline for other editing apps. Editing is held by whoever asks.
func (h *Hub) writeXML(ctx context.Context, e edits.Edit, v edits.Video) (report bool, err error) {
	folder, err := h.finishedFolder(e)
	if err != nil {
		return false, err
	}
	at := premiere.Place{Project: e.File, Timeline: v.Timeline}
	if err := h.premiere.Show(ctx, at); err != nil {
		return false, err
	}
	file := free(folder, v.Name, ".xml")
	if report, err = h.premiere.XML(ctx, at, file); err != nil {
		return false, err
	}
	return report, h.edits.Change(e.ID, func(e *edits.Edit) error {
		if v := e.Video(v.ID); v != nil {
			v.XML = file
		}
		return nil
	})
}

// makeVideos has Premiere make the file of each approved video that has none, or an old one.
func (h *Hub) makeVideos(e edits.Edit) error {
	if e.App != edits.Premiere || e.File == "" {
		return edits.Problem("Studio can’t make these. Export them from your editing app.")
	}
	if !h.premiere.On() {
		return edits.Problem("Editing in Premiere is switched off. It’s in Settings, under Accounts and AI.")
	}
	if _, err := h.finishedFolder(e); err != nil {
		return err
	}
	some := false
	err := h.edits.Change(e.ID, func(e *edits.Edit) error {
		for i := range e.Videos {
			v := &e.Videos[i]
			if v.Approved == 0 || v.Timeline == "" || v.Gone || v.State == edits.Waiting || v.State == edits.Making || v.State == edits.Made && !v.Old {
				continue
			}
			v.State, v.Percent, v.Why, some = edits.Waiting, 0, "", true
		}
		if !some {
			return edits.Problem("There’s nothing new to make.")
		}
		return nil
	})
	if err == nil {
		go h.makeWaiting(e.ID)
	}
	return err
}

func (h *Hub) makeWaiting(id string) {
	h.edit.making.Lock()
	defer h.edit.making.Unlock()
	for {
		e, _ := h.edits.Get(id)
		i := slices.IndexFunc(e.Videos, func(v edits.Video) bool { return v.State == edits.Waiting })
		if i < 0 {
			return
		}
		v := e.Videos[i]
		file, err := "", error(nil)
		if v.Approved != 0 { // it can be taken back while it waits
			file, err = h.makeOne(e, v)
		}
		h.edits.Change(id, func(e *edits.Edit) error {
			now := e.Video(v.ID)
			if now == nil {
				return nil
			}
			switch {
			case err != nil:
				now.State, now.Why = edits.Failed, editorProblem(err).Error()
			case file == "":
				now.State = ""
			default:
				now.State, now.File, now.Percent, now.Posted = edits.Made, file, 100, 0
				now.Sending, now.Sent, now.SentTo = "", 0, nil
				e.Did("", "Made “"+now.Name+"”", time.Now())
			}
			return nil
		})
		select {
		case <-h.closed:
			return
		default:
		}
	}
}

func (h *Hub) makeOne(e edits.Edit, v edits.Video) (string, error) {
	folder, err := h.finishedFolder(e)
	if err != nil {
		return "", err
	}
	file, job := free(folder, cmp.Or(v.Post.Title, v.Name), ".mp4"), ""
	set := func(percent int) {
		h.edits.Change(e.ID, func(e *edits.Edit) error {
			if v := e.Video(v.ID); v != nil {
				v.State, v.Percent = edits.Making, percent
			}
			return nil
		})
	}
	set(0)
	h.edits.Change(e.ID, func(e *edits.Edit) error {
		if v := e.Video(v.ID); v != nil {
			v.Old = false // it is made of what is there from now on
		}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-h.closed:
			cancel()
		case <-ctx.Done():
		}
	}()
	h.editing.Lock() // a change that has begun is let finish
	h.edit.busy.Store(true)
	changed := false
	err = func() error {
		if now, _ := h.edits.Get(e.ID); now.Video(v.ID) == nil || now.Video(v.ID).Approved == 0 {
			changed = true // by the change that was being made: nothing goes out that nobody has approved
			return nil
		}
		p, err := h.premiere.Project(ctx)
		if err != nil {
			return err
		}
		if p.Path != e.File {
			return edits.Problem("Open “" + strings.TrimSuffix(filepath.Base(e.File), ".prproj") + "” in Premiere, then make it again.")
		}
		at := premiere.Place{Project: e.File, Timeline: v.Timeline}
		if err := h.premiere.Show(ctx, at); err != nil {
			return err
		}
		if v.Picture == 0 {
			h.videoPicture(ctx, at, e.ID, v.ID, v.Seconds)
		}
		job, err = h.premiere.Make(ctx, at, file)
		return err
	}()
	h.edit.busy.Store(false)
	h.editing.Unlock()
	if err != nil || changed {
		return "", err
	}
	percent, quiet, lost := 0, 0, 0
	for {
		select {
		case <-ctx.Done():
			return "", edits.Problem("Studio was closed before it was made. Make it again.")
		case <-time.After(h.eachLook):
		}
		now, err := h.premiere.Making(ctx, job)
		if err != nil {
			if lost++; lost > lostAfter {
				return "", err
			}
			continue
		}
		switch now.Status {
		case "completed":
			if quiet++; now.Sure || quiet >= sureAfter {
				return file, nil
			}
			continue
		case "failed", "cancelled":
			if now.Sure {
				return "", edits.Problem("Adobe Media Encoder didn’t make it. Look there for what it says, then try again.")
			}
			lost++
		case "unknown":
			lost++
		default:
			quiet, lost = 0, 0
		}
		if lost > lostAfter {
			return "", edits.Problem("Adobe Media Encoder hasn’t said anything about it for a while. Look there, then try again.")
		}
		if now.Percent != nil && int(*now.Percent) > percent {
			percent = min(99, int(*now.Percent))
			set(percent)
		}
	}
}
