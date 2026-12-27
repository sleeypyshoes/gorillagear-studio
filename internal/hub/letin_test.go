package hub

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// asks is a device pressing "Ask to come in". It gives back the cookie it was given.
func asks(t *testing.T, h *Hub, from, name string) (int, Asked, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "http://192.168.1.5:8070/api/ask", strings.NewReader(`{"name":"`+name+`","kind":"tablet"}`))
	r.RemoteAddr = from
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.server.Handler.ServeHTTP(w, r)
	var a Asked
	json.Unmarshal(w.Body.Bytes(), &a)
	cookie := ""
	if c := w.Result().Cookies(); len(c) == 1 {
		cookie = c[0].Name + "=" + c[0].Value
	}
	return w.Code, a, cookie
}

func stateOf(t *testing.T, h *Hub, from string, headers ...string) (int, State) {
	t.Helper()
	code, text := ask(h, from, "GET", "/api/state", "", headers...)
	var s State
	json.Unmarshal([]byte(text), &s)
	return code, s
}

const tablet, stranger = "192.168.1.77:5000", "192.168.1.66:5000"

func withPIN(t *testing.T) *Hub {
	h, _ := newHub(t, suite.Pi)
	suite.SetPIN(h.Dir, "0427")
	suite.RequirePIN(h.Dir, true)
	return h
}

func TestAskingToComeIn(t *testing.T) {
	h := withPIN(t)
	code, a, cookie := asks(t, h, tablet, "Sam’s iPad")
	if code != 200 || a.State != "waiting" || a.Number < 10 || a.Number > 99 || cookie == "" {
		t.Fatalf("asking: %d %+v %q", code, a, cookie)
	}
	if code, _ := stateOf(t, h, tablet, "Cookie", cookie); code != 401 {
		t.Errorf("in before anyone said yes: %d", code)
	}
	_, s := stateOf(t, h, here)
	if len(s.Asks) != 1 || s.Asks[0].Name != "Sam’s iPad" || s.Asks[0].Number != a.Number || s.Asks[0].Kind != "tablet" {
		t.Fatalf("on the machine itself: %+v", s.Asks)
	}
	yes := "/api/ask/" + s.Asks[0].ID
	// neither the one asking nor any other that isn't in may say yes, nor anyone from further away
	for who, from := range map[string]string{"itself": tablet, "a stranger": stranger} {
		if code, _ := ask(h, from, "POST", yes, `{"yes":true}`, "Cookie", cookie); code == 200 {
			t.Errorf("%s let it in", who)
		}
	}
	if code, _ := ask(h, here, "POST", yes, `{"yes":true}`, "X-Forwarded-For", "203.0.113.9"); code == 200 {
		t.Error("let in from the internet")
	}
	if code, text := ask(h, here, "POST", yes, `{"yes":true}`); code != 200 {
		t.Fatalf("allow: %d %s", code, text)
	}
	if _, text := ask(h, tablet, "GET", "/api/ask", "", "Cookie", cookie); !strings.Contains(text, `"in"`) {
		t.Errorf("told: %s", text)
	}
	code, s = stateOf(t, h, tablet, "Cookie", cookie)
	if code != 200 || len(s.Joined) != 1 || s.Joined[0].Name != "Sam’s iPad" || s.Joined[0].Kind != "tablet" {
		t.Errorf("in: %d %+v", code, s.Joined)
	}
	// and now it may let in the next one itself
	_, _, second := asks(t, h, stranger, "Phone")
	_, s = stateOf(t, h, tablet, "Cookie", cookie)
	if len(s.Asks) != 1 {
		t.Fatalf("a device that's in isn't told: %+v", s.Asks)
	}
	if code, _ := ask(h, tablet, "POST", "/api/ask/"+s.Asks[0].ID, `{"yes":false}`, "Cookie", cookie); code != 200 {
		t.Errorf("not now: %d", code)
	}
	if _, text := ask(h, stranger, "GET", "/api/ask", "", "Cookie", second); !strings.Contains(text, `"no"`) {
		t.Errorf("told no: %s", text)
	}
	if code, _ := ask(h, stranger, "POST", "/api/ask", `{}`, "Cookie", second); code != 429 {
		t.Errorf("asks straight again: %d", code)
	}
}

