package hub

import (
	"math"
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
		out["temperature_c"] = w.Celsius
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
