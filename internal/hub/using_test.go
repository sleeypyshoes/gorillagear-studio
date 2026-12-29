package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const nobody = "http://127.0.0.1:9"

func at(h *Hub) string { return "http://127.0.0.1:" + strconv.Itoa(h.Port()) }

// A Pi that was starting again, or has a new address, and is connected once more is still the linked one, and no second one.
func TestLinkedPiComesBackAsItself(t *testing.T) {
	for _, c := range []struct {
		name   string
		before func(s *Settings)
	}{
		{"by the sign-in it knows", func(s *Settings) { s.LinkName, s.LinkKind = "", "" }}, // hub.json from before names were kept
		{"by its name, if it was signed out there", func(s *Settings) { s.LinkToken = strings.Repeat("x", 43) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			pi, pc, _ := linkedWithPIN(t)
			if s := pc.snapshot(); s.LinkName != pi.Machine || s.LinkKind != suite.Pi {
				t.Fatalf("its name wasn't kept: %+v", s)
			}
			pc.changeSettings(func(s *Settings) { s.Link = nobody; c.before(s) })
			if a := joinWithPIN(t, pc, pi.Port(), "2468"); a.State != "in" || a.Beside {
				t.Errorf("%+v", a)
			}
			if s := pc.snapshot(); len(s.Beside) != 0 || s.Link != at(pi) {
				t.Errorf("%+v", s)
			}
		})
	}
}

// Two that are there already become one, and two machines with one name stay two.
func TestTwinOfTheLinkedPiGoes(t *testing.T) {
	pi, pc, _ := linkedWithPIN(t)
	token := pc.snapshot().LinkToken
	twin := func(link string) Settings {
		pc.changeSettings(func(s *Settings) {
			s.Link, s.Beside = link, []Beside{{ID: "twin", Name: pi.Machine, Kind: suite.Pi, Address: at(pi), Token: token}}
		})
		pc.compared.Clear()
		pc.oneEach("twin")
		return pc.snapshot()
	}
	byName := "http://localhost:" + strconv.Itoa(pi.Port())
	if s := twin(byName); len(s.Beside) != 0 || s.Link != byName {
		t.Errorf("both answer: %+v", s)
	}
	if s := twin(nobody); len(s.Beside) != 0 || s.Link != at(pi) || s.LinkToken != token {
		t.Errorf("only the twin answers: %+v", s)
	}
	kit, other, _ := linkedWithPIN(t)
	pc.changeSettings(func(s *Settings) {
		s.Link, s.Beside = at(pi), []Beside{{ID: "kit", Name: pi.Machine, Kind: suite.Pi, Address: at(kit), Token: other.snapshot().LinkToken}}
	})
	pc.oneEach("kit")
	if s := pc.snapshot(); len(s.Beside) != 1 || s.Link != at(pi) {
		t.Errorf("another kit was taken for it: %+v", s)
	}
}

func TestLinkedPiIsFoundAtItsNewAddress(t *testing.T) {
	pi, pc, _ := linkedWithPIN(t)
	pc.changeSettings(func(s *Settings) { s.Link = nobody })
	look := func(at string) string {
		pc.lookedFor = nil
		pc.finder.list, pc.finder.at = []Found{{Name: pi.Machine, Kind: suite.Pi, Address: at}}, time.Now()
		pc.findAgain("other")
		return pc.snapshot().Link
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"proof":"00"}`)) }))
	defer fake.Close()
	if got := look(fake.URL); got != nobody {
		t.Errorf("went to an impostor: %s", got)
	}
	if got := look(at(pi)); got != at(pi) {
		t.Errorf("not found again: %s", got)
	}
}

func TestLinkedPiIsTakenOffByHand(t *testing.T) {
	_, pc, _ := linkedWithPIN(t)
	if code, _ := ask(pc, phone, "POST", "/api/machines/other/remove", "{}"); code == 200 {
		t.Error("taken off from another device")
	}
	ask(pc, here, "POST", "/api/machines/other/remove", "{}")
	if s := pc.snapshot(); s.Link != "" || s.LinkToken != "" || s.LinkName != "" {
		t.Errorf("%+v", s)
	}
}

// Off, Studio closed there, and busy with somebody else's work are three things.
func TestWhyAMachineIsSilent(t *testing.T) {
	stop := make(chan struct{})
	slow := func(answers map[string]string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a, ok := answers[r.URL.Path]; ok {
				w.Write([]byte(a))
				return
			}
			select {
			case <-stop:
			case <-r.Context().Done():
			}
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	ping := `{"id":"hub","machine":"autocue","machine_kind":"pi"}`
	cases := []struct{ name, link, why, using string }{
		{"closed", nobody, "closed", "Claude"}, // who used it when it was last heard
		{"busy", slow(map[string]string{"/api/ping": ping, "/api/using": `{"using":[{"name":"Claude on studio-pc","since":1,"last":2}]}`}), "busy", "Claude on studio-pc"},
		{"off", slow(nil), "off", "Claude"},
	}
	t.Cleanup(func() { close(stop) }) // before the stand-ins close, which wait for what they are asked
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pc, _ := newHub(t, suite.Windows)
			pc.changeSettings(func(s *Settings) { s.Link = c.link })
			pc.usedThere.Store("other", []InUse{{Name: "Claude", Since: 1, Last: 2}})
			code, text := ask(pc, here, "GET", "/api/state?machine=other", "")
			var got struct {
				Error, Away string
				Using       []InUse
			}
			json.Unmarshal([]byte(text), &got)
			if code != 502 || got.Error == "" || got.Away != c.why || len(got.Using) != 1 || got.Using[0].Name != c.using {
				t.Errorf("%d %s", code, text)
			}
		})
	}
}

func TestWhoIsUsingIt(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	now := time.UnixMilli(1000000)
	h.users.now = func() time.Time { return now }
	who := connect.AI{ID: "a", Name: "Claude on studio-pc", Can: connect.Do}
	for _, tool := range h.counted(who, h.tools(who)) {
		if tool.Name == "studio_status" {
			tool.Do(t.Context(), json.RawMessage(`{}`))
		}
	}
	if _, text := ask(h, here, "GET", "/api/state", ""); !strings.Contains(text, `"using":[{"name":"Claude on studio-pc","since":1000000`) {
		t.Errorf("not said: %s", text)
	}
	done := h.users.starts(who) // something long
	now = now.Add(time.Hour)
	if l := h.users.list(); len(l) != 1 || l[0].Since != 1000000 {
		t.Errorf("still at it: %+v", l)
	}
	done()
	if now = now.Add(usedFor + time.Second); len(h.users.list()) != 0 {
		t.Error("it left")
	}
}
