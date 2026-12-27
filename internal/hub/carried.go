package hub

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The settings of the parts, the same on two linked machines. Each part decides which of its settings are about the person and not
// about the machine, and lists those that were ever changed, with when, in settings-<part>.json in the shared folder. The hubs swap
// these lists, and what is newer on the other machine is left for the part in settings-for-<part>.json. The part takes it from
// there when it suits, and checks it as it would check anything a screen sends. Each file has one writer, so none needs a lock.
//
// There are no secrets in them. They go to whoever may use the machine, like the projects do.

const (
	studioItself = "hub"
	maxCarried   = 200     // settings of one part
	maxOfOne     = 4 << 10 // bytes in one
)

var carriers = []string{studioItself, "piprompter", "anysync"}

type setting struct {
	Value json.RawMessage `json:"value"`
	At    int64           `json:"at"` // milliseconds; 1 for what was there before anybody kept count
}

type settingsList struct {
	Version int                `json:"version"`
	Values  map[string]setting `json:"values"`
}

func (h *Hub) ownList(part string) string { return filepath.Join(h.Dir, "settings-"+part+".json") }
func (h *Hub) forList(part string) string { return filepath.Join(h.Dir, "settings-for-"+part+".json") }

// readList is what is in one, and nothing if it isn't there or a newer version made it.
func readList(path string) map[string]setting {
	var l settingsList
	if err := suite.ReadShared(path, &l); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("%s: %v", filepath.Base(path), err)
		}
		return nil
	}
	if l.Version != 1 {
		return nil
	}
	return l.Values
}

// carriedSettings is what this machine has, by part.
func (h *Hub) carriedSettings() (map[string]map[string]setting, error) {
	h.carrying.Lock()
	defer h.carrying.Unlock()
	if err := h.noteColours(); err != nil {
		return nil, err
	}
	all := map[string]map[string]setting{}
	for _, part := range carriers {
		if l := readList(h.ownList(part)); len(l) > 0 {
			all[part] = l
		}
	}
	return all, nil
}

// noteColours keeps count of Studio's own setting that comes along. The first time, nobody knows when it was chosen.
func (h *Hub) noteColours() error {
	now, own := suite.Theme(h.Dir), readList(h.ownList(studioItself))
	var was string
	json.Unmarshal(own["theme"].Value, &was)
	switch {
	case themes[now] && now != was && own == nil:
		return h.keepColours(now, 1)
	case themes[now] && now != was:
		return h.keepColours(now, max(time.Now().UnixMilli(), own["theme"].At+1))
	case own == nil:
		return suite.WriteJSON(h.ownList(studioItself), settingsList{1, map[string]setting{}})
	}
	return nil
}

func (h *Hub) keepColours(theme string, at int64) error {
	v, _ := json.Marshal(theme)
	return suite.WriteJSON(h.ownList(studioItself), settingsList{1, map[string]setting{"theme": {v, at}}})
}

// takeSettings leaves what is newer on the other machine for the part it is of.
func (h *Hub) takeSettings(theirs map[string]map[string]setting) error {
	h.carrying.Lock()
	defer h.carrying.Unlock()
	for _, part := range carriers {
		own, waiting := readList(h.ownList(part)), readList(h.forList(part))
		news := false
		for name, s := range theirs[part] {
			if s.At <= own[name].At || s.At <= waiting[name].At || name == "" || len(name) > 80 || len(s.Value) == 0 || len(s.Value) > maxOfOne {
				continue
			}
			if waiting == nil {
				waiting = map[string]setting{}
			}
			if _, known := waiting[name]; known || len(waiting) < maxCarried {
				waiting[name], news = s, true
			}
		}
		if !news {
			continue
		}
		if part == studioItself {
			var theme string
			if s := waiting["theme"]; json.Unmarshal(s.Value, &theme) == nil && themes[theme] {
				if err := errors.Join(suite.SetTheme(h.Dir, theme), h.keepColours(theme, s.At)); err != nil {
					return err
				}
			}
			continue
		}
		if err := suite.WriteJSON(h.forList(part), settingsList{1, waiting}); err != nil {
			return err
		}
	}
	return nil
}

// swapSettings brings this machine and the linked one up to date with each other.
func (h *Hub) swapSettings() error {
	ctx, cancel := context.WithTimeout(context.Background(), linkTimeout)
	defer cancel()
	mine, err := h.carriedSettings()
	if err != nil {
		return err
	}
	var theirs map[string]map[string]setting
	if err := h.other(ctx, "POST", "/api/setup/settings", mine, &theirs); err != nil {
		return err
	}
	return h.takeSettings(theirs)
}

func (h *Hub) keepSettings(stop <-chan struct{}) {
	wait := setupEvery
	for {
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		// The other machine being off, wanting its PIN or having an older Studio is said elsewhere.
		if wait = setupEvery; h.snapshot().Link != "" && h.swapSettings() != nil {
			wait = setupLater
		}
	}
}

func (h *Hub) settingsRoute(w http.ResponseWriter, r *http.Request) {
	var theirs map[string]map[string]setting
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxShared)).Decode(&theirs) != nil {
		answer(w, nil, problem(http.StatusBadRequest, "That wasn't understood."))
		return
	}
	mine, err := h.carriedSettings()
	if err == nil {
		err = h.takeSettings(theirs)
	}
	answer(w, mine, saved(err))
}
