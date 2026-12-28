package hub

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestFilmingAPartGoesToItsScene(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	id := made(t, h, "/api/projects", `{"name":"Bike review"}`)
	intro := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	ride := made(t, h, "/api/projects/"+id+"/parts", `{"name":"First ride"}`)
	film := func(part string) string { return `{"project":"` + id + `","part":"` + part + `"}` }
	does(t, h, "/api/projects/"+id+"/parts/"+intro, `{"scene":{"id":"desk","name":"Desk"}}`, 200)
	if said := does(t, h, "/api/filming", film(intro), 200); !strings.Contains(said, `"scene":"not"`) || !strings.Contains(said, "isn't on this machine") {
		t.Error("with no Multicam it should film, and say so:", said)
	}

	answers := map[string]string{
		"/api/scenes":                        `{"scenes":[{"id":"desk","name":"Desk","project":"Bike review","live":"two","pictures":["one","two"],"room":true,"saved":5},{"id":"x","name":"Bare","project":"","live":"","pictures":[],"room":false,"saved":6}],"order":null}`,
		"/api/scenes/order":                  `{}`,
		"/api/scenes/part":                   `{}`,
		"/api/scenes/desk/pictures/two.jpg":  "\xff\xd8picture",
		"/api/scenes/desk/pictures/page.jpg": "<html>",
	}
	asked := pretendApp(t, h, "multicam", answers)
	if said := does(t, h, "/api/filming", film(intro), 200); !strings.Contains(said, `"scene":"ready"`) {
		t.Error(said)
	}
	if len(*asked) != 2 {
		t.Fatal(*asked)
	}
	contains(t, "the order", (*asked)[0], "/api/scenes/order ", `"name":"Bike review"`, `"part":"`+intro+`"`, `"scene":"desk","scene_name":"Desk"`, `"name":"First ride","scene":"","scene_name":""`)
	contains(t, "the part", (*asked)[1], "/api/scenes/part ", `"part":"`+intro+`"`, `"tell":false`)

	*asked = nil
	does(t, h, "/api/filming", `{"project":"`+id+`","part":"`+intro+`","from":"multicam"}`, 200)
	does(t, h, "/api/filming", film(ride), 200)
	time.Sleep(200 * time.Millisecond)
	if len(*asked) != 0 {
		t.Error("Multicam sees to its own, and a part with no scene changes nothing:", *asked)
	}

	_, said := ask(h, here, "GET", "/api/scenes", "")
	contains(t, "the scenes", said, `"id":"desk","name":"Desk","project":"Bike review","picture":"two","saved":5`, `"name":"Bare","project":"","picture":""`)
	if code, said := ask(h, here, "GET", "/api/scenes/desk/pictures/two", ""); code != 200 || said != "\xff\xd8picture" {
		t.Error(code, said)
	}
	for _, what := range []string{"page", "none"} {
		if code, _ := ask(h, here, "GET", "/api/scenes/desk/pictures/"+what, ""); code != 404 {
			t.Error(what, code)
		}
	}

	answers["/api/scenes/part"] = `{"asks":"Wide"}`
	if said := does(t, h, "/api/filming", film(intro), 200); !strings.Contains(said, `"scene":"asks"`) {
		t.Error(said)
	}
	answers["/api/scenes/part"] = `409 {"error":"The scene Desk isn't on this computer"}`
	if said := does(t, h, "/api/filming", film(intro), 200); !strings.Contains(said, `"scene":"not"`) || !strings.Contains(said, "Desk isn't on this computer") {
		t.Error(said)
	}

	does(t, h, "/api/projects/nobody/ready", `{}`, 404)
	*asked = nil
	does(t, h, "/api/projects/"+id+"/ready", `{}`, 200)
	if len(*asked) != 1 {
		t.Error(*asked)
	}
	does(t, h, "/api/projects/"+id+"/parts/"+intro, `{"scene":{"id":""}}`, 200)
	if _, said := ask(h, here, "GET", "/api/projects", ""); strings.Contains(said, `"scene"`) {
		t.Error("it should have no scene now:", said)
	}
}

