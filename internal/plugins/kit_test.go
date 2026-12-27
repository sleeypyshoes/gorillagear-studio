package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const rail = `/* suite-app
{"suite":1,"id":"mine.rail","name":"Rail","kind":"plugin","type":"kit","version":"1.0.0","for":["multicam"],
 "kit":{"device":"slider","connect":{"how":"tcp","ports":[9000,80]}}}
*/
kit({connect() {}});`

func TestReadsKit(t *testing.T) {
	for name, answer := range map[string]string{"in a fence": "Here it is:\n```js\n" + rail + "\n```\nHave fun", "alone": rail} {
		d, err := Read(answer, "multicam")
		if err != nil || d.Kit.Device != "slider" || !strings.Contains(d.Code, "kit({connect") || strings.Contains(d.Code, "Have fun") {
			t.Errorf("%s: %v %+v", name, err, d)
		}
	}
	swap := func(from, to string) string { return strings.Replace(rail, from, to, 1) }
	for name, c := range map[string][2]string{
		"another app":    {swap(`"for":["multicam"]`, `"for":["piprompter"]`), "multicam"},
		"device":         {swap(`"slider"`, `"drone"`), `"device"`},
		"how":            {swap(`"tcp"`, `"usb"`), `"how"`},
		"no ports":       {swap(`,"ports":[9000,80]`, ``), `"ports"`},
		"a port":         {swap(`9000`, `90000`), "65535"},
		"any bluetooth":  {swap(`"how":"tcp","ports":[9000,80]`, `"how":"bluetooth"`), `"names"`},
		"a light":        {swap(`"slider"`, `"light"`), `"kelvin"`},
		"field taken":    {swap(`"ports":[9000,80]`, `"ports":[80],"fields":[{"key":"address","label":"A"}]`), "taken"},
		"a mistake":      {swap("kit({", "kit({{"), "mistake"},
		"asks for takes": {swap(`"for":`, `"uses":{"take.log":1},"for":`), "uses"},
	} {
		if _, err := Read(c[0], "multicam"); err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// Multicam makes the same words in multicam/kit/plugins.py, and its test has this same table.
func TestWhatKitAgreesTo(t *testing.T) {
	for in, want := range map[string]string{
		`{"device":"gimbal","connect":{"how":"none"}}`:                                                             "kit.gimbal",
		`{"device":"slider","connect":{"how":"none"}}`:                                                             "kit.slider",
		`{"device":"camera","connect":{"how":"http","ports":[8080,80,80]}}`:                                        "kit.camera reach.http:80,8080",
		`{"device":"other","connect":{"how":"http","https":true,"ports":[443]}}`:                                   "kit.other reach.https:443",
		`{"device":"slider","connect":{"how":"bluetooth","names":["Shark","Nano II"],"services":["ffe0","180f"]}}`: "kit.slider reach.bluetooth:Nano II,Shark|180f,ffe0",
	} {
		var k Kit
		json.Unmarshal([]byte(in), &k)
		if got := strings.Join(k.uses(), " "); got != want || k.check() != nil {
			t.Errorf("got %q, want %q, %v", got, want, k.check())
		}
	}
}

func TestKitAsksAgainWhenItWantsMore(t *testing.T) {
	s := Store{t.TempDir()}
	d, _ := Read(rail, "multicam")
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	if l := s.List(); len(l) != 1 || !l[0].On || len(l[0].Wants) != 2 {
		t.Fatalf("%+v", l)
	}
	if again, err := s.Draft("mine.rail"); err != nil || again.Code != d.Code {
		t.Error(err)
	}
	// Its files now want one more port
	path := filepath.Join(s.Dir, "plugins", "mine.rail", "suite-app.json")
	text, _ := os.ReadFile(path)
	var m map[string]any
	json.Unmarshal(text, &m)
	m["kit"].(map[string]any)["connect"].(map[string]any)["ports"] = []int{80, 9000, 22}
	text, _ = json.Marshal(m)
	os.WriteFile(path, text, 0o644)
	if l := s.List(); l[0].On || !l[0].AsksMore {
		t.Errorf("%+v", l[0])
	}
}

func TestTheExample(t *testing.T) {
	for _, d := range Examples {
		if err := d.Check(); err != nil || !slices.Contains(d.For, "multicam") {
			t.Error(d.ID, err, d.For)
		}
	}
	brief, err := Brief("multicam", "Control my rail", "")
	if err != nil || !strings.Contains(brief, "gorillagear.pretend-slider") || !strings.Contains(brief, "device.axes([{") {
		t.Error("the example isn't in the brief", err)
	}
}
