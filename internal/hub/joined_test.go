package hub

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// comesIn signs a browser in with the PIN, and its page says what it is.
func comesIn(t *testing.T, h *Hub, address, name, kind string) string {
	t.Helper()
	token, err := suite.AddDevice(h.Dir, name)
	if err != nil {
		t.Fatal(err)
	}
	cookie := suite.CookieName + "=" + token
	if code, text := ask(h, address+":5000", "POST", "/api/hello", `{"name":"`+name+`","kind":"`+kind+`"}`, "Cookie", cookie); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	return cookie
}

func TestOneDeviceIsShownOnce(t *testing.T) {
	h := withPIN(t)
	pc := comesIn(t, h, "192.168.1.20", "Windows computer", "computer") // two browsers and Studio on one laptop
	comesIn(t, h, "192.168.1.20", "Windows computer", "computer")
	comesIn(t, h, "192.168.1.20", "suhail-laptop", "computer")
	comesIn(t, h, "192.168.1.31", "suhail-laptop", "computer")    // which got another address later
	comesIn(t, h, "192.168.1.40", "Windows computer", "computer") // another
	comesIn(t, h, "192.168.1.20", "iPhone", "phone")              // and one that got the laptop's old address
	suite.AddDevice(h.Dir, "Windows computer")                    // from before addresses were kept: nobody knows which it is
	_, s := stateOf(t, h, "192.168.1.20:5000", "Cookie", pc)
	if len(s.Joined) != 4 {
		t.Fatalf("%d devices: %+v", len(s.Joined), s.Joined)
	}
	var laptop Joined
	for _, d := range s.Joined {
		if d.Name == "suhail-laptop" {
			laptop = d
		} else if d.You || len(d.IDs) != 1 {
			t.Errorf("%+v", d)
		}
	}
	if len(laptop.IDs) != 4 || !laptop.You {
		t.Fatalf("%+v", laptop)
	}

	// a name of its own keeps it apart, and stays when it comes again
	other := s.Joined[0]
	for _, d := range s.Joined {
		if d.Address == "192.168.1.40" {
			other = d
		}
	}
	if code, text := ask(h, "192.168.1.20:5000", "POST", "/api/devices/name", `{"ids":["`+other.IDs[0]+`"],"name":"Edit PC"}`, "Cookie", pc); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	if code, _ := ask(h, "192.168.1.20:5000", "POST", "/api/devices/name", `{"ids":["`+other.IDs[0]+`"],"name":" "}`, "Cookie", pc); code != 400 {
		t.Errorf("no name: %d", code)
	}
	_, s = stateOf(t, h, here)
	named := false
	for _, d := range s.Joined {
		named = named || d.Name == "Edit PC" && d.IDs[0] == other.IDs[0]
	}
	if !named {
		t.Errorf("%+v", s.Joined)
	}

	// signed out, all of its browsers are, and only by those who are in
	out := `{"ids":["` + laptop.IDs[0] + `","` + laptop.IDs[1] + `","` + laptop.IDs[2] + `","` + laptop.IDs[3] + `"]}`
	if code, _ := ask(h, stranger, "POST", "/api/devices/remove", out); code != 401 && code != 403 {
		t.Errorf("a stranger signed it out: %d", code)
	}
	if code, text := ask(h, here, "POST", "/api/devices/remove", out); code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	if code, _ := stateOf(t, h, "192.168.1.20:5000", "Cookie", pc); code != 401 {
		t.Errorf("still in: %d", code)
	}
	if _, s = stateOf(t, h, here); len(s.Joined) != 3 {
		t.Errorf("%+v", s.Joined)
	}
}

// A Studio that was linked before it said its name says it now, and its windows and browsers are that one device.
func TestALinkedStudioIsKnownByName(t *testing.T) {
	pi := withPIN(t)
	there := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = tablet
		pi.server.Handler.ServeHTTP(w, r)
	}))
	defer there.Close()
	token, _ := suite.AddDevice(pi.Dir, "Another hub")
	laptop, _ := newHub(t, suite.Windows)
	laptop.settings.Link, laptop.settings.LinkToken = there.URL, token
	comesIn(t, pi, "192.168.1.77", "Windows computer", "computer")
	id, _ := suite.DeviceOf(pi.Dir, token)
	window, err := suite.AddWindow(pi.Dir, id, "prompter")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := laptop.otherState(t.Context()); err != nil {
		t.Fatal(err)
	}
	ask(pi, tablet, "POST", "/api/hello", `{"name":"Windows computer","kind":"computer"}`, "Cookie", suite.CookieName+"="+window)
	_, s := stateOf(t, pi, here)
	if len(s.Joined) != 1 || s.Joined[0].Name != "studio-windows" || !s.Joined[0].Studio {
		t.Fatalf("%+v", s.Joined)
	}
	// a person's own name for it stays when it says its own again
	suite.RenameDevice(pi.Dir, s.Joined[0].IDs, "Suhail’s laptop")
	laptop.saidHello.Store("")
	laptop.otherState(t.Context())
	if _, s = stateOf(t, pi, here); len(s.Joined) != 1 || s.Joined[0].Name != "Suhail’s laptop" {
		t.Errorf("%+v", s.Joined)
	}
}

func TestDevicesWithNoPIN(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	suite.RequirePIN(h.Dir, false)
	id := newKey()
	hello := func(id string) {
		ask(h, tablet, "POST", "/api/hello", `{"id":"`+id+`","name":"iPad","kind":"tablet"}`)
	}
	hello(id)
	hello(newKey())
	_, s := stateOf(t, h, here)
	if len(s.Joined) != 1 || len(s.Joined[0].IDs) != 2 || s.SignedIn {
		t.Fatalf("%+v", s.Joined)
	}
	ask(h, here, "POST", "/api/devices/name", `{"ids":["`+id+`"],"name":"Studio iPad"}`)
	hello(id)
	if _, s = stateOf(t, h, here); len(s.Joined) != 1 || s.Joined[0].Name != "Studio iPad" {
		t.Errorf("%+v", s.Joined)
	}
	ask(h, here, "POST", "/api/devices/remove", `{"ids":["`+s.Joined[0].IDs[0]+`","`+s.Joined[0].IDs[1]+`"]}`)
	if _, s = stateOf(t, h, here); len(s.Joined) != 0 {
		t.Errorf("%+v", s.Joined)
	}
}
