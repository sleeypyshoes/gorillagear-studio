package hub

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A name a person chose is the same in the app and for an AI, and changes nothing the network goes by.
func TestAMachineGoesByTheNameItWasGiven(t *testing.T) {
	pc, pi := linkedWithKey(t)
	key := connectAI(t, pc, connect.All)
	pcWas, piWas := pc.Machine, pi.Machine
	id := pi.machineID()
	name := func(machine, name string, code int) {
		t.Helper()
		if got, text := ask(pc, here, "POST", "/api/machines/"+machine+"/name", `{"name":"`+name+`"}`); got != code {
			t.Fatalf("%s: %d %s", name, got, text)
		}
	}
	name("this", "Desktop", 200)
	name("other", "Studio Pi", 200)
	name("other", "desktop", 409) // two of one name
	name("this", "studio pi", 409)
	if pi.name() != "Studio Pi" || pi.Machine != piWas || pc.Machine != pcWas || pi.machineID() != id || pc.machineID() == id {
		t.Error(pi.name(), pi.Machine, pc.Machine)
	}
	said, _ := use(t, pc, key, "studio_status", `{}`)
	contains(t, "both", said, `"machine":"Desktop"`, `"machine":"Studio Pi"`, `"role":"server"`)
	pretendApp(t, pi, "piprompter", map[string]string{"/control": `{"done":"pi"}`})
	for _, on := range []string{"Studio Pi", "studio pi", piWas} {
		if said, ok := use(t, pc, key, "control_prompter", `{"do":"pause","machine":"`+on+`"}`); !ok || !strings.Contains(said, `"done":"pi"`) || !strings.Contains(said, "Studio Pi") {
			t.Error(on, ok, said)
		}
	}
	// still known by it when it is off
	pi.Close()
	said, _ = use(t, pc, key, "studio_status", `{}`)
	contains(t, "off", said, `"machine":"Studio Pi"`)
	name("this", "", 200)
	if pc.name() != pcWas {
		t.Error(pc.name())
	}
	if code, _ := ask(pc, stranger, "POST", "/api/machines/this/name", `{"name":"Mine"}`); code != 401 && code != 403 {
		t.Error("a stranger named it", code)
	}
}

func TestADeviceIsTurnedToAPage(t *testing.T) {
	h := withPIN(t)
	h.turnsIn = 2 * time.Second
	key := connectAI(t, h, connect.All)
	const at = "192.168.1.30:5000"
	cookie := comesIn(t, h, "192.168.1.30", "Reading iPad", "tablet")
	comesIn(t, h, "192.168.1.31", "Laptop", "computer")
	on := func(page string) (s State) {
		t.Helper()
		code, text := ask(h, at, "GET", "/api/state?on="+page, "", "Cookie", cookie)
		if code != 200 || json.Unmarshal([]byte(text), &s) != nil {
			t.Fatal(code, text)
		}
		return s
	}
	if s := on("home"); s.Go != nil {
		t.Error(s.Go)
	}
	_, s := stateOf(t, h, here)
	for _, d := range s.Joined {
		if ipad := d.Name == "Reading iPad"; d.Awake != ipad || ipad && d.On != "home" {
			t.Errorf("%+v", d)
		}
	}
	// it is asked, and only then said to show
	stop := make(chan bool)
	go func() {
		page := "home"
		for {
			select {
			case <-stop:
				return
			case <-time.After(60 * time.Millisecond):
			}
			code, text := ask(h, at, "GET", "/api/state?on="+page, "", "Cookie", cookie)
			var s State
			if code == 200 && json.Unmarshal([]byte(text), &s) == nil && s.Go != nil {
				page = s.Go.key()
			}
		}
	}()
	said, ok := use(t, h, key, "open_page", `{"page":"prompter","screen":"reading ipad"}`)
	if !ok || !strings.Contains(said, `"showing":true`) {
		t.Error(ok, said)
	}
	// not taken from whoever reads from it
	pretendApp(t, h, "piprompter", map[string]string{"/assist": `{"doing":"reading","screens":[]}`})
	h.forgetApps()
	said, _ = use(t, h, key, "open_page", `{"page":"home","screen":"Reading iPad"}`)
	contains(t, "reading", said, `"showing":false`, "being read")
	close(stop)
	// asleep: it says so, and doesn't claim anything
	said, _ = use(t, h, key, "open_page", `{"page":"home","screen":"Laptop"}`)
	contains(t, "asleep", said, `"showing":false`, "can't wake it")
	if said, ok = use(t, h, key, "open_page", `{"page":"home","screen":"Telly"}`); ok || !strings.Contains(said, "Laptop") {
		t.Error(ok, said)
	}
	if code, _ := ask(h, stranger, "POST", "/api/devices/show", `{"ids":["x"],"page":"home"}`); code != 401 && code != 403 {
		t.Error("a stranger turned a device", code)
	}
	if on, _ := suite.PINRequired(h.Dir); !on {
		t.Error("this was to be tried with a PIN")
	}
}
