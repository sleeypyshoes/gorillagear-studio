package hub

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

type did struct{ started, pages, files []string }

func newHub(t *testing.T, kind string) (*Hub, *did) {
	h, d := New(t.TempDir(), kind, "studio-"+kind), &did{}
	h.start = func(name string, args ...string) error {
		d.started = append(d.started, strings.Join(args, " "))
		return nil
	}
	h.openPage = func(url string, full *bool) error {
		how := "as before"
		if full != nil {
			how = strconv.FormatBool(*full)
		}
		d.pages = append(d.pages, url+" "+how)
		return nil
	}
	h.openFile = func(path string) error { d.files = append(d.files, path); return nil }
	h.hasScreen = func() bool { return true }
	return h, d
}

const here, phone = "127.0.0.1:5000", "192.168.1.9:5000"

func ask(h *Hub, from, method, path, body string, head ...string) (int, string) {
	r := httptest.NewRequest(method, "http://192.168.1.5:8070"+path, strings.NewReader(body))
	r.RemoteAddr = from
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(head); i += 2 {
		if head[i] == "Host" {
			r.Host = head[i+1]
		} else {
			r.Header.Set(head[i], head[i+1])
		}
	}
	w := httptest.NewRecorder()
	h.server.Handler.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestWhoMayUseIt(t *testing.T) {
	pi, _ := newHub(t, suite.Pi)
	pc, _ := newHub(t, suite.Windows)
	locked, _ := newHub(t, suite.Pi)
	write(t, filepath.Join(locked.Dir, "security.json"), `{"version":1,"pin_required":true}`)
	unsure, _ := newHub(t, suite.Pi)
	write(t, filepath.Join(unsure.Dir, "apps", "other.json"), `{"id":"other","kind":"app","launch":[]}`)
	theme := `{"theme":"blue"}`
	for _, c := range []struct {
		name               string
		h                  *Hub
		from, method, path string
		body               string
		head               []string
		want               int
	}{
		{"page here", pc, here, "GET", "/", "", nil, 200},
		{"a Pi is open", pi, phone, "GET", "/api/state", "", nil, 200},
		{"a computer isn't", pc, phone, "GET", "/api/state", "", nil, 403},
		{"nor its ping", pc, phone, "GET", "/api/ping", "", nil, 403},
		{"PIN on", locked, phone, "GET", "/api/state", "", nil, 403},
		{"PIN on, ping", locked, phone, "GET", "/api/ping", "", nil, 200},
		{"PIN on, here", locked, here, "GET", "/api/state", "", nil, 200},
		{"PIN not chosen", unsure, phone, "GET", "/api/state", "", nil, 403},
		{"by name", pi, phone, "GET", "/", "", []string{"Host", "studio-pi.local:8070"}, 200},
		{"a website's name", pi, here, "GET", "/api/state", "", []string{"Host", "evil.example:8070"}, 403},
		{"own page", pi, here, "POST", "/api/settings", theme, []string{"Origin", "http://192.168.1.5:8070", "Sec-Fetch-Site", "same-origin"}, 200},
		{"another website", pi, here, "POST", "/api/settings", theme, []string{"Origin", "https://evil.example"}, 403},
		{"another port", pi, here, "POST", "/api/settings", theme, []string{"Sec-Fetch-Site", "same-site"}, 403},
		{"a plain form", pi, here, "POST", "/api/settings", theme, []string{"Content-Type", "text/plain"}, 403},
		{"folders from a phone", pi, phone, "POST", "/api/settings", `{"add_shoots":"/"}`, nil, 403},
		{"unknown theme", pi, here, "POST", "/api/settings", `{"theme":"x"}`, nil, 400},
	} {
		if got, text := ask(c.h, c.from, c.method, c.path, c.body, c.head...); got != c.want {
			t.Errorf("%s: got %d, want %d: %s", c.name, got, c.want, text)
		}
	}
	if _, text := ask(locked, phone, "GET", "/api/ping", ""); strings.Contains(text, `"pid"`) {
		t.Error("the ping gives its pid to others while a PIN is on")
	}
	if _, text := ask(pi, phone, "GET", "/api/state", ""); strings.Contains(text, `"settings"`) {
		t.Error("another device can see the folders")
	}
}

func TestOpeningApps(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":"multicam"}`)) }))
	defer app.Close()
	port := app.URL[strings.LastIndex(app.URL, ":")+1:]
	write(t, filepath.Join(h.Dir, "apps", "multicam.json"), `{"id":"multicam","name":"Multicam","kind":"app","launch":[],"serves":{"port":`+port+`,"page":"/"}}`)
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":[`+string(quoted)+`,"x"]}`)
	open := func(from, id, mode string) (int, string) {
		return ask(h, from, "POST", "/api/apps/"+id+"/open", `{"mode":"`+mode+`"}`)
	}

	if code, text := open(here, "anysync", "fullscreen"); code != 200 || len(d.started) != 1 || d.started[0] != "x --fullscreen" {
		t.Errorf("a program: %d %s %v", code, text, d.started)
	}
	if code, _ := open(here, "multicam", "window"); code != 200 || len(d.pages) != 1 || d.pages[0] != "http://127.0.0.1:"+port+"/ false" {
		t.Errorf("a service: %d %v", code, d.pages)
	}
	if code, text := open(phone, "multicam", "window"); code != 200 || !strings.Contains(text, "http://192.168.1.5:"+port+"/") {
		t.Errorf("from a phone: %d %s", code, text)
	}
	if code, _ := open(phone, "anysync", "window"); code != 409 {
		t.Errorf("no page, from a phone: %d", code)
	}
	if code, _ := open(here, "piprompter", "window"); code != 404 {
		t.Errorf("not installed: %d", code)
	}
	if code, _ := open(here, "anysync", "--help"); code != 400 {
		t.Errorf("odd mode: %d", code)
	}
	if len(d.started) != 1 || len(d.pages) != 1 {
		t.Errorf("opened too much: %+v", d)
	}
}

func TestASecondStart(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	for _, body := range []string{`{}`, `{"fullscreen":true}`, `{"fullscreen":false}`} {
		if code, text := ask(h, here, "POST", "/api/window/show", body); code != 200 {
			t.Errorf("%s: %d %s", body, code, text)
		}
	}
	if len(d.pages) != 3 || !strings.HasSuffix(d.pages[0], " as before") || !strings.HasSuffix(d.pages[1], " true") || !strings.HasSuffix(d.pages[2], " false") {
		t.Errorf("windows: %v", d.pages)
	}
	if code, _ := ask(h, phone, "POST", "/api/window/show", `{}`); code != 409 || len(d.pages) != 3 {
		t.Errorf("from a phone: %d", code)
	}
}

func TestOpeningShoots(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	root := t.TempDir()
	write(t, filepath.Join(root, "Intro", "shoot.json"), `{"format":"shoot","version":1,"name":"Intro"}`)
	set, _ := json.Marshal(map[string]any{"add_shoots": root})
	if code, text := ask(h, here, "POST", "/api/settings", string(set)); code != 200 {
		t.Fatal(text)
	}
	if len(suite.ShootFolders(h.Dir)) != 1 {
		t.Error("the setting wasn't kept")
	}
	key := h.lister.List([]string{root})[0].Key
	open := func(from, key, what string) int {
		code, _ := ask(h, from, "POST", "/api/shoots/"+key+"/open", `{"what":"`+what+`"}`)
		return code
	}
	if open(here, key, "folder") != 200 || len(d.files) != 1 || d.files[0] != filepath.Join(root, "Intro") {
		t.Errorf("folder: %v", d.files)
	}
	if open(here, key, "edit") != 404 || open(phone, key, "folder") != 409 || open(here, "nope", "folder") != 404 || len(d.files) != 1 {
		t.Errorf("opened something it shouldn't: %v", d.files)
	}
}

func TestTwoMachinesAndTheNetworkSwitch(t *testing.T) {
	pi, _ := newHub(t, suite.Pi)
	pc, d := newHub(t, suite.Windows)
	for _, h := range []*Hub{pi, pc} {
		if err := h.Listen(0); err != nil {
			t.Fatal(err)
		}
		defer h.Close()
	}
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":"multicam"}`)) }))
	defer app.Close()
	port := app.URL[strings.LastIndex(app.URL, ":")+1:]
	write(t, filepath.Join(pi.Dir, "apps", "multicam.json"), `{"id":"multicam","kind":"app","launch":[],"serves":{"port":`+port+`}}`)
	pi.hasScreen = func() bool { return false }

	link := func(p int) (int, string) {
		return ask(pc, here, "POST", "/api/settings", `{"link":"127.0.0.1:`+strconv.Itoa(p)+`"}`)
	}
	if code, _ := link(pc.Port()); code != 400 {
		t.Errorf("linked to itself: %d", code)
	}
	if code, text := link(pi.Port()); code != 200 {
		t.Fatal(text)
	}
	if _, text := ask(pc, here, "GET", "/api/state?machine=other", ""); !strings.Contains(text, "studio-pi") || !strings.Contains(text, `"here":false`) {
		t.Errorf("got %s", text)
	}
	if code, text := ask(pc, here, "POST", "/api/apps/multicam/open", `{"mode":"window","machine":"other"}`); code != 200 || len(d.pages) != 1 || !strings.Contains(d.pages[0], port) {
		t.Errorf("got %d %s %v", code, text, d.pages)
	}

	was := pc.Port()
	for _, on := range []string{"true", "false"} {
		if code, text := ask(pc, here, "POST", "/api/settings", `{"open_to_network":`+on+`}`); code != 200 {
			t.Fatal(text)
		}
		res, err := http.Get(suite.LocalURL(was) + "/api/ping")
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("after switching to %s: %v", on, errors.Join(err))
		}
		res.Body.Close()
	}
	if host := pc.listener.Addr().String(); !strings.HasPrefix(host, "127.0.0.1:") {
		t.Errorf("still open on %s", host)
	}
}

