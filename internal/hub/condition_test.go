package hub

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestConditionInWords(t *testing.T) {
	n := func(n int) *int { return &n }
	yes, no, hot := true, false, 83.0
	for _, c := range []struct {
		name string
		st   Status
		want string
	}{
		{"nothing known", Status{}, `{"power":{"battery_percent":"not known","power_coming_in":"not known"},"space":"not known","temperature_c":"not known","wifi":"not known"}`},
		{"a desktop", Status{Power: &suite.Power{Mains: &yes}, Space: &Space{812e9, 2e12}},
			`{"power":{"battery_percent":"none, it runs on the mains","power_coming_in":true},"space":{"free_gb":812,"total_gb":2000},"temperature_c":"not known","wifi":"not known"}`},
		{"a Pi that is low and hot", Status{Power: &suite.Power{Battery: n(14), Mains: &no, Minutes: n(20)}, Heat: &suite.Heat{Celsius: &hot, Slowed: true, Level: "hot"},
			Batteries: []Battery{{Name: "V-lock", Percent: n(70)}, {Name: "Pi", Percent: n(14), Level: "low"}}, Wifi: &Wifi{Connected: true, Band: "5", Signal: n(34), Note: "No internet"}},
			`{"other_batteries":[{"name":"V-lock","percent":70}],"power":{"battery_percent":14,"minutes_left":20,"power_coming_in":false},"space":"not known","temperature_c":83,"warnings":["It is too hot.","It has slowed itself down, for the heat.","Its own battery is low."],"wifi":{"band_ghz":"5","connected":true,"hotspot":false,"note":"No internet","signal_percent":34}}`},
		{"a Pi with an older Studio", Status{Batteries: []Battery{{Name: "Pi", Percent: n(62), Charging: true}}},
			`{"power":{"battery_percent":62,"power_coming_in":true},"space":"not known","temperature_c":"not known","wifi":"not known"}`},
	} {
		if got, _ := json.Marshal(condition(c.st)); string(got) != c.want {
			t.Errorf("%s:\ngot  %s\nwant %s", c.name, got, c.want)
		}
	}
	if got, _ := json.Marshal(conditionOf(suite.Pi, nil, Status{})); !strings.Contains(string(got), "it isn't open there") {
		t.Error("why the battery isn't known:", string(got))
	}
}

func TestDoingNow(t *testing.T) {
	apps := []suite.App{{Name: "PiPrompter", Busy: []string{"recording"}}, {Name: "AnySync"}}
	list := []shoots.Shoot{{Name: "Intro", Status: shoots.Working, Machine: "Autocue"}, {Name: "Outro", Status: shoots.Working, Machine: "pc"}, {Name: "Old", Status: shoots.Ready, Machine: "autocue"}}
	if got := doingNow("autocue", apps, list); got != "PiPrompter is recording, working on Intro" {
		t.Error(got)
	}
	if got := doingNow("autocue", apps[1:], nil); got != "nothing" {
		t.Error(got)
	}
}

// The linked machine's figures come over, and stay to be told once it is silent.
func TestStatusToolTellsHowTheLinkedPiIs(t *testing.T) {
	pc, pi := linkedWithKey(t)
	pretendApp(t, pi, "piprompter", map[string]string{"/ups": `{"available":true,"battery":23,"plugged":false,"low":false,"minutes_left":40}`})
	key := connectAI(t, pc, "do")
	pi.stood.at = time.Time{}
	said, _ := use(t, pc, key, "studio_status", `{}`)
	contains(t, "while it answers", said, `"battery_percent":23`, `"power_coming_in":false`, `"minutes_left":40`, `"doing_now":"nothing"`)
	pi.Close()
	said, _ = use(t, pc, key, "studio_status", `{}`)
	contains(t, "once it is off", said, `"problem"`, `"last_heard"`, `"battery_percent":23`, `"was_doing":"nothing"`)
}
