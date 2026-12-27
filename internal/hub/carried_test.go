package hub

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func listed(t *testing.T, path string) map[string]setting {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var l settingsList
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	return l.Values
}

func swap(t *testing.T, h *Hub) {
	t.Helper()
	if err := h.swapSettings(); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsComeAlongBothWays(t *testing.T) {
	pc, pi, _, _ := linkedPair(t)
	write(t, pc.ownList("piprompter"), `{"version":1,"values":{"a":{"value":1.8,"at":50},"b":{"value":"old","at":10},"same":{"value":1,"at":1}}}`)
	write(t, pi.ownList("piprompter"), `{"version":1,"values":{"b":{"value":"new","at":20},"same":{"value":2,"at":1}}}`)
	write(t, pi.ownList("anysync"), `{"version":1,"values":{"proxy.quality":{"value":"small","at":5}}}`)
	swap(t, pc)
	got := listed(t, pi.forList("piprompter"))
	if len(got) != 1 || string(got["a"].Value) != "1.8" || got["a"].At != 50 {
		t.Error("to the Pi, only what is newer:", got)
	}
	got = listed(t, pc.forList("piprompter"))
	if len(got) != 1 || string(got["b"].Value) != `"new"` {
		t.Error("to the PC, only what is newer:", got)
	}
	if got = listed(t, pc.forList("anysync")); string(got["proxy.quality"].Value) != `"small"` {
		t.Error("of a part that was never opened here:", got)
	}
	before, _ := os.Stat(pc.forList("piprompter"))
	swap(t, pc)
	if after, _ := os.Stat(pc.forList("piprompter")); !os.SameFile(before, after) {
		t.Error("written again with nothing new")
	}
}

func TestTheColoursComeAlong(t *testing.T) {
	pc, pi, _, _ := linkedPair(t)
	if err := suite.SetTheme(pi.Dir, "dark"); err != nil {
		t.Fatal(err)
	}
	swap(t, pc)
	if got := suite.Theme(pc.Dir); got != "dark" {
		t.Fatal("chosen on one before they met:", got)
	}
	suite.SetTheme(pc.Dir, "light")
	swap(t, pc)
	if got := suite.Theme(pi.Dir); got != "light" {
		t.Fatal("changed on the PC:", got)
	}
	suite.SetTheme(pi.Dir, "blue")
	swap(t, pc)
	if a, b := suite.Theme(pi.Dir), suite.Theme(pc.Dir); a != "blue" || b != "blue" {
		t.Fatal("changed on the Pi:", a, b)
	}
}

func TestEachKeepsItsOwnColoursIfBothHadChosen(t *testing.T) {
	pc, pi, _, _ := linkedPair(t)
	suite.SetTheme(pc.Dir, "dark")
	suite.SetTheme(pi.Dir, "light")
	swap(t, pc)
	swap(t, pc)
	if a, b := suite.Theme(pc.Dir), suite.Theme(pi.Dir); a != "dark" || b != "light" {
		t.Fatal(a, b)
	}
}

func TestSettingsThatMakeNoSense(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	long := `"` + strings.Repeat("x", maxOfOne) + `"`
	code, text := ask(h, here, "POST", "/api/setup/settings",
		`{"piprompter":{"long":{"value":`+long+`,"at":9},"":{"value":1,"at":9}},"../evil":{"a":{"value":1,"at":9}},"hub":{"theme":{"value":"plaid","at":9}}}`)
	if code != 200 {
		t.Fatal(code, text)
	}
	if listed(t, h.forList("piprompter")) != nil || suite.Theme(h.Dir) != "" {
		t.Error("taken all the same")
	}
	if code, _ := ask(h, here, "POST", "/api/setup/settings", `[`); code != 400 {
		t.Error(code)
	}
	write(t, h.ownList("piprompter"), `{"version":2,"values":{"a":{"value":1,"at":9}}}`)
	if _, text := ask(h, here, "POST", "/api/setup/settings", `{}`); strings.Contains(text, "piprompter") {
		t.Error("a list of a newer version was passed on:", text)
	}
}
