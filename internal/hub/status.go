package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// How the machine itself is doing, for the top of every page: full screen
// hides the system's own bar, and a Pi may not have one. PiPrompter already
// watches the batteries and the Wi-Fi, so it is asked instead of a second
// program reading the same hardware.

const (
	statusKeeps = 10 * time.Second
	statusWait  = 600 * time.Millisecond
)

type Battery struct {
	Name        string `json:"name"`
	Percent     *int   `json:"percent"`  // nil: it isn't answering
	Charging    bool   `json:"charging"` // power is coming in
	MinutesLeft *int   `json:"minutes_left,omitempty"`
	Level       string `json:"level,omitempty"` // "low", "critical" or nothing
}

type Wifi struct {
	Connected bool   `json:"connected"`
	Hotspot   bool   `json:"hotspot"`
	Band      string `json:"band,omitempty"`
	Signal    *int   `json:"signal,omitempty"`
	Bars      int    `json:"bars"`
	Level     string `json:"level,omitempty"`
	Note      string `json:"note,omitempty"` // why it has that level, in PiPrompter's words: "No internet"
}

type Space struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
}

type Status struct {
	Batteries []Battery `json:"batteries"`
	Wifi      *Wifi     `json:"wifi,omitempty"`
	Space     *Space    `json:"space,omitempty"`
	Clips     *Clips    `json:"clips,omitempty"`
	// What the machine itself runs on: a Pi's battery board, or a laptop's battery. Batteries has the Pi's too, for the top of the page.
	Power *suite.Power `json:"power,omitempty"`
	Heat  *suite.Heat  `json:"heat,omitempty"`
}

// Clips are those coming in from a card or a camera, in PiPrompter's words.
type Clips struct {
	Line string `json:"line"`
}

type statusNote struct {
	mu   sync.Mutex
	last Status
	at   time.Time
}

func (h *Hub) status(ctx context.Context, folders []string) Status {
	h.stood.mu.Lock()
	defer h.stood.mu.Unlock()
	if time.Since(h.stood.at) < statusKeeps {
		return h.stood.last
	}
	st := Status{Batteries: []Battery{}, Space: space(folders), Heat: suite.HowWarm()}
	if p := suite.OwnPower(); p.Battery != nil || p.Mains != nil {
		st.Power = &p
	}
	if h.onPhone() {
		if p, w := suite.FromPhoneApp(h.Dir); p != nil || w != nil {
			st.Power, st.Heat = p, w
		}
	}
	if a, ok := find(h.Apps(ctx), "piprompter"); ok && a.Running && a.Port > 0 {
		h.askPrompter(context.WithoutCancel(ctx), suite.LocalURL(a.Port), &st)
	}
	h.stood.last, h.stood.at = st, time.Now()
	return st
}

// space is of the drive the shoots go on, as that is the one that fills up.
func space(folders []string) *Space {
	if home, err := os.UserHomeDir(); err == nil {
		folders = append(folders[:len(folders):len(folders)], home)
	}
	for _, f := range folders {
		if free, total, err := suite.Space(f); err == nil && total > 0 {
			return &Space{free, total}
		}
	}
	return nil
}

func (h *Hub) askPrompter(ctx context.Context, base string, st *Status) {
	ctx, cancel := context.WithTimeout(ctx, statusWait)
	defer cancel()
	var big struct {
		Available bool   `json:"available"`
		Percent   *int   `json:"percent"`
		Level     string `json:"level"`
		Minutes   *int   `json:"minutes_left"`
	}
	var pi struct {
		Available bool  `json:"available"`
		Battery   *int  `json:"battery"`
		Plugged   *bool `json:"plugged"` // null: not known yet
		Low       bool  `json:"low"`
		Minutes   *int  `json:"minutes_left"`
	}
	var net struct {
		Available bool `json:"available"`
		Wifi
	}
	var footage struct {
		List struct {
			Line string            `json:"line"`
			Rows []json.RawMessage `json:"rows"`
		} `json:"list"`
	}
	var wg sync.WaitGroup
	for path, into := range map[string]any{"/battery": &big, "/ups": &pi, "/net": &net, "/footage": &footage} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			read(ctx, base+path, into)
		}()
	}
	wg.Wait()

	if big.Available {
		b := Battery{Name: "V-lock", Percent: big.Percent, MinutesLeft: big.Minutes}
		switch big.Level {
		case "low", "critical":
			b.Level = big.Level
		case "missing":
			b.Percent, b.MinutesLeft = nil, nil
		}
		st.Batteries = append(st.Batteries, b)
	}
	if pi.Available && pi.Battery != nil {
		in := pi.Plugged != nil && *pi.Plugged
		b := Battery{Name: "Pi", Percent: pi.Battery, Charging: in, MinutesLeft: pi.Minutes}
		if !in && *pi.Battery <= 10 {
			b.Level = "critical"
		} else if pi.Low {
			b.Level = "low"
		}
		st.Batteries = append(st.Batteries, b)
		st.Power = &suite.Power{Battery: pi.Battery, Mains: pi.Plugged, Minutes: pi.Minutes}
	}
	if net.Available {
		st.Wifi = &net.Wifi
	}
	if len(footage.List.Rows) > 0 {
		st.Clips = &Clips{footage.List.Line}
	}
}

// read leaves into as it was if there is no good answer: what isn't known isn't shown.
func read(ctx context.Context, url string, into any) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		_ = suite.ReadJSON(res.Body, into)
	}
}
