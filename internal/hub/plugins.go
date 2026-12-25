package hub

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"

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
		answer(w, map[string]any{"plugins": h.store().List(), "features": features}, nil)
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
		answer(w, h.try(d), nil)
	})
	mux.HandleFunc("POST /api/plugins/{id}/try", func(w http.ResponseWriter, r *http.Request) {
		d, err := h.store().Draft(r.PathValue("id"))
		if err != nil {
			answer(w, nil, saved(err))
			return
		}
		answer(w, h.try(d), nil)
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
				err = saved(h.store().Save(*d))
			}
		}
		answer(w, struct{}{}, err)
	})
}

// try makes a draft the one being tried.
func (h *Hub) try(d plugins.Draft) tried {
	h.draftMu.Lock()
	defer h.draftMu.Unlock()
	h.draft, h.draftID = &d, rand.Text()
	return tried{h.draftID, d.Plugin, d.WantList(), d.Play()}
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
