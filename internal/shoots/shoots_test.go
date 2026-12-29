package shoots

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		states string
		notes  bool
		want   string
	}{
		{"", false, Filmed}, {"waiting waiting", false, Queued}, {"done running waiting", true, Working}, {"done waiting", false, Queued},
		{"done failed waiting", false, Queued}, {"done failed skipped skipped", true, Stopped}, {"done skipped", false, Ready}, {"done done", true, Check}, {"done something-new", false, Queued},
		{"done failed done", false, Check}, {"done failed done waiting", false, Queued}, {"done done failed", true, Stopped}, {"failed skipped", false, Stopped},
		{"held waiting", false, Start}, {"done held:deliver", true, Upload}, {"done failed held:deliver", true, Upload}, {"done running held:deliver", false, Working},
		{"done waiting held:deliver", false, Queued},
	} {
		steps := []Step{}
		for _, s := range strings.Fields(c.states) {
			state, name, _ := strings.Cut(s, ":")
			st := Step{Step: name, State: state}
			if state == "held" {
				st.State, st.Held = "waiting", true
			}
			steps = append(steps, st)
		}
		if got := status(steps, c.notes); got != c.want {
			t.Errorf("%q: got %s, want %s", c.states, got, c.want)
		}
	}
}

const secret = "the words of the script"

func TestReadsAShootAndNothingElse(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Intro")
	write(t, filepath.Join(root, "outside.json"), `{"format":"take","version":1,"started":{"ts":1},"ended":{"ts":2}}`)
	write(t, filepath.Join(dir, "Misc", "Session", "session_1.json"), `{"script":"`+secret+`"}`)
	write(t, filepath.Join(dir, "log.json"), `{"format":"take","version":1,"started":{"ts":1000},"ended":{"ts":9000},"cameras":[{"id":"a"}],"events":[{"kind":"switch","camera_id":"b","ts":4000},{"kind":"switch","camera_id":"a","ts":2000},{"kind":"switch","camera_id":"a","ts":99999},{"kind":"other","ts":3000}]}`)
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"name":"Intro","started":{"ts":1000},"takes":[
		{"id":"1","log":"log.json"},{"id":"2","log":"../outside.json"},{"id":"3","log":"Misc/Session/session_1.json"},{"id":"4","log":"missing.json"}]}`)
	write(t, filepath.Join(dir, "jobs.json"), `{"format":"jobs","version":1,"machine":"pi","steps":[{"step":"sync","state":"done"}],"notes":[]}`)
	write(t, filepath.Join(dir, "Premiere", "run.exe"), "x")

	var l Lister
	got := l.List([]string{root, filepath.Join(root, "nowhere")})
	if len(got) != 1 {
		t.Fatalf("got %d shoots", len(got))
	}
	s := got[0]
	if s.Status != Ready || s.HasEdit || len(s.Takes) != 1 || len(s.Takes[0].Cuts) != 2 || s.Takes[0].Cuts[0].Camera != "a" {
		t.Errorf("got %+v", s)
	}
	sent, _ := json.Marshal(got)
	if strings.Contains(string(sent), secret) || strings.Contains(string(sent), root) {
		t.Error("the script or a full path would be sent to the page")
	}

	// A voiceover's edit is Audition's timeline: there is nothing for the other editors
	write(t, filepath.Join(dir, "XML", "Intro - Takes.xml"), "")
	write(t, filepath.Join(dir, "jobs.json"), `{"version":1,"steps":[{"step":"sync","state":"done"}],"notes":["a"]}`)
	if s = l.List([]string{root})[0]; s.HasEdit {
		t.Errorf("every take whole isn't an edit: %s", s.Edit)
	}
	write(t, filepath.Join(dir, "XML", "Intro - Audition.xml"), "")
	write(t, filepath.Join(dir, "jobs.json"), `{"version":1,"steps":[{"step":"sync","state":"done"}],"notes":["ab"]}`)
	if s = l.List([]string{root})[0]; !s.HasEdit || !strings.HasSuffix(s.Edit, "Audition.xml") {
		t.Errorf("got %+v", s)
	}

	// A change is picked up, and so is damage.
	write(t, filepath.Join(dir, "Premiere", "Intro.prproj"), "")
	write(t, filepath.Join(dir, "jobs.json"), `{"version":1,"steps":[{"step":"sync","state":"done"}],"notes":["look"]}`)
	if s = l.List([]string{root})[0]; s.Status != Check || !strings.HasSuffix(s.Edit, "Intro.prproj") {
		t.Errorf("got %+v", s)
	}
	write(t, filepath.Join(dir, "jobs.json"), `{"steps":`)
	if s = l.List([]string{root})[0]; s.Status != Damaged {
		t.Errorf("got %s", s.Status)
	}
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":2}`)
	if s = l.List([]string{root})[0]; s.Status != Newer || s.Name != "Intro" {
		t.Errorf("got %+v", s)
	}
}

