package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestCheckingSubtitles(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	said, _ := use(t, h, key, "list_subtitles", `{}`)
	contains(t, "with none", said, "More options")

	const id = "0123456789abcdef0123456789abcdef"
	file := filepath.Join(t.TempDir(), "Bike - Tight.srt")
	os.WriteFile(file, []byte("1\r\n00:01:01,000 --> 00:01:02,000\r\nthe break leaver\r\n\r\n"), 0o644)
	// as AnySync writes it
	suite.WriteJSON(filepath.Join(h.Dir, "subtitles", id+".json"), object{"file": file, "made": "2026-12-26T01:00:00.123Z", "name": "Bike", "timeline": "Bike - Tight", "engine": "quick", "unsure": []any{[]any{1, "leaver"}}})
	said, _ = use(t, h, key, "list_subtitles", `{}`)
	contains(t, "the list", said, id, "Bike - Tight", `"engine":"quick"`)
	said, _ = use(t, h, key, "read_subtitles", `{"subtitles":"`+id+`"}`)
	contains(t, "the words", said, "the break leaver", `"unsure":["leaver"]`, `"at":"0:01:01"`)
	var got struct{ Version string }
	json.Unmarshal([]byte(said), &got)
	fix := `{"subtitles":"` + id + `","version":"` + got.Version + `","lines":[{"number":1,"text":"The brake lever."}]}`
	said, ok := use(t, h, key, "correct_subtitles", fix)
	if now, _ := os.ReadFile(file); !ok || !strings.Contains(string(now), "\r\nThe brake lever.\r\n") {
		t.Error(said, string(now))
	}
	if said, ok := use(t, h, key, "correct_subtitles", fix); ok || !strings.Contains(said, "Read it again") {
		t.Error("it had changed", said)
	}
}
