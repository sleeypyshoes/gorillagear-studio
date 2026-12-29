package hub

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// binAsked is what an app was asked to do about the bin, without the questions about it.
func binAsked(asked []string) []string {
	return slices.DeleteFunc(slices.Clone(asked), func(a string) bool { return !strings.HasPrefix(a, "/bin {") })
}

func codeIn(t *testing.T, said string) string {
	t.Helper()
	var got struct{ Code string }
	if json.Unmarshal([]byte(said), &got); got.Code == "" {
		t.Fatal("no code in", said)
	}
	return got.Code
}

// binHub is a machine with one project, whose one part has a recording, and a recording that is for nothing.
func binHub(t *testing.T) (h *Hub, project, part string, asked *[]string) {
	h, _ = newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	for _, s := range []string{"one", "two"} {
		write(t, filepath.Join(folder, s, "shoot.json"), `{"format":"shoot","version":1,"id":"`+s+`","name":"Take `+s+`"}`)
	}
	asked = pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[],"scripts":[]}`, "/bin": `{"freed":2500000000}`,
		"/bin/about": `{"recordings":{"one":{"stamp":"s1","name":"Take one","bytes":2500000000,"seconds":120,"drive":true}},"scripts":[]}`})
	project = made(t, h, "/api/projects", `{"name":"Pizza"}`)
	part = made(t, h, "/api/projects/"+project+"/parts", `{"name":"Intro"}`)
	does(t, h, "/api/recordings/one/place", `{"project":"`+project+`","part":"`+part+`"}`, 200)
	return h, project, part, asked
}

func (h *Hub) has(t *testing.T, id string) string {
	t.Helper()
	v, err := h.binned(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range v.Items {
		if k.ID == id {
			return k.State
		}
	}
	return ""
}

func TestDeletingAProjectOnThePage(t *testing.T) {
	h, project, _, asked := binHub(t)
	contains(t, "what goes with it", does(t, h, "/api/bin/about", `{"kind":"project","id":"`+project+`"}`, 200), `"name":"Pizza"`, `"recordings":1`, `"seconds":120`, `"only":0`)
	does(t, h, "/api/bin", `{"do":"delete","kind":"project","id":"`+project+`"}`, 200)
	if h.has(t, project) != "deleted" || len(h.listed()) != 1 || len(binAsked(*asked)) != 0 {
		t.Error("it and its recording are hidden, and no file is touched:", h.listed(), *asked)
	}
	does(t, h, "/api/bin", `{"do":"restore","kind":"project","id":"`+project+`"}`, 200)
	if h.has(t, project) != "" || len(h.listed()) != 2 {
		t.Error("back with its recording")
	}
	does(t, h, "/api/bin", `{"do":"forever","kind":"project","id":"`+project+`"}`, 409)
	does(t, h, "/api/bin", `{"do":"delete","kind":"project","id":"`+project+`"}`, 200)
	contains(t, "what it freed", does(t, h, "/api/bin", `{"do":"forever","kind":"project","id":"`+project+`"}`, 200), `"deleted":1`, `"freed":5000000000`)
	if h.has(t, project) != "" || !slices.Contains(binAsked(*asked), `/bin {"do":"forever","id":"one","kind":"recording"}`) {
		t.Error("gone from the bin, by way of the prompter:", *asked)
	}
}

func TestArchivingAndSortingRecordings(t *testing.T) {
	h, _, part, _ := binHub(t)
	does(t, h, "/api/bin", `{"do":"archive","kind":"recording","id":"two"}`, 200)
	does(t, h, "/api/bin", `{"do":"archive","kind":"part","id":"`+part+`"}`, 200)
	if h.has(t, "two") != "archived" || h.has(t, part) != "archived" || len(h.listed()) != 0 {
		t.Error(h.listed())
	}
	does(t, h, "/api/bin", `{"do":"empty"}`, 200)
	if h.has(t, "two") != "archived" {
		t.Error("the Archive is never emptied")
	}
	does(t, h, "/api/bin", `{"do":"shred","kind":"recording","id":"two"}`, 400)
	does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"nope"}`, 404)
}

