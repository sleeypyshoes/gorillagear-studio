package hub

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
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
	want("Intro[] loose[{a b/c}]") // its recording went with it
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

func TestReadyToEdit(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	id := made(t, h, "/api/projects", `{"name":"Bike: review?"}`)
	edit := "/api/projects/" + id + "/edit"
	intro := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	ride := made(t, h, "/api/projects/"+id+"/parts", `{"name":"First ride"}`)
	film := func(shoot, part string, timeline bool) {
		write(t, filepath.Join(folder, shoot, "shoot.json"), fmt.Sprintf(`{"format":"shoot","version":1,"id":%q,"started":{"ts":1}}`, shoot))
		if timeline {
			write(t, filepath.Join(folder, shoot, "XML", "x synced.xml"), `<xmeml><project><children><sequence id="s"><duration>250</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`)
		}
		does(t, h, "/api/recordings/"+shoot+"/place", `{"project":"`+id+`","part":"`+part+`"}`, 200)
	}
	does(t, h, edit, `{}`, 409)
	film("one", intro, false)
	does(t, h, edit, `{}`, 409) // filmed, but with no timeline
	film("one", intro, true)
	if said := does(t, h, edit, `{}`, 200); !strings.Contains(said, `"gaps":["First ride"]`) {
		t.Error(said)
	}
	out := filepath.Join(folder, "Projects", "Bike review")
	first := readText(t, filepath.Join(out, "Bike review.xml"))
	if !strings.Contains(first, "Still to film: 2. First ride") {
		t.Error("no marked gap")
	}
	does(t, h, edit, `{}`, 409) // nothing new

	film("two", ride, true)
	if _, said := ask(h, here, "GET", "/api/projects", ""); strings.Count(said, `"new":true`) != 1 {
		t.Error("only the ride is new:", said)
	}
	does(t, h, edit, `{}`, 200)
	if later := readText(t, filepath.Join(out, "Bike review - First ride.xml")); strings.Contains(later, "video-sequence") || !strings.Contains(later, "02 First ride") {
		t.Error("a later part should come by itself:", later)
	}
	does(t, h, edit, `{"fresh":true}`, 200)
	readText(t, filepath.Join(out, "Bike review 2.xml"))
	if readText(t, filepath.Join(out, "Bike review.xml")) != first {
		t.Error("the first edit was written over")
	}
	does(t, h, edit+"/show", `{}`, 200)
	if len(d.files) != 1 || d.files[0] != out {
		t.Error(d.files)
	}
	if _, said := ask(h, phone, "GET", "/api/projects", ""); strings.Contains(said, folder) || !strings.Contains(said, "Bike review 2.xml") {
		t.Error("another device should see the name and not the folder:", said)
	}
	if code, _ := ask(h, phone, "POST", edit+"/show", `{}`); code != 409 {
		t.Error(code)
	}
}

func TestTheEditGoesInTheProjectsOwnFolder(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	id := made(t, h, "/api/projects", `{"name":"Potato history"}`)
	intro := made(t, h, "/api/projects/"+id+"/parts", `{"name":"Intro"}`)
	own := filepath.Join(folder, "Spuds")
	write(t, filepath.Join(own, "project.json"), `{"format":"project","version":1,"id":"`+id+`","name":"Potato history"}`)
	film := func(dir, shoot string) {
		write(t, filepath.Join(dir, "shoot.json"), fmt.Sprintf(`{"format":"shoot","version":1,"id":%q,"started":{"ts":1}}`, shoot))
		write(t, filepath.Join(dir, "XML", "x synced.xml"), `<xmeml><project><children><sequence id="s"><duration>250</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`)
		does(t, h, "/api/recordings/"+shoot+"/place", `{"project":"`+id+`","part":"`+intro+`"}`, 200)
	}
	film(filepath.Join(folder, "Old one"), "old") // made before the project had a folder: it stays where it is
	film(filepath.Join(own, "1 Intro", "New one"), "new")
	does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	edit := readText(t, filepath.Join(own, "Edit", "Potato history.xml"))
	if !strings.Contains(edit, "<name>Recording 2</name>") {
		t.Error("both recordings belong in it, wherever they are kept")
	}
	if _, err := os.Stat(filepath.Join(folder, "Projects")); err == nil {
		t.Error("no second folder for the project beside the shoots")
	}
}

