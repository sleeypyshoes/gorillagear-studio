package hub

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/ai"
	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// builder is the hub's own AI feature. It only runs when someone presses the
// button, so it has no switch.
const builder = "hub.build"

type aiProvider struct {
	ai.Provider
	Key bool `json:"key"` // there is one, and that is all a page is told
}

type aiFeature struct {
	ID      string `json:"id"` // app.feature
	App     string `json:"app"`
	Feature string `json:"feature"`
	AppName string `json:"app_name"`
	Name    string `json:"name"`
	Sends   string `json:"sends"`
	Uses    string `json:"uses"` // a provider's id, or "" for the default
	On      bool   `json:"on"`
	Switch  bool   `json:"switch"` // it can be switched off
	// Sound services it needs that have no key yet, by name.
	Missing []string `json:"missing"`
}

type soundKey struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Key     bool     `json:"key"`
	Region  string   `json:"region,omitempty"`
	Regions []string `json:"regions,omitempty"`
}

type aiState struct {
	Default   string       `json:"default"`
	Providers []aiProvider `json:"providers"`
	Features  []aiFeature  `json:"features"`
	Sound     []soundKey   `json:"sound"`
	Change    bool         `json:"can_change"`
	Build     string       `json:"build,omitempty"`    // the name of the AI that builds plug-ins
	NoBuild   string       `json:"no_build,omitempty"` // why this device can't use it
}

func (h *Hub) aiStore() ai.Store { return ai.Store{Dir: h.Dir} }

// mayChangeAI keeps keys and addresses to the machine itself, because someone
// else on the Wi-Fi could point the person's scripts anywhere. Pressing Allow on
// the machine's own screen can be added here.
func mayChangeAI(r *http.Request) error {
	if !isLocal(r) {
		return problem(http.StatusForbidden, "Change that on the machine itself.")
	}
	return nil
}

// maySpend says whether this device may use the person's AI, which costs them
// money. Another device only gets this far with the PIN, if there is one.
func (h *Hub) maySpend(r *http.Request) error {
	if required, _ := suite.PINRequired(h.Dir); !required && !isLocal(r) {
		return problem(http.StatusForbidden, "To use your AI from another device, turn on the PIN in Settings, on the machine itself.")
	}
	return nil
}

func (h *Hub) aiFeatures(ctx context.Context, now ai.Settings) []aiFeature {
	list := []aiFeature{{ID: builder, App: "hub", AppName: "GORILLAGEAR Studio", Name: "Build a plug-in", Sends: "Your description and the rules for plug-ins", On: true}}
	needs := map[string][]string{}
	for _, a := range h.Apps(ctx) {
		for _, f := range a.Features {
			if f.AI != "" {
				needs[a.ID+"."+f.ID] = f.Needs
				list = append(list, aiFeature{ID: a.ID + "." + f.ID, App: a.ID, Feature: f.ID, AppName: a.Name, Name: f.Name, Sends: f.Sends,
					On: h.store().Feature(a.ID, f.ID, false), Switch: true})
			}
		}
	}
	for i := range list {
		list[i].Uses = now.Features[list[i].ID]
		list[i].Missing = []string{}
		for _, need := range needs[list[i].ID] {
			if name := ai.Sound[need]; name != "" && !h.aiStore().HasKey(need) {
				list[i].Missing = append(list[i].Missing, name)
			}
		}
	}
	return list
}

func (h *Hub) aiState(r *http.Request) (aiState, error) {
	now, err := h.aiStore().Settings()
	if err != nil {
		return aiState{}, aiProblem(err)
	}
	st := aiState{Default: now.Default, Providers: []aiProvider{}, Features: h.aiFeatures(r.Context(), now), Change: mayChangeAI(r) == nil}
	for _, p := range now.Providers {
		st.Providers = append(st.Providers, aiProvider{p, h.aiStore().HasKey(p.ID)})
	}
	for id, name := range ai.Sound {
		st.Sound = append(st.Sound, soundKey{id, name, h.aiStore().HasKey(id), now.Services[id].Region, ai.Regions[id]})
	}
	slices.SortFunc(st.Sound, func(a, b soundKey) int { return cmp.Compare(a.Name, b.Name) })
	if p, ok := now.For(builder); ok {
		st.Build = p.Name
		if err := h.maySpend(r); err != nil {
			st.NoBuild = err.Error()
		}
	}
	return st, nil
}