func TestEmptyingTheArchiveInOneStep(t *testing.T) {
	h, project, _, asked := binHub(t)
	does(t, h, "/api/bin", `{"do":"archive","kind":"project","id":"`+project+`"}`, 200)
	does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"two"}`, 200)
	contains(t, "what it freed", does(t, h, "/api/bin", `{"do":"clear"}`, 200), `"deleted":1`, `"not":[]`)
	if h.has(t, project) != "" || h.has(t, "two") != "deleted" || !slices.Contains(binAsked(*asked), `/bin {"do":"forever","id":"one","kind":"recording"}`) {
		t.Error("what was archived is gone, and the recycle bin is as it was:", *asked)
	}

	// An AI empties either or both, or takes single things from either, after a yes that says which
	h, project, _, _ = binHub(t)
	key := connectAI(t, h, connect.All)
	does(t, h, "/api/bin", `{"do":"archive","kind":"project","id":"`+project+`"}`, 200)
	does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"two"}`, 200)
	if said, _ := use(t, h, key, "empty_bin", `{}`); strings.Contains(said, "Pizza") {
		t.Error("with nothing said, only the recycle bin:", said)
	}
	said, _ := use(t, h, key, "empty_bin", `{"what":"both"}`)
	contains(t, "both", said, "“Pizza”", "“Take two”", "1 of the 2 from the Archive")
	if said, ok := use(t, h, key, "empty_bin", `{"what":"archive","code":"`+codeIn(t, said)+`"}`); !ok || !strings.Contains(said, `"deleted":false`) || h.has(t, project) != "archived" {
		t.Error("a yes to both isn't a yes to another ask:", said)
	}
	said, _ = use(t, h, key, "empty_bin", `{"items":["bin||project|`+project+`"]}`)
	if said, ok := use(t, h, key, "empty_bin", `{"items":["bin||project|`+project+`"],"code":"`+codeIn(t, said)+`"}`); !ok || h.has(t, project) != "" || h.has(t, "two") != "deleted" {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "empty_bin", `{"what":"archive"}`); ok || !strings.Contains(said, "nothing in there") {
		t.Error(said)
	}
}

func TestWorkOnARecordingDoesNotStopItBeingDeleted(t *testing.T) {
	h, project, _, _ := binHub(t)
	about := func(more string) {
		pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[],"scripts":[]}`, "/bin": `{"freed":1,"left":["Premiere/Mine.prproj","a","b","c","d"],"folder":"D:/Bikes"}`,
			"/bin/about": `{"recordings":{"one":{"stamp":"s1","name":"Take one","seconds":120,` + more + `}},"scripts":[]}`})
	}
	key := connectAI(t, h, connect.All)
	about(`"doing":"Its edit is being made (40% done)","busy":true`)
	contains(t, "what is being done", does(t, h, "/api/bin/about", `{"kind":"project","id":"`+project+`"}`, 200), `"doing":["Take one: its edit is being made (40% done)"]`)
	contains(t, "it would never be done in the Archive", does(t, h, "/api/bin", `{"do":"archive","kind":"recording","id":"one"}`, 409), "Take one: its edit is being made (40% done). Archive it when that's done.")
	said, _ := use(t, h, key, "delete_recording", `{"recordings":["one"]}`)
	contains(t, "an AI says so first", said, "stops what is being done now", "its edit is being made (40% done)")
	does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"one"}`, 200)
	contains(t, "what was left, by name", does(t, h, "/api/bin", `{"do":"forever","kind":"recording","id":"one"}`, 200), `"left":["D:/Bikes (Premiere/Mine.prproj, a, b and 2 more)"]`)

	h, _, _, _ = binHub(t)
	about(`"recording":true,"doing":"","busy":true`)
	contains(t, "in the middle of it", does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"one"}`, 409), "being recorded now")
	about(`"busy":true`)
	contains(t, "a prompter from before it could say", does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"one"}`, 409), "Update PiPrompter")
}

func TestAFoundProjectIsDismissedAndADeletedOneIsNotOffered(t *testing.T) {
	h, _, _, _ := binHub(t)
	key := connectAI(t, h, connect.Do)
	folder := suite.ShootFolders(h.Dir)[0]
	for _, id := range []string{"chips1", "waffles"} {
		write(t, filepath.Join(folder, id, "project.json"), `{"format":"project","version":1,"id":"`+id+`","name":"`+id+`"}`)
	}
	offered := func() string {
		found, err := h.foundProjects()
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, f := range found {
			ids = append(ids, f.ID)
		}
		return strings.Join(ids, " ")
	}
	if offered() != "chips1 waffles" {
		t.Fatal(offered())
	}
	does(t, h, "/api/projects/found", `{"id":"chips1"}`, 200)
	does(t, h, "/api/bin", `{"do":"delete","kind":"project","id":"chips1"}`, 200)
	if said, ok := use(t, h, key, "dismiss_found_project", `{"project":"waffles"}`); !ok || offered() != "" {
		t.Error(said, offered())
	}
	does(t, h, "/api/projects/found/dismiss", `{"id":"nope"}`, 404)
}