func TestAskingHasItsLimits(t *testing.T) {
	h := withPIN(t)
	now := time.Now()
	h.askers.now = func() time.Time { return now }
	if code, _, _ := asks(t, h, "203.0.113.9:1", "Far away"); code != 403 {
		t.Errorf("from the internet: %d", code)
	}
	asks(t, h, tablet, "One")
	if code, _, _ := asks(t, h, tablet, "Two"); code != 429 {
		t.Errorf("two at once from one address: %d", code)
	}
	now = now.Add(stillHere + time.Second) // it went away
	if _, s := stateOf(t, h, here); len(s.Asks) != 0 {
		t.Errorf("still asking: %+v", s.Asks)
	}
	refusedAt := 0
	for i := range 20 {
		if code, _, _ := asks(t, h, "192.168.1."+strconv.Itoa(100+i)+":1", "Many"); code == 429 && refusedAt == 0 {
			refusedAt = i + 1
		}
		now = now.Add(stillHere + time.Second)
	}
	if refusedAt != mostAsks {
		t.Errorf("refused from the %dth", refusedAt)
	}
	// with no PIN there is nothing to ask for
	suite.RequirePIN(h.Dir, false)
	if _, a, cookie := asks(t, h, tablet, "One"); a.State != "in" || cookie != "" {
		t.Errorf("no PIN: %+v %q", a, cookie)
	}
}

// With no PIN no device signs in, but Home knows them by name all the same.
func TestDevicesByNameWithNoPIN(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	suite.RequirePIN(h.Dir, false)
	ask(h, here, "POST", "/api/settings", `{"open_to_network":true}`)
	id := newKey()
	for _, name := range []string{"iPad", "Sam’s\\u202e  iPad\\n"} {
		if code, text := ask(h, tablet, "POST", "/api/hello", `{"id":"`+id+`","name":"`+name+`","kind":"tablet"}`); code != 200 {
			t.Fatalf("%d %s", code, text)
		}
	}
	if _, s := stateOf(t, h, here); len(s.Joined) != 1 || s.Joined[0].Name != "Sam’s iPad" {
		t.Errorf("%+v", s.Joined)
	}
}

// Two Studios on one network: one finds the other, asks, and is linked once somebody there says yes.
func TestStudiosFindEachOther(t *testing.T) {
	pi := withPIN(t)
	// it hears the laptop as another device on the network
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = tablet
		pi.server.Handler.ServeHTTP(w, r)
	}))
	defer there.Close()
	at, _ := url.Parse(there.URL)
	laptop, _ := newHub(t, suite.Windows)
	laptop.finder.port, _ = strconv.Atoi(at.Port())
	if got := beside([]net.Addr{&net.IPNet{IP: net.IPv4(192, 168, 1, 5), Mask: net.CIDRMask(24, 32)}, &net.IPNet{IP: net.IPv4(100, 90, 1, 1), Mask: net.CIDRMask(32, 32)},
		&net.IPNet{IP: net.IPv4(8, 8, 8, 8), Mask: net.CIDRMask(24, 32)}}); len(got) != 253 {
		t.Errorf("looks at %d addresses", len(got))
	}
	join := func(method, send string) Asked {
		t.Helper()
		code, text := ask(laptop, here, method, "/api/join", send)
		if code != 200 {
			t.Fatalf("%d %s", code, text)
		}
		var a Asked
		json.Unmarshal([]byte(text), &a)
		return a
	}
	if code, _ := ask(laptop, phone, "POST", "/api/join", `{"address":"`+at.Host+`"}`); code == 200 {
		t.Error("linked from another device")
	}
	a := join("POST", `{"address":"`+at.Host+`"}`)
	if a.State != "waiting" || laptop.snapshot().Link != "" {
		t.Fatalf("%+v", a)
	}
	_, s := stateOf(t, pi, here)
	if len(s.Asks) != 1 || s.Asks[0].Name != "studio-windows" || s.Asks[0].Number != a.Number {
		t.Fatalf("%+v", s.Asks)
	}
	ask(pi, here, "POST", "/api/ask/"+s.Asks[0].ID, `{"yes":true}`)
	if a = join("GET", ""); a.State != "in" || a.Machine != "studio-pi" || laptop.snapshot().Link != "http://"+at.Host {
		t.Fatalf("%+v %q", a, laptop.snapshot().Link)
	}
	if st, err := laptop.otherState(t.Context()); err != nil || st.Machine.Name != "studio-pi" {
		t.Errorf("the other one's state: %v", err)
	}
	// a device at the laptop that isn't in isn't told who asks on the Pi
	asks(t, pi, "192.168.1.90:1", "Phone")
	ask(laptop, here, "POST", "/api/settings", `{"open_to_network":true}`)
	suite.RequirePIN(laptop.Dir, false)
	if _, text := ask(laptop, phone, "GET", "/api/state?machine=other", ""); strings.Contains(text, `"number"`) {
		t.Errorf("told: %s", text)
	}
}
