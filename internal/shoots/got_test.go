package shoots

import (
	"io"
	"path/filepath"
	"testing"
)

func TestHowFarARecordingHasGot(t *testing.T) {
	step := func(name, state string) Step { return Step{Step: name, State: state, Progress: 0.6} }
	for _, c := range []struct {
		name string
		s    Shoot
		want Got
	}{
		{"nothing is known, so nothing is said", Shoot{Status: Filmed}, Got{}},
		{"clips on their way", Shoot{Steps: []Step{step("ingest", "running"), step("conform", "waiting")}}, Got{Clips: "coming"}},
		{"clips nobody has brought in", Shoot{Steps: []Step{step("ingest", "waiting")}}, Got{Clips: "waiting"}},
		{"clips that couldn't come", Shoot{Steps: []Step{step("ingest", "failed")}}, Got{Clips: "waiting"}},
		{"in, and made into a timeline", Shoot{Steps: []Step{step("ingest", "done"), step("conform", "done"), step("deliver", "running")}}, Got{Clips: "in", Synced: true, Drive: "going", DriveAt: 0.6}},
		{"a sync that failed isn't one", Shoot{Steps: []Step{step("ingest", "done"), step("sync", "failed")}}, Got{Clips: "in"}},
		{"sent and looked for there", Shoot{BackedUp: 5, Steps: []Step{step("sync", "done"), step("deliver", "done")}}, Got{Clips: "in", Synced: true, Drive: "in", BackedUp: true}},
		{"copied in by hand", Shoot{Clips: 3, Status: Footage}, Got{Clips: "in"}},
		{"and synced", Shoot{Clips: 3, Status: Ready}, Got{Clips: "in", Synced: true}},
	} {
		if got := c.s.Got(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestBackedUpIsReadFromTheJobs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Intro")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"name":"Intro","started":{"ts":1000}}`)
	write(t, filepath.Join(dir, "jobs.json"), `{"format":"jobs","version":1,"backed_up":1700000000000,"steps":[{"step":"ingest","state":"done"}]}`)
	var l Lister
	if all := l.All([]string{filepath.Dir(dir)}); len(all) != 1 || !all[0].Got().BackedUp {
		t.Errorf("got %+v", all)
	}
}

func TestFilmsToLookAt(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Intro")
	write(t, filepath.Join(root, "Private", "secret.mp4"), "secret")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"name":"Intro","started":{"ts":1},"devices":[
		{"id":"a","kind":"camera","name":"Wide","folder":"Footage/Wide"},{"id":"b","kind":"camera","name":"Close","folder":"Footage/Close"},
		{"id":"c","kind":"camera","name":"Out","folder":"../Private"},{"id":"m","kind":"recorder","name":"Mic","folder":"Audio"}]}`)
	write(t, filepath.Join(dir, "Footage", "Wide", "C0002.MP4"), "whole 2")
	write(t, filepath.Join(dir, "Footage", "Wide", "C0001.MP4"), "whole 1")
	write(t, filepath.Join(dir, "Footage", "Wide", "Proxy", "C0001S03.MP4"), "small 1")
	write(t, filepath.Join(dir, "Footage", "Close", "A001.mxf"), "no page plays this")
	write(t, filepath.Join(dir, "Footage", "Close", "A002.MXF"), "nor this")
	write(t, filepath.Join(dir, "Footage", "Close", "Proxies", "A002.mp4"), "but its small copy")
	films := FilmsOf(dir)
	if len(films) != 2 || films[0].Camera != "Wide" || films[1].Camera != "Close" || len(films[0].Clips) != 2 || len(films[1].Clips) != 1 {
		t.Fatalf("got %+v", films)
	}
	for _, c := range []struct {
		camera, clip int
		want         string
	}{{0, 0, "small 1"}, {0, 1, "whole 2"}, {1, 0, "but its small copy"}} {
		f, _, err := OpenFilm(dir, c.camera, c.clip)
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(f); string(got) != c.want {
			t.Errorf("camera %d, clip %d: got %q, want %q", c.camera, c.clip, got, c.want)
		}
		f.Close()
	}
	for _, at := range [][2]int{{2, 0}, {0, 2}, {-1, 0}, {0, -1}} {
		if _, _, err := OpenFilm(dir, at[0], at[1]); err == nil {
			t.Errorf("%v opened something", at)
		}
	}
	// a card copied in by hand: its CLIP folder is the camera, and SUB has the small copies
	card := filepath.Join(root, "Card")
	write(t, filepath.Join(card, "M4ROOT", "CLIP", "C0009.MP4"), "whole")
	write(t, filepath.Join(card, "M4ROOT", "SUB", "C0009S03.MP4"), "small")
	if films = FilmsOf(card); len(films) != 1 || len(films[0].Clips) != 1 || !films[0].Clips[0].Small {
		t.Errorf("got %+v", films)
	}
}
