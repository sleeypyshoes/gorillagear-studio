package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// pretendCameras is as much of Multicam as a set-up needs: a list of things, and files.
type pretendCameras struct {
	mu     sync.Mutex
	things []string
	files  map[string]string
	given  int
	firsts []bool
	busy   string
	plug   string
	back   bool
}

func (p *pretendCameras) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	say := func(v any) { json.NewEncoder(w).Encode(v) }
	switch r.Method + " " + r.URL.Path {
	case "GET /api/ping":
		say(map[string]any{"id": "multicam", "version": "0.33.0", "busy": []string{}})
	case "POST /api/setup/settle":
		say(map[string]bool{"settled": true})
	case "POST /api/setup/give", "POST /api/setup/take":
		if p.busy != "" {
			w.WriteHeader(409)
			say(map[string]string{"error": p.busy})
			return
		}
		if strings.HasSuffix(r.URL.Path, "give") {
			p.given++
			say(map[string]any{"given": fmt.Sprint("g", p.given), "things": p.things, "secret": "light-key", "devices": []map[string]string{{"plugin": p.plug}}, "cameras": []any{}})
			return
		}
		var got struct {
			Setup struct{ Things []string }
			First bool `json:"mine_first"`
		}
		json.NewDecoder(r.Body).Decode(&got)
		for _, x := range got.Setup.Things {
			if !slices.Contains(p.things, x) {
				p.things = append(p.things, x)
			}
		}
		p.firsts = append(p.firsts, got.First)
		say(map[string]any{"ok": true, "notes": []string{"Find Osmo once"}})
	case "POST /api/setup/remember":
		say(struct{}{})
	case "POST /api/setup/back":
		p.back = true
		say(struct{}{})
	case "POST /api/setup/accounts/give":
		say(map[string]any{"home": nil})
	case "POST /api/setup/accounts/take":
		say(struct{}{})
	case "GET /api/setup/files":
		say(map[string]any{"files": p.files})
	case "GET /api/setup/file":
		io.WriteString(w, p.files[r.URL.Query().Get("name")])
	case "POST /api/setup/file":
		var f carriedFile
		json.NewDecoder(r.Body).Decode(&f)
		p.files[f.Name] = string(f.Data)
		say(struct{}{})
	default:
		w.WriteHeader(404)
	}
}

func (p *pretendCameras) has(want ...string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !slices.ContainsFunc(want, func(x string) bool { return !slices.Contains(p.things, x) })
}

// camerasOn puts one on a machine.
func camerasOn(t *testing.T, h *Hub, things ...string) *pretendCameras {
	p := &pretendCameras{things: things, files: map[string]string{}}
	s := httptest.NewServer(p)
	t.Cleanup(s.Close)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	write(t, filepath.Join(h.Dir, "apps", "multicam.json"), `{"id":"multicam","name":"Multicam","kind":"app","launch":[],"serves":{"port":`+port+`,"page":"/"}}`)
	h.forgetApps()
	return p
}

// linked gives a PC with a link to a Pi, each with a Multicam. The PC only looks in when it is told to.
func linkedPair(t *testing.T) (pc, pi *Hub, onPC, onPi *pretendCameras) {
	pi, _ = newHub(t, suite.Pi)
	pc, _ = newHub(t, suite.Windows)
	if err := pi.Listen(0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pi.Close)
	pc.settings.Link = fmt.Sprintf("http://127.0.0.1:%d", pi.Port())
	return pc, pi, camerasOn(t, pc, "PC cam"), camerasOn(t, pi, "Pi cam")
}

func press(t *testing.T, h *Hub, force bool, want int) Carried {
	t.Helper()
	code, text := ask(h, here, "POST", "/api/setup/here", fmt.Sprintf(`{"force":%v}`, force))
	if code != want {
		t.Fatalf("got %d, want %d: %s", code, want, text)
	}
	var c Carried
	json.Unmarshal([]byte(text), &c)
	return c
}

