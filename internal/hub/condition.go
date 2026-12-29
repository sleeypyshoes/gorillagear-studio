package hub

import (
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// How a machine is doing, in words an AI can pass on. The page shows the same Status.

// lastState is another machine when it last answered, for when it doesn't any more.
type lastState struct {
	at    time.Time
	State State
}

// Last is that for a page: what it was doing is in its apps and in the shoots it was working on.
type Last struct {
	At      int64          `json:"at"`
	Machine Machine        `json:"machine"`
	Status  Status         `json:"status"`
	Apps    []suite.App    `json:"apps"`
	Shoots  []shoots.Shoot `json:"shoots"`
}

func (h *Hub) lastHeard(id string) *Last {
	v, ok := h.lastStates.Load(id)
	if !ok {
		return nil
	}
	l := v.(lastState)
	out := &Last{At: l.at.UnixMilli(), Machine: l.State.Machine, Status: l.State.Status, Apps: l.State.Apps, Shoots: []shoots.Shoot{}}
	for _, s := range l.State.Shoots {
		if s.Status == shoots.Working {
			out.Shoots = append(out.Shoots, s)
		}
	}
	return out
}

// ---- Phones, tablets and computers that join in, each as it says itself

type toldNote struct {
	at    time.Time
	power *suite.Power
	heat  *suite.Heat
}

const saidFor = 3 * time.Minute // a page says it once a minute

// tells is a device's page saying how the device is. Only the Studio app and some browsers know.
func (h *Hub) tells(r *http.Request) error {
	var ask struct {
		ID string `json:"id"`
		suite.Told
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if isLocal(r) || !h.nearby(r) {
		return nil
	}
	id := ask.ID
	if on, _ := suite.PINRequired(h.Dir); on {
		id, _ = suite.DeviceOf(h.Dir, tokenOf(r))
	} else if !slices.ContainsFunc(h.visited(), func(d visitor) bool { return d.ID == id }) {
		return nil // one that never said what it is, or was taken off
	}
	if id == "" {
		return nil
	}
	p, w := ask.Read()
	h.told.Range(func(k, v any) bool {
		if time.Since(v.(toldNote).at) > saidFor {
			h.told.Delete(k)
		}
		return true
	})
	h.told.Store(id, toldNote{time.Now(), p, w})
	return nil
}

func (h *Hub) withCondition(list []Joined) []Joined {
	for i := range list {
		var newest time.Time
		for _, id := range list[i].IDs {
			if v, ok := h.told.Load(id); ok {
				if n := v.(toldNote); time.Since(n.at) < saidFor && n.at.After(newest) {
					newest, list[i].Power, list[i].Heat = n.at, n.power, n.heat
				}
			}
		}
	}
	return list
}

// devicesNow is those for an AI: only the ones that are here and say how they are.
func (h *Hub) devicesNow() []object {
	out := []object{}
	for _, d := range h.joined(nil) {
		if d.Power != nil || d.Heat != nil {
			c := condition(Status{Power: d.Power, Heat: d.Heat})
			o := object{"name": d.Name, "kind": d.Kind, "power": c["power"]}
			if w := c["warnings"]; w != nil {
				o["warnings"] = w
			}
			out = append(out, o)
		}
	}
	return out
}

const unknown = "not known"

// conditionOf says also why a Pi's battery isn't known, where that is something to do about.
func conditionOf(kind string, apps []suite.App, st Status) object {
	out := condition(st)
	if power := out["power"].(object); kind == suite.Pi && power["battery_percent"] == unknown {
		if a, ok := find(apps, "piprompter"); !ok || !a.Running {
			power["note"] = "PiPrompter reads the Pi's batteries, and it isn't open there."
		}
	}
	return out
}

func condition(st Status) object {
	power := object{"battery_percent": any(unknown), "power_coming_in": any(unknown)}
	if p := st.Power; p != nil {
		if p.Battery != nil {
			power["battery_percent"] = *p.Battery
		} else if p.Mains != nil && *p.Mains {
			power["battery_percent"] = "none, it runs on the mains"
		}
		if p.Mains != nil {
			power["power_coming_in"] = *p.Mains
		}
		if p.Minutes != nil {
			power["minutes_left"] = *p.Minutes
		}
	} else {
		for _, b := range st.Batteries { // from a Studio of before there was Power
			if b.Name == "Pi" && b.Percent != nil {
				power["battery_percent"], power["power_coming_in"] = *b.Percent, b.Charging
				if b.MinutesLeft != nil {
					power["minutes_left"] = *b.MinutesLeft
				}
			}
		}
	}
	out := object{"power": power, "temperature_c": any(unknown), "space": any(unknown), "wifi": any(unknown)}
	others := []object{}
	for _, b := range st.Batteries {
		if b.Name == "Pi" {
			continue
		}
		o := object{"name": b.Name, "percent": any(unknown)}
		if b.Percent != nil {
			o["percent"] = *b.Percent
		}
		if b.MinutesLeft != nil {
			o["minutes_left"] = *b.MinutesLeft
		}
		others = append(others, o)
	}
	if len(others) > 0 {
		out["other_batteries"] = others
	}
	warn := []string{}
	if w := st.Heat; w != nil {
		if w.Celsius != nil {
			out["temperature_c"] = *w.Celsius
		}
		if w.Level != "" {
			warn = append(warn, "It is too hot.")
		}
		if w.Slowed {
			warn = append(warn, "It has slowed itself down, for the heat.")
		}
		if w.Starved {
			warn = append(warn, "Its power supply gives too little power.")
		}
	}
	for _, b := range st.Batteries {
		if b.Level != "" {
			name := b.Name + " battery"
			if b.Name == "Pi" {
				name = "own battery"
			}
			warn = append(warn, "Its "+name+" is "+b.Level+".")
		}
	}
	if s := st.Space; s != nil {
		gb := func(n uint64) float64 { return math.Round(float64(n) / 1e9) }
		out["space"] = object{"free_gb": gb(s.Free), "total_gb": gb(s.Total)}
	}
	if w := st.Wifi; w != nil {
		o := object{"connected": w.Connected, "hotspot": w.Hotspot}
		if w.Signal != nil {
			o["signal_percent"] = *w.Signal
		}
		if w.Band != "" {
			o["band_ghz"] = w.Band
		}
		if w.Note != "" {
			o["note"] = w.Note
		}
		out["wifi"] = o
	}
	if len(warn) > 0 {
		out["warnings"] = warn
	}
	return out
}

// doingNow says what the apps are in the middle of, and which shoots are being worked on there.
func doingNow(machine string, apps []suite.App, list []shoots.Shoot) string {
	is := []string{}
	for _, a := range apps {
		if len(a.Busy) > 0 {
			is = append(is, a.Name+" is "+strings.Join(a.Busy, " and "))
		}
	}
	for _, s := range list {
		if s.Status == shoots.Working && strings.EqualFold(s.Machine, machine) {
			is = append(is, "working on "+s.Name)
		}
	}
	if len(is) == 0 {
		return "nothing"
	}
	return strings.Join(is, ", ")
}
