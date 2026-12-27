package suite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func answering(t *testing.T, text string) int {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(text)) }))
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL)
	port, _ := strconv.Atoi(u.Port())
	return port
}

func app(t *testing.T, dir, id string) App {
	t.Helper()
	for _, a := range Discover(context.Background(), dir, Pi) {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("%s not listed", id)
	return App{}
}

func TestInstalledIgnoresBadEntries(t *testing.T) {
	dir := t.TempDir()
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	write(t, filepath.Join(dir, "apps", "good.json"), `{"id":"good","kind":"app","launch":[`+string(quoted)+`],"later":{"x":1},"provides":["new shape"]}`)
	write(t, filepath.Join(dir, "apps", "service.json"), `{"id":"service","kind":"app","launch":[]}`)
	write(t, filepath.Join(dir, "apps", "gone.json"), `{"id":"gone","kind":"app","launch":["/no/such/program"]}`)
	write(t, filepath.Join(dir, "apps", "relative.json"), `{"id":"relative","kind":"app","launch":["sh"]}`)
	write(t, filepath.Join(dir, "apps", "liar.json"), `{"id":"good","kind":"app","launch":[]}`)
	write(t, filepath.Join(dir, "apps", "half.json"), `{"id":"ha`)
	got := Installed(dir)
	if len(got) != 2 || got[0].ID != "good" || got[1].ID != "service" {
		t.Fatalf("got %+v", got)
	}
}

func TestRunningIsCheckedWithAPing(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "apps", "multicam.json"), `{"id":"multicam","kind":"app","version":"1","launch":[],"serves":{"port":1,"page":"/"}}`)
	run := filepath.Join(dir, "running", "multicam.json")

	write(t, run, `{"port":1,"pid":1}`)
	if a := app(t, dir, "multicam"); a.Running || !a.Installed {
		t.Errorf("a leftover note was believed: %+v", a)
	}
	write(t, run, `{"port":`+strconv.Itoa(answering(t, `{"id":"something-else"}`))+`}`)
	if app(t, dir, "multicam").Running {
		t.Error("another program's answer was believed")
	}
	port := answering(t, `{"id":"multicam","version":"2","busy":["recording","???"]}`)
	write(t, run, `{"port":`+strconv.Itoa(port)+`}`)
	a := app(t, dir, "multicam")
	if !a.Running || a.Port != port || a.Version != "2" || len(a.Busy) != 1 {
		t.Errorf("got %+v", a)
	}
	write(t, run, `{"port":`+strconv.Itoa(answering(t, `{"app":"multicam-viewer","version":"0.15"}`))+`}`)
	if !app(t, dir, "multicam").Running {
		t.Error("today's Multicam wasn't recognised")
	}
}

func TestSlowAppIsStillOpen(t *testing.T) {
	done := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer slow.Close()
	defer close(done)
	port := slow.URL[strings.LastIndex(slow.URL, ":")+1:]
	dir := t.TempDir()
	write(t, filepath.Join(dir, "apps", "multicam.json"), `{"id":"multicam","kind":"app","version":"1","launch":[],"serves":{"port":1,"page":"/"}}`)
	run := filepath.Join(dir, "running", "multicam.json")
	write(t, run, `{"port":`+port+`,"pid":`+strconv.Itoa(os.Getpid())+`}`)
	if a := app(t, dir, "multicam"); !a.Running || a.Version != "1" {
		t.Errorf("an app too busy to answer counts as closed: %+v", a)
	}
	write(t, run, `{"port":`+port+`,"pid":99999999}`)
	if app(t, dir, "multicam").Running {
		t.Error("a process that has gone counts as open")
	}
}

func TestAppWithNoPage(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "apps", "anysync.json"), `{"id":"anysync","kind":"app","launch":[]}`)
	run := filepath.Join(dir, "running", "anysync.json")
	write(t, run, `{"pid":`+strconv.Itoa(os.Getpid())+`}`)
	if a := app(t, dir, "anysync"); !a.Running || a.HasPage {
		t.Errorf("got %+v", a)
	}
	write(t, run, `{"pid":99999999}`)
	if app(t, dir, "anysync").Running {
		t.Error("a process that has gone counts as open")
	}
}

func TestPIN(t *testing.T) {
	for text, want := range map[string]bool{`{"version":1,"pin_required":false}`: false, `{"version":1,"pin_required":true}`: true, `{"version":1}`: true, `{`: true, `{"version":2,"pin_required":false}`: true} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "security.json"), text)
		if got, chosen := PINRequired(dir); got != want || !chosen {
			t.Errorf("%s: got %v %v", text, got, chosen)
		}
	}
	if _, chosen := PINRequired(t.TempDir()); chosen {
		t.Error("a missing file counts as a choice")
	}
}

func TestSharedFilesKeepWhatTheyDontKnow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	write(t, path, `{"version":1,"theme":"blue","later":{"x":1}}`)
	if err := SetTheme(dir, "light"); err != nil || Theme(dir) != "light" {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !json.Valid(data) || !strings.Contains(string(data), `"later"`) {
		t.Errorf("lost a field: %s", data)
	}
	for _, text := range []string{`{"version":2,"theme":"blue"}`, `{"theme":`} {
		write(t, path, text)
		if SetTheme(dir, "light") == nil {
			t.Errorf("wrote over %s", text)
		}
	}
	for _, c := range [][2]string{{"/b", ""}, {"/a", ""}, {"/a", ""}, {"", "/b"}} {
		if err := ChangeShootFolders(dir, c[0], c[1]); err != nil {
			t.Fatal(err)
		}
	}
	if got := ShootFolders(dir); len(got) != 1 || got[0] != "/a" {
		t.Errorf("got %v", got)
	}
}

