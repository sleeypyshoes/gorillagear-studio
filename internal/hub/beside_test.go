package hub

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// ipad is a tablet with the Studio app, its PIN on, and a prompter and cameras that keep what they are told.
func ipad(t *testing.T) (h *Hub, told func() []string) {
	t.Helper()
	t.Setenv("GORILLAGEAR_DEVICE", "iPad")
	h, _ = newHub(t, "iphone")
	h.Machine = "ipad"
	h.hasScreen = func() bool { return false }
	var mu sync.Mutex
	var list []string
	for _, id := range []string{"piprompter", "multicam"} {
		app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" {
				b, _ := io.ReadAll(r.Body)
				mu.Lock()
				list = append(list, r.URL.Path+" "+strings.TrimSpace(string(b)))
				mu.Unlock()
			}
			w.Write([]byte(`{"id":"` + id + `"}`))
		}))
		t.Cleanup(app.Close)
		write(t, filepath.Join(h.Dir, "apps", id+".json"), `{"id":"`+id+`","kind":"app","launch":[],"serves":{"port":`+app.URL[strings.LastIndex(app.URL, ":")+1:]+`}}`)
	}
	suite.SetPIN(h.Dir, "1357")
	suite.RequirePIN(h.Dir, true)
	if err := h.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	return h, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, list...) }
}

func joinWithPIN(t *testing.T, pc *Hub, port int, pin string) Asked {
	t.Helper()
	code, text := ask(pc, here, "POST", "/api/join", `{"address":"127.0.0.1:`+strconv.Itoa(port)+`","pin":"`+pin+`"}`)
	if code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	var a Asked
	json.Unmarshal([]byte(text), &a)
	return a
}

// An iPad comes beside the Pi, and takes nothing from it.
func TestTabletBesideTheLinkedPi(t *testing.T) {
	pi, pc, d := linkedWithPIN(t)
	tab, _ := ipad(t)
	link, token := pc.snapshot().Link, pc.snapshot().LinkToken
	if a := joinWithPIN(t, pc, tab.Port(), "1357"); a.State != "in" || !a.Beside || a.Machine != "ipad" {
		t.Fatalf("%+v", a)
	}
	s := pc.snapshot()
	if s.Link != link || s.LinkToken != token || len(s.Beside) != 1 || s.Beside[0].Form != "tablet" || s.Beside[0].Token == "" {
		t.Fatalf("%+v", s)
	}
	id := s.Beside[0].ID
	code, text := ask(pc, here, "GET", "/api/state", "")
	if code != 200 || !strings.Contains(text, `"id":"`+id+`"`) || strings.Contains(text, s.Beside[0].Token) {
		t.Errorf("its own page: %s", text)
	}
	var st State
	_, text = ask(pc, here, "GET", "/api/state?machine="+id, "")
	json.Unmarshal([]byte(text), &st)
	if st.Machine.Name != "ipad" || st.Machine.Form != "tablet" || st.Here {
		t.Errorf("the iPad's state: %s", text)
	}
	if st, err := pc.otherState(t.Context()); err != nil || st.Machine.Name != pi.Machine {
		t.Errorf("the Pi's: %v %+v", err, st.Machine)
	}
	// its prompter opens signed in, on its own address
	if code, text = ask(pc, here, "POST", "/api/apps/piprompter/open", `{"mode":"window","machine":"`+id+`"}`); code != 200 || !strings.Contains(d.first, ":"+strconv.Itoa(tab.Port())+"/") {
		t.Errorf("%d %s, opened %q", code, text, d.first)
	}
	// once more is the same one
	if joinWithPIN(t, pc, tab.Port(), "1357"); len(pc.snapshot().Beside) != 1 || pc.snapshot().Beside[0].ID != id {
		t.Errorf("%+v", pc.snapshot().Beside)
	}
	// only this machine itself takes it off
	if code, _ = ask(pc, phone, "POST", "/api/machines/"+id+"/remove", "{}"); code == 200 {
		t.Error("taken off from another device")
	}
	ask(pc, here, "POST", "/api/machines/"+id+"/remove", "{}")
	if s = pc.snapshot(); len(s.Beside) != 0 || s.Link != link {
		t.Errorf("%+v", s)
	}
	if code, _ = ask(pc, here, "GET", "/api/state?machine="+id, ""); code != 404 {
		t.Errorf("still there: %d", code)
	}
}