func TestTryingAPlugin(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	page := `<!doctype html><html><head><script type="application/json" id="suite-app">{"suite":1,"id":"mine.x","name":"X","kind":"plugin","type":"page","version":"1","for":["multicam"]}</script></head></html>`
	send, _ := json.Marshal(map[string]string{"app": "multicam", "answer": page})
	check := func() string {
		_, text := ask(h, here, "POST", "/api/build/check", string(send))
		var t struct{ Try string }
		json.Unmarshal([]byte(text), &t)
		return t.Try
	}
	first := check()
	r := httptest.NewRequest("GET", "http://127.0.0.1/try/"+first, nil)
	r.RemoteAddr = here
	w := httptest.NewRecorder()
	h.server.Handler.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != page || !strings.HasPrefix(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts; default-src 'none'") {
		t.Errorf("got %d %v", w.Code, w.Header())
	}
	second := check()
	if code, _ := ask(h, here, "POST", "/api/build/add", `{"try":"`+first+`"}`); code != 409 {
		t.Errorf("an old draft was added: %d", code)
	}
	if code, text := ask(h, here, "POST", "/api/build/add", `{"try":"`+second+`"}`); code != 200 || len(h.store().List()) != 1 {
		t.Errorf("got %d %s", code, text)
	}
	if code, _ := ask(h, here, "POST", "/api/features/multicam/nope/switch", `{"on":false}`); code != 404 {
		t.Errorf("switched a feature that isn't there: %d", code)
	}
	if code, _ := ask(h, here, "POST", "/api/plugins/mine.x/remove", `{}`); code != 200 || len(h.store().List()) != 0 {
		t.Errorf("not removed: %d", code)
	}
}

