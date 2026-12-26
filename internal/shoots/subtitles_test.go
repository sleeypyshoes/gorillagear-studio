package shoots

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const id = "0123456789abcdef0123456789abcdef"

func TestCorrectingSubtitles(t *testing.T) {
	s := Subtitles{Dir: t.TempDir()}
	file := filepath.Join(t.TempDir(), "x - Tight.srt")
	first := "1\r\n00:00:01,000 --> 00:00:02,000\r\nWell i'm hear\r\n\r\n2\r\n00:00:03,000 --> 00:00:04,500\r\ntwo\r\nrows\r\n\r\n"
	os.WriteFile(file, []byte(first), 0o644)
	note := func(id, file string) {
		suite.WriteJSON(s.note(id), Subtitled{File: file, Name: "x", Made: time.Now(), Unsure: [][]any{{1, "hear"}, {2, "rows"}}})
	}
	note(id, file)
	note(strings.Repeat("a", 32), file+".gone.srt")
	other := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(other, []byte(first), 0o644)
	note(strings.Repeat("b", 32), other)
	if all := s.All(); len(all) != 1 || all[0].ID != id {
		t.Fatal("only subtitle files that are there", all)
	}
	for _, bad := range []string{strings.Repeat("b", 32), "../ai", ""} {
		if _, _, _, err := s.Read(bad); !errors.Is(err, ErrNoSubtitles) {
			t.Error(bad, err)
		}
	}

	_, cues, read, err := s.Read(id)
	if err != nil || len(cues) != 2 || cues[0].Unsure[0] != "hear" || cues[1].Text != "two rows" || cues[1].End != 4.5 {
		t.Fatal(cues, err)
	}
	for _, bad := range []map[int]string{{3: "no"}, {1: " \n"}, {1: "a --> b"}, {1: strings.Repeat("a", 201)}} {
		if _, _, err := s.Correct(id, read, bad); err == nil {
			t.Error("it took", bad)
		}
	}
	if now, _ := os.ReadFile(file); string(now) != first {
		t.Fatal("a refusal changed the file")
	}
	kept, next, err := s.Correct(id, read, map[int]string{1: "Well, I'm\r\n\r\nhere."})
	if err != nil {
		t.Fatal(err)
	}
	now, _ := os.ReadFile(file)
	if want := strings.Replace(first, "Well i'm hear", "Well, I'm here.", 1); string(now) != want {
		t.Errorf("%q", now)
	}
	if _, _, err := s.Correct(id, read, map[int]string{2: "Late"}); !errors.Is(err, ErrChanged) {
		t.Error("it had changed", err)
	}
	if _, _, err := s.Correct(id, next, map[int]string{2: "Two rows."}); err != nil {
		t.Error(err)
	}
	if was, _ := os.ReadFile(kept); string(was) != first {
		t.Errorf("the first version is what is kept, not %q", was)
	}
	if _, cues, _, _ := s.Read(id); len(cues) != 2 || cues[0].Unsure != nil || cues[1].Text != "Two rows." || cues[1].Unsure != nil {
		t.Error(cues)
	}
}