// kinds are the choices on the page. Each saves as one of the contract's types.
var kinds = map[string]ai.Provider{
	"claude": {ID: "claude", Type: ai.Claude, Name: "Claude"},
	"gemini": {ID: "gemini", Type: ai.Gemini, Name: "Gemini"},
	"openai": {ID: "openai", Type: ai.Compatible, Name: "OpenAI", URL: "https://api.openai.com/v1"},
	"local":  {Type: ai.Compatible, Name: "Local model"},
	"other":  {Type: ai.Compatible},
}

// addAI checks that the AI answers before saving it.
func (h *Hub) addAI(r *http.Request) error {
	var ask struct{ Kind, Name, URL, Key string }
	if err := body(r, &ask); err != nil {
		return err
	}
	p, ok := kinds[ask.Kind]
	key := strings.TrimSpace(ask.Key)
	if !ok {
		return problem(http.StatusBadRequest, "Pick which AI first.")
	}
	if p.ID != "" && key == "" {
		return problem(http.StatusBadRequest, "Paste your %s key first.", p.Name)
	}
	if strings.ContainsFunc(key, func(c rune) bool { return c <= ' ' || c > '~' }) {
		return problem(http.StatusBadRequest, "That doesn't look like a key. Copy it again, on its own.")
	}
	if p.ID == "" {
		if p.Name = cmp.Or(strings.TrimSpace(ask.Name), p.Name); p.Name == "" || len(p.Name) > 40 {
			return problem(http.StatusBadRequest, "Give it a short name.")
		}
		var err error
		if p.URL, err = ai.CleanURL(ask.URL); err != nil {
			return problem(http.StatusBadRequest, "%s.", sentence(err))
		}
		if p.ID = ai.NewID(p.Name); kinds[p.ID].ID != "" {
			p.ID += "-2"
		}
	}
	now, err := h.aiStore().Settings()
	if err != nil {
		return err
	}
	old, had := now.Find(p.ID)
	if had && (old.Type != p.Type || old.URL != p.URL) {
		// An old key must never go to a new address.
		return problem(http.StatusConflict, "There's already an AI called %s. Remove it first, or pick another name.", p.Name)
	}
	models, err := ai.Models(r.Context(), p, key)
	if err != nil {
		return err
	}
	p.Fast, p.Best = ai.Pick(models)
	if had && slices.Contains(models, old.Fast) && slices.Contains(models, old.Best) {
		p.Fast, p.Best = old.Fast, old.Best
	}
	return h.aiStore().Save(p, key)
}

func (h *Hub) aiProvider(r *http.Request) (ai.Provider, error) {
	now, err := h.aiStore().Settings()
	if err != nil {
		return ai.Provider{}, err
	}
	p, ok := now.Find(r.PathValue("id"))
	if !ok {
		return p, problem(http.StatusNotFound, "That AI isn't on this machine any more.")
	}
	return p, nil
}