func TestAProjectCarriedHereOnADrive(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	drive := t.TempDir()
	suite.ChangeShootFolders(h.Dir, drive, "")
	potato := filepath.Join(drive, "Potato history")
	write(t, filepath.Join(potato, "project.json"), `{"format":"project","version":1,"id":"potato1","name":"Potato history"}`)
	write(t, filepath.Join(potato, "2 The famine", "part.json"), `{"format":"part","version":1,"project":"potato1","id":"pf2","name":"The famine"}`)
	write(t, filepath.Join(potato, "1 Intro", "part.json"), `{"format":"part","version":1,"project":"potato1","id":"pf1","name":"Intro"}`)
	write(t, filepath.Join(potato, "2 The famine", "A recording", "shoot.json"),
		`{"format":"shoot","version":1,"id":"rec1","name":"The famine","started":{"ts":1},"for":{"project":"potato1","part":"pf2","project_name":"Potato history","part_name":"The famine"}}`)

	_, before := ask(h, here, "GET", "/api/projects", "")
	if !strings.Contains(before, `"found":[{"id":"potato1","name":"Potato history"`) || !strings.Contains(before, `"projects":[]`) {
		t.Fatalf("it is offered, and nothing is added unasked: %s", before)
	}
	does(t, h, "/api/projects/found", `{"id":"nope"}`, 404)
	if got := made(t, h, "/api/projects/found", `{"id":"potato1"}`); got != "potato1" {
		t.Errorf("it keeps its own id: %q", got)
	}
	_, after := ask(h, here, "GET", "/api/projects", "")
	if !strings.Contains(after, `"found":[]`) || !strings.Contains(after, `"loose":[]`) {
		t.Errorf("it is in the list now and its recording has its part: %s", after)
	}
	intro, famine, rec := strings.Index(after, `"name":"Intro"`), strings.Index(after, `"name":"The famine","kind"`), strings.Index(after, `"id":"rec1"`)
	if intro < 0 || famine < intro || rec < famine {
		t.Errorf("its parts in the order of their folders, the recording under the second: %s", after)
	}
	does(t, h, "/api/projects/found", `{"id":"potato1"}`, 404)
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestATimelineForClipsCopiedByHand(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	without, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(without.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	suite.ChangeShootFolders(without.Dir, folder, "")
	dir, old := filepath.Join(folder, "Helmet"), time.Now().Add(-time.Hour)
	write(t, filepath.Join(dir, "A.MP4"), "x")
	os.Chtimes(dir, old, old)
	key := h.recordings()[0].Key
	ask := "/api/recordings/" + key + "/timeline"
	exe, _ := os.Executable()
	launch, _ := json.Marshal([]string{exe})
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":`+string(launch)+`}`)
	does(t, without, ask, `{}`, 409) // no AnySync there
	does(t, h, ask, `{}`, 200)
	if len(d.started) != 1 || d.started[0] != "--sync "+dir {
		t.Error(d.started)
	}
	if s := h.recordings()[0]; s.Status != shoots.Working {
		t.Error("it is being worked on, not", s.Status)
	}
	does(t, h, ask, `{}`, 409)
	does(t, h, "/api/recordings/nothing/timeline", `{}`, 404)
	if len(d.started) != 1 {
		t.Error("asked twice")
	}
}

func TestOneListOnTwoMachines(t *testing.T) {
	pi, _ := newHub(t, suite.Pi)
	pc, _ := newHub(t, suite.Windows)
	for _, h := range []*Hub{pi, pc} {
		if err := h.Listen(0); err != nil {
			t.Fatal(err)
		}
		defer h.Close()
	}
	shows := func(h *Hub, want ...string) {
		t.Helper()
		text := ""
		for range 100 {
			pc.meetMu.Lock()
			pc.meetNext = time.Time{} // without the wait
			pc.meetMu.Unlock()
			ask(pc, here, "GET", "/api/projects", "") // the linked one is who asks
			_, text = ask(h, here, "GET", "/api/projects", "")
			if !slices.ContainsFunc(want, func(w string) bool { return !strings.Contains(text, w) }) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		_, asked := ask(pc, here, "GET", "/api/projects", "")
		t.Fatalf("no %q in %s\nthe PC says %s", want, text, asked)
	}
	bike := made(t, pc, "/api/projects", `{"name":"Bike review"}`)
	made(t, pi, "/api/projects", `{"name":"Bag review"}`)
	shows(pc, `"shared":null`)
	if code, text := ask(pc, here, "POST", "/api/settings", `{"link":"127.0.0.1:`+strconv.Itoa(pi.Port())+`"}`); code != 200 {
		t.Fatal(text)
	}
	shows(pc, "Bike review", "Bag review", `"at":1`)
	shows(pi, "Bike review", "Bag review") // it was told, though only the PC is linked

	// With the Pi off, the PC carries on, and says so.
	port := pi.Port()
	pi.Close()
	does(t, pc, "/api/projects/"+bike, `{"name":"The bike"}`, 200)
	shows(pc, "The bike", "isn't answering")
	pi = New(pi.Dir, suite.Pi, pi.Machine) // on again
	if err := pi.Listen(port); err != nil {
		t.Fatal(err)
	}
	defer pi.Close()
	shows(pc, "The bike", `"shared":{"at":1`)
	shows(pi, "The bike")
	does(t, pi, "/api/projects/shared", `{"version":9}`, 400)
}
