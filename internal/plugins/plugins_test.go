package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestReadFindsThePluginInTheChat(t *testing.T) {
	for name, answer := range map[string]string{
		"page in a fence": "Sure! Here it is:\n\n```html\n" + clock + "\n```\nLet me know if you'd like changes.",
		"page alone":      clock,
		"pack in a fence": "Here you go\n```json\n" + lights + "\n```\n",
		"pack alone":      lights,
	} {
		if d, err := Read(answer, "multicam"); err != nil || !strings.HasPrefix(d.ID, "mine.") {
			t.Errorf("%s: %v %s", name, err, d.ID)
		}
	}
	// A made plug-in can't pass itself off as someone else's.
	d, err := Read(strings.Replace(clock, "mine.take-clock", "gorillagear.take-clock", 1), "multicam")
	if err != nil || d.ID != "mine.take-clock" || d.By != "" {
		t.Errorf("got %q by %q, %v", d.ID, d.By, err)
	}
}

func TestReadSaysWhatIsWrong(t *testing.T) {
	swap := func(from, to string) string { return strings.Replace(clock, from, to, 1) }
	for name, c := range map[string][2]string{
		"only chat":        {"Here is your plug-in. Enjoy!", "no plug-in"},
		"no manifest":      {swap(`id="suite-app"`, ""), "no manifest"},
		"broken manifest":  {swap(`"suite":1,`, `"suite":`), "valid JSON"},
		"no app":           {swap(`"for":["multicam"]`, `"for":[]`), "which app"},
		"other app":        {swap(`"for":["multicam"],"uses":{"take.log":1}`, `"for":["anysync"]`), "different app"},
		"unknown app":      {swap(`["multicam"]`, `["premiere"]`), "isn't in the suite"},
		"asks too much":    {swap("take.log", "record.all"), "can't give"},
		"a program":        {swap(`"type":"page"`, `"type":"service"`), `"type": "page"`},
		"bad id":           {swap("mine.take-clock", "mine.../../x"), `"id"`},
		"script from away": {swap("<body>", `<body><script src="https://example.com/x.js"></script>`), "internet"},
		"font from away":   {swap("<body>", `<body><style>@import "x"</style>`), "internet"},
		"onclick":          {swap("<b id", `<b onclick="x()" id`), "addEventListener"},
		"cut short":        {strings.TrimSuffix(clock, "</html>"), "no plug-in"},
	} {
		if _, err := Read(c[0], "multicam"); err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestPlaysOnlyWhatWasAskedFor(t *testing.T) {
	d, _ := Read(clock, "multicam")
	if len(d.Play()) != 6 {
		t.Errorf("got %d", len(d.Play()))
	}
	d.Uses = nil
	if p := d.Play(); len(p) != 1 || p[0].Event != "hello" {
		t.Error("sent something it didn't ask for")
	}
}

func TestTheBriefMakesSense(t *testing.T) {
	for app := range Apps {
		text, err := Brief(app, "  A big clock  ", "")
		if err != nil || strings.Contains(text, "{{") || !strings.Contains(text, "\nA big clock\n") || !strings.Contains(text, `"for": ["`+app+`"]`) {
			t.Errorf("%s: %v\n%s", app, err, text)
		}
	}
	if _, err := Brief("premiere", "x", ""); err == nil {
		t.Error("made a brief for an unknown app")
	}
}

func TestStore(t *testing.T) {
	s := Store{t.TempDir()}
	d, _ := Read(clock, "multicam")
	if err := s.Save(d); err != nil {
		t.Fatal(err)
	}
	list := s.List()
	if len(list) != 1 || !list[0].On || !list[0].Mine || len(list[0].Wants) != 1 {
		t.Fatalf("got %+v", list)
	}
	if err := s.Switch(d.ID, false); err != nil || s.List()[0].On {
		t.Error("still on")
	}
	if s.SwitchFeature("multicam", "zebra", false) != nil || s.Feature("multicam", "zebra", true) || !s.Feature("multicam", "other", true) {
		t.Error("the feature switch wasn't kept")
	}

	// An update that asks for more goes off until the person agrees again.
	s.Switch(d.ID, true)
	d.Uses, d.For = map[string]int{"take.log": 1, "captions": 1}, []string{"multicam", "piprompter"}
	suite.WriteJSON(filepath.Join(s.folder(d.ID), "suite-app.json"), d.Plugin)
	if a := s.List()[0]; a.On || !a.AsksMore {
		t.Errorf("got %+v", a)
	}
	if s.Settle() != nil || s.switches().Plugins[d.ID] {
		t.Error("the apps would still see it as on")
	}
	if s.Switch(d.ID, true) != nil || !s.List()[0].On || len(s.switches().Allowed[d.ID]) != 2 {
		t.Error("agreeing didn't switch it on")
	}

	d.ID = "someone.nosy"
	suite.WriteJSON(filepath.Join(s.folder(d.ID), "suite-app.json"), d.Plugin)
	if s.Switch(d.ID, true) == nil {
		t.Error("someone else's plug-in may hear what is said")
	}
	os.RemoveAll(s.folder(d.ID))
	d.ID = "mine.take-clock"

	keep := filepath.Join(s.Dir, "keep.txt")
	os.WriteFile(keep, nil, 0o644)
	for _, id := range []string{"..", "../..", "", "mine.other", "mine.take-clock/.."} {
		if s.Remove(id) == nil || s.Switch(id, true) == nil {
			t.Errorf("%q was accepted", id)
		}
	}
	if err := s.Remove(d.ID); err != nil || len(s.List()) != 0 {
		t.Error("not removed", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("removed too much")
	}

	// A switch file from a newer version is left as it is.
	os.WriteFile(s.switchFile(), []byte(`{"version":2}`), 0o644)
	if s.SwitchFeature("multicam", "zebra", true) == nil {
		t.Error("wrote over a newer file")
	}
}

func TestFrameGuardsEveryScript(t *testing.T) {
	page, policy := Frame("<script type=\"application/json\" id=\"suite-app\">{}</script><script>a()</script>\r\n<SCRIPT defer>b()\r\n</SCRIPT>")
	if strings.Count(page, guard) != 2 || strings.Count(policy, "'sha256-") != 2 || strings.Contains(policy, "script-src 'unsafe-inline'") || strings.Contains(page, "\r") {
		t.Errorf("%s\n%s", page, policy)
	}
	if _, policy = Frame("<p>"); !strings.Contains(policy, "script-src 'none'") {
		t.Error(policy)
	}
}
