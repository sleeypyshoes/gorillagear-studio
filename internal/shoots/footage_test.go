package shoots

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFootage(t *testing.T) {
	folder, now := t.TempDir(), time.Now()
	old := now.Add(-48 * time.Hour).Truncate(time.Second)
	age := func(path string, at time.Time) {
		t.Helper()
		if err := os.Chtimes(filepath.Join(folder, path), at, at); err != nil {
			t.Fatal(err)
		}
	}
	add := func(path string) {
		t.Helper()
		write(t, filepath.Join(folder, path), "x")
		age(path, old)
		for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
			age(dir, old)
		}
	}
	add("Helmet/DCIM/B.MP4")
	add("Helmet/DCIM/A.mov")
	age("Helmet/DCIM/A.mov", old.Add(-time.Hour))
	add("Helmet/DCIM/.hidden.mp4")
	add("Shoot/shoot.json")
	add("Shoot/Footage/A.MP4")
	add("Prompter/Misc/session_1.json")
	add("Prompter/A.MP4")
	add("Notes/notes.txt")
	add("Projects/Bike/Bike.xml")
	add("Copying/A.MP4")
	age("Copying", now)

	l := &Lister{Now: func() time.Time { return now }}
	look := func() []Shoot { return l.Footage([]string{folder, folder}) }
	found := look()
	if len(found) != 1 {
		t.Fatalf("only the helmet camera's folder is ready: %+v", found)
	}
	s := found[0]
	if s.Name != "Helmet" || s.Clips != 2 || s.Status != Footage || s.Started != old.Add(-time.Hour).UnixMilli() {
		t.Errorf("%+v", s)
	}

	// AnySync at work in it changes the folder, and it stays in the list.
	age("Helmet", now)
	now = now.Add(time.Minute)
	if found = look(); len(found) != 1 || found[0].Key != s.Key {
		t.Errorf("%+v", found)
	}
	// The copying has finished, and there is a timeline for the other.
	write(t, filepath.Join(folder, "Helmet", "SYNCS", "XML", "Helmet.xml"), "x")
	now = now.Add(3 * time.Minute)
	found = look()
	if len(found) != 2 {
		t.Fatalf("%+v", found)
	}
	for _, s := range found {
		if want := map[string]string{"Helmet": Ready, "Copying": Footage}[s.Name]; s.Status != want {
			t.Errorf("%s is %s, not %s", s.Name, s.Status, want)
		}
	}
}
