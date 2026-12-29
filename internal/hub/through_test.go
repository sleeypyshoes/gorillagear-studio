package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// AnySync answers its own machine only. Studio lets the person's other devices through to it, by its own rules.
func TestSyncFromAnotherDevice(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	defer h.closeThroughs()
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	through, practice := true, 0
	var got *http.Request
	page := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ping":
			json.NewEncoder(w).Encode(map[string]any{"id": "anysync", "here_only": true, "through_studio": through})
			return
		case "/api/call/open-practice":
			io.WriteString(w, `{"value":{"port":`+strconv.Itoa(practice)+`}}`)
			return
		}
		got = r.Clone(r.Context())
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'self' http://127.0.0.1:* http://localhost:*")
		io.WriteString(w, "the page")
	}
	port := func() int {
		s := httptest.NewServer(http.HandlerFunc(page))
		t.Cleanup(s.Close)
		_, p, _ := strings.Cut(strings.TrimPrefix(s.URL, "http://"), ":")
		n, _ := strconv.Atoi(p)
		return n
	}
	at := port()
	practice = port()
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":[`+string(quoted)+`],"window":{"desktop":true,"none":true}}`)
	write(t, filepath.Join(h.Dir, "running", "anysync.json"), `{"pid":1,"port":`+strconv.Itoa(at)+`}`)
	section := func(from string) (int, string) {
		h.forgetApps()
		code, text := ask(h, from, "POST", "/api/apps/anysync/section", `{}`)
		var to Opened
		json.Unmarshal([]byte(text), &to)
		return code, to.URL
	}
	if code, url := section(here); code != 200 || url != "http://192.168.1.5:"+strconv.Itoa(at)+"/?in=studio" {
		t.Fatal("on the machine itself it goes straight there:", code, url)
	}
	code, url := section(phone)
	_, own, _ := strings.Cut(strings.TrimPrefix(strings.TrimSuffix(url, "/?in=studio"), "http://"), ":")
	if n, _ := strconv.Atoi(own); code != 200 || n < throughPort || n > throughPort+8 {
		t.Fatal("a phone goes through Studio:", code, url)
	}

	pass := func(name, from, method, path, body string, head ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://192.168.1.5:"+own+path, strings.NewReader(body))
		r.RemoteAddr = from
		r.Header.Set("Content-Type", "application/json")
		for i := 0; i+1 < len(head); i += 2 {
			if r.Header.Set(head[i], head[i+1]); head[i] == "Host" {
				r.Host = head[i+1]
			}
		}
		w := httptest.NewRecorder()
		h.throughs.open[name].server.Handler.ServeHTTP(w, r)
		return w
	}
	const cookie = ownCookie + "=1"
	w := pass("anysync", phone, "GET", "/?in=studio", "")
	if w.Code != 200 || w.Body.String() != "the page" || !strings.Contains(w.Header().Get("Set-Cookie"), "SameSite=Strict") {
		t.Fatal(w.Code, w.Body, w.Header())
	}
	if csp := w.Header().Get("Content-Security-Policy"); csp != "default-src 'self'; frame-ancestors 'self' http://192.168.1.5:"+strconv.Itoa(h.Port()) {
		t.Error("only Studio's own page may show it:", csp)
	}
	w = pass("anysync", phone, "POST", "/api/call/scan", "[]", "Cookie", cookie+"; "+suite.CookieName+"=secret", "Origin", "http://192.168.1.5:"+own, awayMark, "0")
	local := "127.0.0.1:" + strconv.Itoa(at)
	if w.Code != 200 || got.Host != local || got.Header.Get("Origin") != "http://"+local || got.Header.Get(awayMark) != "1" || got.Header.Get("Cookie") != "" {
		t.Error("marked, and with no sign-in in it:", w.Code, got.Host, got.Header)
	}
	if pass("anysync", here, "GET", "/start.js", "", "Cookie", cookie, awayMark, "1"); got.URL.Path != "/start.js" || got.Header.Get(awayMark) != "" {
		t.Error("the machine itself isn't marked:", got.Header)
	}
	for name, no := range map[string]*httptest.ResponseRecorder{
		"another website's call":     pass("anysync", phone, "POST", "/api/call/scan", "[]", "Cookie", cookie, "Origin", "http://evil.example"),
		"another website's look":     pass("anysync", phone, "GET", "/media?path=/x.mp4", ""),
		"the start from a website":   pass("anysync", phone, "GET", "/start.js", ""),
		"a name pointed here":        pass("anysync", phone, "GET", "/", "", "Host", "evil.example:"+own),
		"closing it":                 pass("anysync", phone, "POST", "/api/quit", "{}", "Cookie", cookie),
		"from the internet, no PIN":  pass("anysync", "8.8.8.8:5000", "GET", "/", ""),
		"passed on by a tunnel here": pass("anysync", here, "GET", "/", "", "X-Forwarded-For", "8.8.8.8"),
	} {
		if no.Code != 403 {
			t.Errorf("%s: %d %s", name, no.Code, no.Body)
		}
	}

	// the practice is a second AnySync, with a port in front of it too
	w = pass("anysync", phone, "POST", "/api/call/open-practice", "[]", "Cookie", cookie)
	var said struct{ Value struct{ Port int } }
	json.Unmarshal(w.Body.Bytes(), &said)
	if tried := h.throughs.open[practising]; tried == nil || said.Value.Port != tried.port || tried.target() != practice {
		t.Fatal("the practice:", w.Code, w.Body)
	}
	if w = pass(practising, phone, "GET", "/", ""); w.Code != 200 {
		t.Error(w.Code, w.Body)
	}
	pass(practising, phone, "POST", "/api/call/leave-practice", "[]", "Cookie", cookie)
	if w = pass(practising, phone, "GET", "/", ""); w.Code != 502 {
		t.Error("it leads nowhere once it is left:", w.Code, w.Body)
	}

	// Studio's PIN is asked for here too, for everything
	if err := suite.SetPIN(h.Dir, "0427"); err != nil {
		t.Fatal(err)
	}
	if err := suite.RequirePIN(h.Dir, true); err != nil {
		t.Fatal(err)
	}
	if w = pass("anysync", phone, "GET", "/", ""); w.Code != 401 {
		t.Error("before the PIN:", w.Code)
	}
	token, err := suite.AddDevice(h.Dir, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	if w = pass("anysync", phone, "GET", "/", "", "Cookie", suite.CookieName+"="+token); w.Code != 200 {
		t.Error("a device that is let in:", w.Code, w.Body)
	}

	// closed to other devices, it is closed here as well
	if code, text := ask(h, here, "POST", "/api/settings", `{"open_to_network":false}`); code != 200 {
		t.Fatal(code, text)
	}
	if h.throughs.open != nil {
		t.Error("the ports are still open")
	}
	if code, _ := section(phone); code != 403 {
		t.Error("closed:", code)
	}
	ask(h, here, "POST", "/api/settings", `{"open_to_network":true}`)
	if code, text := ask(h, phone, "POST", "/api/apps/anysync/open", `{"mode":"window"}`, "Cookie", suite.CookieName+"="+token); code != 200 || !strings.Contains(text, "http://192.168.1.5:807") {
		t.Error("in a window of its own:", code, text)
	}
	h.closeThroughs()
	through = false
	h.forgetApps()
	if code, text := ask(h, phone, "POST", "/api/apps/anysync/section", `{}`, "Cookie", suite.CookieName+"="+token); code != 409 || !strings.Contains(text, "This version") || h.throughs.open != nil {
		t.Error("an AnySync from before this:", code, text)
	}
}
