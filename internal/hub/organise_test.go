package hub

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

func TestFoldersOnThePage(t *testing.T) {
	h, project, part, _ := binHub(t)
	show := made(t, h, "/api/folders", `{"name":"Show"}`)
	in := made(t, h, "/api/folders", `{"name":"Series","in":"`+show+`"}`)
	does(t, h, "/api/folders/"+in, `{"name":"Series one"}`, 200)
	does(t, h, "/api/move", `{"items":[{"kind":"project","id":"`+project+`"}],"to":{"kind":"folder","id":"`+in+`"}}`, 200)
	other := made(t, h, "/api/projects", `{"name":"Pasta","in":"`+in+`"}`)
	v, _ := h.running().Look(nil)
	if len(v.Folders) != 2 || slices.ContainsFunc(v.Projects, func(p projects.Shown) bool { return p.In != in }) {
		t.Errorf("%+v", v)
	}
	// What can't go somewhere
	does(t, h, "/api/move", `{"items":[{"kind":"folder","id":"`+show+`"}],"to":{"kind":"folder","id":"`+in+`"}}`, 409)
	does(t, h, "/api/move", `{"items":[{"kind":"part","id":"`+part+`"}],"to":{"kind":"folder","id":"`+in+`"}}`, 400)
	does(t, h, "/api/move", `{"items":[{"kind":"part","id":"`+part+`"},{"kind":"project","id":"`+project+`"}],"to":{"kind":"project","id":"`+other+`"}}`, 400)
	does(t, h, "/api/move", `{"items":[],"to":{"kind":"folder","id":""}}`, 400)
	does(t, h, "/api/folders/nowhere", `{"name":"X"}`, 404)
	// A recording listed twice keeps its footage when one of the two goes
	does(t, h, "/api/copy", `{"items":[{"kind":"recording","id":"one"}],"to":{"kind":"project","id":"`+other+`"}}`, 200)
	contains(t, "nothing goes with it", does(t, h, "/api/bin/about", `{"kind":"project","id":"`+project+`"}`, 200), `"recordings":0`)
	does(t, h, "/api/move", `{"items":[{"kind":"recording","id":"one","from":"`+other+`"}],"to":{"kind":"project","id":""}}`, 200)
	does(t, h, "/api/move", `{"items":[{"kind":"part","id":"`+part+`"}],"to":{"kind":"project","id":"`+other+`"}}`, 200)
	if o, _, _ := h.running().Order(other); len(o.Parts) != 1 {
		t.Error("the part moved:", o)
	}
	// The whole folder
	_, about := ask(h, here, "GET", "/api/folders/"+show+"/about", "")
	contains(t, "what goes", about, `"projects":2`, `"recordings":1`)
	does(t, h, "/api/folders/"+show+"/bin", `{"do":"burn"}`, 400)
	said := does(t, h, "/api/folders/"+show+"/bin", `{"do":"delete"}`, 200)
	if h.has(t, project) != "deleted" || h.has(t, other) != "deleted" {
		t.Error("its projects are in the recycle bin")
	}
	does(t, h, "/api/folders/"+show+"/bin", strings.Replace(said, "{", `{"do":"restore",`, 1), 200)
	if h.has(t, project) != "" || h.has(t, other) != "" {
		t.Error("and come back with it")
	}
}

func TestAnAIUsesFolders(t *testing.T) {
	h, project, part, _ := binHub(t)
	key := connectAI(t, h, connect.All)
	do := func(tool, args string) string {
		t.Helper()
		said, ok := use(t, h, key, tool, args)
		if !ok {
			t.Fatal(tool, said)
		}
		return said
	}
	var got struct{ Folder string }
	json.Unmarshal([]byte(do("add_folder", `{"name":"Show"}`)), &got)
	do("move", `{"items":[{"kind":"project","id":"`+project+`"}],"to":"`+got.Folder+`"}`)
	contains(t, "listed", do("list_projects", `{}`), `"folders":[{`, `"name":"Show"`, `"in":"`+got.Folder+`"`)
	do("rename_folder", `{"folder":"`+got.Folder+`","name":"The show"}`)
	contains(t, "copied", do("copy", `{"items":[{"kind":"part","id":"`+part+`"}],"to":"`+project+`"}`), `"kind":"part"`)
	if said, ok := use(t, h, key, "move", `{"items":[{"kind":"part","id":"`+part+`"}],"to":"`+got.Folder+`"}`); ok || !strings.Contains(said, "can't go there") {
		t.Error(said)
	}
	code := codeIn(t, do("delete_folder", `{"folder":"`+got.Folder+`"}`))
	if h.has(t, project) != "" {
		t.Fatal("it asks first")
	}
	contains(t, "deleted", do("delete_folder", `{"folder":"`+got.Folder+`","code":"`+code+`"}`), `"restore_with":["`)
	if h.has(t, project) != "deleted" {
		t.Error("in the recycle bin")
	}
}

func TestARecordingIsPlayed(t *testing.T) {
	h, _, _, _ := binHub(t)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/bin/about": `{"recordings":{"one":{"stamp":"s1","name":"Take one"}},"scripts":[]}`, "/assist/do": `{"playing":true}`})
	does(t, h, "/api/recordings/one/play", `{}`, 200)
	if got := last(asked); got != `/assist/do {"do":"play","recording":"s1","what":"read"}` {
		t.Error(got)
	}
	does(t, h, "/api/recordings/one/play", `{"at":12.5}`, 200)
	if got := last(asked); got != `/assist/do {"at":12.5,"do":"play","recording":"s1","what":"read"}` {
		t.Error(got)
	}
	contains(t, "how far it has got", gets(t, h, "/api/play?shape=1"), `"playing":true`)
	if got := last(asked); got != `/assist/do {"do":"play","shape":true,"what":"where"}` {
		t.Error(got)
	}
	does(t, h, "/api/play/stop", `{}`, 200)
	if got := last(asked); got != `/assist/do {"do":"play","what":"stop"}` {
		t.Error(got)
	}
	pretendApp(t, h, "piprompter", map[string]string{"/bin/about": `{"recordings":{},"scripts":[]}`})
	does(t, h, "/api/recordings/two/play", `{}`, 404)
}
