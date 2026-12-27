package hub

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const aTimeline = `<xmeml><project><children><sequence id="s"><duration>250</duration><rate><timebase>25</timebase></rate><media/></sequence></children></project></xmeml>`

// editor stands in for PiPrompter's own editing: what it was asked for, and how each recording gets on.
type editor struct {
	sync.Mutex
	folder string
	asked  []string
	state  map[string]string // by recording: the conform stage, as PiPrompter says it
	send   string            // GET /delivery
}

func (e *editor) set(shoot, state string) {
	e.Lock()
	defer e.Unlock()
	e.state[shoot] = state
}

func (e *editor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	e.Lock()
	defer e.Unlock()
	switch {
	case r.URL.Path == "/api/ping":
		io.WriteString(w, `{"id":"piprompter","version":"1.0","busy":[]}`)
	case r.URL.Path == "/delivery":
		io.WriteString(w, e.send)
	case r.URL.Path == "/jobs" && r.Method == "POST":
		data, _ := io.ReadAll(r.Body)
		e.asked = append(e.asked, string(data))
		io.WriteString(w, `{}`)
	case r.URL.Path == "/jobs":
		jobs := []string{}
		for shoot, state := range e.state {
			jobs = append(jobs, fmt.Sprintf(`{"stamp":"stamp-%s","facts":{"shoot":%q},"stages":{"conform":%s}}`, shoot, filepath.Join(e.folder, shoot), state))
		}
		io.WriteString(w, `{"jobs":[`+strings.Join(jobs, ",")+`]}`)
	default:
		w.WriteHeader(404)
	}
}

// partlyEdited is a project with an Intro that has its edit, The bird that was recorded and hasn't, and The end with nothing.
func partlyEdited(t *testing.T, bird string) (*Hub, *did, *editor, string) {
	h, d := newHub(t, suite.Pi)
	was := lookAtEdits
	lookAtEdits = 5 * time.Millisecond
	t.Cleanup(func() { lookAtEdits = was })
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	e := &editor{folder: t.TempDir(), state: map[string]string{"bird": bird}, send: `{"auto":false,"destination":"none"}`}
	s := httptest.NewServer(e)
	t.Cleanup(s.Close)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"id":"piprompter","name":"PiPrompter","kind":"app","launch":[],"serves":{"port":`+port+`,"page":"/"}}`)
	h.forgetApps()
	suite.ChangeShootFolders(h.Dir, e.folder, "")
	id := made(t, h, "/api/projects", `{"name":"Birds"}`)
	for _, p := range [][2]string{{"intro", "Intro"}, {"bird", "The bird"}, {"", "The end"}} {
		part := made(t, h, "/api/projects/"+id+"/parts", `{"name":"`+p[1]+`","kind":"voiceover"}`)
		if p[0] == "" {
			continue
		}
		write(t, filepath.Join(e.folder, p[0], "shoot.json"), fmt.Sprintf(`{"format":"shoot","version":1,"id":%q,"started":{"ts":1}}`, p[0]))
		does(t, h, "/api/recordings/"+p[0]+"/place", `{"project":"`+id+`","part":"`+part+`"}`, 200)
	}
	write(t, filepath.Join(e.folder, "intro", "XML", "x synced.xml"), aTimeline)
	return h, d, e, id
}

func becomes(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happened:", what)
		}
	}
}

func TestPartsAreEditedFirst(t *testing.T) {
	h, _, e, id := partlyEdited(t, `{"state":"waiting","waits":[]}`)
	go func() {
		for asked := 0; asked == 0; time.Sleep(time.Millisecond) {
			e.Lock()
			asked = len(e.asked)
			e.Unlock()
		}
		e.set("bird", `{"state":"running"}`)
		os.MkdirAll(filepath.Join(e.folder, "bird", "XML"), 0o755)
		os.WriteFile(filepath.Join(e.folder, "bird", "XML", "x synced.xml"), []byte(aTimeline), 0o644)
		e.set("bird", `{"state":"done"}`)
	}()
	said := does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	contains(t, "the edit", said, `"making":[]`, `"left":[{"part":"The end","why":"Not recorded yet."}]`)
	if len(e.asked) != 1 || !strings.Contains(e.asked[0], `"stamp":"stamp-bird"`) || !strings.Contains(e.asked[0], `"conform"`) {
		t.Error("only the one with no edit is made:", e.asked)
	}
	edit := readText(t, filepath.Join(e.folder, "Projects", "Birds", "Birds.xml"))
	if strings.Contains(edit, "edited yet") || !strings.Contains(edit, "Still to film: 3. The end") {
		t.Error("only The end is a gap:", edit)
	}
}

func TestAPartThatCantBeEditedSaysWhy(t *testing.T) {
	h, _, _, id := partlyEdited(t, `{"state":"failed","message":"The sound file is damaged."}`)
	said := does(t, h, "/api/projects/"+id+"/edit", `{}`, 200)
	contains(t, "left out", said, `{"part":"The bird","why":"Recorded but not edited yet. The sound file is damaged."}`, `{"part":"The end","why":"Not recorded yet."}`)
}

func TestARecordingThePrompterDoesntHave(t *testing.T) {
	h, _, e, id := partlyEdited(t, `{}`)
	e.Lock()
	e.state = map[string]string{}
	e.Unlock()
	contains(t, "left out", does(t, h, "/api/projects/"+id+"/edit", `{}`, 200), "doesn’t have it")
}

// Another machine's prompter is working on it, in a folder both can see: AnySync must not start on it as well.
func TestARecordingAnotherPrompterIsWorkingOn(t *testing.T) {
	h, d, e, id := partlyEdited(t, `{}`)
	e.Lock()
	e.state = map[string]string{}
	e.Unlock()
	write(t, filepath.Join(e.folder, "bird", "shoot.json"), `{"format":"shoot","version":1,"id":"bird","started":{"ts":1},"devices":[{"id":"a","kind":"camera","name":"Wide"}]}`)
	write(t, filepath.Join(e.folder, "bird", "jobs.json"), fmt.Sprintf(`{"format":"jobs","version":1,"machine":"pi","run_by":{"app":"piprompter","machine":"pi","pid":1},"updated":%d,"steps":[{"step":"ingest","app":"piprompter","state":"running"}]}`, time.Now().UnixMilli()))
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":["`+os.Args[0]+`"]}`)
	h.forgetApps()
	contains(t, "left out", does(t, h, "/api/projects/"+id+"/edit", `{}`, 200), "still working on it")
	if len(d.started) != 0 {
		t.Error("AnySync was started on it as well:", d.started)
	}
}

