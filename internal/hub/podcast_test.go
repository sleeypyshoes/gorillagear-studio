package hub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/podcast"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// parts are the prompter and Multicam as far as a podcast goes: what they were asked, and what they say to it.
type parts struct {
	asked     []string
	recording bool
	refuse    string
	mix       string
}

func (p *parts) serve(t *testing.T, h *Hub, id, name string) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := io.ReadAll(r.Body)
		if r.Method == "POST" {
			p.asked = append(p.asked, r.URL.Path+" "+string(b))
		}
		switch {
		case r.URL.Path == "/api/ping":
			io.WriteString(w, `{"suite":1,"id":"`+id+`","busy":[]}`)
		case p.refuse != "" && strings.HasPrefix(r.URL.Path, p.refuse):
			w.WriteHeader(http.StatusConflict)
			io.WriteString(w, `{"error":"The box isn't connected"}`)
		case r.URL.Path == "/api/room/record":
			p.recording = true
			io.WriteString(w, `{}`)
		case r.URL.Path == "/api/room/stop":
			p.recording = false
			now := float64(time.Now().UnixMilli()) / 1000
			json.NewEncoder(w).Encode(object{"files": []object{{"name": "Sam", "file": "Sam mic/Sam mic 1.wav", "seconds": 20, "started": now - 20, "problem": ""}}})
		case r.URL.Path == "/api/room":
			rec := "null"
			if p.recording {
				rec = `{"take":1}`
			}
			io.WriteString(w, `{"on":true,"people":[{"name":"Sam","channel":1,"level":-20,"talking":true}],"recording":`+rec+`,"mix":`+p.mix+`}`)
		case r.URL.Path == "/api/record_all":
			io.WriteString(w, `{"errors":{"a":null}}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(s.Close)
	port := s.URL[strings.LastIndex(s.URL, ":")+1:]
	program := filepath.Join(h.Dir, id)
	write(t, program, "")
	write(t, filepath.Join(h.Dir, "apps", id+".json"), `{"id":"`+id+`","name":"`+name+`","kind":"app","launch":[`+strconv.Quote(program)+`],"serves":{"port":`+port+`,"page":"/"}}`)
}

func (p *parts) was(what string) int {
	n := 0
	for _, a := range p.asked {
		if strings.HasPrefix(a, what) {
			n++
		}
	}
	return n
}

const inTheRoom = `{"name":"Winter: rides","device":"Box","people":[{"name":"Sam","channel":1,"camera":"a"}],"questions":["Why?"],"chapters":true,"sound":true,"music":true}`

func podcastHub(t *testing.T) (*Hub, *parts, string) {
	h, _ := newHub(t, suite.Windows)
	p, folder := &parts{mix: "{}"}, t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	p.serve(t, h, "piprompter", "PiPrompter")
	p.serve(t, h, "multicam", "Multicam")
	return h, p, folder
}

func must(t *testing.T, h *Hub, path, body string) {
	t.Helper()
	if code, text := ask(h, here, "POST", "/api/podcast"+path, body); code != 200 {
		t.Fatal(path, body, code, text)
	}
}

func TestAPodcastInTheRoom(t *testing.T) {
	h, p, root := podcastHub(t)
	must(t, h, "/do", `{"do":"new"}`)
	must(t, h, "/setup", inTheRoom)
	if p.was("/api/room/open") != 1 {
		t.Error("the microphones weren't put on:", p.asked)
	}
	must(t, h, "/do", `{"do":"record"}`)
	folder := h.podcast.look().Folder
	if filepath.Dir(folder) != root || !strings.HasSuffix(folder, " Winter rides") || p.was(`/api/record_all {"on":true`) != 1 {
		t.Error(folder, p.asked)
	}
	if code, text := ask(h, here, "POST", "/api/update", `{"version":"9.9.9"}`); code == 200 {
		t.Error("an update could go in while it records:", text)
	}
	for _, no := range []string{`{"do":"new"}`, `{"do":"leave"}`} {
		if code, _ := ask(h, here, "POST", "/api/podcast/do", no); code != 409 {
			t.Error("a recording was left behind by", no)
		}
	}
	must(t, h, "/do", `{"do":"question","at":0}`)
	if _, text := ask(h, here, "GET", "/api/podcast/now", ""); !strings.Contains(text, `"talking":true`) || p.was("/api/room/record") != 1 {
		t.Error(text, p.asked)
	}
	p.mix = `{"folder":` + strconv.Quote(filepath.ToSlash(folder)) + `,"state":"making"}`
	write(t, filepath.Join(folder, "Sam mic", "Sam mic 1 part 2.wav"), "x")
	must(t, h, "/do", `{"do":"stop"}`)
	s := h.podcast.look()
	if s.Phase != podcast.Over || len(s.Takes[0].Files) != 2 || s.Takes[0].Files[1].Problem == "" || len(s.Marks) != 2 || p.was(`/api/record_all {"on":false`) != 1 || p.was("/api/room/mix") != 1 {
		t.Errorf("%+v %v", s, p.asked)
	}
	if _, text := ask(h, here, "GET", "/api/podcast", ""); !strings.Contains(text, `"mixing":true`) || strings.Contains(text, filepath.Base(root)+"/") {
		t.Error(text)
	}
	if code, _ := ask(h, here, "GET", "/api/podcast/sound", ""); code != 404 {
		t.Error(code)
	}
	p.mix = `{"folder":` + strconv.Quote(folder) + `,"state":"done","file":"Winter rides.m4a","seconds":20}`
	write(t, filepath.Join(folder, "Winter rides.m4a"), "sound")
	if _, text := ask(h, here, "GET", "/api/podcast", ""); !strings.Contains(text, `"mixing":false`) || !strings.Contains(text, `"stale":false`) || !strings.Contains(text, `"made":"Winter rides.m4a"`) {
		t.Error(text)
	}
	if code, text := ask(h, here, "GET", "/api/podcast/sound", ""); code != 200 || text != "sound" {
		t.Error(code, text)
	}
	must(t, h, "/do", `{"do":"rename","at":1,"name":"The start"}`)
	if _, text := ask(h, here, "GET", "/api/podcast", ""); !strings.Contains(text, `"stale":true`) {
		t.Error("a chapter was renamed, and the file still has the old name")
	}

	again := newPodcasts(h.interviewDir()).look()
	if again.Marks[1].Name != "The start" || again.Folder != folder {
		t.Errorf("forgotten at a restart: %+v", again)
	}
	must(t, h, "/do", `{"do":"new"}`)
	if s := h.podcast.look(); s.Setup.People[0].Name != "Sam" || s.Setup.Name != "" || len(s.Takes) != 0 || s.Folder != "" {
		t.Errorf("%+v", s)
	}
}

func TestNoFolderIsMadeWithoutMicrophones(t *testing.T) {
	h, p, root := podcastHub(t)
	must(t, h, "/do", `{"do":"new"}`)
	p.refuse = "/api/room/open"
	must(t, h, "/setup", inTheRoom) // what was chosen is kept all the same
	if _, text := ask(h, here, "GET", "/api/podcast/now", ""); !strings.Contains(text, "The box isn't connected.") {
		t.Error(text)
	}
	if code, text := ask(h, here, "POST", "/api/podcast/do", `{"do":"record"}`); code != 409 || !strings.Contains(text, "The box isn't connected.") || strings.Contains(text, "said") {
		t.Error(code, text)
	}
	if left, _ := os.ReadDir(root); len(left) != 0 || h.podcast.recording() {
		t.Error("something was begun:", left)
	}
}

func TestTheSoundGoesOnAfterThePrompterStops(t *testing.T) {
	h, p, _ := podcastHub(t)
	must(t, h, "/do", `{"do":"new"}`)
	must(t, h, "/setup", inTheRoom)
	must(t, h, "/do", `{"do":"record"}`)
	p.recording = false // it was started again, and knows nothing of it
	h.podcast.change(func(s *podcast.Show) error { s.Takes[0].Start -= 60000; return nil })
	h.podcast.tried = time.Time{}
	h.podcastNow(t.Context())
	if p.was("/api/room/record") != 2 || !p.recording {
		t.Error(p.asked)
	}
}

func TestMusic(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	send := func(name string) int {
		code, _ := ask(h, here, "POST", "/api/podcast/music?name="+name, "sound", "Content-Type", "application/octet-stream")
		return code
	}
	if send("..%2F..%2Fours.mp3") != 200 || filepath.Dir(h.podcastMusic()) != filepath.Join(h.interviewDir(), musicFolder) {
		t.Error(h.podcastMusic())
	}
	if send("New.wav") != 200 || filepath.Base(h.podcastMusic()) != "New.wav" {
		t.Error("the old one stayed:", h.podcastMusic())
	}
	if send("page.html") != 409 || filepath.Base(h.podcastMusic()) != "New.wav" {
		t.Error("something that isn't music was taken")
	}
	if list, _ := os.ReadDir(filepath.Join(h.interviewDir(), musicFolder)); len(list) != 1 {
		t.Error(list)
	}
	if code, _ := ask(h, here, "POST", "/api/podcast/music?name=a.wav", "x", "Content-Type", "application/octet-stream", "Origin", "http://evil.example"); code != 403 {
		t.Error("another website could send music")
	}
}

func TestAutoWaitsForMulticam(t *testing.T) {
	h, p, _ := podcastHub(t)
	look := func() int { ask(h, here, "GET", "/api/podcast/now", ""); return p.was(`/api/switcher {"auto":true`) }
	p.refuse = "/api/switcher" // Multicam isn't ready yet
	must(t, h, "/do", `{"do":"new"}`)
	p.refuse = ""
	before := p.was("/api/switcher")
	if look() != before+1 || look() != before+1 {
		t.Error("Auto wasn't turned on once, when Multicam was there:", p.asked)
	}
	p.refuse = "/api/switcher"
	must(t, h, "/do", `{"do":"new"}`)
	p.refuse = ""
	must(t, h, "/do", `{"do":"auto","auto":false}`)
	if before = p.was("/api/switcher"); look() > before || p.was("/api/switcher") != before {
		t.Error("someone chose for themselves, and Auto came on all the same:", p.asked)
	}
}