func (h *Hub) aiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ai", func(w http.ResponseWriter, r *http.Request) {
		st, err := h.aiState(r)
		answer(w, st, err)
	})
	change := func(path string, do func(r *http.Request) error) {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
			err := mayChangeAI(r)
			if err == nil {
				err = aiProblem(do(r))
			}
			answer(w, struct{}{}, err)
		})
	}
	change("/api/ai/providers", h.addAI)
	change("/api/ai/providers/{id}/remove", func(r *http.Request) error { return h.aiStore().Remove(r.PathValue("id")) })
	change("/api/ai/providers/{id}/models", func(r *http.Request) error {
		var ask struct{ Fast, Best string }
		p, err := h.aiProvider(r)
		if err == nil {
			err = body(r, &ask)
		}
		if err != nil {
			return err
		}
		p.Fast, p.Best = cmp.Or(ask.Fast, p.Fast), cmp.Or(ask.Best, p.Best)
		return h.aiStore().Save(p, "")
	})
	// Asks for the list again, which also tests the key.
	mux.HandleFunc("POST /api/ai/providers/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		var models []string
		err := mayChangeAI(r)
		if err == nil {
			var p ai.Provider
			if p, err = h.aiProvider(r); err == nil {
				var key string
				if key, err = h.aiStore().Key(p.ID); err == nil {
					models, err = ai.Models(r.Context(), p, key)
				}
			}
		}
		answer(w, map[string][]string{"models": models}, aiProblem(err))
	})
	// The first AI brings one question: use it for everything, or pick.
	change("/api/ai/default", func(r *http.Request) error {
		var ask struct {
			ID         string
			Everything bool
		}
		if err := body(r, &ask); err != nil {
			return err
		}
		now, err := h.aiStore().Settings()
		if err != nil {
			return err
		}
		if _, ok := now.Find(ask.ID); !ok {
			return problem(http.StatusBadRequest, "Pick one of your AIs.")
		}
		if err := h.aiStore().SetDefault(ask.ID); err != nil || !ask.Everything {
			return err
		}
		for _, f := range h.aiFeatures(r.Context(), now) {
			if f.Switch {
				if err := h.store().SwitchFeature(f.App, f.Feature, true); err != nil {
					return err
				}
			}
		}
		return nil
	})
	change("/api/ai/features/{id}", func(r *http.Request) error {
		var ask struct{ Uses string }
		if err := body(r, &ask); err != nil {
			return err
		}
		now, err := h.aiStore().Settings()
		if err != nil {
			return err
		}
		id := r.PathValue("id")
		if _, ok := now.Find(ask.Uses); !ok && ask.Uses != "" || !slices.ContainsFunc(h.aiFeatures(r.Context(), now), func(f aiFeature) bool { return f.ID == id }) {
			return problem(http.StatusBadRequest, "Pick one of your AIs.")
		}
		return h.aiStore().SetFeature(id, ask.Uses)
	})
	change("/api/ai/sound/{id}", func(r *http.Request) error {
		var ask struct{ Key, Region string }
		if err := body(r, &ask); err != nil {
			return err
		}
		id := r.PathValue("id")
		if ai.Sound[id] == "" {
			return problem(http.StatusNotFound, "There's no sound service with that name.")
		}
		key := strings.TrimSpace(ask.Key)
		if key != "" {
			if places := ai.Regions[id]; len(places) > 0 && !slices.Contains(places, ask.Region) {
				return problem(http.StatusBadRequest, "Choose where your %s account is first.", ai.Sound[id])
			}
			if err := h.aiStore().SetRegion(id, ask.Region); err != nil {
				return err
			}
		}
		return h.aiStore().SetKey(id, key)
	})
	mux.HandleFunc("POST /api/build/make", func(w http.ResponseWriter, r *http.Request) {
		made, err := h.make(r)
		answer(w, made, aiProblem(err))
	})
}

// make has the person's AI write a plug-in. It stops if the page goes away, so
// nothing carries on costing money unseen.
func (h *Hub) make(r *http.Request) (any, error) {
	var ask struct{ App, Want string }
	if err := h.maySpend(r); err != nil {
		return nil, err
	}
	if err := body(r, &ask); err != nil {
		return nil, err
	}
	if strings.TrimSpace(ask.Want) == "" {
		return nil, problem(http.StatusBadRequest, "Say what it should do first.")
	}
	brief, err := plugins.Brief(ask.App, ask.Want, "")
	if err != nil {
		return nil, problem(http.StatusBadRequest, "Pick an app first.")
	}
	now, err := h.aiStore().Settings()
	if err != nil {
		return nil, err
	}
	p, ok := now.For(builder)
	if !ok {
		return nil, problem(http.StatusConflict, "Add an AI in Settings first.")
	}
	key, err := h.aiStore().Key(p.ID)
	if err != nil {
		return nil, err
	}
	if !h.making.TryLock() {
		return nil, problem(http.StatusConflict, "It's already making one. Wait for that to finish.")
	}
	defer h.making.Unlock()

	turns := []ai.Turn{{Role: "user", Text: brief}}
	for again := false; ; again = true {
		reply, err := ai.Ask(r.Context(), p, key, p.Best, turns)
		if err != nil {
			return nil, err
		}
		d, err := plugins.Read(reply, ask.App)
		if err == nil {
			var t tried
			if t, err = h.try(d); err == nil {
				return t, nil
			}
			if _, ours := err.(Problem); ours {
				return nil, err // nothing the AI could put right
			}
		}
		switch {
		case errors.Is(err, plugins.ErrNone) && len(reply) < 1500 && strings.TrimSpace(reply) != "":
			return map[string]string{"said": strings.TrimSpace(reply)}, nil // why it can't be done
		case again || strings.TrimSpace(reply) == "":
			return map[string]string{"problem": err.Error(), "fix": plugins.Fix(err)}, nil
		}
		// One mistake is common, and telling it what was wrong usually fixes it.
		turns = append(turns, ai.Turn{Role: "assistant", Text: reply}, ai.Turn{Role: "user", Text: plugins.Fix(err)})
	}
}

func aiProblem(err error) error {
	var p ai.Problem
	if errors.As(err, &p) {
		return problem(http.StatusBadGateway, "%s", p.Error())
	}
	return saved(err)
}

func sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:]
}