func TestPINSignIn(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	now := time.Now()
	h.guesses.now = func() time.Time { return now }
	set := func(from, text string, want int) {
		t.Helper()
		if code, text := ask(h, from, "POST", "/api/pin", text); code != want {
			t.Fatalf("got %d, want %d: %s", code, want, text)
		}
	}
	set(phone, `{"pin":"0000","on":true}`, 403)
	set(here, `{"on":true}`, 400)
	set(here, `{"pin":"0427","on":true}`, 200)

	login := func(from, pin string) (int, string) {
		r := httptest.NewRequest("POST", "http://192.168.1.5:8070/api/login", strings.NewReader(`{"pin":"`+pin+`"}`))
		r.RemoteAddr = from
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.server.Handler.ServeHTTP(w, r)
		if c := w.Result().Cookies(); len(c) == 1 && c[0].HttpOnly {
			return w.Code, c[0].Name + "=" + c[0].Value
		}
		return w.Code, ""
	}
	state := func(cookie string) int {
		code, _ := ask(h, phone, "GET", "/api/state", "", "Cookie", cookie)
		return code
	}
	for path, want := range map[string]int{"/": 200, "/hub.js": 200, "/api/ping": 200, "/api/state": 401, "/api/plugins": 401, "/try/x": 401, "/api/suite": 401} {
		if code, _ := ask(h, phone, "GET", path, ""); code != want {
			t.Errorf("%s before signing in: got %d, want %d", path, code, want)
		}
	}
	code, cookie := login(phone, "0427")
	if code != 200 || cookie == "" || state(cookie) != 200 || state("gg_device=wrong") != 401 {
		t.Fatalf("got %d %q", code, cookie)
	}
	kept, _ := os.ReadFile(filepath.Join(h.Dir, "devices.json"))
	info, _ := os.Stat(filepath.Join(h.Dir, "pin.json"))
	if strings.Contains(string(kept), strings.TrimPrefix(cookie, "gg_device=")) || info.Mode().Perm() != 0o600 {
		t.Errorf("the token or the PIN can be read: %v", info.Mode())
	}
	if _, text := ask(h, phone, "GET", "/api/state", "", "Cookie", cookie); strings.Contains(text, "0427") {
		t.Error("the PIN was sent to another device")
	}

	// Wrong guesses run out for that address, and in the end for everyone.
	for range eachWrong {
		if code, _ := login("10.0.0.1:1", "9999"); code != 401 {
			t.Errorf("got %d", code)
		}
	}
	if code, _ := login("10.0.0.1:2", "0427"); code != 429 {
		t.Errorf("the right PIN after too many wrong ones: %d", code)
	}
	for i := range allWrong {
		login("10.0.1."+strconv.Itoa(i)+":1", "9999")
	}
	if code, _ := login("10.0.2.1:1", "0427"); code != 429 || state(cookie) != 200 {
		t.Errorf("got %d", code)
	}
	now = now.Add(2 * time.Hour)
	if code, _ := login("10.0.0.1:1", "0427"); code != 200 {
		t.Errorf("still shut after waiting: %d", code)
	}

	// Removing a device, changing the PIN, and a file that goes missing.
	list, _ := suite.Devices(h.Dir)
	if code, text := ask(h, here, "POST", "/api/devices/"+list[0].ID+"/remove", `{}`); code != 200 || state(cookie) != 401 {
		t.Errorf("a removed device is still in: %d %s", code, text)
	}
	_, cookie = login(phone, "0427")
	set(here, `{"pin":"12345"}`, 200)
	if state(cookie) != 401 {
		t.Error("the old PIN still counts")
	}
	_, cookie = login(phone, "12345")
	os.Remove(filepath.Join(h.Dir, "devices.json"))
	if code, _ := login(phone, "12345"); code == 200 || state(cookie) != 403 {
		t.Error("let in with the list missing")
	}
	if _, err := os.Stat(filepath.Join(h.Dir, "devices.json")); err == nil {
		t.Error("the list was made again by itself")
	}
}

func TestLinkingToAMachineWithAPIN(t *testing.T) {
	pi, _ := newHub(t, suite.Pi)
	pc, _ := newHub(t, suite.Windows)
	if err := pi.Listen(0); err != nil {
		t.Fatal(err)
	}
	defer pi.Close()
	suite.SetPIN(pi.Dir, "0427")
	suite.RequirePIN(pi.Dir, true)
	ip := ""
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			ip = n.IP.String()
		}
	}
	if ip == "" {
		t.Skip("no network to try it over")
	}
	link := func(pin string) int {
		code, _ := ask(pc, here, "POST", "/api/settings", `{"link":"`+ip+":"+strconv.Itoa(pi.Port())+`","link_pin":"`+pin+`"}`)
		return code
	}
	other := func() string { _, text := ask(pc, here, "GET", "/api/state?machine=other", ""); return text }
	if link("") != 200 || !strings.Contains(other(), "wants its PIN") {
		t.Errorf("got %s", other())
	}
	if link("1111") == 200 {
		t.Error("a wrong PIN was accepted")
	}
	if link("0427") != 200 || !strings.Contains(other(), `"studio-pi"`) {
		t.Errorf("got %s", other())
	}
}
