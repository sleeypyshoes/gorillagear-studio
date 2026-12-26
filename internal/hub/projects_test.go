package hub

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// made sends something that makes a project or a part, and returns its id.
func made(t *testing.T, h *Hub, path, body string) string {
	t.Helper()
	code, text := ask(h, here, "POST", path, body)
	var got struct{ ID string }
	if json.Unmarshal([]byte(text), &got); code != 200 || got.ID == "" {
		t.Fatalf("%s: %d %s", path, code, text)
	}
	return got.ID
}

func does(t *testing.T, h *Hub, path, body string, want int) string {
	t.Helper()
	code, text := ask(h, here, "POST", path, body)
	if code != want {
		t.Errorf("%s %s: got %d, want %d: %s", path, body, code, want, text)
	}
	return text
}

func TestAProjectFromStartToEnd(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	id := made(t, h, "/api/projects", `{"name":"Bike review"}`)
	intro := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	ride := made(t, h, "/api/projects/"+id+"/parts", `{"name":"First ride","kind":"freestyle"}`)
	does(t, h, "/api/projects/"+id+"/parts/"+ride, `{"to":0}`, 200)
	does(t, h, "/api/filming", `{"project":"`+id+`","part":"`+intro+`"}`, 200)

	shoot := func(id string, at time.Time) {
		write(t, filepath.Join(folder, id[:3], "shoot.json"), fmt.Sprintf(`{"format":"shoot","version":1,"id":%q,"name":"Untitled","started":{"ts":%d}}`, id, at.UnixMilli()))
	}
	shoot("a b/c", time.Now().Add(time.Second))
	shoot("early", time.Now().Add(-time.Hour))
	look := func() string {
		_, text := ask(h, here, "GET", "/api/projects", "")
		var v struct {
			Projects []struct {
				Parts []struct {
					Name       string
					Recordings []struct{ ID string }
				}
			}
			Loose []struct{ ID string }
		}
		if json.Unmarshal([]byte(text), &v) != nil || len(v.Projects) != 1 {
			t.Fatal(text)
		}
		out := ""
		for _, p := range v.Projects[0].Parts {
			out += fmt.Sprint(p.Name, p.Recordings, " ")
		}
		return out + fmt.Sprint("loose", v.Loose)
	}
	want := func(want string) {
		t.Helper()
		if got := look(); got != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
	want("First ride[] Intro[{a b/c}] loose[{early}]")
	does(t, h, "/api/filming", `{}`, 200)
	does(t, h, "/api/recordings/early/place", `{"project":"`+id+`","part":"`+ride+`"}`, 200)
	does(t, h, "/api/recordings/a%20b%2Fc/place", `{}`, 200)
	want("First ride[{early}] Intro[] loose[{a b/c}]")

	does(t, h, "/api/recordings/nobody/place", `{}`, 404)
	does(t, h, "/api/projects", `{"name":" "}`, 400)
	does(t, h, "/api/projects/x", `{"name":"Y"}`, 404)
	does(t, h, "/api/projects/"+id+"/parts/"+ride+"/remove", `{}`, 200)
	want("Intro[] loose[{a b/c} {early}]")
	does(t, h, "/api/projects/"+id+"/remove", `{}`, 200)
	if !suite.Exists(filepath.Join(folder, "ear")) {
		t.Error("removing a project touched its footage")
	}
}

func TestFilmingPutsItsScriptUp(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	id := made(t, h, "/api/projects", `{"name":"Bike review"}`)
	intro := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	film := `{"project":"` + id + `","part":"` + intro + `"}`
	if said := does(t, h, "/api/filming", film, 200); strings.Contains(said, "script") {
		t.Error("it has no script:", said)
	}
	does(t, h, "/api/projects/"+id+"/parts/"+intro, `{"script":{"title":"Intro","filename":"Intro.md","source":"saved"}}`, 200)
	if said := does(t, h, "/api/filming", film, 200); !strings.Contains(said, `"not"`) || !strings.Contains(said, "isn't on this machine") {
		t.Error("with no PiPrompter it should film, and say so:", said)
	}
	if code, said := ask(h, here, "GET", "/api/scripts", ""); code != 409 {
		t.Error(code, said)
	}

	asked := pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"scripts":[{"title":"Intro","filename":"Intro.md","source":"saved","edited":1}]}`, "/scripts/open": `{}`})
	if said := does(t, h, "/api/filming", film, 200); !strings.Contains(said, `"ready"`) || len(*asked) != 1 || !strings.Contains((*asked)[0], `"filename":"Intro.md"`) {
		t.Error(said, *asked)
	}
	if _, said := ask(h, here, "GET", "/api/scripts", ""); !strings.Contains(said, `"title":"Intro"`) {
		t.Error(said)
	}

	busy := pretendApp(t, h, "piprompter", map[string]string{"/api/ping": `{"id":"piprompter","busy":["prompting"]}`, "/scripts/open": `{}`})
	if said := does(t, h, "/api/filming", film, 200); !strings.Contains(said, `"not"`) || len(*busy) != 0 {
		t.Error("a read should never be interrupted:", said, *busy)
	}
}
