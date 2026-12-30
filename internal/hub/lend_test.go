package hub

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// lentMulticam is the Multicam of the machine that lends. It keeps what it was asked, and by whom.
func lentMulticam(t *testing.T, h *Hub) (asked func() []string) {
	t.Helper()
	var mu sync.Mutex
	var list []string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/lend") {
			mu.Lock()
			list = append(list, r.Method+" "+r.URL.RequestURI()+" for "+r.Header.Get(lendWho)+" called "+r.Header.Get(lendName))
			if r.Header.Get("Cookie") != "" {
				list = append(list, "a cookie came along")
			}
			mu.Unlock()
		}
		switch {
		case r.URL.Path == "/lend/ws":
			c, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			c.Write(r.Context(), websocket.MessageText, []byte(`{"type":"snapshot"}`))
			c.Close(websocket.StatusNormalClosure, "")
		case r.URL.Path == "/lend/take":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"ok":false,"state":"asking"}`))
		default:
			w.Write([]byte(`{"id":"multicam","ok":true,"cameras":[]}`))
		}
	}))
	t.Cleanup(app.Close)
	write(t, filepath.Join(h.Dir, "apps", "multicam.json"), `{"id":"multicam","kind":"app","launch":[],"serves":{"port":`+app.URL[strings.LastIndex(app.URL, ":")+1:]+`}}`)
	h.forgetApps()
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, list...) }
}

// Multicam on a computer reaches the cameras of an iPad, signed in by the two Studios, and never sees that sign-in.
func TestBorrowACameraOfAnIPad(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	tab, _ := ipad(t)
	asked := lentMulticam(t, tab)
	joinWithPIN(t, pc, tab.Port(), "1357")
	id, token := pc.snapshot().Beside[0].ID, pc.snapshot().Beside[0].Token

	code, text := ask(pc, here, "GET", "/api/borrow", "", borrowMark, "1")
	if code != 200 || !strings.Contains(text, `"id":"`+id+`","name":"iPad"`) || strings.Contains(text, token) {
		t.Fatalf("%d %s", code, text)
	}
	code, text = ask(pc, here, "GET", "/api/borrow/"+id+"/cameras?x=1", "", borrowMark, "1")
	if code != 200 || !strings.Contains(text, `"cameras":[]`) {
		t.Fatalf("%d %s", code, text)
	}
	who := "signed-" + suite.TokenMark(token)
	if got := asked(); len(got) != 1 || got[0] != "GET /lend/cameras?x=1 for "+who+" called studio-windows" {
		t.Fatalf("%q", got)
	}
	// what Multicam there says to it comes back as it is
	if code, text = ask(pc, here, "POST", "/api/borrow/"+id+"/take", `{"camera":"own"}`, borrowMark, "1"); code != 403 || !strings.Contains(text, `"asking"`) {
		t.Errorf("%d %s", code, text)
	}
	if !tab.lending() || pc.lending() {
		t.Error("the iPad's cameras are in use, and the computer's aren't")
	}

	// the line that stays open
	if err := pc.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	c, _, err := websocket.Dial(ctx, "ws://127.0.0.1:"+strconv.Itoa(pc.Port())+"/api/borrow/"+id+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{borrowMark: {"1"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if _, said, err := c.Read(ctx); err != nil || string(said) != `{"type":"snapshot"}` {
		t.Errorf("%s %v", said, err)
	}
}

// Both ends show the names people gave the two machines.
func TestLendingGoesByTheNamesPeopleGave(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	tab, _ := ipad(t)
	asked := lentMulticam(t, tab)
	joinWithPIN(t, pc, tab.Port(), "1357")
	id := pc.snapshot().Beside[0].ID
	pc.changeSettings(func(s *Settings) { s.Called = "Desktop" })
	pc.calledNow(id, "Front of house")
	code, text := ask(pc, here, "GET", "/api/borrow", "", borrowMark, "1")
	if code != 200 || !strings.Contains(text, `"name":"Front of house"`) || !strings.Contains(text, `"name":"Desktop"`) {
		t.Errorf("%d %s", code, text)
	}
	ask(pc, here, "GET", "/api/borrow/"+id+"/cameras", "", borrowMark, "1")
	if got := asked(); len(got) != 1 || !strings.HasSuffix(got[0], " called Desktop") {
		t.Errorf("%q", got)
	}
	// Multicam here still knows it by the name it had before
	if now, err := pc.lender(id, "iPad"); now != id || err != nil {
		t.Errorf("%s %v", now, err)
	}
}

// Only Multicam on the machine itself may borrow, and nobody gets out of the part of the other one that is for lending.
func TestBorrowingIsForMulticamHere(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	tab, _ := ipad(t)
	asked := lentMulticam(t, tab)
	joinWithPIN(t, pc, tab.Port(), "1357")
	id := pc.snapshot().Beside[0].ID
	for name, r := range map[string][2]string{"another device": {phone, "1"}, "a page of a website": {here, ""}} {
		for _, path := range []string{"/api/borrow", "/api/borrow/" + id + "/cameras"} {
			if code, text := ask(pc, r[0], "GET", path, "", borrowMark, r[1]); code == 200 {
				t.Errorf("%s got %s: %s", name, path, text)
			}
		}
	}
	ask(pc, here, "GET", "/api/borrow/"+id+"/..%2f..%2fapi/state", "", borrowMark, "1")
	for _, a := range asked() {
		if !strings.HasPrefix(a, "GET /lend/") {
			t.Errorf("reached %s", a)
		}
	}
	// and the other way in: with the PIN on, only what is signed in
	tab.changeSettings(func(s *Settings) { on := true; s.Open = &on })
	if code, _ := ask(tab, phone, "GET", "/api/lend/cameras", "", lendName, "Somebody"); code != 401 {
		t.Errorf("not signed in: %d", code)
	}
	if code, _ := ask(tab, phone, "GET", "/api/lend/cameras", ""); code == 200 {
		t.Error("without a name")
	}
}

// With no PIN there is no sign-in to know a machine by, so it is known by its address. It can't say itself who it is.
func TestLendingWithNoPIN(t *testing.T) {
	tab, _ := ipad(t)
	asked := lentMulticam(t, tab)
	suite.RequirePIN(tab.Dir, false)
	tab.changeSettings(func(s *Settings) { on := true; s.Open = &on })
	code, text := ask(tab, phone, "GET", "/api/lend/cameras", "", lendName, "Desk%20top", lendWho, "signed-made-up")
	if code != 200 {
		t.Fatalf("%d %s", code, text)
	}
	if got := asked(); len(got) != 1 || !strings.HasSuffix(got[0], "for at-192.168.1.9 called Desk%20top") {
		t.Errorf("%q", got)
	}
}

// A machine that is off, or was taken off the list.
func TestBorrowFromOneThatIsAway(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	pc.changeSettings(func(s *Settings) {
		s.Beside = []Beside{{ID: "abc", Name: "ipad", Kind: "iphone", Form: "tablet", Address: "http://127.0.0.1:9"}}
	})
	code, text := ask(pc, here, "GET", "/api/borrow/abc/cameras", "", borrowMark, "1", borrowCalls, "iPad")
	if code != 502 || !strings.Contains(text, "iPad isn't answering. Open Studio on it") {
		t.Errorf("%d %s", code, text)
	}
	// it was added again, and has another id now
	if id, err := pc.lender("old", "iPad"); err != nil || id != "abc" {
		t.Error(id, err)
	}
	// or another name
	if id, err := pc.lender("abc", "Tablet"); err != nil || id != "abc" {
		t.Error(id, err)
	}
	code, text = ask(pc, here, "GET", "/api/borrow/old/cameras", "", borrowMark, "1", borrowCalls, "Old%20Laptop")
	var p struct{ Error string }
	json.Unmarshal([]byte(text), &p)
	if code != 410 || !strings.HasPrefix(p.Error, "Old Laptop isn't connected") {
		t.Errorf("%d %s", code, text)
	}
}

// The screens of the machine that lends: who asks and who uses a camera, the answer, and nothing while nobody borrows.
func TestTheScreensOfTheOneThatLends(t *testing.T) {
	tab, _ := ipad(t)
	var got []string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ping" {
			body, _ := io.ReadAll(r.Body)
			got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(body)+r.Header.Get("Cookie"))
		}
		w.Write([]byte(`{"id":"multicam","asks":[{"id":"at-192.168.1.9","name":"Desktop"}],"using":[]}`))
	}))
	defer app.Close()
	write(t, filepath.Join(tab.Dir, "apps", "multicam.json"), `{"id":"multicam","kind":"app","launch":[],"serves":{"port":`+app.URL[strings.LastIndex(app.URL, ":")+1:]+`}}`)
	tab.forgetApps() // the hub may have looked just before
	suite.RequirePIN(tab.Dir, false)
	tab.changeSettings(func(s *Settings) { on := true; s.Open = &on })
	if code, text := ask(tab, here, "GET", "/api/lending", ""); code != 200 || strings.Contains(text, "Desktop") || len(got) > 0 {
		t.Errorf("nobody borrows: %d %s %q", code, text, got)
	}
	tab.lentAt.Store(time.Now().UnixMilli())
	if code, text := ask(tab, here, "GET", "/api/lending", ""); code != 200 || !strings.Contains(text, "Desktop") {
		t.Errorf("%d %s", code, text)
	}
	allow := `{"do":"allow","id":"at-192.168.1.9"}`
	if code, _ := ask(tab, phone, "POST", "/api/lending", allow); code != 403 {
		t.Errorf("it let itself in: %d", code)
	}
	if code, _ := ask(tab, here, "POST", "/api/lending", allow); code != 200 {
		t.Errorf("allow: %d", code)
	}
	ask(tab, here, "GET", "/api/lending/cam1", "")
	if want := []string{"GET /api/lending ", "POST /api/lending " + allow, "GET /stream/cam1?q=light&fps=8 "}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// Multicam isn't closed as unused while another machine looks through it.
func TestLentCamerasStayOpen(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	if h.lending() {
		t.Fatal("nobody asked for one")
	}
	h.lentAt.Store(time.Now().Add(-time.Hour).UnixMilli())
	h.lentNow.Add(1)
	if !h.lending() {
		t.Error("a picture is being looked at")
	}
	h.lentNow.Add(-1)
	if h.lending() {
		t.Error("that was an hour ago")
	}
}
