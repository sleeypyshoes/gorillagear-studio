package hub

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAISyncsAnyFolder(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	exe, _ := os.Executable()
	app := func(version string) {
		launch, _ := json.Marshal([]string{exe})
		write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","version":"`+version+`","launch":`+string(launch)+`}`)
		h.forgetApps()
	}
	days := filepath.Join(t.TempDir(), "Swipe Right")
	one, two := filepath.Join(days, "Day 1"), filepath.Join(days, "Day 2")
	for _, dir := range []string{one, two} {
		write(t, filepath.Join(dir, "FX30", "C0001.MP4"), "x")
	}
	arg := func(path, more string) string {
		p, _ := json.Marshal(path)
		return `{"shoot":` + string(p) + more + `}`
	}
	ran, goOn := make(chan []string, 9), make(chan string)
	h.lines = func(each func(string), name string, args ...string) error {
		ran <- args
		each(`{"step":"sync","progress":0.4,"paused":"multicam"}`)
		each(`not for us`)
		for line := range goOn {
			if line == "end" {
				return nil
			}
			if line == "die" {
				return errors.New("gone")
			}
			each(line)
		}
		return nil
	}
	job := func() (jobs []map[string]any) {
		t.Helper()
		said, ok := use(t, h, key, "sync_progress", `{}`)
		var got struct{ Jobs []map[string]any }
		if json.Unmarshal([]byte(said), &got); !ok {
			t.Fatal(said)
		}
		return got.Jobs
	}
	until := func(what string, i int, want string) map[string]any {
		t.Helper()
		for range 200 {
			if l := job(); len(l) > i && strings.Contains(l[i]["state"].(string), want) {
				return l[i]
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(what, job())
		return nil
	}

	app("0.28.1")
	if said, ok := use(t, h, key, "sync_shoot", arg(two, "")); ok || !strings.Contains(said, foldersFrom) {
		t.Error("an AnySync that can't:", said)
	}
	app(foldersFrom)
	if said, ok := use(t, h, key, "sync_shoot", arg(one, "")); !ok || !strings.Contains(said, `"started":true`) {
		t.Fatal(said)
	}
	if args := <-ran; strings.Join(args[:3], " ") != "--sync "+one+" --keep" || strings.Contains(strings.Join(args, " "), "--review") {
		t.Error(args)
	}
	until("paused", 0, "multicam is busy")
	if said, ok := use(t, h, key, "sync_shoot", arg(one, "")); ok || !strings.Contains(said, "already") {
		t.Error("twice at once:", said)
	}
	if said, ok := use(t, h, key, "make_review_video", arg(two, `,"height":"720","timeline":"full"`)); !ok || !strings.Contains(said, `"waiting_for":1`) {
		t.Error("one after the other:", said)
	}
	until("the second waits", 0, "waiting its turn")
	if !h.syncJobs.busy() {
		t.Error("Studio would be updated in the middle of it")
	}
	goOn <- `{"result":"check","notes":["LAV2: 1 clip could not be synced"],"files":["/x/SYNCS/XML/Day 1.xml"],"tracks":[{"name":"FX30","kind":"camera","clips":58,"synced":58,"seconds":8160}],"review":null}`
	goOn <- "end"
	args := strings.Join(<-ran, " ")
	if !strings.Contains(args, "--sync "+two+" --keep") || !strings.HasSuffix(args, "--review 720 --review-of full") {
		t.Error("it syncs first, with its timelines:", args)
	}
	if done := until("the first", 1, "finished, with things to check"); done["notes"] == nil || done["files"] == nil || done["tracks"] == nil {
		t.Error(done)
	}
	goOn <- `{"step":"review","progress":0.25,"left":600}`
	if now := until("the video", 0, "making the review video"); now["minutes_left"] != 10.0 || now["percent_of_this_step"] != 25.0 {
		t.Error(now)
	}

	// Stopped by a file, as Windows has no polite way to ask a program to stop
	id := job()[0]["id"].(string)
	if said, ok := use(t, h, key, "stop_sync", `{"id":"`+id+`"}`); !ok {
		t.Error(said)
	}
	file := h.syncJobs.list[1].stopFile
	if _, err := os.Stat(file); err != nil {
		t.Error(err)
	}
	until("stopping", 0, "stopping")
	goOn <- "die"
	until("stopped", 0, "stopped before it finished")
	for range 100 {
		if _, err := os.Stat(file); err != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the file that stops it is left behind")
	}

	// Synced already: the video alone, and a clip can be moved
	write(t, filepath.Join(two, "SYNCS", "AnySync", "sync.json"), `{}`)
	use(t, h, key, "make_review_video", arg(two, ""))
	if args := strings.Join(<-ran, " "); !strings.HasSuffix(args, "--review 540 --review-of tight --editors none") {
		t.Error(args)
	}
	if said, ok := use(t, h, key, "adjust_sync", arg(two, `,"what":"FX30","frames":2`)); ok {
		t.Error("in the middle of it:", said)
	}
	goOn <- `{"result":"ready","notes":[],"review":"/x/Day 2 review.mp4"}`
	goOn <- "end"
	if done := until("the video is made", 0, "finished"); done["review_video"] != "/x/Day 2 review.mp4" {
		t.Error(done)
	}
	var moved string
	h.last = func(_ string, args ...string) (string, error) {
		moved = strings.Join(args, " ")
		return `{"result":"ready","notes":[]}`, nil
	}
	if said, ok := use(t, h, key, "adjust_sync", arg(two, `,"what":"FX30","frames":2`)); !ok || moved != "--sync "+two+" --move FX30=2f --keep" {
		t.Error(said, moved)
	}

	// What it won't take
	shootDir := t.TempDir()
	suite.ChangeShootFolders(h.Dir, shootDir, "")
	bike := filepath.Join(shootDir, "Bike")
	write(t, filepath.Join(bike, "shoot.json"), `{"format":"shoot","version":1,"id":"x","name":"Bike"}`)
	write(t, filepath.Join(bike, "Footage", "Wide", "C0001.MP4"), "x")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	write(t, filepath.Join(home, ".private", "a.mp4"), "x")
	for _, no := range []string{"/", "/etc", home, filepath.Dir(home), filepath.Join(home, ".private"), h.Dir, shootDir, filepath.Join(bike, "Footage"), filepath.Join(days, "Day 9"), filepath.Join(one, "FX30", "C0001.MP4"), "Day/1"} {
		for _, tool := range []string{"sync_shoot", "make_review_video"} {
			if said, ok := use(t, h, key, tool, arg(no, "")); ok {
				t.Error(tool, no, said)
			}
		}
	}
	if said, ok := use(t, h, key, "make_review_video", arg(one, `,"height":"2160"`)); ok {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "sync_shoot", arg(bike, "")); !ok || len(d.started) != 1 || d.started[0] != "--sync "+bike {
		t.Error("a shoot by its folder is that shoot:", said, d.started)
	}
	if said, ok := use(t, h, connectAI(t, h, connect.Look), "make_review_video", arg(one, "")); ok {
		t.Error("only looking", said)
	}
	if len(ran) != 0 {
		t.Error(<-ran)
	}
}
