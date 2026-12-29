package suite

import "math"

// Power is what this machine runs on. What isn't known is nil.
type Power struct {
	Battery *int  `json:"battery"` // per cent, of the machine's own
	Mains   *bool `json:"mains"`   // power is coming in
	Minutes *int  `json:"minutes_left,omitempty"`
}

// Heat is how warm the processor is. A Raspberry Pi slows itself down from 80 °C, and says so.
type Heat struct {
	Celsius float64 `json:"celsius"`
	Slowed  bool    `json:"slowed,omitempty"`     // it holds itself back now, for the heat
	Starved bool    `json:"weak_power,omitempty"` // its supply gives too little power now
	Level   string  `json:"level,omitempty"`      // "hot" or nothing
}

const tooHot = 80 // where a Raspberry Pi starts to slow down

// heat reads what Linux gives: thousandths of a degree, and a Raspberry Pi's flags. Only those of now count, and not those of earlier.
func heat(milli int, flags uint64) *Heat {
	const starved, slowed, limited = 1 << 0, 1 << 2, 1 << 3
	h := &Heat{Celsius: math.Round(float64(milli)/100) / 10, Slowed: flags&(slowed|limited) != 0, Starved: flags&starved != 0}
	if h.Celsius >= tooHot {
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