// With no Pi or computer linked an iPad still isn't the linked one, and a computer that comes later is.
func TestTabletIsNeverTheLinkedOne(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	tab, _ := ipad(t)
	if a := joinWithPIN(t, pc, tab.Port(), "1357"); !a.Beside || pc.snapshot().Link != "" {
		t.Errorf("%+v %+v", a, pc.snapshot())
	}
	pi, _, _ := linkedWithPIN(t)
	if a := joinWithPIN(t, pc, pi.Port(), "2468"); a.Beside || pc.snapshot().Link == "" || len(pc.snapshot().Beside) != 1 {
		t.Errorf("%+v %+v", a, pc.snapshot())
	}
}

// One switch on a phone: its prompter and cameras follow Studio's.
func TestPartsOfAPhoneFollowStudio(t *testing.T) {
	h, told := ipad(t)
	ask(h, here, "POST", "/api/settings", `{"open_to_network":true}`)
	for i := 0; len(told()) < 2 && i < 100; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	all := strings.Join(told(), "\n")
	if !strings.Contains(all, `/camera-access {"do":"others","on":true}`) || !strings.Contains(all, `/api/lan {"enabled":true}`) {
		t.Errorf("told: %s", all)
	}
	pc, _ := newHub(t, suite.Windows)
	pc.partsToo(true) // nothing there: a computer has a switch for each
}

// An address changes. The machine is found again by a proof, and one that only has its name never sees the sign-in.
func TestFoundAgainAtAnotherAddress(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	tab, _ := ipad(t)
	joinWithPIN(t, pc, tab.Port(), "1357")
	id, token := pc.snapshot().Beside[0].ID, pc.snapshot().Beside[0].Token
	now := "http://127.0.0.1:" + strconv.Itoa(tab.Port())
	gone := func() {
		pc.changeSettings(func(s *Settings) { s.Beside[0].Address = "http://127.0.0.1:9" })
		pc.lookedFor = nil
	}
	look := func(at string) string {
		gone()
		pc.finder.list, pc.finder.at = []Found{{Name: "ipad", Kind: "iphone", Address: at}}, time.Now()
		pc.findAgain(id)
		return pc.snapshot().Beside[0].Address
	}
	if at := look(now); at != now {
		t.Errorf("not found again: %s", at)
	}
	var saw strings.Builder
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		saw.WriteString(r.URL.String() + r.Header.Get("Cookie"))
		w.Write([]byte(`{"proof":"00"}`))
	}))
	defer fake.Close()
	if at := look(fake.URL); at == fake.URL || strings.Contains(saw.String(), token) {
		t.Errorf("went to an impostor: %s, which saw %s", at, saw.String())
	}
	// one that passes the question on to the real one, at its own address, gets a proof that is for another address
	relay := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := http.Get(now + r.URL.String())
		if err == nil {
			defer res.Body.Close()
			io.Copy(w, res.Body)
		}
	}))
	if l, err := net.Listen("tcp", "127.0.0.2:0"); err == nil {
		relay.Listener.Close()
		relay.Listener = l
		relay.Start()
		defer relay.Close()
		if at := look(relay.URL); at == relay.URL {
			t.Error("believed a relay")
		}
	}
	u, _ := url.Parse(now)
	if code, _ := ask(tab, "203.0.113.9:1", "GET", "/api/known?who="+suite.TokenMark(token)+"&n="+strings.Repeat("a", 26), ""); code == 200 || u == nil {
		t.Errorf("answered the internet: %d", code)
	}
}

func TestFormOfAPhone(t *testing.T) {
	for _, c := range [][3]string{{"iphone", "iPad", "tablet"}, {"iphone", "iPhone", "phone"}, {"android", "tablet", "tablet"}, {"android", "phone", "phone"}, {suite.Pi, "iPad", ""}} {
		h, _ := newHub(t, c[0])
		os.Setenv("GORILLAGEAR_DEVICE", c[1])
		if got := h.form(); got != c[2] {
			t.Errorf("%v: %q", c, got)
		}
	}
	os.Unsetenv("GORILLAGEAR_DEVICE")
}
