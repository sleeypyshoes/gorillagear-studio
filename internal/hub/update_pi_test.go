package hub

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// aPi has this version running from versions/<version>, and Multicam as one of its parts.
func aPi(t *testing.T, h *Hub) (base string) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights there")
	}
	base = t.TempDir()
	parts := filepath.Join(base, "versions", Version, "Parts")
	write(t, filepath.Join(base, "versions", Version, ".ready"), "")
	write(t, filepath.Join(parts, "multicam.json"), `{"id":"multicam","name":"Multicam","kind":"app","version":"1.0.0","window":{"none":true}}`)
	was := suite.PartsFolders
	suite.PartsFolders = func() []string { return []string{parts} }
	t.Cleanup(func() { suite.PartsFolders = was })
	h.installer.folder, h.installer.first, h.installer.run = base, "0.1.0", nil
	h.installer.prepare = func(file string) error {
		held, _ := os.ReadFile(file)
		v := strings.TrimSuffix(strings.TrimPrefix(string(held), "/files/Studio-"), ".exe")
		write(t, filepath.Join(base, "versions", v, ".ready"), "")
		return nil
	}
	if err := h.installer.point(Version); err != nil {
		t.Fatal(err)
	}
	return base
}

func runs(t *testing.T, base string) string {
	t.Helper()
	to, err := os.Readlink(filepath.Join(base, "current"))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Base(to)
}

func TestAPiUpdatesWithoutAPassword(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	releasesOf(t, h, realSum, next(Version), Version)
	base := aPi(t, h)
	h.start = func(string, ...string) error { t.Error("the Pi's services start things, not the hub"); return nil }
	h.look()
	cameras := &aPart{}
	cameras.in(t, h, "multicam")

	cameras.busy.Store("recording")
	if err := updateTo(h, next(Version)); err != nil {
		t.Fatal(err)
	}
	if u := settled(t, h); !strings.Contains(u.Problem, "Cameras is recording") || cameras.closed.Load() || runs(t, base) != Version {
		t.Fatalf("a recording was put at risk: %+v", u)
	}

	cameras.busy.Store("")
	if err := updateTo(h, next(Version)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-h.Replaced:
	case <-time.After(30 * time.Second):
		t.Fatalf("it didn't go in: %+v", h.updateNow())
	}
	if runs(t, base) != next(Version) || !cameras.closed.Load() {
		t.Errorf("%s runs, and Cameras closed: %v", runs(t, base), cameras.closed.Load())
	}
	note, _ := os.ReadFile(h.updateNote())
	for _, has := range []string{`"to": "` + next(Version) + `"`, `"from": "` + Version + `"`, `"multicam"`} {
		if !strings.Contains(string(note), has) {
			t.Errorf("the note has no %s: %s", has, note)
		}
	}
}

// One that was skipped is newer than the one that is still there.
func TestAPiOffersToGoBackToTheVersionItKept(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	releasesOf(t, h, realSum, next(Version), Version, "0.12.0", "0.11.0")
	base := aPi(t, h)
	h.look()
	if u := h.updateNow(); u.Back != "0.12.0" {
		t.Errorf("with none kept it is the newest before this one, not %q", u.Back)
	}
	write(t, filepath.Join(base, "versions", "0.11.0", ".ready"), "")
	h.look()
	if u := h.updateNow(); u.Back != "0.11.0" || u.Version != next(Version) {
		t.Errorf("%+v", u)
	}
}

func TestAPiGoesBackIfAPartDoesntStart(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	base := aPi(t, h)
	cameras := &aPart{}
	cameras.in(t, h, "multicam")
	write(t, filepath.Join(base, "versions", "0.0.1", ".ready"), "") // two versions ago
	write(t, filepath.Join(base, "versions", "0.0.2", ".ready"), "")
	was := updateNote{To: Version, From: "0.0.2", Parts: []string{"multicam"}, Tries: 1}
	suite.WriteJSON(h.updateNote(), was)

	h.settle(was, time.Second)
	if u := h.updating.now; u.Done != Version {
		t.Fatalf("every part was back: %+v", u)
	}
	if h.installer.isReady("0.0.1") || !h.installer.isReady("0.0.2") || !h.installer.isReady(Version) {
		t.Error("it keeps this version and the one before, and no more")
	}
	if _, err := os.Stat(h.updateNote()); err == nil {
		t.Error("the note is still there")
	}

	cameras.closed.Store(true)
	h.settle(was, time.Second)
	select {
	case <-h.Replaced:
	default:
		t.Fatal("it stayed on a version whose cameras don't start")
	}
	if runs(t, base) != "0.0.2" {
		t.Errorf("%s runs", runs(t, base))
	}
	note, _ := os.ReadFile(h.updateNote())
	if !strings.Contains(string(note), `"to": "`+Version+`"`) || strings.Contains(string(note), "from") {
		t.Errorf("the version before won't know what happened: %s", note)
	}
}

func TestOnlyADeviceWithThePINUpdatesAPi(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	aPi(t, h)
	r := httptest.NewRequest("GET", "/api/state", nil)
	r.RemoteAddr = "192.168.1.9:1"
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	if h.mayUpdate(r) {
		t.Error("anyone on the network could")
	}
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":true}`)
	if !h.mayUpdate(r) {
		t.Error("a phone that is let in couldn't, and a Pi may have no screen")
	}
	h.installer.folder = ""
	if h.mayUpdate(r) {
		t.Error("a computer is updated on the computer itself")
	}
}