func TestAnAIAsksInTheChatBeforeRecordingsGo(t *testing.T) {
	h, project, _, asked := binHub(t)
	key := connectAI(t, h, connect.All)
	said, _ := use(t, h, key, "delete_recording", `{"recordings":["one","two"]}`)
	contains(t, "what would go", said, "“Take one”, “Take two”", "2 recordings (4 minutes)", "5.0 GB", "restored from the recycle bin")
	contains(t, "one that the prompter knows nothing of may be the only copy", does(t, h, "/api/bin/about", `{"kind":"recording","id":"two"}`, 200), `"only":1`)
	if len(h.listed()) != 2 {
		t.Fatal("before the yes")
	}
	if said, _ := use(t, h, key, "delete_recording", `{"recordings":["two"],"code":"`+codeIn(t, said)+`"}`); !strings.Contains(said, `"deleted":false`) || len(h.listed()) != 2 {
		t.Error("a yes to two isn't a yes to another ask:", said)
	}
	said, _ = use(t, h, key, "delete_recording", `{"recordings":["one","two"]}`)
	if said, ok := use(t, h, key, "delete_recording", `{"recordings":["two","one"],"code":"`+codeIn(t, said)+`"}`); !ok || !strings.Contains(said, `"deleted":2`) || len(h.listed()) != 0 {
		t.Fatal(said)
	}
	said, _ = use(t, h, key, "list_bin", `{}`)
	contains(t, "the bin", said, `"item":"bin||recording|one"`, `"length":"2 minutes"`, `"name":"Take two"`)
	if said, ok := use(t, h, key, "restore", `{"items":["bin||recording|one"]}`); !ok || len(h.listed()) != 1 {
		t.Error(said)
	}
	said, _ = use(t, h, key, "empty_bin", `{}`)
	contains(t, "it can't be undone", said, "“Take two”", "can't be undone")
	if strings.Contains(said, "Take one") || len(binAsked(*asked)) != 0 {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "empty_bin", `{"code":"`+codeIn(t, said)+`"}`); !ok || !strings.Contains(said, `"deleted_permanently":1`) || h.has(t, "two") != "" {
		t.Error(said)
	}

	// Archiving, and deleting what has nothing in it, are done when asked
	if said, ok := use(t, h, key, "archive", `{"kind":"project","id":"`+project+`"}`); !ok || h.has(t, project) != "archived" {
		t.Error(said)
	}
	bare := made(t, h, "/api/projects", `{"name":"Bare"}`)
	pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"projects":[],"scripts":[]}`, "/bin/about": `{"recordings":{},"scripts":[]}`})
	if said, ok := use(t, h, key, "delete_project", `{"project":"`+bare+`"}`); !ok || h.has(t, bare) != "deleted" {
		t.Error(said)
	}
	for tool, args := range map[string]string{"restore": `{"items":["project|x"]}`, "empty_bin": `{"items":["bin||recording|one"]}`, "delete_recording": `{"recordings":["nope"]}`, "archive": `{"kind":"scene","id":"x"}`} {
		if said, ok := use(t, h, key, tool, args); ok {
			t.Error(tool, said)
		}
	}
}

func TestAnAIThatHasToAskWaitsBeforeTheBinIsEmptied(t *testing.T) {
	h, _, _, _ := binHub(t)
	does(t, h, "/api/bin", `{"do":"delete","kind":"recording","id":"two"}`, 200)
	key := connectAI(t, h, connect.Do)
	for tool, args := range map[string]string{"empty_bin": `{}`, "delete_recording": `{"recordings":["one"]}`} {
		if said, ok := use(t, h, key, tool, args); !ok || !strings.Contains(said, waiting) || h.has(t, "two") != "deleted" {
			t.Error(tool, said)
		}
	}
	if said, ok := use(t, h, connectAI(t, h, connect.Look), "empty_bin", `{}`); ok {
		t.Error("one that only looks:", said)
	}
}

func TestACameraClipInTheBin(t *testing.T) {
	h, _, _, _ := binHub(t)
	asked := pretendApp(t, h, "piprompter", map[string]string{
		"/bin": `{"items":[{"kind":"clip","id":"b1","name":"C0004.MP4","state":"deleted","at":5,"bytes":3000000000,"in":"Pizza"}],"freed":3000000000}`})
	_, page := ask(h, here, "GET", "/api/bin", "")
	contains(t, "it may be the only copy", page, `"kind":"clip"`, `"here":1`, `"only":1`, `"in":"Pizza"`)
	key := connectAI(t, h, connect.All)
	said, _ := use(t, h, key, "list_bin", `{}`)
	contains(t, "the list", said, `"item":"bin|piprompter|clip|b1"`, `"may_be_the_only_copy":true`, "3.0 GB")
	said, _ = use(t, h, key, "empty_bin", `{}`)
	contains(t, "before it goes for good", said, "“C0004.MP4”", "1 camera clip in it may be the only copy")
	if strings.Contains(said, "recordings aren't known") || len(binAsked(*asked)) != 0 {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "restore", `{"items":["bin|piprompter|clip|b1"]}`); !ok {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "empty_bin", `{"code":"`+codeIn(t, said)+`"}`); !ok {
		t.Error(said)
	}
	contains(t, "what the prompter was asked", strings.Join(binAsked(*asked), " "), `"restore"`, `"forever"`, `"clip"`, `"b1"`)
}
