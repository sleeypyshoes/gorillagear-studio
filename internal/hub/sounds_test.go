package hub

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func aSound(t *testing.T, path string) string {
	t.Helper()
	b := &bytes.Buffer{}
	b.WriteString("RIFF\x00\x00\x00\x00WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		_ = binary.Write(b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	_ = binary.Write(b, binary.LittleEndian, uint32(16000))
	b.Write(make([]byte, 16000))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func soundsNow(t *testing.T, h *Hub, from, query string) soundsPage {
	t.Helper()
	code, body := ask(h, from, "GET", "/api/sounds"+query, "")
	var s soundsPage
	if err := json.Unmarshal([]byte(body), &s); code != http.StatusOK || err != nil {
		t.Fatal(code, body, err)
	}
	return s
}

func TestSoundsOnThePage(t *testing.T) {
	h, _ := newHub(t, "pi")
	mine := t.TempDir()
	aSound(t, filepath.Join(mine, "Doors", "Old door creak.wav"))
	secret := filepath.Join(mine, "secret.txt")
	if err := os.WriteFile(secret, []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := soundsNow(t, h, here, ""); s.OwnTotal != 0 || s.StockTotal < 100 || len(s.Stock) != soundsAPage || !s.Change || s.Own == nil {
		t.Errorf("%+v", s)
	}
	choose := func(from, do, folder string, want int) {
		t.Helper()
		raw, _ := json.Marshal(soundsAsk{Do: do, Folder: folder, Licence: "Mine"})
		if code, body := ask(h, from, "POST", "/api/sounds", string(raw)); code != want {
			t.Error(do, folder, code, body)
		}
	}
	choose(phone, "folder", mine, http.StatusForbidden)
	choose(here, "folder", filepath.Join(mine, "nothing"), http.StatusBadRequest)
	choose(here, "folder", h.Dir, http.StatusConflict)
	choose(here, "folder", mine, http.StatusOK)
	s := soundsNow(t, h, here, "?find=creaking+door")
	if s.OwnTotal != 1 || s.Own[0].Licence != "Mine" || s.Own[0].Seconds != 1 || s.StockTotal == 0 || s.Folders[1].Path != mine {
		t.Fatalf("%+v", s)
	}
	if far := soundsNow(t, h, phone, ""); far.Change || far.Folders[1].Path != filepath.Base(mine) {
		t.Errorf("%+v", far.Folders)
	}
	for _, id := range []string{s.Own[0].ID, s.Stock[0].ID} {
		if code, body := ask(h, phone, "GET", "/api/sounds/file/"+id, ""); code != http.StatusOK || len(body) < 500 {
			t.Error(id, code, len(body))
		}
	}
	for _, id := range []string{"nothing", url.PathEscape(secret), "own-000000000000", "..%2f..%2fhub.json"} {
		if code, _ := ask(h, here, "GET", "/api/sounds/file/"+id, ""); code == http.StatusOK {
			t.Error(id, "was given out")
		}
	}
	data, _ := os.ReadFile(filepath.Join(mine, "Doors", "Old door creak.wav"))
	if code, body := ask(h, here, "POST", "/api/sounds/add?name=..%2F..%2FMine.wav&licence=Mine", string(data), "Content-Type", "application/octet-stream"); code != http.StatusOK || !strings.Contains(body, `"title":"Mine"`) {
		t.Error(code, body)
	}
	if code, body := ask(h, here, "POST", "/api/sounds/add?name=Mine.wav", "not a sound"); code != http.StatusConflict {
		t.Error(code, body)
	}
	if there, _ := os.ReadDir(filepath.Join(h.Dir, "Sounds")); len(there) != 1 || there[0].Name() != "Mine.wav" {
		t.Error(there)
	}
	choose(here, "drop", mine, http.StatusOK)
	if s := soundsNow(t, h, here, ""); s.OwnTotal != 1 {
		t.Error(s.Own)
	}
}

func TestSoundsForAnAI(t *testing.T) {
	h, _ := newHub(t, "laptop")
	looks, does := connectAI(t, h, "look"), connectAI(t, h, "all")
	mine := t.TempDir()
	one := aSound(t, filepath.Join(t.TempDir(), "My whoosh.wav"))
	aSound(t, filepath.Join(mine, "Doors", "Old door creak.wav"))
	give := func(paths ...string) string {
		raw, _ := json.Marshal(object{"paths": paths, "licence": "Bought from Artlist"})
		return string(raw)
	}
	if said, ok := use(t, h, looks, "add_sounds", give(one)); ok {
		t.Error("one that may only look added something:", said)
	}
	if said, ok := use(t, h, does, "add_sounds", give(one, mine, filepath.Join(mine, "gone.wav"))); !ok || !strings.Contains(said, "My whoosh") || !strings.Contains(said, "gone.wav") {
		t.Error(said)
	}
	if said, ok := use(t, h, does, "add_sounds", give(h.settingsPath(), "/etc/passwd")); ok {
		t.Error(said)
	}
	said, ok := use(t, h, looks, "find_sounds", `{"words":"door creak"}`)
	var got struct {
		Own, Stock []struct {
			ID, Title, Licence string
			Free               bool
		}
	}
	if err := json.Unmarshal([]byte(said), &got); !ok || err != nil || len(got.Own) != 1 || got.Own[0].Title != "Old door creak" || got.Own[0].Licence != "Bought from Artlist" || got.Own[0].Free || len(got.Stock) == 0 || !got.Stock[0].Free {
		t.Fatal(said, err)
	}
	if strings.Contains(said, mine) {
		t.Error("where it is needn't be told")
	}
	if said, ok = use(t, h, looks, "find_sounds", `{"words":"helicopter"}`); !ok || !strings.Contains(said, "Whooshes") {
		t.Error("nothing found lists the groups:", said)
	}
	project := t.TempDir()
	s, path, err := h.soundInto(got.Own[0].ID, project)
	if err != nil || path != filepath.Join(project, "Sounds", "Old door creak.wav") || s.Seconds != 1 || s.Rate != 8000 {
		t.Error(s, path, err)
	}
}