func uses(t *testing.T, h *Hub, turn int, name string) {
	t.Helper()
	if u := h.used(); u.Turn != turn || u.Name != name || u.Here != (name == h.Machine) {
		t.Fatalf("on %s: %+v, want turn %d and %s", h.Machine, u, turn, name)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestTheSetUpComesAlong(t *testing.T) {
	pc, pi, onPC, onPi := linkedPair(t)
	onPi.files["scenes/a.jpg"] = "\xff\xd8\xffpicture"
	if st := pc.setupState(); st == nil || st.Turn != 0 || !st.Here {
		t.Fatalf("before: %+v", st)
	}
	if c := press(t, pc, false, 200); !c.OK || len(c.Notes) != 1 {
		t.Fatal(c)
	}
	uses(t, pc, 1, pc.Machine)
	uses(t, pi, 1, pc.Machine)
	if !onPC.has("PC cam", "Pi cam") || onPi.has("PC cam") {
		t.Fatal(onPC.things, onPi.things)
	}
	if pi.used().Given != "g1" {
		t.Error("the Pi's Multicam doesn't hear that it arrived:", pi.used())
	}
	eventually(t, "the picture", func() bool {
		onPC.mu.Lock()
		defer onPC.mu.Unlock()
		return onPC.files["scenes/a.jpg"] == "\xff\xd8\xffpicture"
	})

	// On the Pi, which has no link: it asks, and the PC gives it the next time it looks in.
	done := make(chan Carried)
	go func() { done <- press(t, pi, false, 200) }()
	eventually(t, "the Pi asks", func() bool { return pi.used().Asks })
	if err := pc.lookIn(); err != nil {
		t.Fatal(err)
	}
	if c := <-done; !c.OK || c.Ask != "" || len(c.Notes) != 1 {
		t.Fatal(c)
	}
	uses(t, pi, 2, pi.Machine)
	uses(t, pc, 2, pi.Machine)
	if pi.used().Asks || pc.used().Given != "g1" || !onPi.has("PC cam", "Pi cam") {
		t.Fatal(pi.used(), pc.used(), onPi.things)
	}
	if press(t, pi, false, 200); onPC.given != 1 {
		t.Error("pressed again, nothing needs to come")
	}
}

func TestWithTheOtherMachineOff(t *testing.T) {
	pc, pi, onPC, onPi := linkedPair(t)
	press(t, pc, false, 200)
	if err := pc.adopt(t.Context(), 2, pi.Machine, ""); err != nil {
		t.Fatal(err)
	}
	pi.adopt(t.Context(), 2, pi.Machine, "")
	link := pc.settings.Link
	pc.settings.Link = "http://127.0.0.1:1"
	if c := press(t, pc, false, 200); !strings.Contains(c.Ask, pi.Machine+" isn't answering") {
		t.Fatal(c)
	}
	uses(t, pc, 2, pi.Machine)
	press(t, pc, true, 200)
	uses(t, pc, 3, pc.Machine)
	onPi.mu.Lock()
	onPi.things = append(onPi.things, "New on the Pi")
	onPi.mu.Unlock()

	// It is back: it lets go, and what was new there comes along, with the PC's own first.
	pc.settings.Link = link
	if err := pc.lookIn(); err != nil {
		t.Fatal(err)
	}
	uses(t, pi, 3, pc.Machine)
	if pc.used().Late || !onPC.has("New on the Pi") || !onPC.firsts[len(onPC.firsts)-1] || pi.used().Given != "g2" {
		t.Fatal(pc.used(), pi.used(), onPC.things, onPC.firsts)
	}

	// The same from the Pi, which can't ask a PC that hasn't been by.
	pi.setup.met = time.Time{}
	if c := press(t, pi, false, 200); !strings.Contains(c.Ask, pc.Machine+" isn't answering") {
		t.Fatal(c)
	}
	press(t, pi, true, 200)
	if err := pc.lookIn(); err != nil {
		t.Fatal(err)
	}
	uses(t, pc, 4, pi.Machine)
	if pi.used().Late || !onPi.firsts[len(onPi.firsts)-1] {
		t.Fatal(pi.used(), onPi.firsts)
	}

	// Both, as often: one of them has it in the end.
	pc.adopt(t.Context(), 5, pc.Machine, "")
	pi.adopt(t.Context(), 5, pi.Machine, "")
	if err := pc.lookIn(); err != nil {
		t.Fatal(err)
	}
	uses(t, pc, 6, pc.Machine)
	uses(t, pi, 6, pc.Machine)
}

func TestNotWhileItRecords(t *testing.T) {
	pc, pi, onPC, onPi := linkedPair(t)
	onPi.busy = "A camera is recording there. Stop it first"
	if _, text := ask(pc, here, "POST", "/api/setup/here", `{}`); !strings.Contains(text, `"A camera is recording there`) {
		t.Fatal(text)
	}
	uses(t, pc, 0, pc.Machine)
	uses(t, pi, 0, pi.Machine)
	onPi.busy, onPC.busy = "", "A camera is recording there. Stop it first"
	if err := pc.lookIn(); err != nil {
		t.Fatal(err)
	}
	said := make(chan string)
	go func() { _, text := ask(pi, here, "POST", "/api/setup/here", `{}`); said <- text }()
	eventually(t, "the Pi asks", func() bool { return pi.used().Asks })
	pc.lookIn()
	if text := <-said; !strings.Contains(text, "recording there") || pi.used().Asks {
		t.Fatal(text, pi.used())
	}
}

func TestTheSetUpIsOnlyForAMachineThatSignedIn(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	camerasOn(t, h, "cam")
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	paths := [][2]string{{"POST", "meet"}, {"POST", "give"}, {"POST", "take"}, {"GET", "files"}, {"GET", "file"}, {"POST", "file"}}
	for _, p := range paths {
		if code, text := ask(h, phone, p[0], "/api/setup/"+p[1], `{}`); code != 401 || !strings.Contains(text, "needs_pin") {
			t.Errorf("%s with the PIN off: %d %s", p[1], code, text)
		}
	}
	uses(t, h, 0, h.Machine)
	if err := suite.SetPIN(h.Dir, "4321"); err != nil {
		t.Fatal(err)
	}
	token, err := suite.AddDevice(h.Dir, "PC")
	if err != nil {
		t.Fatal(err)
	}
	pc, _ := newHub(t, suite.Windows)
	key, _ := json.Marshal(parcel{Key: pc.setup.key.PublicKey().Bytes()})
	code, text := ask(h, phone, "POST", "/api/setup/give", string(key), "Cookie", suite.CookieName+"="+token)
	if code != 200 || strings.Contains(text, "light-key") {
		t.Fatal(code, text)
	}
	var p parcel
	json.Unmarshal([]byte(text), &p)
	camerasOn(t, pc)
	p.Sealed[len(p.Sealed)-1] ^= 1
	if _, _, err := pc.unpack(t.Context(), p); err == nil {
		t.Error("changed on the way, and still taken")
	}
	p.Sealed[len(p.Sealed)-1] ^= 1
	if _, _, err := h.unpack(t.Context(), p); err == nil {
		t.Error("another machine can open it")
	}
	if _, _, err := pc.unpack(t.Context(), p); err != nil {
		t.Error(err)
	}
	if code, _ := ask(h, phone, "POST", "/api/setup/give", `{"key":"AAAA"}`, "Cookie", suite.CookieName+"="+token); code != 400 {
		t.Error(code)
	}
}

func TestItSaysWhatIsMissing(t *testing.T) {
	alone, _ := newHub(t, suite.Windows)
	camerasOn(t, alone)
	if alone.setupState() != nil {
		t.Error("with one machine there is nothing to say")
	}
	if _, text := ask(alone, here, "POST", "/api/setup/here", `{}`); !strings.Contains(text, "No other machine is linked") {
		t.Error(text)
	}
	for status, needs := range map[int]string{404: "update", 405: "update", 401: "pin"} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))
		alone.settings.Link = s.URL
		if alone.lookIn() == nil || alone.setupState().Needs != needs {
			t.Error(status, alone.setupState())
		}
		s.Close()
	}
	pc, pi, _, _ := linkedPair(t)
	os.Remove(filepath.Join(pi.Dir, "apps", "multicam.json"))
	pi.forgetApps()
	if _, text := ask(pc, here, "POST", "/api/setup/here", `{}`); !strings.Contains(text, "There is no Multicam on "+pi.Machine) {
		t.Error(text)
	}
}

func TestAPlugInComesAlongSwitchedOff(t *testing.T) {
	pc, pi, _, onPi := linkedPair(t)
	x := plugins.Examples[2] // the pretend slider
	if err := pi.store().Save(x); err != nil {
		t.Fatal(err)
	}
	onPi.plug = x.ID
	press(t, pc, false, 200)
	list := pc.store().List()
	if len(list) != 1 || list[0].ID != x.ID || list[0].On || list[0].AsksMore {
		t.Fatalf("%+v", list)
	}
	if err := pc.store().Switch(x.ID, true); err != nil {
		t.Fatal(err)
	}
	if pc.store().Keep(x); !pc.store().List()[0].On {
		t.Error("one that was here already is changed")
	}
}
