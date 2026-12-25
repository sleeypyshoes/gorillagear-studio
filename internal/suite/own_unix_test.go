//go:build !windows

package suite

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAStartNoteAnyoneCouldWriteIsNotBelieved(t *testing.T) {
	dir := t.TempDir()
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	note := filepath.Join(dir, "apps", "good.json")
	write(t, note, `{"id":"good","kind":"app","launch":[`+string(quoted)+`]}`)
	write(t, filepath.Join(dir, "apps", "service.json"), `{"id":"service","kind":"app","launch":[]}`)
	if got := Installed(dir); len(got) != 2 {
		t.Fatalf("its own notes aren't believed: %+v", got)
	}
	// The note itself is open to everyone on the machine
	if err := os.Chmod(note, 0o666); err != nil {
		t.Fatal(err)
	}
	if got := Installed(dir); len(got) != 1 || got[0].ID != "service" {
		t.Fatalf("got %+v", got)
	}
	// Or its folder is, so anyone could swap the note
	os.Chmod(note, 0o644)
	if err := os.Chmod(filepath.Dir(note), 0o777); err != nil {
		t.Fatal(err)
	}
	if got := Installed(dir); len(got) != 1 || got[0].ID != "service" {
		t.Fatalf("got %+v", got)
	}
	os.Chmod(filepath.Dir(note), 0o755)
	if got := Installed(dir); len(got) != 2 {
		t.Fatalf("put right, and still not believed: %+v", got)
	}
}
