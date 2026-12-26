package hub

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

type feature struct {
	App     string `json:"app"`
	AppName string `json:"app_name"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	On      bool   `json:"on"`
}

type tried struct {
	Try    string           `json:"try"` // names this draft
	Plugin plugins.Plugin   `json:"plugin"`
	Wants  []string         `json:"wants"`
	Play   []plugins.Sample `json:"play"`
	Kit    *kit.State       `json:"kit,omitempty"`
}

func (h *Hub) store() plugins.Store { return plugins.Store{Dir: h.Dir} }

// mayKeepPlugins says whether this device may add or remove a plug-in. Another
// device only may once it has signed in with the PIN: with no PIN, anyone on
// the Wi-Fi would do.
func (h *Hub) mayKeepPlugins(r *http.Request) error {
	if required, _ := suite.PINRequired(h.Dir); !required && !isLocal(r) {
		return problem(http.StatusForbidden, "To add or remove plug-ins from another device, turn on the PIN in Settings, on the machine itself.")
	}
	return nil
}

func (h *Hub) pluginRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/plugins", func(w http.ResponseWriter, r *http.Request) {
		if err := h.store().Settle(); err != nil {
			answer(w, nil, saved(err))
			return
		}
		features := []feature{}
		for _, a := range h.Apps(r.Context()) {
			for _, f := range a.Features {
				if f.AI != "" {
					continue // on the AI page, beside the choice of which one
				}
				features = append(features, feature{a.ID, a.Name, f.ID, f.Name, h.store().Feature(a.ID, f.ID, f.Default)})
			}
		}
		list := h.store().List()
		answer(w, map[string]any{"plugins": list, "features": features, "examples": h.offer(list)}, nil)
	})
	mux.HandleFunc("POST /api/plugins/{id}/switch", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ On bool }
		err := body(r, &ask)
		if err == nil {
			err = saved(h.store().Switch(r.PathValue("id"), ask.On))
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /api/plugins/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		err := h.mayKeepPlugins(r)
		if err == nil {
			err = saved(h.store().Remove(r.PathValue("id")))
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /api/features/{app}/{id}/switch", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ On bool }
		err := body(r, &ask)
		app, id := r.PathValue("app"), r.PathValue("id")
		a, _ := find(h.Apps(r.Context()), app)
		if err == nil && !slices.ContainsFunc(a.Features, func(f suite.Feature) bool { return f.ID == id }) {
			err = fs.ErrNotExist
		}
		if err == nil {
			err = h.store().SwitchFeature(app, id, ask.On)
		}
		answer(w, struct{}{}, saved(err))
	})
	mux.HandleFunc("POST /api/build/brief", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			App, Want string
			Files     bool // for an agent on this machine that saves the files itself
		}
		err := body(r, &ask)
		folder := ""
		if ask.Files {
			folder = h.store().Folder()
			if err == nil && !isLocal(r) {
				err = problem(http.StatusForbidden, "That only works on the machine itself.")
			}
		}
		if err == nil && strings.TrimSpace(ask.Want) == "" {
			err = problem(http.StatusBadRequest, "Say what it should do first.")
		}
		var brief string
		if err == nil {
			if brief, err = plugins.Brief(ask.App, ask.Want, folder); err != nil {
				err = problem(http.StatusBadRequest, "Pick an app first.")
			}
		}
		answer(w, map[string]string{"brief": brief}, err)
	})
	mux.HandleFunc("POST /api/build/check", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ App, Answer string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 3<<20)).Decode(&ask) != nil {
			answer(w, nil, problem(http.StatusBadRequest, "That's too large to be a plug-in."))
			return
		}
		d, err := plugins.Read(ask.Answer, ask.App)
		if err != nil {
			answer(w, map[string]string{"problem": err.Error(), "fix": plugins.Fix(err)}, nil)
			return
		}
		h.answerTry(w, d)
	})
	mux.HandleFunc("POST /api/plugins/{id}/try", func(w http.ResponseWriter, r *http.Request) {
		d, err := h.store().Draft(r.PathValue("id"))
		if err != nil {
			answer(w, nil, saved(err))
			return
		}
		h.answerTry(w, d)
	})
	// The pretend slider and gimbal that come with Studio, to try first and then add like any other.
	mux.HandleFunc("POST /api/build/example", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ ID string }
		err := body(r, &ask)
		i := slices.IndexFunc(plugins.Examples, func(d plugins.Draft) bool { return d.ID == ask.ID })
		if err == nil && i < 0 {
			err = problem(http.StatusNotFound, "There is no such example.")
		}
		if err != nil {
			answer(w, nil, err)
			return
		}
		h.answerTry(w, plugins.Examples[i])
	})
	mux.HandleFunc("GET /api/try/{id}/kit", func(w http.ResponseWriter, r *http.Request) {
		s := h.trying(r.PathValue("id"))
		if s == nil {
			answer(w, nil, problem(http.StatusConflict, "Another plug-in is being tried now."))
			return
		}
		answer(w, s.State(), nil)
	})
	mux.HandleFunc("POST /api/try/{id}/kit", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Do   string
			With map[string]any
		}
		err := body(r, &ask)
		if err == nil {
			if s := h.trying(r.PathValue("id")); s == nil {
				err = problem(http.StatusConflict, "Another plug-in is being tried now.")
			} else if why := s.Do(ask.Do, ask.With); why != nil {
				err = problem(http.StatusBadGateway, "%s", why.Error())
			}
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("GET /try/{id}", func(w http.ResponseWriter, r *http.Request) {
		d := h.drafted(r.PathValue("id"))
		if d == nil || d.HTML == "" {
			http.NotFound(w, r)
			return
		}
		page, policy := plugins.Frame(d.HTML)
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(page))
	})
	mux.HandleFunc("POST /api/build/add", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Try string }
		err := body(r, &ask)
		if err == nil {
			err = h.mayKeepPlugins(r)
		}
		if err == nil {
			if d := h.drafted(ask.Try); d == nil {
				err = problem(http.StatusConflict, "Another plug-in was being tried, so check this one again.")
			} else {
				if err = saved(h.store().Save(*d)); err == nil {
					h.draftMu.Lock()
					h.stopTrying()
					h.draftMu.Unlock()
				}
			}
		}
		answer(w, struct{}{}, err)
	})
}

// offer is the examples that aren't here already, if they can run here.
func (h *Hub) offer(list []plugins.Added) []map[string]string {
	some := []map[string]string{}
	for _, d := range plugins.Examples {
		if h.KitRunner() != nil && !slices.ContainsFunc(list, func(a plugins.Added) bool { return a.ID == d.ID }) {
			some = append(some, map[string]string{"id": d.ID, "name": d.Name})
		}
	}
	return some
}

// KitRunner is this same program, started as the closed-off runner. A phone's app can't start programs, so there is none there.
func (h *Hub) KitRunner() []string {
	if h.runner != nil {
		return h.runner
	}
	exe, err := os.Executable()
	if err != nil || !slices.Contains([]string{suite.Pi, suite.Windows, suite.Mac, "linux"}, h.Kind) {
		return nil
	}
	return []string{exe, kit.Option}
}

func (h *Hub) answerTry(w http.ResponseWriter, d plugins.Draft) {
	t, err := h.try(d)
	var p Problem
	if errors.As(err, &p) {
		answer(w, nil, err)
	} else if err != nil {
		answer(w, map[string]string{"problem": err.Error(), "fix": plugins.Fix(err)}, nil)
	} else {
		answer(w, t, nil)
	}
}

// try makes a draft the one being tried. One that controls kit is started, with nothing connected.
func (h *Hub) try(d plugins.Draft) (tried, error) {
	var s *kit.Session
	var now *kit.State
	if d.Type == "kit" {
		runner := h.KitRunner()
		if runner == nil {
			return tried{}, problem(http.StatusConflict, "Plug-ins that control kit don’t run on this device. Try it on a computer or a Raspberry Pi.")
		}
		var err error
		if s, err = kit.Try(runner, d.Code); err != nil {
			return tried{}, fmt.Errorf("it doesn't start: %s", strings.TrimRight(err.Error(), "."))
		}
		st := s.State()
		now = &st
	}
	h.draftMu.Lock()
	defer h.draftMu.Unlock()
	h.stopTrying()
	h.draft, h.draftID, h.session = &d, rand.Text(), s
	if s != nil {
		// Nobody says when they have finished trying one, so it ends by itself
		id := h.draftID
		time.AfterFunc(15*time.Minute, func() {
			h.draftMu.Lock()
			defer h.draftMu.Unlock()
			if h.draftID == id {
				h.stopTrying()
			}
		})
	}
	return tried{h.draftID, d.Plugin, d.WantList(), d.Play(), now}, nil
}

// stopTrying ends the program of the one being tried. draftMu is held.
func (h *Hub) stopTrying() {
	if h.session != nil {
		h.session.Close()
		h.session = nil
	}
}

func (h *Hub) trying(id string) *kit.Session {
	h.draftMu.Lock()
	defer h.draftMu.Unlock()
	if id != h.draftID {
		return nil
	}
	return h.session
}

func (h *Hub) drafted(id string) *plugins.Draft {
	h.draftMu.Lock()
	defer h.draftMu.Unlock()
	if h.draft == nil || id != h.draftID {
		return nil
	}
	return h.draft
}

func saved(err error) error {
	var p Problem
	switch {
	case err == nil || errors.As(err, &p):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return problem(http.StatusNotFound, "That isn't on this machine any more.")
	}
	return problem(http.StatusInternalServerError, "That couldn't be saved: %v.", err)
}
