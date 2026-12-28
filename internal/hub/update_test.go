package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// aPart is an app of the suite that can be asked to close.
type aPart struct {
	busy   atomic.Value
	closed atomic.Bool
	gently atomic.Bool
}

func (p *aPart) in(t *testing.T, h *Hub, id string) {
	p.busy.Store("")
	mux := http.NewServeMux()
	var server *httptest.Server
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		if p.closed.Load() {
			http.Error(w, "gone", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"id":%q,"version":"1.0.0"}`, id)
	})
	mux.HandleFunc("GET /api/quit", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"busy": p.busy.Load()})
	})
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Gently bool }
		json.NewDecoder(r.Body).Decode(&ask)
		busy := p.busy.Load().(string)
		if ask.Gently && p.gently.Load() {
			busy = "in use"
		}
		if busy != "" {
			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{"busy": busy})
			return
		}
		p.closed.Store(true)
		w.Write([]byte("{}"))
	})
	server = httptest.NewServer(mux)
	t.Cleanup(server.Close)
	exe, _ := os.Executable()
	port := server.Listener.Addr().String()
	port = port[strings.LastIndex(port, ":")+1:]
	write(t, filepath.Join(h.Dir, "apps", id+".json"), fmt.Sprintf(`{"id":%q,"name":%q,"kind":"app","version":"1.0.0","launch":[%q],"window":{"none":true}}`, id, id, exe))
	write(t, filepath.Join(h.Dir, "running", id+".json"), `{"pid":0,"port":`+port+`}`)
	h.forgetApps()
}

// releasesOf stands in for GitHub: what each version's installer holds is its own name.
func releasesOf(t *testing.T, h *Hub, sum func([]byte) string, versions ...string) *[]string {
	mux := http.NewServeMux()
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	mux.HandleFunc("GET /files/", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.URL.Path)) })
	mux.HandleFunc("GET /releases", func(w http.ResponseWriter, r *http.Request) {
		list := []map[string]any{}
		for _, v := range versions {
			name := "/files/Studio-" + v + ".exe"
			list = append(list, map[string]any{"tag_name": "v" + v, "html_url": "https://example.test/" + v, "assets": []map[string]any{
				{"name": "Studio-" + v + "-other.pkg", "browser_download_url": s.URL + "/other", "digest": "sha256:0", "size": 1},
				{"name": "Studio-" + v + ".exe", "browser_download_url": s.URL + name, "digest": "sha256:" + sum([]byte(name)), "size": len(name)}}})
		}
		json.NewEncoder(w).Encode(list)
	})
	ran := &[]string{}
	h.installer = installer{ending: ".exe", releases: s.URL + "/releases", first: firstWhole, run: func(file string, back bool) error {
		held, _ := os.ReadFile(file)
		*ran = append(*ran, fmt.Sprintf("%s %v", held, back))
		return nil
	}}
	return ran
}

func realSum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func next(v string) string { return v + ".1" }

func settled(t *testing.T, h *Hub) Update {
	t.Helper()
	for range 200 {
		if u := h.updateNow(); u.Doing == "" {
			return *u
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the update never ended")
	return Update{}
}

func updateTo(h *Hub, version string) error {
	r := httptest.NewRequest("POST", "/api/update", strings.NewReader(`{"version":"`+version+`"}`))
	r.RemoteAddr = "127.0.0.1:1"
	return h.update(r)
}

func TestStudioUpdatesInOneGo(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	ran := releasesOf(t, h, realSum, "0.8.0", next(Version), Version, "0.7.0")
	var started []string
	h.start = func(_ string, args ...string) error { started = args; return nil }
	h.look()
	u := h.updateNow()
	if u.Version != next(Version) || !strings.HasSuffix(u.Notes, next(Version)) || u.Back != "" {
		t.Fatalf("got %+v", u)
	}
	if updateTo(h, "0.8.0") == nil {
		t.Error("an installer that can't go back was used to")
	}

	cameras := &aPart{}
	cameras.in(t, h, "multicam")
	cameras.busy.Store("recording")
	if err := updateTo(h, next(Version)); err != nil {
		t.Fatal(err)
	}
	if u := settled(t, h); !strings.Contains(u.Problem, "Cameras is recording") || cameras.closed.Load() || len(*ran) > 0 {
		t.Fatalf("a recording was put at risk: %+v", u)
	}

	cameras.busy.Store("")
	if err := updateTo(h, next(Version)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Replaced:
	case <-time.After(20 * time.Second):
		t.Fatalf("it didn't go in: %+v", h.updateNow())
	}
	if !cameras.closed.Load() || len(*ran) != 1 || (*ran)[0] != "/files/Studio-"+next(Version)+".exe false" {
		t.Errorf("ran %v", *ran)
	}
	if len(started) != 2 || started[0] != "--installed" || started[1] != fmt.Sprintf("--updated=%d", os.Getpid()) {
		t.Errorf("started with %v", started)
	}

	// The next one says how it went.
	write(t, h.updateNote(), `{"to":"`+Version+`"}`)
	if u := New(h.Dir, suite.Windows, "x").updating.now; u.Done != Version || u.Problem != "" {
		t.Errorf("got %+v", u)
	}
	write(t, h.updateNote(), `{"to":"99.0.0"}`)
	if u := New(h.Dir, suite.Windows, "x").updating.now; u.Done != "" || u.Problem == "" {
		t.Errorf("got %+v", u)
	}
}

func TestAnUpdateThatCantBeTrustedIsNotUsed(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	ran := releasesOf(t, h, func([]byte) string { return strings.Repeat("0", 64) }, next(Version))
	h.look()
	if err := updateTo(h, next(Version)); err != nil {
		t.Fatal(err)
	}
	if u := settled(t, h); u.Problem == "" || len(*ran) > 0 {
		t.Errorf("got %+v, ran %v", u, *ran)
	}
	r := httptest.NewRequest("POST", "/api/update", strings.NewReader(`{"version":"`+next(Version)+`"}`))
	r.RemoteAddr = "192.168.1.9:1"
	if h.update(r) == nil {
		t.Error("another device updated it")
	}
	h.installer.run = func(string, bool) error { return errors.New("no") }
	h.installer.ending = ""
	if h.updateNow() != nil {
		t.Error("offered where Studio can't update itself")
	}
}

func TestPartsCloseAfterStudiosWindow(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	mine, theirs := &aPart{}, &aPart{}
	mine.in(t, h, "piprompter")
	theirs.in(t, h, "multicam") // opened by the person, not for a section
	h.seen.started("piprompter")
	mine.gently.Store(true) // a phone has its remote open
	h.closeIdle()
	if mine.closed.Load() {
		t.Fatal("closed under someone's hands")
	}
	mine.gently.Store(false)
	h.closeIdle()
	if !mine.closed.Load() || theirs.closed.Load() {
		t.Errorf("closed: %v and %v", mine.closed.Load(), theirs.closed.Load())
	}
}

// A machine ran 0.22.0 for hours after 0.23.0 and 0.24.0 were out, and said that it had the newest.
func TestANewVersionIsSeenWhenStudioIsOpenedAgain(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	releasesOf(t, h, realSum, Version)
	look := func(from, ask string) (*Update, error) {
		r := httptest.NewRequest("POST", "/api/update/look", strings.NewReader(ask))
		r.RemoteAddr = from
		return h.lookNow(r)
	}
	const here, opened, pressed = "127.0.0.1:1", `{"opened":true}`, `{}`
	ago := func(d time.Duration) { h.updating.tried = time.Now().Add(-d) }

	if u, err := look(here, opened); err != nil || !u.Looked || u.Version != "" {
		t.Fatalf("got %+v, %v", u, err)
	}
	releasesOf(t, h, realSum, next(Version), Version) // it comes out while Studio is running
	if u, _ := look(here, opened); u.Version != "" {
		t.Error("it looked again straight away")
	}
	ago(lookOpened)
	if u, _ := look(here, opened); u.Version != next(Version) {
		t.Errorf("opened again, and got %+v", u)
	}

	h.updating.now.Version = ""
	ago(lookAsked)
	if u, _ := look(here, pressed); u.Version != next(Version) {
		t.Errorf("the button got %+v", u)
	}

	// One that can't look says so, and forgets nothing.
	h.installer.releases = "http://127.0.0.1:1/"
	ago(lookAsked)
	if u, _ := look(here, pressed); !u.Unsure || u.Version != next(Version) {
		t.Errorf("without the internet: %+v", u)
	}
	if until := time.Until(h.updating.next); until > lookAgain {
		t.Errorf("looks again in %v", until)
	}
	if _, err := look("192.168.1.9:1", pressed); err == nil {
		t.Error("another device made it look")
	}
}
