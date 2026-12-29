package suite

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Power is what this machine runs on. What isn't known is nil.
type Power struct {
	Battery *int  `json:"battery"` // per cent, of the machine's own
	Mains   *bool `json:"mains"`   // power is coming in
	Minutes *int  `json:"minutes_left,omitempty"`
}

// Heat is how warm the processor is. A Raspberry Pi slows itself down from 80 °C, and says so. A phone says only that it is too hot.
type Heat struct {
	Celsius *float64 `json:"celsius,omitempty"`
	Slowed  bool     `json:"slowed,omitempty"`     // it holds itself back now, for the heat
	Starved bool     `json:"weak_power,omitempty"` // its supply gives too little power now
	Level   string   `json:"level,omitempty"`      // "hot" or nothing
}

const tooHot = 80 // where a Raspberry Pi starts to slow down

// heat reads what Linux gives: thousandths of a degree, and a Raspberry Pi's flags. Only those of now count, and not those of earlier.
func heat(milli int, flags uint64) *Heat {
	const starved, slowed, limited = 1 << 0, 1 << 2, 1 << 3
	c := math.Round(float64(milli)/100) / 10
	h := &Heat{Celsius: &c, Slowed: flags&(slowed|limited) != 0, Starved: flags&starved != 0}
	if c >= tooHot {
		h.Level = "hot"
	}
	return h
}

// power reads what Windows gives: 255, or all ones, is "not known", and flag 128 is "no battery".
func power(line, flag, percent byte, seconds uint32) Power {
	var p Power
	if line <= 1 {
		in := line == 1
		p.Mains = &in
	}
	if flag != 255 && flag&128 == 0 && percent <= 100 {
		n := int(percent)
		p.Battery = &n
		if line == 0 && seconds != 1<<32-1 {
			m := int(seconds / 60)
			p.Minutes = &m
		}
	}
	return p
}

var (
	macPercent = regexp.MustCompile(`InternalBattery[^\n]*?(\d+)%`)
	macLeft    = regexp.MustCompile(`discharging; (\d+):(\d\d) remaining`)
)

// macPower reads what "pmset -g batt" prints.
func macPower(said string) Power {
	var p Power
	if in := strings.Contains(said, "'AC Power'"); in || strings.Contains(said, "'Battery Power'") {
		p.Mains = &in
	}
	if m := macPercent.FindStringSubmatch(said); m != nil {
		n, _ := strconv.Atoi(m[1])
		p.Battery = &n
	}
	if m := macLeft.FindStringSubmatch(said); m != nil {
		h, _ := strconv.Atoi(m[1])
		min, _ := strconv.Atoi(m[2])
		min += h * 60
		p.Minutes = &min
	}
	return p
}

// Told is what a phone or tablet says of itself. The Studio app is told by the phone, and passes it on.
type Told struct {
	Battery  *int  `json:"battery"`
	Charging *bool `json:"charging"`
	Hot      *bool `json:"hot"`
}

// Read makes the same of it as of any machine. What makes no sense is left out.
func (t Told) Read() (*Power, *Heat) {
	var p *Power
	if t.Battery != nil && *t.Battery >= 0 && *t.Battery <= 100 {
		p = &Power{Battery: t.Battery, Mains: t.Charging}
	}
	if t.Hot == nil {
		return p, nil
	}
	h := &Heat{Slowed: *t.Hot}
	if *t.Hot {
		h.Level = "hot"
	}
	return p, h
}

const (
	toldFile = "condition.json" // the phone app writes it twice a minute, in Studio's own folder
	toldFor  = 2 * time.Minute
)

// FromPhoneApp is nil, nil unless the phone app wrote it just now.
func FromPhoneApp(dir string) (*Power, *Heat) {
	path := filepath.Join(dir, toldFile)
	var t Told
	if info, err := os.Stat(path); err != nil || time.Since(info.ModTime()) > toldFor || ReadShared(path, &t) != nil {
		return nil, nil
	}
	return t.Read()
}
