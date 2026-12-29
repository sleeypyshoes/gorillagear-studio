package suite

import (
	"encoding/json"
	"testing"
)

func TestHeatOfAPi(t *testing.T) {
	for _, c := range []struct {
		milli int
		flags uint64
		want  string
	}{
		{54321, 0, `{"celsius":54.3}`},
		{61000, 0x50005, `{"celsius":61,"slowed":true,"weak_power":true}`},
		{61000, 0xd0000, `{"celsius":61}`}, // all of that was earlier
		{83200, 0x8, `{"celsius":83.2,"slowed":true,"level":"hot"}`},
	} {
		if got, _ := json.Marshal(heat(c.milli, c.flags)); string(got) != c.want {
			t.Errorf("%d %x: %s, want %s", c.milli, c.flags, got, c.want)
		}
	}
}

func TestPowerOfAWindowsMachine(t *testing.T) {
	for _, c := range []struct {
		name                string
		line, flag, percent byte
		seconds             uint32
		want                string
	}{
		{"a desktop", 1, 128, 255, 1<<32 - 1, `{"battery":null,"mains":true}`},
		{"a laptop that charges", 1, 8, 62, 1<<32 - 1, `{"battery":62,"mains":true}`},
		{"a laptop on its battery", 0, 0, 40, 5400, `{"battery":40,"mains":false,"minutes_left":90}`},
		{"one that was only just unplugged", 0, 0, 40, 1<<32 - 1, `{"battery":40,"mains":false}`},
		{"nothing known", 255, 255, 255, 1<<32 - 1, `{"battery":null,"mains":null}`},
	} {
		if got, _ := json.Marshal(power(c.line, c.flag, c.percent, c.seconds)); string(got) != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
