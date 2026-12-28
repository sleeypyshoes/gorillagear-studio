package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/podcast"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A podcast with everyone in one room, a microphone each. PiPrompter records
// the sound and says who is talking, and Multicam films. internal/podcast
// keeps what was chosen and recorded; here is what asks the two for it.

const (
	restarts    = 3 * time.Second // the prompter may need this to say that it records
	musicFolder = "music"
	mostMusic   = 200 << 20
)

type podcasts struct {
	path string

	acting sync.Mutex // one thing at a time is asked of the apps
	asking sync.Mutex // Multicam is being asked for Auto

	mu      sync.Mutex // of what is below
	show    podcast.Show
	opening string    // why the microphones aren't on
	tried   time.Time // when they were last asked for
	mixing  string    // which mix is being made (Mix.Of), "" for none
	mixSaid string    // why there is none
	auto    bool      // Multicam is still to be asked to follow whoever is talking
}

func newPodcasts(dir string) *podcasts {
	p := &podcasts{path: filepath.Join(dir, "podcast.json"), show: podcast.Show{Version: 1, At: -1, Setup: podcast.Setup{Chapters: true, Sound: true}}}
	if f, err := os.Open(p.path); err == nil {
		defer f.Close()
		var s podcast.Show
		if suite.ReadJSON(f, &s) == nil && s.Version == 1 {
			p.show = s
		} else {
			log.Print("podcast.json can't be used, so there is no podcast")
		}
	}
	return p
}

func (p *podcasts) look() podcast.Show {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.copy()
}

func (p *podcasts) copy() podcast.Show {
	s := p.show
	// lists, never null, for the page
	s.Takes, s.Marks = append([]podcast.Take{}, s.Takes...), append([]podcast.Mark{}, s.Marks...)
	s.Setup.People, s.Setup.Questions = append([]podcast.Person{}, s.Setup.People...), append([]string{}, s.Setup.Questions...)
	return s
}

// change saves what it did, unless it says no.
func (p *podcasts) change(do func(*podcast.Show) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.copy()
	if err := do(&s); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	if err := suite.WriteJSON(p.path, s); err != nil {
		return err
	}
	p.show = s
	return nil
}

func (p *podcasts) recording() bool { return p.look().Phase == podcast.Recording }

// podWords is for the page: what went wrong, in words for the person.
func podWords(err error) error {
	var p podcast.Problem
	var i interview.Problem
	switch {
	case errors.As(err, &p):
		return problem(http.StatusConflict, "%s", string(p))
	case errors.As(err, &i):
		return problem(http.StatusConflict, "%s", string(i))
	}
	return saved(err)
}

// ask asks the prompter or Multicam. What it says goes to the person as it is.
func (h *Hub) askPart(ctx context.Context, id, method, path string, send, get any) error {
	err := h.app(ctx, id, method, path, send, get)
	if err == nil {
		return nil
	}
	text := err.Error()
	if _, said, ok := strings.Cut(text, " said: "); ok {
		text = said
	}
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return podcast.Problem(text)
}

// heard is one microphone, as PiPrompter hears it.
type heard struct {
	Name    string   `json:"name"`
	Channel int      `json:"channel"`
	Level   *float64 `json:"level"`
	TooLoud bool     `json:"too_loud"`
	Talking bool     `json:"talking"`
}

// each gives everyone what their microphone hears, in the order they were set up: the page doesn't need to know who shares one.
func each(people []podcast.Person, mics []heard) []heard {
	out := make([]heard, len(people))
	for i, p := range people {
		if m := slices.IndexFunc(mics, func(h heard) bool { return h.Channel == p.Channel }); m >= 0 {
			out[i] = mics[m]
		}
		out[i].Name, out[i].Channel = p.Name, p.Channel
	}
	return out
}

// roomState is what the prompter says of the room's microphones.
type roomState struct {
	On        bool            `json:"on"`
	Device    string          `json:"device"`
	People    []heard         `json:"people"`
	Together  bool            `json:"together"`
	Problem   string          `json:"problem"`
	Recording json.RawMessage `json:"recording"`
}

