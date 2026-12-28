package hub

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/rescue"
)

// sampleOf unpacks one of the made-up files (internal/rescue, TestWriteSamples).
func sampleOf(t *testing.T, name, to string) string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name+".gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(z)
	if err == nil {
		err = os.WriteFile(to, b, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func rescueNow(t *testing.T, h *Hub) rescuePage {
	t.Helper()
	code, body := ask(h, here, "GET", rescueAt, "")
	var p rescuePage
	if err := json.Unmarshal([]byte(body), &p); code != http.StatusOK || err != nil {
		t.Fatal(code, body, err)
	}
	return p
}

func rescueSay(t *testing.T, h *Hub, from string, want int, a rescueAsk) string {
	t.Helper()
	raw, _ := json.Marshal(a)
	code, body := ask(h, from, "POST", rescueAt, string(raw))
	if code != want {
		t.Fatalf("%+v: %d %s", a, code, body)
	}
	return body
}

func untilRescue(t *testing.T, h *Hub, what string, ok func(rescuePage) bool) rescuePage {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		p := rescueNow(t, h)
		if ok(p) {
			return p
		}
		if time.Now().After(end) {
			t.Fatalf("never %s: %+v", what, p)
		}
	}
}

func rescueHub(t *testing.T) (*Hub, string) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	h, _ := newHub(t, "pi")
	h.rescue.drives = func() ([]rescue.Drive, bool) { return nil, true }
	t.Cleanup(func() { h.stopRescue(); _ = h.dropCard() }) // a card that is open can't be taken away on Windows
	return h, home
}

func TestRescueACard(t *testing.T) {
	h, home := rescueHub(t)
	card := sampleOf(t, "card.img", filepath.Join(home, "card.img"))
	before, _ := os.ReadFile(card)
	rescueSay(t, h, phone, http.StatusForbidden, rescueAsk{Do: "look", Path: card})
	rescueSay(t, h, here, http.StatusNotFound, rescueAsk{Do: "look", Card: "Z:"})
	rescueSay(t, h, here, http.StatusConflict, rescueAsk{Do: "save", Clips: []int{0}})
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "look", Path: card})
	p := untilRescue(t, h, "found", func(p rescuePage) bool { return p.Phase == resFound })
	if len(p.Days) != 2 || p.Days[0].Day != "2026-12-27" || len(p.Days[0].Clips) != 2 || len(p.Days[1].Clips) != 5 || p.Days[1].Clips[0].Time != "09:10" {
		t.Fatalf("%+v", p.Days)
	}
	if last := p.Days[0].Clips[1]; last.Whole || last.From <= 0 || last.Film {
		t.Errorf("the one with only its ending: %+v", last)
	}
	if code, body := ask(h, here, "GET", rescueAt+"/film/0", ""); code != http.StatusOK || !strings.Contains(body[:40], "ftyp") {
		t.Error("it can't be watched before it is saved:", code)
	}
	if code, _ := ask(h, here, "GET", rescueAt+"/film/99", ""); code != http.StatusNotFound {
		t.Error(code)
	}

	into := filepath.Join(home, "Films")
	if err := os.Mkdir(into, 0o755); err != nil {
		t.Fatal(err)
	}
	h.rescue.mu.Lock()
	h.rescue.from.Place = into
	h.rescue.mu.Unlock()
	if body := rescueSay(t, h, here, http.StatusConflict, rescueAsk{Do: "folder", Path: into}); !strings.Contains(body, "card itself") {
		t.Error(body)
	}
	h.rescue.mu.Lock()
	h.rescue.from.Place = ""
	h.rescue.mu.Unlock()
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "folder", Path: into})
	rescueSay(t, h, here, http.StatusBadRequest, rescueAsk{Do: "save"})
	rescueSay(t, h, here, http.StatusBadRequest, rescueAsk{Do: "save", Clips: []int{70}})
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "save", Clips: []int{0, 0, 1, 6}})
	p = untilRescue(t, h, "saved", func(p rescuePage) bool { return p.Phase == resSaved })
	if p.Saved.Whole != 2 || p.Saved.Parts != 1 || p.Saved.Failed != 0 || p.Saved.Wrong != 0 || p.Problem != "" {
		t.Fatalf("%+v %q", p.Saved, p.Problem)
	}
	for _, name := range []string{"2026-12-26 09-10-11.MP4", "2026-12-26 09-24-40.MP4"} {
		if _, err := os.Stat(filepath.Join(p.Saved.Folder, name)); err != nil {
			t.Error(err)
		}
	}
	if !strings.HasPrefix(p.Saved.Folder, filepath.Join(into, rescuedFolder)) {
		t.Error(p.Saved.Folder)
	}
	if body := rescueSay(t, h, here, http.StatusConflict, rescueAsk{Do: "copy", Path: home}); !strings.Contains(body, "same drive") {
		t.Error(body)
	}
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "back"}) // for the others
	p = rescueNow(t, h)
	if p.Phase != resFound || len(p.Days) != 2 {
		t.Errorf("%+v", p)
	}
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "again"})
	if p = rescueNow(t, h); p.Phase != resIdle || p.Card != nil {
		t.Errorf("%+v", p)
	}
	if after, _ := os.ReadFile(card); string(after) != string(before) {
		t.Error("the card was changed")
	}
}

