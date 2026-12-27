package hub

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// What a recording that has no part is of, by what was said in it. PiPrompter sets its words beside the parts' scripts, so
// that the guess is more than a name and a day.

const (
	aboutPath  = "/assist/about" // of PiPrompter, from 0.37.0
	aboutMost  = 20
	aboutAgain = 30 * time.Second
)

type about struct {
	Seconds float64            `json:"seconds"`
	Words   int                `json:"words"`
	Begins  string             `json:"begins"`
	Note    string             `json:"note"`
	Fits    map[string]float64 `json:"fits"`
}

// heardNote keeps the last answer for the page, which asks again every few seconds.
type heardNote struct {
	mu   sync.Mutex
	at   time.Time
	busy bool
	said map[string]about
}

// abouts asks PiPrompter of the newest recordings with no part, by their id here. With listen it also begins to make out the
// words of those it has none of.
func (h *Hub) abouts(ctx context.Context, v projects.View, listen bool) map[string]about {
	stamps, ids, ask := h.stamps(ctx), map[string]string{}, []string{}
	dirs := map[string]string{}
	for _, s := range h.recordings() {
		dirs[projects.ID(s)] = stamps[s.Dir]
	}
	for _, l := range v.Loose {
		if s := dirs[l.ID]; s != "" && !l.Aside && len(ask) < aboutMost {
			ask, ids[s] = append(ask, s), l.ID
		}
	}
	out := map[string]about{}
	if len(ask) == 0 {
		return out
	}
	scripts := []object{}
	for _, p := range v.Projects {
		for _, part := range p.Parts {
			if !p.Archived && part.Script != nil && part.Script.Filename != "" {
				scripts = append(scripts, object{"key": part.ID, "filename": part.Script.Filename, "source": part.Script.Source})
			}
		}
	}
	var got struct {
		Recordings map[string]about `json:"recordings"`
	}
	if h.app(ctx, thePrompter, "POST", aboutPath, object{"recordings": ask, "scripts": scripts, "listen": listen}, &got) != nil {
		return out // closed, or older: the names and days are all there is to go by
	}
	for stamp, a := range got.Recordings {
		a.Begins = strings.TrimSpace(clean(a.Begins))
		out[ids[stamp]] = a
	}
	return out
}

func fits(said map[string]about) map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	for id, a := range said {
		if len(a.Fits) > 0 {
			out[id] = a.Fits
		}
	}
	return out
}

// hear betters the guesses of the page by the words, from what was found a moment ago. It never waits for PiPrompter.
func (h *Hub) hear(ctx context.Context, v *projects.View) {
	h.heard.mu.Lock()
	defer h.heard.mu.Unlock()
	if !h.heard.busy && time.Since(h.heard.at) > aboutAgain && len(v.Loose) > 0 {
		h.heard.busy = true
		at := *v
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		go func() {
			defer cancel()
			said := h.abouts(ctx, at, false)
			h.heard.mu.Lock()
			h.heard.said, h.heard.at, h.heard.busy = said, time.Now(), false
			h.heard.mu.Unlock()
		}()
	}
	v.Hear(fits(h.heard.said))
}