type podNow struct {
	Phase    string     `json:"phase"`
	Now      int64      `json:"now"`
	Room     *roomState `json:"room"`
	Problem  string     `json:"problem,omitempty"`
	Live     string     `json:"live"` // the camera that is on
	Auto     bool       `json:"auto"`
	Multicam bool       `json:"multicam"`
}

func (r *roomState) records() bool { return len(r.Recording) > 0 && string(r.Recording) != "null" }

// podcastNow is asked twice a second while the page is looked at, which is also what keeps the microphones on.
func (h *Hub) podcastNow(ctx context.Context) podNow {
	p := h.podcast
	s := p.look()
	out := podNow{Phase: s.Phase, Now: time.Now().UnixMilli()}
	if s.Phase != podcast.Ready && s.Phase != podcast.Recording {
		return out
	}
	var room roomState
	if err := h.askPart(ctx, thePrompter, "GET", "/api/room", nil, &room); err != nil {
		out.Problem = err.Error()
	} else {
		if !room.On || s.Phase == podcast.Recording && !room.records() {
			h.wakeRoom(ctx)
		}
		p.mu.Lock()
		out.Problem = p.opening
		p.mu.Unlock()
		if room.On {
			room.People = each(s.Setup.People, room.People)
			out.Room = &room
			if room.Problem != "" {
				out.Problem = room.Problem
			}
		}
	}
	var got struct {
		Switcher struct {
			Auto   bool   `json:"auto"`
			Camera string `json:"camera_id"`
		} `json:"switcher"`
	}
	if h.app(ctx, "multicam", "GET", "/api/switcher", nil, &got) == nil {
		out.Multicam, out.Auto, out.Live = true, got.Switcher.Auto || h.startAuto(ctx), got.Switcher.Camera
	}
	return out
}

// startAuto has a new podcast begin on Auto, once Multicam is there to be asked, unless someone has chosen by then.
func (h *Hub) startAuto(ctx context.Context) bool {
	p := h.podcast
	if !p.asking.TryLock() {
		return false
	}
	defer p.asking.Unlock()
	p.mu.Lock()
	wanted := p.auto
	p.mu.Unlock()
	if !wanted || h.app(ctx, "multicam", "POST", "/api/switcher", object{"on": true, "auto": true}, nil) != nil {
		return false // it films without that too
	}
	p.chose()
	return true
}

func (p *podcasts) chose() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.auto = false
}

func openRoom(s podcast.Setup) object {
	return object{"device": s.Device, "people": s.Mics(), "wide": s.Wide}
}

