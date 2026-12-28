package interview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type clock struct{ at time.Time }

func room(t *testing.T) (*Room, *clock, string) {
	t.Helper()
	c, shoots := &clock{time.Date(2026, 12, 27, 14, 5, 0, 0, time.Local)}, t.TempDir()
	r := &Room{Dir: t.TempDir(), Roots: func() []string { return []string{shoots} }, Free: func(string) (uint64, bool) { return 1 << 40, true }, Now: func() time.Time { return c.at }}
	r.Open()
	return r, c, shoots
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sum(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }

// talking has a guest in the call, both pages there.
func talking(t *testing.T, r *Room) (key, token string) {
	t.Helper()
	must(t, r.Invite("Winter: rides", "Sam", "", []string{" How  did it start? ", "", "What next?"}, 8443, false, ByWiFi))
	key = r.Look().Key
	token, err := r.Join(key, "Alex", true, true)
	must(t, err)
	must(t, r.Sit(HostSide, "h"))
	must(t, r.Sit(GuestSide, "g"))
	must(t, r.Do(Do{Do: "letin"}))
	return key, token
}

func TestOnlyWhoWasInvited(t *testing.T) {
	r, _, _ := room(t)
	must(t, r.Invite("Rides", "Sam", "", nil, 1, false, ByWiFi))
	key := r.Look().Key
	if _, err := r.Join("nope", "Alex", true, false); err != ErrNone {
		t.Error("a wrong link let someone in")
	}
	if _, err := r.Join(key, "Alex", false, false); err == nil {
		t.Error("in without agreeing")
	}
	token, err := r.Join(key, "Alex", true, false)
	must(t, err)
	if _, err := r.Join(key, "Someone else", true, false); err != ErrNotYours {
		t.Error("the link let a second person in")
	}
	if w, _ := r.Welcome(key, ""); !w.Taken || w.Guest != "" {
		t.Errorf("a stranger is told %+v", w)
	}
	must(t, r.Do(Do{Do: "refuse"}))
	if r.Mine(key, token) || r.Look().Guest != "" {
		t.Error("still in after being refused")
	}
	if _, err := r.Join(key, "Alex", true, false); err != nil {
		t.Error("can't knock again")
	}
}

func TestTheGuestIsNeverToldTheQuestions(t *testing.T) {
	r, _, _ := room(t)
	talking(t, r)
	must(t, r.Do(Do{Do: "message", Text: "Ask about the crash"}))
	for side, want := range map[Side]bool{HostSide: true, GuestSide: false} {
		page := map[Side]string{HostSide: "h", GuestSide: "g"}[side]
		n, err := r.Wait(context.Background(), side, page, -1, 0)
		must(t, err)
		if data, _ := json.Marshal(n); strings.Contains(string(data), "How did it start?") != want || strings.Contains(string(data), "the crash") != want {
			t.Errorf("%s", data)
		}
	}
}

func TestAMessageStaysUntilItIsDealtWith(t *testing.T) {
	r, _, _ := room(t)
	must(t, r.Invite("Rides", "Sam", "", nil, 1, false, ByWiFi))
	if err := r.Do(Do{Do: "message", Text: "Hello"}); err == nil {
		t.Error("a message with nobody to talk to")
	}
	talking(t, r)
	say := func(text, want string) {
		t.Helper()
		must(t, r.Do(Do{Do: "message", Text: text}))
		if got := r.Look().Message; got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	say(" Five  minutes\nleft ", "Five minutes left")
	say(strings.Repeat("é", 200), strings.Repeat("é", maxMessage))
	say("", "")
	say("Slow down", "Slow down")
	must(t, r.Do(Do{Do: "question", At: 1}))
	if v := r.Look(); v.Message != "" || v.At != 1 {
		t.Errorf("after the next question: %+v", v)
	}
	say("Wrap up", "Wrap up")
	must(t, r.Do(Do{Do: "question", At: 2})) // past the last one
	if v := r.Look(); v.Message != "" || v.At != 1 {
		t.Errorf("after the last question: %+v", v)
	}
	say("Wrap up", "Wrap up")
	must(t, r.Do(Do{Do: "end"}))
	if r.Look().Message != "" {
		t.Error("still there after the end")
	}
}

func TestRecordingsComeInPieces(t *testing.T) {
	r, c, shoots := room(t)
	talking(t, r)
	const id, kind = "guest-1-abcdef", "video/mp4;codecs=avc1"
	if _, err := r.Add(GuestSide, id, 0, 1, kind, sum("one"), []byte("one")); err == nil {
		t.Error("a recording was taken before Record")
	}
	must(t, r.Do(Do{Do: "record"}))
	if _, err := r.Add(GuestSide, "host-1-abcdef", 0, 1, kind, sum("x"), []byte("x")); err != ErrNotYours {
		t.Error("a guest can write the host's recording")
	}
	if _, err := r.Add(GuestSide, "guest-1-../../x", 0, 1, kind, sum("x"), []byte("x")); err != ErrNotYours {
		t.Error("a recording's name can lead out of its folder")
	}
	add := func(r *Room, n int, text string, have int) {
		t.Helper()
		p, err := r.Add(GuestSide, id, n, 3, kind, sum(text), []byte(text))
		if must(t, err); p.Have != have {
			t.Errorf("piece %d: %+v", n, p)
		}
	}
	add(r, 0, "one ", 1)
	add(r, 0, "one ", 1)  // twice
	add(r, 2, "three", 1) // too early
	if _, err := r.Add(GuestSide, id, 1, 3, kind, sum("two "), []byte("tw0 ")); err == nil {
		t.Error("a damaged piece was taken")
	}

	// Studio stops while a piece is being written: what it wrote doesn't count, and is written over
	f, err := os.OpenFile(filepath.Join(r.Look().Folder, coming, id+".mp4"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	f.WriteString("half a pie and a good deal more")
	f.Close()
	again := &Room{Dir: r.Dir, Roots: r.Roots, Free: r.Free, Now: r.Now}
	again.Open()
	add(again, 1, "two ", 2)
	if p, err := again.End(GuestSide, id, 3, false); err != nil || p.Done {
		t.Error("it ended with a piece missing", p, err)
	}
	add(again, 2, "three", 3)
	c.at = c.at.Add(time.Hour)
	again.Sit(HostSide, "h")
	must(t, again.Do(Do{Do: "end"}))
	if again.Look().Waiting != 1 {
		t.Error("it isn't waited for")
	}
	c.at = c.at.Add(time.Hour)
	p, err := again.End(GuestSide, id, 3, false)
	if must(t, err); !p.Done || again.Look().Waiting != 0 {
		t.Errorf("%+v", p)
	}
	made := filepath.Join(shoots, "2026-12-27 1405 Winter rides", "Guest", "Guest 1.mp4")
	if data, err := os.ReadFile(made); err != nil || string(data) != "one two three" {
		t.Errorf("%q %v", data, err)
	}
	if info, _ := os.Stat(made); info.ModTime().Hour() != 15 {
		t.Error("its time isn't when the take ended:", info.ModTime())
	}
	if said, _ := os.ReadFile(filepath.Join(shoots, "2026-12-27 1405 Winter rides", "Consent.txt")); !strings.Contains(string(said), "Alex agreed on 27 December 2026 at 14:05") {
		t.Errorf("%s", said)
	}
}

func TestWhenTheDoorIsOpen(t *testing.T) {
	r, c, _ := room(t)
	open := func(want bool, when string) {
		t.Helper()
		if _, is := r.Live(); is != want {
			t.Errorf("%s: %v", when, is)
		}
	}
	open(false, "with no interview")
	talking(t, r)
	open(true, "in the call")
	must(t, r.Do(Do{Do: "record"}))
	must(t, r.Do(Do{Do: "end"}))
	c.at = c.at.Add(48 * time.Hour)
	open(true, "with the guest's recording still to come")
	if err := r.Invite("Next", "Sam", "", nil, 1, false, ByWiFi); err == nil {
		t.Error("a new interview would lose that recording")
	}
	must(t, r.Do(Do{Do: "finish"}))
	open(false, "with nothing to come")
	must(t, r.Invite("Next", "Sam", "", nil, 1, false, ByWiFi))
	open(true, "invited")
	c.at = c.at.Add(25 * time.Hour)
	open(false, "a day later")
}

func TestLettersReachOnlyThePageTheyAreFor(t *testing.T) {
	r, _, _ := room(t)
	talking(t, r)
	must(t, r.Post(HostSide, "h", "g", json.RawMessage(`{"a":1}`)))
	must(t, r.Post(HostSide, "h", "an older page", json.RawMessage(`{"a":2}`)))
	n, _ := r.Wait(context.Background(), GuestSide, "g", -1, 0)
	if len(n.Letters) != 1 || string(n.Letters[0].Data) != `{"a":1}` {
		t.Errorf("%+v", n.Letters)
	}
	if n, _ = r.Wait(context.Background(), GuestSide, "g", -1, n.Letters[0].N); len(n.Letters) != 0 {
		t.Error("a letter came twice")
	}
	must(t, r.Sit(GuestSide, "g2"))
	if n, _ = r.Wait(context.Background(), GuestSide, "g", -1, 0); !n.Moved {
		t.Error("the older page wasn't told")
	}
}

func TestTheGuestsDoor(t *testing.T) {
	r, _, _ := room(t)
	key, token := talking(t, r)
	near := true
	d := &Door{Room: r, Files: fstest.MapFS{"guest.html": {Data: []byte("page")}, "interview.html": {Data: []byte("screen")}, "hub.js": {Data: []byte("hub")}, "guest.js": {Data: []byte("js")}}, Nearby: func(*http.Request) bool { return near },
		Host: map[string]func(*http.Request) (any, error){"POST /do": func(*http.Request) (any, error) { return nil, nil }}}
	ask := func(method, path, body string, head ...string) int {
		q := httptest.NewRequest(method, "https://192.168.1.5:8443"+path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		for i := 0; i < len(head); i += 2 {
			q.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		d.ServeHTTP(w, q)
		return w.Code
	}
	me := []string{tokenHeader, token}
	for _, c := range []struct {
		what, method, path, body string
		head                     []string
		want                     int
	}{
		{"the page", "GET", "/i/" + key, "", nil, 200},
		{"its script", "GET", "/studio/guest.js", "", nil, 200},
		{"Studio's own", "GET", "/studio/hub.js", "", nil, 404},
		{"the hub's questions", "GET", "/api/state", "", nil, 404},
		{"the front", "GET", "/", "", nil, 404},
		{"another link", "GET", "/i/OTHER/welcome", "", nil, 410},
		{"news without the token", "GET", "/i/" + key + "/news?page=g&since=-1", "", nil, 403},
		{"news", "GET", "/i/" + key + "/news?page=g&since=-1", "", me, 200},
		{"what only the host may do", "POST", "/i/" + key + "/do", `{"do":"record"}`, me, 404},
		{"from another website", "POST", "/i/" + key + "/stop", `{}`, append([]string{"Origin", "https://evil.example"}, me...), 403},
		{"the host's page", "GET", "/studio/interview.html", "", nil, 200},
		{"the host's news with the guest's token", "GET", "/host/news?page=h&since=-1", "", me, 403},
		{"the host's news", "GET", "/host/news?page=h&since=-1", "", []string{hostHeader, r.Look().HostKey}, 200},
		{"the host's buttons without the key", "POST", "/host/do", `{"do":"record"}`, me, 403},
		{"a camera without the key", "GET", "/host/camera/a", "", me, 404},
		{"its own page", "POST", "/i/" + key + "/stop", `{}`, append([]string{"Origin", "https://192.168.1.5:8443"}, me...), 200},
	} {
		if got := ask(c.method, c.path, c.body, c.head...); got != c.want {
			t.Errorf("%s: %d, not %d", c.what, got, c.want)
		}
	}
	host := []string{hostHeader, r.Look().HostKey}
	near = false
	if ask("GET", "/host/news?page=h&since=-1", "", host...) != 403 {
		t.Error("the host's end answered another network")
	}
	if ask("GET", "/i/"+key, "") != 404 || ask("GET", "/i/"+key+"/news?page=g&since=-1", "", me...) != 403 {
		t.Error("it answered someone from another network")
	}
}

func TestAGuestFromAway(t *testing.T) {
	r, _, _ := room(t)
	files := fstest.MapFS{"guest.html": {Data: []byte(`<script src="/studio/guest.js">`)}, "guest.js": {Data: []byte("js")}, "hub.js": {Data: []byte("hub")}}
	away := (&Door{Room: r, Files: files, Nearby: func(*http.Request) bool { return false },
		Find: func(*http.Request) (any, error) { return "servers", nil },
		Host: map[string]func(*http.Request) (any, error){"POST /do": func(*http.Request) (any, error) { return nil, nil }}}).Away(ByPoint)
	ask := func(method, path, body string, head ...string) (int, string) {
		q := httptest.NewRequest(method, "https://meet.example"+path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		for i := 0; i < len(head); i += 2 {
			q.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		away.ServeHTTP(w, q)
		return w.Code, w.Body.String()
	}
	must(t, r.Invite("Rides", "Sam", "", nil, 1, false, ByWiFi))
	if code, _ := ask("GET", "/i/"+r.Look().Key, ""); code == 200 {
		t.Error("an interview at home was open to the internet")
	}
	must(t, r.Invite("Rides", "Sam", "", nil, 1, true, ByPoint))
	key := r.Look().Key
	if code, page := ask("GET", "/i/"+key, ""); code != 200 || page != `<script src="/i/`+key+`/studio/guest.js">` {
		t.Error(code, page)
	}
	token, err := r.Join(key, "Alex", true, true)
	must(t, err)
	me := []string{tokenHeader, token}
	for _, c := range []struct {
		what, method, path, body string
		head                     []string
		want                     int
	}{
		{"its script", "GET", "/i/" + key + "/studio/guest.js", "", nil, 200},
		{"its script by another link", "GET", "/i/OTHER/studio/guest.js", "", nil, 404},
		{"Studio's own", "GET", "/i/" + key + "/studio/hub.js", "", nil, 404},
		{"a page of another link", "GET", "/i/OTHER", "", nil, 410},
		{"how to find the other end", "GET", "/i/" + key + "/find", "", me, 200},
		{"that without the token", "GET", "/i/" + key + "/find", "", nil, 403},
		{"a recording by this way", "POST", "/i/" + key + "/pieces/guest-1-abcdef/0", "x", append([]string{"Content-Type", "application/octet-stream"}, me...), 404},
		{"how much of one there is", "GET", "/i/" + key + "/pieces/guest-1-abcdef", "", me, 200},
		{"the host's end", "GET", "/host/news?page=h&since=-1", "", []string{hostHeader, r.Look().HostKey}, 404},
		{"the host's buttons", "POST", "/host/do", `{"do":"record"}`, []string{hostHeader, r.Look().HostKey}, 404},
		{"from another website", "POST", "/i/" + key + "/stop", `{}`, append([]string{"Origin", "https://evil.example"}, me...), 403},
	} {
		if got, _ := ask(c.method, c.path, c.body, c.head...); got != c.want {
			t.Errorf("%s: %d, not %d", c.what, got, c.want)
		}
	}

	// Recordings go across to the call screen, during the call and after it, and it hands them on
	must(t, r.Sit(HostSide, "h"))
	must(t, r.Sit(GuestSide, "g"))
	across := func() string { n, err := r.Wait(t.Context(), HostSide, "h", -1, 0); must(t, err); return n.Across }
	if across() != "" || r.Post(GuestSide, "g", "h", []byte("1")) == nil {
		t.Error("the way across was open before they were let in")
	}
	must(t, r.Do(Do{Do: "letin"}))
	must(t, r.Do(Do{Do: "record"}))
	hand := httptest.NewRequest("POST", "/passed/x/0?made=1&type=video/mp4&sum="+sum("film"), strings.NewReader("film"))
	hand.SetPathValue("id", "guest-1-abcdef")
	hand.SetPathValue("n", "0")
	if p, err := r.PageRoutes(HostSide)["POST /passed/{id}/{n}"](hand); err != nil || p.(Piece).Have != 1 {
		t.Error(p, err)
	}
	if r.PageRoutes(GuestSide)["POST /passed/{id}/{n}"] != nil {
		t.Error("a guest can hand things on")
	}
	must(t, r.Do(Do{Do: "end"}))
	if across() != "g" || r.Post(GuestSide, "g", "h", []byte("1")) != nil {
		t.Error("the way across shut before the recording was in")
	}
}

func TestCertificate(t *testing.T) {
	dir, now := t.TempDir(), time.Now()
	one, err := Certificate(dir, []string{"192.168.1.5"}, now)
	must(t, err)
	same, _ := Certificate(dir, []string{"192.168.1.5"}, now)
	moved, _ := Certificate(dir, []string{"192.168.1.6"}, now)
	old, _ := Certificate(dir, []string{"192.168.1.6"}, now.AddDate(2, 0, 0))
	if string(one.Certificate[0]) != string(same.Certificate[0]) || string(one.Certificate[0]) == string(moved.Certificate[0]) || string(moved.Certificate[0]) == string(old.Certificate[0]) {
		t.Error("kept or made again at the wrong time")
	}
	if info, err := os.Stat(filepath.Join(dir, "door.pem")); err != nil || info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Error("others on this machine can read its key")
	}
}

func TestAnInterviewIsAShootLikeAnyOther(t *testing.T) {
	r, c, _ := room(t)
	talking(t, r)
	must(t, r.Do(Do{Do: "record"}))
	path := filepath.Join(r.Look().Folder, "shoot.json")
	var got struct {
		Format, ID, Name string
		Started          struct{ TS int64 }
		Devices          []device
		Interview        About
		Kept             string
	}
	read := func() {
		t.Helper()
		data, err := os.ReadFile(path)
		must(t, err)
		must(t, json.Unmarshal(data, &got))
	}
	read()
	id := got.ID
	if got.Format != "shoot" || got.Name != "Winter: rides" || got.Started.TS != c.at.UnixMilli() || len(id) != 36 || got.Interview.Guest != "Alex" || len(got.Interview.Recordings) != 3 {
		t.Errorf("%+v", got)
	}
	// another app adds to it
	data, _ := os.ReadFile(path)
	must(t, os.WriteFile(path, []byte(strings.Replace(string(data), "{", `{"kept":"yes",`, 1)), 0o644))
	_, err := r.Add(GuestSide, "guest-1-abcdef", 0, 1, "video/mp4", sum("a"), []byte("a"))
	must(t, err)
	_, err = r.End(GuestSide, "guest-1-abcdef", 1, false)
	must(t, err)
	c.at = c.at.Add(47 * time.Second)
	must(t, r.Do(Do{Do: "end"}))
	read()
	if o := got.Interview.Recordings; got.Kept != "yes" || got.ID != id || got.Interview.Seconds != 47 || o[0].State != Arrived || o[0].File != "Guest/Guest 1.mp4" || o[1].State != Not || len(got.Devices) != 1 || got.Devices[0].Folder != "Guest" {
		t.Errorf("%+v", got)
	}
}

func TestAFileTheGuestKept(t *testing.T) {
	r, _, _ := room(t)
	talking(t, r)
	must(t, r.Do(Do{Do: "record"}))
	_, err := r.Add(GuestSide, "guest-1-abcdef", 0, 9, "video/mp4", sum("part"), []byte("part"))
	must(t, err)
	if r.AddFile(1, "IMG.mov", strings.NewReader("whole")) == nil {
		t.Error("added during the call")
	}
	must(t, r.Do(Do{Do: "end"}))
	folder := r.Look().Folder
	for _, bad := range []string{"x.exe", ""} {
		if r.AddFile(1, bad, strings.NewReader("x")) == nil {
			t.Error("took", bad)
		}
	}
	if r.AddFile(2, "a.mp4", strings.NewReader("x")) == nil || r.AddFile(1, "a.mp4", strings.NewReader("")) == nil {
		t.Error("took a file for nothing, or an empty one")
	}
	must(t, r.AddFile(1, "IMG_1.MOV", strings.NewReader("whole")))
	for name, want := range map[string]string{"Guest/Guest 1.mov": "whole", ".replaced/Guest 1.mp4": "part"} {
		if got, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(got) != want {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	if v := r.Look(); v.Waiting != 0 {
		t.Error("still waits", v.Waiting)
	}
	if a := r.About().Recordings; !a[0].ByHand || a[0].State != Arrived || a[0].File != "Guest/Guest 1.mov" || a[1].Who == "guest" {
		t.Errorf("%+v", a)
	}
	must(t, r.AddFile(1, "again.mov", strings.NewReader("better"))) // the wrong file was picked the first time
	if got, _ := os.ReadFile(filepath.Join(folder, "Guest/Guest 1.mov")); string(got) != "better" {
		t.Errorf("%q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(folder, ".coming", "*")); len(left) != 0 {
		t.Error("left behind", left)
	}
}

func TestBackToWaitingOutside(t *testing.T) {
	r, c, _ := room(t)
	key, token := talking(t, r)
	must(t, r.Do(Do{Do: "record"}))
	c.at = c.at.Add(5 * time.Second)
	must(t, r.Sit(HostSide, "h"))
	must(t, r.Do(Do{Do: "remove"}))
	if v := r.Look(); v.Phase != Knocking || v.Takes[0].End == 0 || !r.Mine(key, token) {
		t.Errorf("%+v", v)
	}
	if r.Do(Do{Do: "refuse"}) == nil {
		t.Error("a guest who was recorded was forgotten, and their recording with them")
	}
	must(t, r.Do(Do{Do: "letin"}))
	must(t, r.Do(Do{Do: "remove"}))
	must(t, r.Do(Do{Do: "end"}))
}

func TestHowEachEndIsDoing(t *testing.T) {
	r, c, _ := room(t)
	talking(t, r)
	if v := r.Look(); v.GuestIs != nil {
		t.Error("made up")
	}
	must(t, r.Fare(GuestSide, Health{Picture: true, FPS: 15.2}))
	if v := r.Look(); v.GuestIs == nil || v.GuestIs.FPS != 15.2 || v.HostIs != nil {
		t.Errorf("%+v", v)
	}
	c.at = c.at.Add(time.Minute)
	if v := r.Look(); v.GuestIs != nil {
		t.Error("old news passed off as new")
	}
}