func TestRegister(t *testing.T) {
	dir := t.TempDir()
	e := Entry{Manifest: Manifest{ID: "hub", Kind: "hub"}, InstalledAt: "first", Launch: []string{}}
	done, err := Register(dir, e, Running{Port: 5, PID: 6})
	if err != nil || RunningPort(dir, "hub") != 5 {
		t.Fatal(err)
	}
	done()
	if RunningPort(dir, "hub") != 0 {
		t.Error("still noted as running")
	}
	e.InstalledAt = "second"
	Register(dir, e, Running{})
	if got := Installed(dir); len(got) != 1 || got[0].InstalledAt != "first" {
		t.Errorf("got %+v", got)
	}
}

func TestPremiereYear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	write(t, path, `{"version":1,"theme":"blue","editors":{"resolve":21}}`)
	if err := SetPremiere(dir, 2027); err != nil || Premiere(dir) != 2027 || Theme(dir) != "blue" {
		t.Error("got", Premiere(dir), err)
	}
	SetPremiere(dir, 0)
	if text, _ := os.ReadFile(path); strings.Contains(string(text), "premiere") || !strings.Contains(string(text), `"resolve": 21`) {
		t.Errorf("got %s", text)
	}
	for _, odd := range []string{`"2027"`, `1999`, `2027.5`, `null`} {
		write(t, path, `{"version":1,"theme":"blue","editors":{"premiere":`+odd+`}}`)
		if Premiere(dir) != 0 || Theme(dir) != "blue" {
			t.Error("took", odd)
		}
	}
}

func TestAnAppNotOpenedYetIsFoundWhereItsInstallerPutIt(t *testing.T) {
	exe, _ := os.Executable()
	for _, k := range catalogue {
		e, there := atItsPlace(k, []string{filepath.Join(t.TempDir(), "not here"), exe})
		if !there || e.ID != k.id || len(e.Launch) != 1 || e.Launch[0] != exe {
			t.Errorf("%s: %v %+v", k.id, there, e)
		}
		if _, there := atItsPlace(k, []string{t.TempDir()}); there {
			t.Errorf("%s: a folder was taken for the program", k.id)
		}
	}
}

func TestPartsThatCameWithStudio(t *testing.T) {
	dir, parts := t.TempDir(), t.TempDir()
	was := PartsFolders
	PartsFolders = func() []string { return []string{parts} }
	t.Cleanup(func() { PartsFolders = was })
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	write(t, filepath.Join(parts, "multicam.json"), `{"id":"multicam","name":"Multicam Viewer","version":"0.24.0","runs_on":["pi"],"window":{"none":true}}`)
	note := func(version string) {
		write(t, filepath.Join(dir, "apps", "multicam.json"), `{"id":"multicam","name":"Multicam Viewer","kind":"app","version":"`+version+`","launch":[`+string(quoted)+`]}`)
	}
	note("0.9.0") // from before Studio brought a newer one, which hasn't been opened yet
	if a := app(t, dir, "multicam"); a.Version != "0.24.0" || !a.Framed || a.Launch[0] != exe {
		t.Errorf("got %+v", a)
	}
	note("0.25.0") // the person has put in a newer one
	if a := app(t, dir, "multicam"); a.Version != "0.25.0" || a.Framed {
		t.Errorf("got %+v", a)
	}
	if held := Held(); len(held) != 1 || held[0] != "multicam" {
		t.Errorf("held %v", held)
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.10.0", "0.9.0", true}, {"0.9", "0.9.0", false}, {"0.9.0", "0.9", false}, {"0.15.1.1", "0.15.1", true}, {"", "0.1", false}, {"x", "0.1", false}} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("%q after %q", c.a, c.b)
		}
	}
}

func TestAFolderThatWasTakenOutStaysOut(t *testing.T) {
	dir := t.TempDir()
	kept := func() string {
		data, _ := os.ReadFile(filepath.Join(dir, "shoots.json"))
		return string(data)
	}
	one, two := filepath.Join(dir, "one"), filepath.Join(dir, "two")
	for _, f := range []string{one, two} {
		if err := ChangeShootFolders(dir, f, ""); err != nil {
			t.Fatal(err)
		}
	}
	ChangeShootFolders(dir, "", one)
	var s struct{ Folders, Removed []string }
	if json.Unmarshal([]byte(kept()), &s); len(s.Folders) != 1 || s.Folders[0] != two || len(s.Removed) != 1 || s.Removed[0] != one {
		t.Errorf("the app that keeps its shoots there can see that it was taken out: %s", kept())
	}
	ChangeShootFolders(dir, one, "")
	s.Removed = nil
	if json.Unmarshal([]byte(kept()), &s); len(s.Folders) != 2 || len(s.Removed) != 0 {
		t.Errorf("added again, it isn't: %s", kept())
	}
}