func TestAnEditThatTakesAWhile(t *testing.T) {
	h, _, e, id := partlyEdited(t, `{"state":"running"}`)
	w, err := h.beginEdit(id, false)
	if err != nil {
		t.Fatal(err)
	}
	if now, _ := h.waitForEdit(t.Context(), w, time.Millisecond); len(now.Making) != 1 || now.Making[0] != "The bird" {
		t.Error("it should say what is being made:", now)
	}
	if again, _ := h.beginEdit(id, false); again != w {
		t.Error("a second press joins the first")
	}
	_, said := ask(h, here, "GET", "/api/projects", "")
	contains(t, "the page", said, `"edits":{"`+id+`":{"parts":["The bird"],"done":false}}`)
	e.Lock()
	if len(e.asked) != 0 {
		t.Error("it was on its way already:", e.asked)
	}
	e.Unlock()
	write(t, filepath.Join(e.folder, "bird", "XML", "x synced.xml"), aTimeline)
	e.set("bird", `{"state":"done"}`)
	becomes(t, "the edit", func() bool { return h.editsNow()[id].Done })
	if h.untoldEdit(id) != nil {
		t.Error("the page asked for that one, not an AI")
	}
	h.worksMu.Lock()
	h.works[id].ai = true
	h.worksMu.Unlock()
	if h.untoldEdit(id) == nil || h.untoldEdit(id) != nil {
		t.Error("an AI is given the result once")
	}
}

func TestAnUploadIsAskedAboutFirst(t *testing.T) {
	h, _, e, id := partlyEdited(t, `{"state":"waiting","waits":[]}`)
	e.send = `{"auto":true,"destination":"drive","emails":["a@example.com"]}`
	a := asker{Hub: h}
	a.who.Can = "ask"
	said, err := a.makeEdit(t.Context(), struct {
		Project string `json:"project"`
		Fresh   bool   `json:"fresh"`
	}{Project: id})
	if err != nil {
		t.Fatal(err)
	}
	if e.asked != nil {
		t.Error("nothing should start before the yes:", said, e.asked)
	}
}

func TestClipsCopiedInGoToAnySync(t *testing.T) {
	h, d, e, _ := partlyEdited(t, `{"state":"done"}`)
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":["`+os.Args[0]+`"]}`)
	h.forgetApps()
	folder := filepath.Join(e.folder, "By hand")
	why := map[string]string{}
	u := unedited{id: "x", part: "The bird"}
	u.shoot.Dir, u.shoot.Clips = folder, 2
	if err := h.askSync(t.Context(), u, why); err != nil || len(d.started) != 1 || !strings.Contains(d.started[0], "--sync "+folder) {
		t.Error(err, why, d.started)
	}
	if err := h.askSync(t.Context(), u, why); err != nil || len(d.started) != 1 {
		t.Error("one it was just asked for is waited for:", err, d.started)
	}
}
