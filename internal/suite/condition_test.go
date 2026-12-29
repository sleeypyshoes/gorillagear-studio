package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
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

func TestPowerOfAMac(t *testing.T) {
	for said, want := range map[string]string{
		"Now drawing from 'AC Power'\n": `{"battery":null,"mains":true}`,
		"Now drawing from 'AC Power'\n -InternalBattery-0 (id=1)\t62%; charging; 1:20 remaining present: true\n":         `{"battery":62,"mains":true}`,
		"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1)\t48%; discharging; 3:05 remaining present: true\n": `{"battery":48,"mains":false,"minutes_left":185}`,
		"Now drawing from 'Battery Power'\n -InternalBattery-0 (id=1)\t48%; discharging; (no estimate) present: true\n":  `{"battery":48,"mains":false}`,
		"": `{"battery":null,"mains":null}`,
	} {
		if got, _ := json.Marshal(macPower(said)); string(got) != want {
			t.Errorf("%q: %s, want %s", said, got, want)
		}
	}
}

func TestWhatThePhoneAppWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, toldFile)
	is := func(what, text, want string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		p, h := FromPhoneApp(dir)
		if got, _ := json.Marshal([]any{p, h}); string(got) != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	is("an iPad", `{"battery":62,"charging":true,"hot":false}`, `[{"battery":62,"mains":true},{}]`)
	is("a phone that is too hot", `{"battery":9,"charging":false,"hot":true}`, `[{"battery":9,"mains":false},{"slowed":true,"level":"hot"}]`)
	is("one that doesn't know its battery", `{"battery":-1}`, `[null,null]`)
	is("half a file", `{"batt`, `[null,null]`)
	is("again", `{"battery":62}`, `[{"battery":62,"mains":null},null]`)
	old := time.Now().Add(-10 * time.Minute)
	os.Chtimes(path, old, old)
	if p, h := FromPhoneApp(dir); p != nil || h != nil {
		t.Error("from an app that has stopped:", p, h)
	}
}
