package hub

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
)

// The iPad was connected and showed the prompter, and Claude couldn't see it: it ran a Studio of its own (Suhail, 29 December).
func TestAnAISeesATabletWithItsOwnStudio(t *testing.T) {
	pc, pi := linkedWithKey(t)
	key := connectAI(t, pc, connect.All)
	const none = `{"doing":"stopped","screens":[],"remotes":[]}`
	onPC := pretendApp(t, pc, "piprompter", map[string]string{"/assist": none, "/control": `{"done":"pc"}`})
	pretendApp(t, pi, "piprompter", map[string]string{"/assist": none, "/jobs": `{}`})
	tab, _ := ipad(t)
	onTab := pretendApp(t, tab, "piprompter", map[string]string{"/control": `{"done":"ipad"}`,
		"/assist": `{"doing":"stopped","script":{"title":"Laptop test intro"},"screens":[{"name":"This computer","type":"iPad","awake":true}],"remotes":[]}`})
	joinWithPIN(t, pc, tab.Port(), "1357")
	// each asks the others, and must not be asked back for ever
	joinWithPIN(t, tab, pi.Port(), "2468")

	began := time.Now()
	said, ok := use(t, pc, key, "recording_status", `{}`)
	contains(t, "its own screen", said, `"other_machines"`, `"name":"ipad"`, `"type":"iPad"`, "Laptop test intro", `"awake":true`, `"type":"Raspberry Pi"`)
	if !ok || time.Since(began) > 3*time.Second {
		t.Error(ok, time.Since(began), said)
	}
	said, _ = use(t, pc, key, "studio_status", `{}`)
	contains(t, "beside", said, `"machines_beside"`, `"machine":"ipad"`, "a Studio of its own")

	// and it can be run by its name, or by what it is
	for _, name := range []string{"ipad", "iPad"} {
		*onTab = nil
		if said, ok = use(t, pc, key, "control_prompter", `{"do":"pause","machine":"`+name+`"}`); !ok || !strings.Contains(said, `"done":"ipad"`) || len(*onTab) != 1 {
			t.Error(name, ok, said)
		}
	}
	if len(*onPC) != 0 {
		t.Error("something for the iPad was done on the PC", *onPC)
	}

	// put away, it says so, and nothing is done here in its place
	tab.Close()
	said, ok = use(t, pc, key, "recording_status", `{}`)
	contains(t, "asleep", said, `"answering":false`, "opens the Studio app there")
	if !ok {
		t.Error(said)
	}
	if said, ok = use(t, pc, key, "control_prompter", `{"do":"pause","machine":"ipad"}`); ok || !strings.Contains(said, "can't wake it") || len(*onPC) != 0 {
		t.Error(ok, said, *onPC)
	}
}

func TestMachinesHaveNamesOfTheirOwnForAnAI(t *testing.T) {
	h, _ := newHub(t, "windows")
	if len(h.fars()) != 0 {
		t.Fatal(h.fars())
	}
	h.changeSettings(func(s *Settings) {
		for i, name := range []string{"ipad", "ipad", h.Machine} {
			s.Beside = append(s.Beside, Beside{ID: "b" + strconv.Itoa(i), Name: name, Kind: "iphone", Form: "tablet", Address: "http://192.168.1." + strconv.Itoa(50+i) + ":8070"})
		}
	})
	list := h.fars()
	if list[0].name != "ipad 1" || list[1].name != "ipad 2" || list[2].name != h.Machine+" 1" {
		t.Errorf("%+v", list)
	}
	if f, ok := h.farCalled("iPad 2"); !ok || f.id != "b1" {
		t.Error(f, ok)
	}
	for _, which := range []string{"ipad", "tablet"} {
		if f, ok := h.farCalled(which); ok {
			t.Error("it guessed which:", f)
		}
	}
}
