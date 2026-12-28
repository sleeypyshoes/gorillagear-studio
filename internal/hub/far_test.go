package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAGuestWithAnOrdinaryLink(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("guest.js")) }))
	defer page.Close()
	t.Setenv("STUDIO_GUEST_PAGE", page.URL+"/")
	h, _ := newHub(t, suite.Windows)
	defer h.closeDoor()
	h.guests.first = 18503
	suite.ChangeShootFolders(h.Dir, t.TempDir(), "")
	room := h.guests.room
	far := func(method, path, token, send string) (int, string) {
		t.Helper()
		q, _ := json.Marshal(object{"method": method, "path": path, "token": token, "body": send})
		code, text := ask(h, here, "POST", "/api/interview/far", string(q))
		var got struct {
			Status int             `json:"status"`
			Data   json.RawMessage `json:"data"`
		}
		if code != 200 || json.Unmarshal([]byte(text), &got) != nil {
			return code, text
		}
		return got.Status, string(got.Data)
	}
	if code, _ := far("GET", "/welcome", "", ""); code != 409 {
		t.Error("it answered with no interview:", code)
	}
	if code, text := ask(h, here, "POST", "/api/interview/invite", `{"name":"Rides","host":"Sam","guest":"Jo"}`); code != 200 {
		t.Fatal(code, text)
	}
	key := room.Look().Key
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, text := ask(h, here, "GET", "/api/interview", "")
		contains(t, "the link", text, page.URL+"/#"+key, `"for":"Jo"`, `"way":"link"`)
		if strings.Contains(text, `"checked":"ok"`) {
			break
		} else if time.Now().After(end) {
			t.Fatal("the link was never tried:", text)
		}
	}
	_, text := ask(h, here, "POST", "/api/interview/line", `{"up":true}`)
	contains(t, "what the call screen is found by", text, key)
	if code, text := far("GET", "/welcome", "", ""); code != 200 || !strings.Contains(text, `"host":"Sam"`) || !strings.Contains(text, `"away":true`) {
		t.Fatal(code, text)
	}
	if code, _ := far("GET", "/news?page=g", "", ""); code != 403 {
		t.Error("one who hasn't joined hears the news:", code)
	}
	// Whether VDO.Ninja can be found shows on the page after a while
	ask(h, here, "POST", "/api/interview/line", `{"up":false}`)
	h.far.since = time.Now().Add(-time.Minute)
	_, text = ask(h, here, "GET", "/api/interview", "")
	contains(t, "why nobody can come", text, "VDO.Ninja isn’t answering")
	ask(h, here, "POST", "/api/interview/line", `{"up":true}`)
	if _, text = ask(h, here, "GET", "/api/interview", ""); strings.Contains(text, "isn’t answering") {
		t.Error(text)
	}
	_, text = far("POST", "/join", "", `{"name":"Jo","agreed":true}`)
	var got struct{ Token string }
	if json.Unmarshal([]byte(text), &got); got.Token == "" || room.Look().Phase != interview.Knocking {
		t.Fatal(text)
	}
	if code, text := far("POST", "/sit", got.Token, `{"page":"g"}`); code != 200 {
		t.Error(code, text)
	}
	// The guest's side is all there is behind it
	for _, path := range []string{"/pieces/guest-1-abcdef/0", "/../../host/do", "/../../api/state", "/studio/guest.js", "/do"} {
		if code, text := far("POST", path, got.Token, `{"do":"letin"}`); code == 200 || room.Look().Phase != interview.Knocking {
			t.Error(path, code, text)
		}
	}
	if code, _ := ask(h, phone, "POST", "/api/interview/far", `{"method":"GET","path":"/welcome"}`); code != 403 {
		t.Error("another device got in by it")
	}
}
