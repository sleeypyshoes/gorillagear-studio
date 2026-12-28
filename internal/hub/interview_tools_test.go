package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIRunsAnInterview(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	defer h.closeDoor()
	h.guests.first = 18483
	suite.ChangeShootFolders(h.Dir, t.TempDir(), "")
	key, room := connectAI(t, h, connect.All), h.guests.room
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("guest.js")) }))
	defer page.Close()
	t.Setenv("STUDIO_GUEST_PAGE", page.URL+"/")
	if said, ok := use(t, h, key, "invite_guest", `{"name":"Rides","host":"Sam","guest":"Jo"}`); !ok || !strings.Contains(said, page.URL+"/#"+room.Look().Key) || !strings.Contains(said, "Hello Jo, here") {
		t.Fatal("a link that opens anywhere, with nothing set up:", said)
	}
	if said, ok := use(t, h, key, "invite_guest", `{"name":"Rides","host":"Sam","questions":["Why?","How?"],"wifi_only":true}`); !ok || !strings.Contains(said, "isn't private") {
		t.Fatal(said)
	}
	if said, ok := use(t, h, key, "open_call_screen", `{}`); !ok || len(d.pages) != 1 {
		t.Error(said, d.pages)
	}
	room.Join(room.Look().Key, "Alex", true, true)
	room.Sit(interview.HostSide, "h")
	room.Sit(interview.GuestSide, "g")
	room.Fare(interview.GuestSide, interview.Health{Picture: true, Sound: true, FPS: 15, Peak: -9})
	said, _ := use(t, h, key, "interview_status", `{}`)
	contains(t, "who is waiting", said, `"guest":"Alex"`, "waiting outside", `"frames_a_second":15`, `"call_screen_open":true`)
	for _, wrong := range []string{`{}`, `{"guest":""}`, `{"guest":"Robin"}`} {
		if said, ok := use(t, h, key, "let_guest_in", wrong); ok || room.Look().Phase != interview.Knocking {
			t.Error("somebody was let in without being named:", wrong, said)
		}
	}
	// An AI that has to ask the person can't let anyone in by itself, and a looking one can't at all
	if said, _ := use(t, h, connectAI(t, h, connect.Do), "let_guest_in", `{"guest":"Alex"}`); !strings.Contains(said, "Nothing has happened yet") || room.Look().Phase != interview.Knocking {
		t.Error(said)
	}
	if _, ok := use(t, h, connectAI(t, h, connect.Look), "let_guest_in", `{"guest":"Alex"}`); ok || room.Look().Phase != interview.Knocking {
		t.Error("one that may only look let somebody in")
	}
	steps := []struct{ tool, args, phase string }{
		{"let_guest_in", `{"guest":"alex"}`, interview.Talking}, {"interview_prompt", `{"question":2,"message":"Smile"}`, interview.Talking},
		{"record_interview", `{"recording":true}`, interview.Recording}, {"remove_guest", `{}`, interview.Knocking},
		{"let_guest_in", `{"guest":"Alex"}`, interview.Talking}, {"end_interview", `{}`, interview.Over},
	}
	for _, s := range steps {
		if said, ok := use(t, h, key, s.tool, s.args); !ok || room.Look().Phase != s.phase {
			t.Fatal(s.tool, room.Look().Phase, said)
		}
	}
	if v := room.Look(); v.At != 1 {
		t.Error("the question didn't move:", v.At)
	}
	h.interviewDo(interview.Do{Do: "finish"})
	for _, tool := range []string{"studio_status", "interview_status", "list_projects"} {
		said, _ := use(t, h, key, tool, `{}`)
		contains(t, tool, said, "Rides", `"guest":"Alex"`, `"state":"not arrived"`)
	}
}

func TestALinkIsTriedBeforeItIsSent(t *testing.T) {
	page := func(status int, body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status); w.Write([]byte(body)) })
	}
	good := httptest.NewServer(page(200, `<script src="guest.js">`))
	defer good.Close()
	other := httptest.NewServer(page(200, `Not here`))
	defer other.Close()
	homemade := httptest.NewTLSServer(page(200, `guest.js`))
	defer homemade.Close()
	for link, want := range map[string]string{good.URL: "ok", other.URL: "not the guest’s page", homemade.URL: "certificate", "http://127.0.0.1:1": "couldn’t open"} {
		if said := opensFromAway(context.Background(), link); !strings.Contains(said, want) {
			t.Errorf("%s: %s", link, said)
		}
	}
}

func TestAFileFromTheGuestIsAdded(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	defer h.closeDoor()
	h.guests.first = 18493
	suite.ChangeShootFolders(h.Dir, t.TempDir(), "")
	room := h.guests.room
	room.Invite("Rides", "Sam", "", nil, 0, false, interview.ByWiFi)
	room.Join(room.Look().Key, "Alex", true, true)
	room.Sit(interview.HostSide, "h")
	room.Sit(interview.GuestSide, "g")
	for _, do := range []string{"letin", "record", "end"} {
		if err := h.interviewDo(interview.Do{Do: do}); err != nil {
			t.Fatal(do, err)
		}
	}
	if code, text := ask(h, here, "POST", addedPath+"?take=1&name=clip.mov", "film", "Content-Type", "application/octet-stream"); code != 200 {
		t.Fatal(code, text)
	}
	if data, err := os.ReadFile(filepath.Join(room.Look().Folder, "Guest", "Guest 1.mov")); err != nil || string(data) != "film" {
		t.Error(string(data), err)
	}
	if code, _ := ask(h, here, "POST", addedPath+"?take=1&name=clip.exe", "x", "Content-Type", "application/octet-stream"); code != 409 {
		t.Error("anything could be added:", code)
	}
}
