package behave

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHowItComesAndWhatIsKept(t *testing.T) {
	s := Store{t.TempDir()}
	if r, set, err := s.Read(); r != Usual || set || err != nil {
		t.Fatal(r, set, err)
	}
	now, err := s.Change(func(r *Rules) { r.Talk, r.Words = Chatty, "  Two takes.\r\nCamera A\u202e is wide.\x07 " })
	if want := (Rules{Chatty, Silent, "Two takes.\nCamera A is wide."}); now != want || err != nil {
		t.Fatalf("%q %v", now, err)
	}
	if r, set, err := s.Read(); r != now || !set || err != nil {
		t.Error(r, set, err)
	}
	if _, err := s.Change(func(r *Rules) { r.Take = "loud" }); err != ErrPick {
		t.Error(err)
	}
	if _, err := s.Change(func(r *Rules) { r.Words = strings.Repeat("é", MostWords+1) }); err != ErrWords {
		t.Error(err)
	}
	if r, _, _ := s.Read(); r != now {
		t.Error("a refused change was kept", r)
	}
	if r := (Rules{Take: Answers}).Over(now); r.Talk != Chatty || r.Take != Answers || r.Words != "" {
		t.Error(r)
	}
	if s.Forget() != nil || s.Forget() != nil {
		t.Error("forgetting twice")
	}
	os.WriteFile(filepath.Join(s.Dir, fileName), []byte("{"), 0o600)
	if r, _, err := s.Read(); r != Usual || err == nil {
		t.Error("a damaged file", r, err)
	}
}