// wakeRoom puts the microphones on, and goes on recording if the prompter was started again meanwhile.
func (h *Hub) wakeRoom(ctx context.Context) {
	p := h.podcast
	if !p.acting.TryLock() {
		return // something is being done with them
	}
	defer p.acting.Unlock()
	p.mu.Lock()
	s, soon := p.copy(), time.Since(p.tried) < 2*time.Second
	if !soon {
		p.tried = time.Now()
	}
	p.mu.Unlock()
	recording := s.Phase == podcast.Recording
	if soon || s.Setup.Device == "" || s.Phase != podcast.Ready && !recording {
		return
	}
	if recording && time.Since(time.UnixMilli(s.Takes[len(s.Takes)-1].Start)) < restarts {
		return
	}
	err := h.askPart(ctx, thePrompter, "POST", "/api/room/open", openRoom(s.Setup), nil)
	if err == nil && recording {
		log.Print("the podcast's sound had stopped, and is begun again")
		err = h.askPart(ctx, thePrompter, "POST", "/api/room/record", object{"folder": s.Folder, "take": len(s.Takes)}, nil)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.opening = ""; err != nil {
		p.opening = err.Error()
	}
}

type podState struct {
	Show     podcast.Show      `json:"show"`
	Chapters []podcast.Chapter `json:"chapters"`
	YouTube  string            `json:"youtube"`
	Short    string            `json:"youtube_problem,omitempty"`
	Length   float64           `json:"length"`
	Now      int64             `json:"now"`
	Ready    bool              `json:"ready"` // it's known where shoots go
	Prompter string            `json:"prompter,omitempty"`
	Cameras  []livePicture     `json:"cameras"`
	Music    string            `json:"music,omitempty"`
	Folder   string            `json:"folder,omitempty"`
	Lined    bool              `json:"lined_up"`
	Mixing   bool              `json:"mixing"`
	Mix      string            `json:"mix_problem,omitempty"`
	Stale    bool              `json:"stale"` // something was changed since the sound-only version was made
}

func (h *Hub) podcastState(ctx context.Context) podState {
	p := h.podcast
	h.settleMix(ctx)
	s := p.look()
	music := h.podcastMusic()
	st := podState{Show: s, Chapters: s.Chapters(), Length: s.Length(), Now: time.Now().UnixMilli(), Cameras: h.pictures(ctx)}
	st.YouTube, st.Short = s.YouTube()
	if music != "" {
		st.Music = filepath.Base(music)
	}
	for _, f := range suite.ShootFolders(h.Dir) {
		st.Ready = st.Ready || suite.Exists(f)
	}
	if a, ok := find(h.Apps(ctx), thePrompter); !ok || !a.Installed {
		st.Prompter = "missing"
	} else if !a.Running {
		st.Prompter = "closed"
	}
	if s.Folder != "" {
		st.Folder, st.Lined = filepath.Base(s.Folder), shoots.Timelined(s.Folder)
	}
	p.mu.Lock()
	st.Mixing, st.Mix = p.mixing != "", p.mixSaid
	p.mu.Unlock()
	st.Stale = s.Made != "" && s.MadeOf != s.Mix(music).Of()
	s.Folder = "" // where it is on this machine is nobody else's business
	st.Show = s
	return st
}

func (h *Hub) podcastRoutes(mux *http.ServeMux) {
	const at = "/api/podcast"
	mux.HandleFunc("GET "+at, func(w http.ResponseWriter, r *http.Request) { answer(w, h.podcastState(r.Context()), nil) })
	mux.HandleFunc("GET "+at+"/now", func(w http.ResponseWriter, r *http.Request) { answer(w, h.podcastNow(r.Context()), nil) })
	mux.HandleFunc("GET "+at+"/devices", func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Devices []struct {
				Name   string `json:"name"`
				Label  string `json:"label"`
				Inputs int    `json:"inputs"`
			} `json:"devices"`
		}
		err := h.askPart(r.Context(), thePrompter, "GET", "/api/room?devices=1", nil, &got)
		answer(w, got, podWords(err))
	})
	mux.HandleFunc("POST "+at+"/setup", func(w http.ResponseWriter, r *http.Request) {
		var ask podcast.Setup
		err := body(r, &ask)
		if err == nil {
			err = podWords(h.podcastSetup(r.Context(), ask))
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST "+at+"/do", func(w http.ResponseWriter, r *http.Request) {
		var ask podAsk
		err := body(r, &ask)
		if err == nil {
			err = podWords(h.podcastDo(r.Context(), ask))
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST "+at+"/folder", func(w http.ResponseWriter, r *http.Request) {
		s := h.podcast.look()
		var at Opened
		var err error
		if !h.showsFolders(r) {
			err = problem(http.StatusConflict, "The folder only opens on the machine it's on.")
		} else if s.Folder == "" || !suite.Exists(s.Folder) {
			err = problem(http.StatusConflict, "That folder couldn't be opened. Is its drive plugged in?")
		} else {
			at, err = h.showFolder(s.Folder)
		}
		answer(w, at, err)
	})
	mux.HandleFunc("POST "+musicPath, func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, podWords(h.takeMusic(w, r))) })
	mux.HandleFunc("GET "+at+"/sound", func(w http.ResponseWriter, r *http.Request) {
		s := h.podcast.look()
		if s.Made == "" || s.Folder == "" {
			answer(w, nil, problem(http.StatusNotFound, "There's no sound-only version yet."))
			return
		}
		w.Header().Set("Content-Type", "audio/mp4")
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFile(w, r, filepath.Join(s.Folder, filepath.Base(s.Made)))
	})
	mux.HandleFunc("GET "+at+"/still/{id}", h.still)
}

