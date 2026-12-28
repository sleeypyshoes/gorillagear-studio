package hub

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestInterviewDoor(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	defer h.closeDoor()
	h.guests.first = 18443
	shoots := t.TempDir()
	if err := suite.ChangeShootFolders(h.Dir, shoots, ""); err != nil {
		t.Fatal(err)
	}
	if h.settleInterview(); h.guests.server != nil {
		t.Error("the door is open with no interview")
	}
	if code, text := ask(h, here, "POST", "/api/interview/invite", `{"name":"Rides","host":"Sam","questions":["Why?"],"way":"wifi"}`); code != 200 {
		t.Fatal(code, text)
	}
	if h.homeAddress() != "" {
		if _, text := ask(h, here, "GET", "/api/interview", ""); h.guests.server == nil || !strings.Contains(text, `"link":"https://`) || !strings.Contains(text, `"qr":"M`) {
			t.Error("no link:", text)
		}
	}
	if code, _ := ask(h, phone, "GET", "/api/interview", ""); code != 403 {
		t.Error("the guest's door opened the rest of Studio as well")
	}
	if code, text := ask(h, here, "POST", "/api/interview/screen", `{"fullscreen":true}`); code != 200 || len(d.pages) != 1 || !strings.Contains(d.pages[0], "/interview.html true") {
		t.Error(code, text, d.pages)
	}
	ask(h, here, "POST", "/api/interview/sit", `{"page":"h"}`)
	if code, _ := ask(h, here, "POST", "/api/interview/screen", `{"fullscreen":true}`); code != 409 || len(d.pages) != 1 {
		t.Error("the call screen was opened afresh, which would cut off its recording")
	}
	if code, _ := ask(h, here, "POST", "/api/interview/do", `{"do":"close"}`); code != 200 || h.guests.server != nil {
		t.Error("the door stayed open")
	}
}

func TestPiecesAreTheOnlyThingNotInJSON(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	for path, want := range map[string]int{"/api/interview/pieces/host-1-abcdef/0": http.StatusConflict, "/api/interview/do": http.StatusForbidden, "/api/settings": http.StatusForbidden} {
		if code, _ := ask(h, here, "POST", path, "x", "Content-Type", "application/octet-stream"); code != want {
			t.Errorf("%s: %d", path, code)
		}
	}
	if code, _ := ask(h, here, "POST", "/api/interview/pieces/host-1-abcdef/0", "x", "Content-Type", "application/octet-stream", "Origin", "http://evil.example"); code != 403 {
		t.Error("another website could send a recording")
	}
}

func TestInterviewIsLinedUpOnce(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	defer h.closeDoor()
	h.guests.first = 18453
	shoots := t.TempDir()
	suite.ChangeShootFolders(h.Dir, shoots, "")
	program := filepath.Join(h.Dir, "AnySync")
	write(t, program, "")
	launch, _ := json.Marshal([]string{program})
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":`+string(launch)+`}`)
	room := h.guests.room
	if err := room.Invite("Rides", "Sam", "", nil, 0, false, interview.ByWiFi); err != nil {
		t.Fatal(err)
	}
	room.Join(room.Look().Key, "Alex", true, true)
	room.Sit(interview.HostSide, "h")
	room.Sit(interview.GuestSide, "g")
	for _, do := range []string{"letin", "record"} {
		if err := h.interviewDo(interview.Do{Do: do}); err != nil {
			t.Fatal(do, err)
		}
	}
	if _, err := os.Stat(room.Look().Folder); err != nil {
		t.Error(err)
	}
	u := `{"version":"9.9.9"}`
	if code, text := ask(h, here, "POST", "/api/update", u); code == 200 {
		t.Error("an update could go in while it records:", text)
	}
	h.interviewDo(interview.Do{Do: "end"})
	if h.settleInterview(); len(d.started) != 0 {
		t.Error("lined up without the guest's recording")
	}
	h.interviewDo(interview.Do{Do: "finish"})
	h.settleInterview()
	h.settleInterview()
	if len(d.started) != 1 || d.started[0] != "--sync "+room.Look().Folder || !room.Look().Synced {
		t.Error(d.started)
	}
}

func TestTheCallOnTheDeviceInHand(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	defer h.closeDoor()
	h.guests.first = 18463
	h.hasScreen = func() bool { return false }
	suite.ChangeShootFolders(h.Dir, t.TempDir(), "")
	if err := h.guests.room.Invite("Rides", "Sam", "", nil, 0, false, interview.ByWiFi); err != nil {
		t.Fatal(err)
	}
	key := h.guests.room.Look().HostKey
	if _, text := ask(h, phone, "GET", "/api/interview", ""); h.homeAddress() != "" && !strings.Contains(text, `/studio/interview.html#`+key+`"`) || !strings.Contains(text, `"can_open_screen":false`) {
		t.Error(text)
	}
	if _, text := ask(h, here, "GET", "/api/interview", ""); !strings.Contains(text, `"on_this_device":"/interview.html"`) || strings.Contains(text, key) {
		t.Error(text)
	}
}

func TestTheCallOnThePromptersScreen(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	defer h.closeDoor()
	h.guests.first = 18473
	h.hasScreen = func() bool { return false }
	h.hasKiosk = func() bool { return true }
	opened := ""
	h.openPage = func(address, first string, full *bool) error { opened = address; return nil }
	suite.ChangeShootFolders(h.Dir, t.TempDir(), "")
	if err := h.guests.room.Invite("Rides", "Sam", "", nil, 0, false, interview.ByWiFi); err != nil {
		t.Fatal(err)
	}
	if _, text := ask(h, phone, "GET", "/api/interview", ""); !strings.Contains(text, `"on_prompter":true`) || !strings.Contains(text, `"can_open_screen":true`) {
		t.Error(text)
	}
	answers := map[string]string{"/api/ping": `{"id":"piprompter","busy":["prompting"]}`, "/api/lend-microphone": `{"free":true}`}
	pretendApp(t, h, "piprompter", answers)
	if _, err := h.callScreen(true, false); err == nil || opened != "" {
		t.Error("over a read", err, opened)
	}
	answers["/api/ping"] = `{"id":"piprompter","busy":["uploading"]}`
	if _, err := h.callScreen(true, false); err != nil || !strings.HasSuffix(opened, "/interview.html?in=prompter") {
		t.Error(err, opened)
	}
	if code, text := ask(h, here, "POST", "/api/interview/microphone", "{}"); code != 200 || !strings.Contains(text, `"free":true`) {
		t.Error(code, text)
	}
	if code, _ := ask(h, phone, "POST", "/api/interview/microphone", "{}"); code != 403 {
		t.Error("another device took the microphone", code)
	}
}