func TestRescueNothing(t *testing.T) {
	h, home := rescueHub(t)
	empty := filepath.Join(home, "empty.img")
	if err := os.WriteFile(empty, make([]byte, 8<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "look", Path: empty})
	untilRescue(t, h, "finished", func(p rescuePage) bool { return p.Phase == resNothing })
}

func TestRepairOnThePage(t *testing.T) {
	h, home := rescueHub(t)
	dir := filepath.Join(home, "Videos")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	broken := sampleOf(t, "stopped.mp4", filepath.Join(dir, "C0002.MP4"))
	rescueSay(t, h, phone, http.StatusForbidden, rescueAsk{Do: "repair", Path: broken})
	rescueSay(t, h, here, http.StatusBadRequest, rescueAsk{Do: "repair", Path: "C0002.MP4"})
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "repair", Path: broken})
	p := untilRescue(t, h, "said", func(p rescuePage) bool { return p.Fixed != nil })
	if !strings.Contains(p.Fixed.Problem, "good video") {
		t.Errorf("with none to learn from: %+v", p.Fixed)
	}
	good := sampleOf(t, "good.mp4", filepath.Join(dir, "C0001.MP4"))
	rescueSay(t, h, here, http.StatusConflict, rescueAsk{Do: "repair", Path: good})

	code, body := ask(h, here, "GET", rescueAt+"/files?in="+url.QueryEscape(dir), "")
	var list rescueList
	if err := json.Unmarshal([]byte(body), &list); code != http.StatusOK || err != nil || len(list.Entries) != 2 {
		t.Fatal(code, body, err)
	}
	for _, e := range list.Entries {
		if want := map[string]string{"C0001.MP4": rescue.Fine, "C0002.MP4": rescue.Broken}[e.Name]; e.State != want {
			t.Errorf("%+v", e)
		}
	}
	if code, _ := ask(h, phone, "GET", rescueAt+"/files", ""); code != http.StatusForbidden {
		t.Error("a phone saw the folders:", code)
	}

	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "repair", Path: broken})
	p = untilRescue(t, h, "repaired", func(p rescuePage) bool { return p.Fixing == "" && p.Fixed != nil })
	if p.Fixed.File != "C0002 repaired.MP4" || !p.Fixed.Sound || !p.Fixed.InStep || p.Fixed.Used != "C0001.MP4" {
		t.Errorf("%+v", p.Fixed)
	}
	if s, err := rescue.State(filepath.Join(dir, p.Fixed.File)); s != rescue.Fine {
		t.Error(s, err)
	}
	empty := filepath.Join(dir, "C0003.MP4")
	if err := os.WriteFile(empty, make([]byte, 200_000), 0o644); err != nil {
		t.Fatal(err)
	}
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "repair", Path: empty})
	if p = rescueNow(t, h); p.Fixed == nil || !p.Fixed.Empty {
		t.Errorf("%+v", p.Fixed)
	}
}

func TestRescueForAnAI(t *testing.T) {
	h, home := rescueHub(t)
	card := sampleOf(t, "card.img", filepath.Join(home, "card.img"))
	key := connectAI(t, h, "do")
	if got, ok := use(t, h, key, "rescue_status", `{}`); !ok || !strings.Contains(got, "nothing") {
		t.Error(got)
	}
	if got, ok := use(t, h, key, "rescue_card", `{"do":"look","card":"Z:"}`); ok {
		t.Error("it found a card that isn't there:", got)
	}
	rescueSay(t, h, here, http.StatusOK, rescueAsk{Do: "look", Path: card})
	untilRescue(t, h, "found", func(p rescuePage) bool { return p.Phase == resFound })
	if got, ok := use(t, h, key, "rescue_status", `{}`); !ok || !strings.Contains(got, "2026-12-27") {
		t.Error(got)
	}
	if got, ok := use(t, h, key, "rescue_card", `{"do":"save","clips":[5]}`); !ok {
		t.Error(got)
	}
	untilRescue(t, h, "saved", func(p rescuePage) bool { return p.Phase == resSaved && p.Saved.Whole == 1 })
	looks := connectAI(t, h, "look")
	if got, ok := use(t, h, looks, "repair_video", `{"path":"/x.mp4"}`); ok {
		t.Error("one that may only look repaired a video:", got)
	}
}