// podcastSetup keeps what was chosen. While the page is open that also sets the microphones.
func (h *Hub) podcastSetup(ctx context.Context, n podcast.Setup) error {
	p := h.podcast
	p.acting.Lock()
	defer p.acting.Unlock()
	if err := p.change(func(s *podcast.Show) error { return s.Choose(n) }); err != nil {
		return err
	}
	s := p.look()
	if s.Phase != podcast.Ready && s.Phase != podcast.Recording || s.Setup.Device == "" {
		return nil
	}
	err := h.askPart(ctx, thePrompter, "POST", "/api/room/open", openRoom(s.Setup), nil)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tried, p.opening = time.Now(), ""; err != nil { // shown on the page: what was chosen is kept all the same
		p.opening = err.Error()
	}
	return nil
}

type podAsk struct {
	Do     string `json:"do"`
	At     int    `json:"at"`
	Name   string `json:"name"`
	Camera string `json:"camera"`
	Auto   bool   `json:"auto"`
}

func (h *Hub) podcastDo(ctx context.Context, ask podAsk) error {
	p := h.podcast
	p.acting.Lock()
	defer p.acting.Unlock()
	now := time.Now().UnixMilli()
	switch ask.Do {
	case "new": // the people, the music and the rest are as they were last time
		err := p.change(func(s *podcast.Show) error {
			if s.Phase == podcast.Recording {
				return podcast.Problem("It’s recording. Stop it first.")
			}
			setup := s.Setup
			setup.Name, setup.Questions = "", []string{}
			*s = podcast.Show{Version: 1, Setup: setup, Phase: podcast.Ready, At: -1, Takes: []podcast.Take{}, Marks: []podcast.Mark{}}
			return nil
		})
		if err != nil {
			return err
		}
		p.mu.Lock()
		p.mixing, p.mixSaid, p.opening, p.tried, p.auto = "", "", "", time.Time{}, true
		p.mu.Unlock()
		h.startAuto(ctx)
		return nil
	case "leave":
		err := p.change(func(s *podcast.Show) error {
			if s.Phase == podcast.Recording {
				return podcast.Problem("It’s recording. Stop it first.")
			}
			if s.Phase = podcast.None; len(s.Takes) > 0 {
				s.Phase = podcast.Over
			}
			return nil
		})
		if err == nil {
			h.app(ctx, thePrompter, "POST", "/api/room/close", object{}, nil) // they go off by themselves too, a little later
		}
		return err
	case "more":
		return p.change(func(s *podcast.Show) error {
			if s.Phase == podcast.Over {
				s.Phase = podcast.Ready
			}
			return nil
		})
	case "record":
		return h.podcastRecord(ctx)
	case "stop":
		return h.podcastStop(ctx)
	case "question":
		return p.change(func(s *podcast.Show) error { s.Ask(ask.At, now); return nil })
	case "mark":
		return p.change(func(s *podcast.Show) error { return s.Mark(now) })
	case "rename":
		return p.change(func(s *podcast.Show) error { return s.Rename(ask.At, ask.Name) })
	case "live":
		p.chose()
		return h.askPart(ctx, "multicam", "POST", "/api/switch", object{"camera_id": ask.Camera, "countdown": false}, nil)
	case "auto":
		p.chose()
		return h.askPart(ctx, "multicam", "POST", "/api/switcher", object{"on": true, "auto": ask.Auto}, nil)
	case "mix":
		return h.podcastMix(ctx)
	case "sync":
		s := p.look()
		if s.Phase != podcast.Over || s.Folder == "" {
			return podcast.Problem("There’s nothing to line up yet.")
		}
		if err := h.startSync(ctx, shoots.Shoot{Dir: s.Folder}); err != nil {
			return podcast.Problem(err.Error())
		}
		return p.change(func(s *podcast.Show) error { s.Synced = true; return nil })
	}
	return podcast.Problem("That wasn’t understood.")
}