func TestCutOffIsSeenByWatching(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "shoot.json"), `{"format":"shoot","version":1}`)
	save := func(updated string) {
		write(t, filepath.Join(root, "a", "jobs.json"), `{"version":1,`+updated+`"steps":[{"step":"sync","state":"running"}]}`)
	}
	now := time.Now()
	l := Lister{Now: func() time.Time { return now }}
	look := func(want string, moving bool) {
		t.Helper()
		if s := l.List([]string{root})[0]; s.Status != want || s.Moving != moving {
			t.Errorf("got %s %v, want %s %v", s.Status, s.Moving, want, moving)
		}
	}
	save(`"updated":5,`) // a clock that is years out
	look(Working, false)
	now = now.Add(4 * time.Minute)
	look(Working, false)
	save(`"updated":60005,`)
	look(Working, true)
	now = now.Add(5 * time.Minute)
	look(CutOff, true)
	save(`"updated":120006,`)
	look(Working, true)
	save(``)
	now = now.Add(time.Hour)
	look(Working, false)
}

func TestNewestFirst(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "shoot.json"), `{"format":"shoot","version":1,"started":{"ts":1}}`)
	write(t, filepath.Join(root, "b", "shoot.json"), `{"format":"shoot","version":1,"started":{"ts":2}}`)
	write(t, filepath.Join(root, "c", "holiday.json"), `{}`)
	var l Lister
	if got := l.List([]string{root}); len(got) != 2 || got[0].Name != "b" || got[0].Status != Filmed {
		t.Errorf("got %+v", got)
	}
}

// PiPrompter says which part of a running order a recording is of. One that says nothing is of none.
func TestReadsWhichPartItIsFor(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a", "shoot.json"), `{"format":"shoot","version":1,"name":"A","started":{"ts":2000},"for":{"project":"p1","part":"x1","project_name":"Potato history","part_name":"Intro"}}`)
	write(t, filepath.Join(root, "b", "shoot.json"), `{"format":"shoot","version":1,"name":"B","started":{"ts":1000}}`)
	var l Lister
	got := map[string]For{}
	for _, s := range l.List([]string{root}) {
		got[s.Name] = s.For
	}
	if got["A"] != (For{Project: "p1", Part: "x1"}) || got["B"] != (For{}) || len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

func TestARecordingKeepsItsKeyWhenItsFolderMoves(t *testing.T) {
	root := t.TempDir()
	was := filepath.Join(root, "Bike review", "1 Ride", "2026-12-27 1937 Ride")
	if err := os.MkdirAll(was, 0o755); err != nil {
		t.Fatal(err)
	}
	about := `{"format":"shoot","version":1,"id":"3d570c28-44c2-4f50-9350-350a548d76bf","name":"Ride"}`
	if err := os.WriteFile(filepath.Join(was, "shoot.json"), []byte(about), 0o644); err != nil {
		t.Fatal(err)
	}
	before, ok := read(was)
	if !ok || before.Key == before.Was || before.Was != placeKey(was) {
		t.Fatalf("read: %+v %v", before, ok)
	}
	now := filepath.Join(root, "Old shoots", "Bike review", "1 Ride", "2026-12-27 1937 Ride")
	if err := os.MkdirAll(filepath.Dir(now), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	after, ok := read(now)
	if !ok || after.Key != before.Key {
		t.Errorf("the key changed with the folder: %s, then %s", before.Key, after.Key)
	}
	// What it was known by before keys followed the recording is still answered to, and nothing else is
	if !after.Is(after.Key) || !after.Is(placeKey(now)) || after.Is(before.Was) || after.Is("") {
		t.Errorf("Is: %+v", after)
	}

	// A copy of the folder has the same id: one keeps the key, the copy is known by its place
	copied := filepath.Join(root, "Old shoots", "Bike review", "1 Ride", "2026-12-27 1937 Ride copy")
	if err := os.MkdirAll(copied, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copied, "shoot.json"), []byte(about), 0o644); err != nil {
		t.Fatal(err)
	}
	list := (&Lister{}).All([]string{filepath.Dir(now)})
	if len(list) != 2 || list[0].Key == list[1].Key || (list[0].Key != before.Key && list[1].Key != before.Key) {
		t.Errorf("two folders of one recording: %+v", list)
	}

	// Clips with no shoot.json have only their place to go by
	clips := filepath.Join(root, "card")
	os.MkdirAll(clips, 0o755)
	os.WriteFile(filepath.Join(clips, "C0001.MP4"), []byte("x"), 0o644)
	if s, ok := lookIn(clips, time.Now().Add(time.Hour), true); ok && (s.Key != placeKey(clips) || s.Was != s.Key) {
		t.Errorf("a folder of clips: %+v", s)
	}
}
