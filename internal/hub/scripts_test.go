package hub

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func gets(t *testing.T, h *Hub, path string) string {
	t.Helper()
	code, text := ask(h, here, "GET", path, "")
	if code != 200 {
		t.Fatalf("%s: %d %s", path, code, text)
	}
	return text
}

func scriptsAt(t *testing.T, h *Hub) map[string]listedScript {
	t.Helper()
	var got struct{ Scripts []listedScript }
	if err := json.Unmarshal([]byte(gets(t, h, "/api/scripts")), &got); err != nil {
		t.Fatal(err)
	}
	out := map[string]listedScript{}
	for _, s := range got.Scripts {
		out[s.Title] = s
	}
	return out
}

func TestScriptsInFoldersAndProjects(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	project, folder := made(t, h, "/api/projects", `{"name":"Pizza"}`), made(t, h, "/api/folders", `{"name":"Openers","for":"scripts"}`)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[{"id":"pp1","name":"Pizza","studio":"` + project + `"},{"id":"pp2","name":"Old one","studio":""}],
		"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved","project":"pp1","edited":5,"words":148},{"title":"Hello","filename":"Hello.md","source":"saved"},
		{"title":"Bye","filename":"Bye.md","source":"saved"},{"title":"Old","filename":"Old.md","source":"saved","project":"pp2"}]}`,
		"/assist/do": `{"filename":"Hi.md","source":"saved","title":"Hi","before":"b.md"}`, "/scripts/download": "Hello there"})
	if s := scriptsAt(t, h); s["Facts"].Project != project || *s["Facts"].Words != 148 || s["Facts"].Edited != 5000 || s["Hello"].Words != nil || s["Old"].Theirs != "Old one" {
		t.Fatalf("%+v", s)
	}

	// Into a folder, one before the other. The prompter has nothing to do for it
	move := func(ids, to, before string) string {
		return `{"items":[` + ids + `],"to":` + to + `,"before":"` + before + `"}`
	}
	it := func(name string) string { return `{"kind":"script","id":"saved/` + name + `.md"}` }
	in := `{"kind":"folder","id":"` + folder + `"}`
	does(t, h, "/api/move", move(it("Hello"), in, ""), 200)
	does(t, h, "/api/move", move(it("Bye"), in, "saved/Hello.md"), 200)
	if s := scriptsAt(t, h); s["Hello"].Folder != folder || s["Bye"].Folder != folder || s["Bye"].At > s["Hello"].At {
		t.Errorf("%+v", s)
	}
	if len(*asked) != 0 {
		t.Error("nothing changed for the prompter:", *asked)
	}
	// Into a project it is the prompter that remembers, and out of one again
	does(t, h, "/api/move", move(it("Hello"), `{"kind":"project","id":"`+project+`"}`, ""), 200)
	does(t, h, "/api/move", move(it("Facts"), in, ""), 200)
	contains(t, "what the prompter was asked", strings.Join(*asked, " | "), `"do":"put_script","filename":"Hello.md","project":"pp1"`, `"do":"put_script","filename":"Facts.md","project":""`)
	if s := scriptsAt(t, h); s["Hello"].Folder != "" {
		t.Errorf("%+v", s["Hello"])
	}
	does(t, h, "/api/move", move(it("Gone"), in, ""), 404)
	does(t, h, "/api/move", move(it("Hello"), `{"kind":"part","id":"x"}`, ""), 400)

	// Another name keeps its folder, and the parts that use it
	part := made(t, h, "/api/projects/"+project+"/parts", `{"name":"One"}`)
	does(t, h, "/api/projects/"+project+"/parts/"+part, `{"script":{"title":"Bye","filename":"Bye.md","source":"saved"}}`, 200)
	does(t, h, "/api/scripts/change", `{"filename":"Bye.md","name":"Hi"}`, 200)
	if at, _ := h.running().Listed(scriptKind); at.In["saved/Hi.md"] != folder {
		t.Error(at)
	}
	if p, _, _ := h.running().Order(project); p.Parts[0].Script.Filename != "Hi.md" {
		t.Error(p.Parts[0].Script)
	}

	// New words, but never over words changed somewhere else
	contains(t, "what puts them back", does(t, h, "/api/scripts/change", `{"filename":"Hello.md","text":"New","was":"Hello there\r\n"}`, 200), `"before":"b.md"`)
	contains(t, "why not", does(t, h, "/api/scripts/change", `{"filename":"Hello.md","text":"New","was":"Hello"}`, 409), "somewhere else")
	contains(t, "with nothing linked", does(t, h, "/api/scripts/send", `{"filename":"Hello.md"}`, 409), "No other machine is linked")
	contains(t, "its words", gets(t, h, "/api/scripts/words?filename=Hello.md&source=saved"), "Hello there")

	does(t, h, "/api/copy", `{"items":[`+it("Hello")+`],"to":`+in+`,"before":""}`, 200)
	contains(t, "a copy", strings.Join(*asked, " | "), `"do":"copy_script","filename":"Hello.md","project":""`)
}

func TestAnAIMovesAScript(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, folder := connectAI(t, h, connect.Do), made(t, h, "/api/folders", `{"name":"Openers"}`)
	pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[{"id":"pp1","name":"Pizza","studio":""}],"scripts":[{"title":"Facts","filename":"Facts.md","source":"saved"},{"title":"In one","filename":"In one.md","source":"saved","project":"pp1"}]}`,
		"/assist/do": `409 {"error":"No such command"}`})
	if said, ok := use(t, h, key, "move", `{"items":[{"kind":"script","id":"Facts.md"}],"to":"`+folder+`"}`); !ok {
		t.Fatal(said)
	}
	said, _ := use(t, h, key, "list_scripts", `{}`)
	contains(t, "where it is", said, `"folder":"`+folder+`"`)
	said, ok := use(t, h, key, "move", `{"items":[{"kind":"script","id":"In one.md"}],"to":"`+folder+`"}`)
	if ok || !strings.Contains(said, "0.41.0") {
		t.Error("an older prompter can't, and it says so:", said)
	}
	if at, _ := h.running().Listed(scriptKind); at.In["saved/In one.md"] != "" {
		t.Error("nothing is half done")
	}
}