// podcastRecord begins the sound and then the cameras. The sound doesn't wait for them, or need them.
func (h *Hub) podcastRecord(ctx context.Context) error {
	p := h.podcast
	s := p.look()
	switch {
	case s.Phase == podcast.Recording:
		return nil
	case s.Phase != podcast.Ready:
		return podcast.Problem("Choose who’s taking part first.")
	case s.Setup.Device == "":
		return podcast.Problem("Choose the microphones first.")
	}
	folder := s.Folder
	if folder == "" || !suite.Exists(folder) {
		if err := h.askPart(ctx, thePrompter, "POST", "/api/room/open", openRoom(s.Setup), nil); err != nil {
			return err // before there is an empty folder
		}
		root := ""
		for _, f := range suite.ShootFolders(h.Dir) {
			if root == "" && suite.Exists(f) {
				root = f
			}
		}
		name := s.Setup.Name
		if name == "" {
			name = "Podcast"
		}
		var err error
		if folder, err = interview.NewFolder(root, name, time.Now(), h.guests.room.Free); err != nil {
			return err
		}
		if err := p.change(func(s *podcast.Show) error { s.Folder = folder; return nil }); err != nil {
			return err
		}
	} else if err := h.askPart(ctx, thePrompter, "POST", "/api/room/open", openRoom(s.Setup), nil); err != nil {
		return err
	}
	if err := h.askPart(ctx, thePrompter, "POST", "/api/room/record", object{"folder": folder, "take": len(s.Takes) + 1}, nil); err != nil {
		return err
	}
	if err := p.change(func(s *podcast.Show) error { s.Begin(time.Now().UnixMilli()); return nil }); err != nil {
		h.app(ctx, thePrompter, "POST", "/api/room/stop", object{}, nil)
		return err
	}
	var got struct {
		Errors map[string]*string `json:"errors"`
	}
	if h.app(ctx, "multicam", "POST", "/api/record_all", object{"on": true, "source": "podcast"}, &got) == nil {
		for _, e := range got.Errors {
			if e == nil {
				return p.change(func(s *podcast.Show) error { s.Cameras, s.Rolling = true, true; return nil })
			}
		}
	}
	return nil
}

func (h *Hub) podcastStop(ctx context.Context) error {
	p := h.podcast
	s := p.look()
	if s.Phase != podcast.Recording {
		return nil
	}
	var got struct {
		Files []podcast.File `json:"files"`
	}
	if err := h.askPart(ctx, thePrompter, "POST", "/api/room/stop", object{}, &got); err != nil {
		h.forgetApps()
		if a, ok := find(h.Apps(ctx), thePrompter); ok && a.Running {
			return err
		}
	}
	files := append(got.Files, left(s, got.Files)...)
	if err := p.change(func(s *podcast.Show) error { s.End(time.Now().UnixMilli(), files); return nil }); err != nil {
		return err
	}
	h.app(ctx, thePrompter, "POST", "/api/room/close", object{}, nil)
	if s.Rolling {
		if err := h.app(ctx, "multicam", "POST", "/api/record_all", object{"on": false, "source": "podcast"}, nil); err != nil {
			log.Printf("Multicam's cameras after the podcast: %v", err)
			p.mu.Lock()
			p.opening = "The cameras may still be recording. Stop them on the Cameras page."
			p.mu.Unlock()
		}
		p.change(func(s *podcast.Show) error { s.Rolling = false; return nil })
	}
	if s.Setup.Sound {
		if err := h.podcastMix(ctx); err != nil {
			p.mu.Lock()
			p.mixSaid = err.Error()
			p.mu.Unlock()
		}
	}
	return nil
}

// left finds sound that the prompter began and never told of, because it was stopped part way.
func left(s podcast.Show, now []podcast.File) []podcast.File {
	known := map[string]bool{}
	for _, f := range now {
		known[f.File] = true
	}
	for _, t := range s.Takes {
		for _, f := range t.Files {
			known[f.File] = true
		}
	}
	var out []podcast.File
	found, _ := filepath.Glob(filepath.Join(s.Folder, "* mic", "*.wav"))
	for _, path := range found {
		who := filepath.Base(filepath.Dir(path))
		if file := who + "/" + filepath.Base(path); !known[file] {
			out = append(out, podcast.File{Name: strings.TrimSuffix(who, " mic"), File: file, Problem: "The prompter stopped part way through this one"})
		}
	}
	return out
}

// ---- The sound-only version

func (h *Hub) podcastMix(ctx context.Context) error {
	p := h.podcast
	s := p.look()
	if s.Phase != podcast.Over {
		return podcast.Problem("Stop recording first.")
	}
	mix := s.Mix(h.podcastMusic())
	if err := h.askPart(ctx, thePrompter, "POST", "/api/room/mix", mix, nil); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mixing, p.mixSaid = mix.Of(), ""
	return nil
}

