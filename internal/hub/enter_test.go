package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// linkedWithPIN is a PC linked to a Pi that wants its PIN, with both prompter and cameras on the Pi.
func linkedWithPIN(t *testing.T) (pi, pc *Hub, d *did) {
	t.Helper()
	pi, _ = newHub(t, suite.Pi)
	pc, d = newHub(t, suite.Windows)
	pi.hasScreen = func() bool { return false }
	for _, id := range []string{"piprompter", "multicam"} {
		app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":"` + id + `"}`)) }))
		t.Cleanup(app.Close)
		port := app.URL[strings.LastIndex(app.URL, ":")+1:]
		write(t, filepath.Join(pi.Dir, "apps", id+".json"), `{"id":"`+id+`","kind":"app","launch":[],"serves":{"port":`+port+`}}`)
	}
	if err := pi.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pi.Close() })
	if err := suite.SetPIN(pi.Dir, "2468"); err != nil {
		t.Fatal(err)
	}
	if err := suite.RequirePIN(pi.Dir, true); err != nil {
		t.Fatal(err)
	}
	if code, text := ask(pc, here, "POST", "/api/settings", `{"link":"127.0.0.1:`+strconv.Itoa(pi.Port())+`","link_pin":"2468"}`); code != 200 {
		t.Fatal(text)
	}
	if pc.snapshot().LinkToken == "" {
		t.Fatal("the PC wasn't signed in")
	}
	return pi, pc, d
}

// visit is a browser with these cookies going to an address. It follows nothing.
func visit(t *testing.T, address string, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("GET", address, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}

func rows(t *testing.T, h *Hub) int {
	t.Helper()
	list, err := suite.Devices(h.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

func TestALinkedMachinesWindowNeedsNoPIN(t *testing.T) {
	pi, pc, d := linkedWithPIN(t)
	open := func(app, view string) (string, string) {
		t.Helper()
		if code, text := ask(pc, here, "POST", "/api/apps/"+app+"/open", `{"mode":"window","machine":"other","view":"`+view+`"}`); code != 200 {
			t.Fatal(text)
		}
		return strings.Fields(d.pages[len(d.pages)-1])[0], d.first
	}
	for _, c := range [][2]string{{"piprompter", "remote"}, {"piprompter", "prompter"}, {"multicam", ""}} {
		before := rows(t, pi)
		page, first := open(c[0], c[1])
		if strings.Contains(page, "code=") || !strings.HasPrefix(first, pc.snapshot().Link+enterPath+"?code=") {
			t.Fatalf("%v: page %s, first %s", c, page, first)
		}
		res := visit(t, first)
		if res.Header.Get("Location") != page || len(res.Cookies()) != 1 {
			t.Fatalf("%v: went to %q with %v, not %s", c, res.Header.Get("Location"), res.Cookies(), page)
		}
		mine := res.Cookies()[0]
		if in, err := suite.LetIn(pi.Dir, mine.Value); !in || err != nil || !mine.HttpOnly {
			t.Errorf("%v: not in: %v", c, err)
		}
		// The code is used up.
		if res := visit(t, first); len(res.Cookies()) != 0 || res.Header.Get("Location") != "/" {
			t.Errorf("%v: a code worked twice", c)
		}
		// A window that is in keeps its sign-in, and one that lost its cookies takes the place of its last.
		_, first = open(c[0], c[1])
		if res := visit(t, first, mine); len(res.Cookies()) != 0 || res.Header.Get("Location") != page {
			t.Errorf("%v: signed in again", c)
		}
		_, first = open(c[0], c[1])
		visit(t, first)
		if got := rows(t, pi); got != before+1 {
			t.Errorf("%v: %d sign-ins, not %d", c, got, before+1)
		}
	}
	// To a person it is one device, and removing that shuts every window, also one on its way.
	_, st := stateOf(t, pi, here)
	list := st.Joined
	if len(list) != 1 {
		t.Fatalf("shown as %v", list)
	}
	_, first := open("multicam", "")
	if err := suite.RemoveDevices(pi.Dir, list[0].IDs); err != nil {
		t.Fatal(err)
	}
	if res := visit(t, first); len(res.Cookies()) != 0 || rows(t, pi) != 0 {
		t.Error("a removed machine's window got in")
	}
}

func TestWhoGetsACodeForAWindow(t *testing.T) {
	pi, pc, d := linkedWithPIN(t)
	const other = `{"mode":"window","machine":"other","view":"remote"}`
	// Somebody at another device has their own way in to the Pi, not this computer's.
	if code, text := ask(pc, here, "POST", "/api/settings", `{"open_to_network":true}`); code != 200 {
		t.Fatal(text)
	}
	t.Cleanup(func() { pc.Close() })
	var to Opened
	code, text := ask(pc, phone, "POST", "/api/apps/piprompter/open", other)
	if json.Unmarshal([]byte(text), &to); code != 200 || to.URL == "" || strings.Contains(text, "enter") {
		t.Errorf("a phone got %d %s", code, text)
	}
	// Nor does one that never signed in there get one, or anyone who doesn't ask.
	const wants = `{"mode":"window","view":"remote","enter":true}`
	if _, text := ask(pi, here, "POST", "/api/apps/piprompter/open", wants); strings.Contains(text, "enter") {
		t.Errorf("without a sign-in: %s", text)
	}
	if code, _ := ask(pi, phone, "POST", "/api/apps/piprompter/open", wants); code != 401 {
		t.Errorf("a stranger got %d", code)
	}
	// With the PIN off, there is nothing to sign in to.
	if err := suite.RequirePIN(pi.Dir, false); err != nil {
		t.Fatal(err)
	}
	if code, text := ask(pc, here, "POST", "/api/apps/piprompter/open", other); code != 200 || d.first != "" {
		t.Errorf("with the PIN off: %d %s, first %q", code, text, d.first)
	}
}
