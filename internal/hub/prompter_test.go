package hub

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// listening is a PiPrompter that passes on what it is told: the projects, and "open" when a script is put up.
func listening(t *testing.T, h *Hub) chan any {
	t.Helper()
	heard := make(chan any, 50)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/ping":
			fmt.Fprint(w, `{"id":"piprompter","version":"0.27.0","busy":[]}`)
			return
		case "PUT /projects/studio":
			var list TheirList
			json.NewDecoder(r.Body).Decode(&list)
			heard <- list
		case "POST /scripts/open":
			heard <- "open"
		}
		fmt.Fprint(w, "{}")
	}))
	t.Cleanup(s.Close)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), fmt.Sprintf(`{"id":"piprompter","name":"PiPrompter","kind":"app","launch":[],"serves":{"port":%s,"page":"/"}}`, port))
	h.forgetApps()
	return heard
}

// until waits for something it hears to be as wanted. What comes before that is let go.
func until(t *testing.T, heard chan any, what string, want func(any) bool) {
	t.Helper()
	for end := time.After(5 * time.Second); ; {
		select {
		case got := <-heard:
			if want(got) {
				return
			}
		case <-end:
			t.Fatal("PiPrompter never heard: " + what)
		}
	}
}

func TestPiPrompterHearsOfEveryChange(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	heard := listening(t, h)
	list := func(want func(TheirList) bool) func(any) bool {
		return func(got any) bool { l, ok := got.(TheirList); return ok && want(l) }
	}
	id := made(t, h, "/api/projects", `{"name":"Potato history"}`)
	until(t, heard, "a new project", list(func(l TheirList) bool { return len(l.Projects) == 1 && l.Projects[0].Name == "Potato history" }))
	part := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	until(t, heard, "a new part", list(func(l TheirList) bool { return len(l.Projects[0].Parts) == 1 && l.Projects[0].Parts[0].Script == nil }))
	does(t, h, "/api/projects/"+id+"/parts/"+part, `{"script":{"title":"Peru","filename":"Peru.md","source":"saved"}}`, 200)
	until(t, heard, "its script", list(func(l TheirList) bool {
		s := l.Projects[0].Parts[0].Script
		return s != nil && s.Filename == "Peru.md" && l.Filming == nil
	}))

	for _, from := range []string{"", "multicam", "piprompter"} { // wherever Film this was pressed
		told := false
		does(t, h, "/api/filming", `{"project":"`+id+`","part":"`+part+`","from":"`+from+`"}`, 200)
		until(t, heard, "the part, and then its script, from "+from, func(got any) bool {
			if l, ok := got.(TheirList); ok && l.Filming != nil {
				told = l.Filming.Part == part && l.Filming.Project == id && l.Filming.From > 0 && l.Filming.Until > l.Filming.From
			}
			return got == "open" && told
		})
	}
	does(t, h, "/api/filming", `{}`, 200)
	until(t, heard, "that filming is over", list(func(l TheirList) bool { return l.Filming == nil }))

	does(t, h, "/api/projects/"+id, `{"archived":true}`, 200)
	until(t, heard, "that it is put away, under the same name", list(func(l TheirList) bool { return l.Projects[0].Archived && l.Projects[0].Name == "Potato history" }))
	does(t, h, "/api/projects/"+id, `{"archived":false,"name":"Spuds"}`, 200)
	until(t, heard, "that it is back, with a new name", list(func(l TheirList) bool { return !l.Projects[0].Archived && l.Projects[0].Name == "Spuds" }))
	does(t, h, "/api/projects/"+id, `{}`, 400) // no name and nothing else: refused, as before

	if code, said := ask(h, here, "GET", "/api/prompter/projects", ""); code != 200 || !strings.Contains(said, `"Peru.md"`) || !strings.Contains(said, `"filming":null`) {
		t.Error("what it asks as it starts:", code, said)
	}
}