// settleMix looks how it is getting on.
func (h *Hub) settleMix(ctx context.Context) {
	p := h.podcast
	p.mu.Lock()
	of, folder := p.mixing, p.show.Folder
	p.mu.Unlock()
	if of == "" {
		return
	}
	var got struct {
		Mix struct {
			Folder  string  `json:"folder"`
			State   string  `json:"state"`
			File    string  `json:"file"`
			Seconds float64 `json:"seconds"`
			Problem string  `json:"problem"`
		} `json:"mix"`
	}
	if h.app(ctx, thePrompter, "GET", "/api/room", nil, &got) != nil {
		return
	}
	said := ""
	switch {
	case got.Mix.Folder != folder: // the prompter was started again
		said = "The prompter stopped before the sound was ready."
	case got.Mix.State == "failed":
		said = got.Mix.Problem + "."
	case got.Mix.State == "done":
		if err := p.change(func(s *podcast.Show) error {
			if s.Folder == folder {
				s.Made, s.MadeOf, s.Seconds = filepath.Base(got.Mix.File), of, int(got.Mix.Seconds)
			}
			return nil
		}); err != nil {
			log.Print(err)
			return
		}
	default:
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mixing == of {
		p.mixing, p.mixSaid = "", said
	}
}

// ---- The person's own music

const musicPath = "/api/podcast/music"

var musicKinds = []string{".wav", ".mp3", ".m4a", ".aac", ".flac", ".ogg", ".opus", ".aif", ".aiff"}

// podcastMusic is the file's path, "" when there is none.
func (h *Hub) podcastMusic() string {
	list, _ := os.ReadDir(filepath.Join(h.interviewDir(), musicFolder))
	for _, f := range list {
		if f.Type().IsRegular() && slices.Contains(musicKinds, strings.ToLower(filepath.Ext(f.Name()))) {
			return filepath.Join(h.interviewDir(), musicFolder, f.Name())
		}
	}
	return ""
}

// takeMusic keeps a copy, so the person's own file can move. It takes the place of the one before.
func (h *Hub) takeMusic(w http.ResponseWriter, r *http.Request) error {
	name := strings.Map(func(c rune) rune {
		if c < ' ' || strings.ContainsRune(`<>:"/\|?*`, c) {
			return ' '
		}
		return c
	}, r.URL.Query().Get("name"))
	ext := strings.ToLower(filepath.Ext(name))
	if !slices.Contains(musicKinds, ext) {
		return podcast.Problem("Choose a sound file, such as a WAV or an MP3.")
	}
	name = podcast.Tidy(strings.Trim(strings.TrimSuffix(name, filepath.Ext(name)), ". "), 80)
	if name == "" {
		name = "Music"
	}
	dir := filepath.Join(h.interviewDir(), musicFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	part, err := os.CreateTemp(dir, "coming-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	_, err = io.Copy(part, http.MaxBytesReader(w, r.Body, mostMusic))
	if err = errors.Join(err, part.Close()); err != nil {
		var most *http.MaxBytesError
		if errors.As(err, &most) {
			return podcast.Problem("That file is too big. It can be up to 200 MB.")
		}
		return err
	}
	old := h.podcastMusic()
	to := filepath.Join(dir, name+ext)
	if err := os.Rename(part.Name(), to); err != nil {
		return err
	}
	if old != "" && old != to {
		os.Remove(old)
	}
	return nil
}

// still passes on one picture of a camera. A page may only have six connections open to a machine, too few for every camera's moving one.
func (h *Hub) still(w http.ResponseWriter, r *http.Request) {
	a, ok := find(h.Apps(r.Context()), "multicam")
	if !ok || !a.Running || a.Port == 0 {
		answer(w, nil, problem(http.StatusConflict, "Multicam isn't open."))
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", suite.LocalURL(a.Port)+"/snapshot/"+url.PathEscape(r.PathValue("id"))+".jpg", nil)
	if err != nil {
		answer(w, nil, err)
		return
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		answer(w, nil, problem(http.StatusConflict, "Multicam didn't answer."))
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "image/jpeg") {
		answer(w, nil, problem(http.StatusNotFound, "That camera has no picture."))
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	io.Copy(w, io.LimitReader(res.Body, 8<<20))
}
