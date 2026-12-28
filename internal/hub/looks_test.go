package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const someLooks = `{"looks":[
	{"id":"warm","name":"Warm","project":"","lights":{"a":{"on":true,"mode":"white","kelvin":3200},"b":{"on":true,"mode":"white","kelvin":3200},"c":{"on":false,"mode":"white","kelvin":5600}}},
	{"id":"night","name":"Night","project":"pizza","lights":{"a":{"on":true,"mode":"colour","kelvin":3200}},"animation":{"motion":"glow"}},
	{"id":"old","name":"Old","project":"Bike","lights":{}}]}`

func looksAt(t *testing.T, h *Hub) map[string]listedLook {
	t.Helper()
	var got struct{ Looks []listedLook }
	if err := json.Unmarshal([]byte(gets(t, h, "/api/looks")), &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]listedLook{}
	for _, l := range got.Looks {
		out[l.ID] = l
	}
	return out
}

func TestLooksInFoldersAndProjects(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	project, folder := made(t, h, "/api/projects", `{"name":"Pizza"}`), made(t, h, "/api/folders", `{"name":"Everyday","for":"looks"}`)
	answers := map[string]string{"/api/lights": someLooks, "/api/looks/warm": `{"undo":"u1"}`, "/api/looks/night": `{}`, "/api/looks/warm/copy": `{"id":"n1","name":"Warm (2)"}`,
		"/api/looks": `{"id":"n2"}`, "/api/removed": `{"removed":[]}`, "/api/removed/u1/restore": `{}`, "/api/looks/warm/use": `{}`}
	asked := pretendApp(t, h, "multicam", answers)
	l := looksAt(t, h)
	if w := l["warm"]; w.Lights != 2 || w.Kelvin != 3200 || w.in() != "" || w.Moving {
		t.Errorf("%+v", w)
	}
	if n := l["night"]; n.Project != project || n.Lights != 1 || n.Kelvin != 0 || !n.Moving {
		t.Errorf("found by its project's name: %+v", n)
	}
	if l["old"].Theirs != "Bike" {
		t.Errorf("%+v", l["old"])
	}

	in := `{"kind":"folder","id":"` + folder + `"}`
	does(t, h, "/api/move", `{"items":[{"kind":"look","id":"warm"}],"to":`+in+`,"before":""}`, 200)
	if l := looksAt(t, h); l["warm"].Folder != folder {
		t.Errorf("%+v", l["warm"])
	}
	does(t, h, "/api/copy", `{"items":[{"kind":"look","id":"warm"}],"to":{"kind":"project","id":"`+project+`"},"before":""}`, 200)
	contains(t, "what Multicam was asked", strings.Join(*asked, " | "), `/api/looks/warm/copy {"project":"Pizza"}`)
	does(t, h, "/api/move", `{"items":[{"kind":"look","id":"gone"}],"to":`+in+`,"before":""}`, 404)
	does(t, h, "/api/move", `{"items":[{"kind":"look","id":"warm"}],"to":{"kind":"part","id":"x"},"before":""}`, 400)

	// A new one has a name that is free there
	does(t, h, "/api/looks", `{"name":"Night","to":{"kind":"project","id":"`+project+`"}}`, 200)
	contains(t, "its name", strings.Join(*asked, " | "), `/api/looks {"name":"Night 2","project":"Pizza"}`)

	contains(t, "what undoes it", does(t, h, "/api/looks/warm", `{"again":true}`, 200), `"undo":"u1"`)
	does(t, h, "/api/looks/warm", `{"back":"u1"}`, 200)
	does(t, h, "/api/looks/warm/use", `{}`, 200)
	contains(t, "what Multicam was asked", strings.Join(*asked, " | "), "/api/removed/u1/restore", "/api/looks/warm/use")
}

// Multicam's own page can change a look's project, and Studio a project's name.
func TestWhereALookIs(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	pizza, bikes, folder := made(t, h, "/api/projects", `{"name":"Pizza"}`), made(t, h, "/api/projects", `{"name":"Bikes"}`), made(t, h, "/api/folders", `{"name":"Everyday"}`)
	v, err := h.running().Look(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ in, theirs, project, folder, only string }{
		{pizza, "Pizza", pizza, "", ""},
		{pizza, "Old name", pizza, "", ""}, // renamed in Studio since
		{pizza, "bikes", bikes, "", ""},    // moved in Multicam since
		{pizza, "", "", "", ""},            // taken out of it in Multicam
		{folder, "", "", folder, ""},
		{folder, "Pizza", pizza, "", ""},
		{"", "Nobody's", "", "", "Nobody's"},
	} {
		if p, f, o := lookPlace(v, x.in, x.theirs); p != x.project || f != x.folder || o != x.only {
			t.Errorf("%+v: %q %q %q", x, p, f, o)
		}
	}
	if got := lookProject("  A name that is  longer than Multicam would ever take "); got != "A name that is longer than Multicam woul" {
		t.Errorf("%q", got)
	}
}

func TestAnAIMovesALook(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, folder := connectAI(t, h, connect.Do), made(t, h, "/api/folders", `{"name":"Everyday"}`)
	pretendApp(t, h, "multicam", map[string]string{"/api/lights": someLooks, "/api/looks/warm": `{}`})
	if said, ok := use(t, h, key, "move", `{"items":[{"kind":"look","id":"warm"}],"to":"`+folder+`"}`); !ok {
		t.Fatal(said)
	}
	if looksAt(t, h)["warm"].Folder != folder {
		t.Error("it isn't there")
	}
	if said, ok := use(t, h, key, "copy", `{"items":[{"kind":"look","id":"warm"}],"to":"`+folder+`"}`); ok || !strings.Contains(said, "0.41.0") {
		t.Error("an older Multicam can't, and it says so:", said)
	}
}