func TestMulticamHearsWhenItsRunningOrderChanges(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	id := made(t, h, "/api/projects", `{"name":"Bike review"}`)
	part := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	other := made(t, h, "/api/projects", `{"name":"Bag review"}`)
	asked := pretendApp(t, h, "multicam", map[string]string{"/api/scenes": `{"scenes":[],"order":{"project":"` + id + `","name":"Old","parts":[],"part":""}}`, "/api/scenes/order": `{}`})
	hears := func(why, path, body string, want ...string) {
		t.Helper()
		h.ordering.Lock()
		*asked = nil
		h.ordering.Unlock()
		does(t, h, path, body, 200)
		// What an earlier change set off can come in late, before this one, so it's the newest that counts.
		newest := ""
		for i := 0; i < 100; i++ {
			h.ordering.Lock()
			if n := len(*asked); n > 0 {
				newest = (*asked)[n-1]
			}
			h.ordering.Unlock()
			if newest != "" && !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(newest, w) }) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		if newest != "" {
			contains(t, why, newest, want...)
			return
		}
		t.Error(why, "wasn't heard")
	}
	hears("a new name", "/api/projects/"+id, `{"name":"Bikes"}`, `"name":"Bikes"`)
	hears("a scene", "/api/projects/"+id+"/parts/"+part, `{"scene":{"id":"desk","name":"Desk"}}`, `"scene":"desk"`)
	hears("another project's change tells it the same again", "/api/projects/"+other, `{"name":"Bags"}`, `"name":"Bikes"`)
	hears("removing it", "/api/projects/"+id+"/remove", `{}`, "/api/scenes/order {}")
}

func TestAPartWithALook(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	id := made(t, h, "/api/projects", `{"name":"Bike review"}`)
	answers := map[string]string{
		"/api/scenes":       `{"scenes":[{"id":"desk","name":"Desk"}],"order":null}`,
		"/api/lights":       `{"looks":[{"id":"warm","name":"Warm evening","project":""}]}`,
		"/api/scenes/order": `{}`,
		"/api/scenes/part":  `{}`,
		"/api/removed":      `{}`,
	}
	asked := pretendApp(t, h, "multicam", answers)
	said, ok := use(t, h, key, "add_part", `{"project":"`+id+`","name":"Voice","kind":"voiceover","look":"warm"}`)
	if !ok {
		t.Fatal(said)
	}
	p, _, _ := h.running().Order(id)
	part := p.Parts[0]
	if part.Look == nil || part.Look.Name != "Warm evening" || part.Scene != nil {
		t.Fatal(part)
	}
	if said, _ := use(t, h, key, "list_projects", `{}`); !strings.Contains(said, "Warm evening") {
		t.Error(said)
	}
	time.Sleep(200 * time.Millisecond) // what the change set going
	film := `{"project":"` + id + `","part":"` + part.ID + `"}`
	*asked = nil
	if said := does(t, h, "/api/filming", film, 200); !strings.Contains(said, `"scene":"ready"`) {
		t.Error("a voiceover sets its lights too:", said)
	}
	contains(t, "what Multicam heard", strings.Join(*asked, "\n"), `"look":"warm","look_name":"Warm evening"`, "/api/scenes/part ")

	if said, _ := use(t, h, key, "film_part", film); !strings.Contains(said, `“Warm evening”`) || !strings.Contains(said, "set now") {
		t.Error("the AI is told what was set:", said)
	}

	// One takes the place of the other
	change := func(args string) projects.Part {
		t.Helper()
		if said, ok := use(t, h, key, "update_part", `{"project":"`+id+`","part":"`+part.ID+`",`+args+`}`); !ok {
			t.Error(args, said)
		}
		p, _, _ := h.running().Order(id)
		return p.Parts[0]
	}
	if x := change(`"scene":"desk"`); x.Scene == nil || x.Scene.Name != "Desk" || x.Look != nil {
		t.Error(x)
	}
	if x := change(`"look":"warm"`); x.Look == nil || x.Scene != nil {
		t.Error(x)
	}
	if x := change(`"scene":"none"`); x.Look == nil {
		t.Error("taking a scene off leaves a look:", x)
	}
	if x := change(`"look":"none"`); x.Look != nil || x.Scene != nil {
		t.Error(x)
	}
	for _, args := range []string{`"look":"gone"`, `"scene":"gone"`, `"scene":"desk","look":"warm"`} {
		if said, ok := use(t, h, key, "update_part", `{"project":"`+id+`","part":"`+part.ID+`",`+args+`}`); ok {
			t.Error(args, said)
		}
	}
	if said, _ := use(t, h, key, "film_part", film); !strings.Contains(said, "no look or scene") {
		t.Error("the AI is told that there was nothing to set:", said)
	}
	// A Multicam from before looks in a running order says so, and doesn't pretend
	change(`"look":"warm"`)
	delete(answers, "/api/removed")
	if said := does(t, h, "/api/filming", film, 200); !strings.Contains(said, `"scene":"not"`) {
		t.Error(said)
	}
	if said, _ := use(t, h, key, "film_part", film); !strings.Contains(said, `"result":"not set"`) {
		t.Error("the AI is told that it isn't set:", said)
	}
}
