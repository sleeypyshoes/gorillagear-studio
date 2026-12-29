package edits

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var then = time.UnixMilli(1000)

func begun(t *testing.T) (*Store, Edit) {
	t.Helper()
	s := Open(t.TempDir())
	e, err := s.Start(Edit{Name: "Bike review", Project: "p1", App: Premiere, File: "/a.prproj", Helper: "ai", Named: "Claude"})
	if err != nil {
		t.Fatal(err)
	}
	return s, e
}

func TestAnEditIsKeptAndTheSameProjectComesBackToIt(t *testing.T) {
	s, e := begun(t)
	if err := s.Change(e.ID, func(e *Edit) error { _, err := e.Add(Long, "Main", "t1", 60); return err }); err != nil {
		t.Fatal(err)
	}
	again, err := Open(filepath.Dir(s.path)).Start(Edit{Name: "Bike review", Project: "p1", App: Resolve})
	if err != nil || again.ID != e.ID || again.App != Resolve || len(again.Videos) != 1 || again.File != "/a.prproj" || again.Helper != "" {
		t.Fatalf("%+v %v", again, err)
	}
	if _, ok := s.In("/b.prproj"); ok {
		t.Fatal("another project's")
	}
	if _, err := s.Start(Edit{Name: "x", App: "word"}); err == nil {
		t.Fatal("an app that isn't one")
	}
}

func TestAFileFromANewerStudioIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "edits.json")
	os.WriteFile(path, []byte(`{"version":9}`), 0o600)
	if _, err := Open(dir).Start(Edit{Name: "x", App: Premiere}); err == nil {
		t.Fatal("it was written over")
	}
	if got, _ := os.ReadFile(path); string(got) != `{"version":9}` {
		t.Fatalf("%s", got)
	}
}

func TestStepsFollowEachOther(t *testing.T) {
	_, e := begun(t)
	e.Work(Cut, Now, "24:10 became 8:42", then)
	e.Work(Sound, Now, "", then)
	if e.Steps[Cut] != (Step{Done, "24:10 became 8:42"}) || e.Steps[Sound].State != Now {
		t.Fatalf("%+v", e.Steps)
	}
	e.Finish()
	if !e.Ready || e.Steps[Sound].State != Done || e.Steps[Graphics].State != "" {
		t.Fatalf("%+v", e.Steps)
	}
	if e.Work("dance", Now, "", then) == nil {
		t.Fatal("a step that isn't one")
	}
}

func TestThereIsOneLongVideoAndItIsFirst(t *testing.T) {
	_, e := begun(t)
	e.Add(Short, "One", "s1", 30)
	v, _ := e.Add(Long, "Main", "t1", 60)
	v.Write(Post{Title: "Hello", Places: []string{"YouTube"}}, "Claude", false)
	v.Approve(true, then)
	v, err := e.Add(Long, "Main again", "t2", 50)
	if err != nil || len(e.Videos) != 2 || e.Videos[0].Timeline != "t2" || v.Post.Title != "Hello" || v.Approved != 0 {
		t.Fatalf("%+v %v", e.Videos, err)
	}
	if _, err := e.Add(Short, "x", "t2", 1); err == nil {
		t.Fatal("one timeline, twice")
	}
}

func TestAnAIDoesntWriteOverThePersonAndCantKeepAnApproval(t *testing.T) {
	_, e := begun(t)
	v, _ := e.Add(Short, "One", "s1", 30)
	if v.Approve(true, then) == nil {
		t.Fatal("approved with no title")
	}
	mine := Post{Title: "Mine", Places: []string{"TikTok", "YouTube"}}
	if err := v.Write(mine, "", false); err != nil {
		t.Fatal(err)
	}
	if err := v.Approve(true, then); err != nil || v.Approved == 0 {
		t.Fatal(err)
	}
	if err := v.Write(v.Post, "", false); err != nil || v.Approved == 0 {
		t.Fatal("nothing changed, so it is still approved")
	}
	if v.Write(Post{Title: "Its own", Places: mine.Places}, "Claude", false) == nil || v.Post.Title != "Mine" || v.Approved == 0 {
		t.Fatal("it wrote over the person")
	}
	if err := v.Write(Post{Title: "Asked for", Places: mine.Places}, "Claude", true); err != nil || v.Approved != 0 || v.Hand {
		t.Fatalf("%+v %v", v, err)
	}
	v.Approve(true, then)
	if v.Changed(); v.Approved != 0 || v.Old {
		t.Fatal("the picture changed after it was approved")
	}
}

func TestAVideoTakenOffComesBack(t *testing.T) {
	e := Edit{}
	long, _ := e.Add(Long, "All of it", "", 0)
	whole := long.ID
	for _, name := range []string{"One", "Two"} {
		if _, err := e.Add(Short, name, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	one, two := e.Videos[1].ID, e.Videos[2].ID
	e.Videos[1].Post.Title, e.Videos[1].Approved, e.Videos[1].State = "Its words", 5, Making
	if err := e.Drop(one); err != nil || len(e.Videos) != 2 {
		t.Fatal(err, e.Videos)
	}
	if err := e.Back(one, two); err != nil {
		t.Fatal(err)
	}
	if v := e.Videos[1]; v.ID != one || v.Post.Title != "Its words" || v.Approved != 5 || v.State != "" || len(e.Off) != 0 {
		t.Errorf("%+v", v)
	}
	if e.Back(one, "") == nil {
		t.Error("it is there already")
	}

	n, err := e.Another(one)
	if err != nil || n.Name != "One copy" || n.Post.Title != "Its words" || n.Approved != 0 || e.Videos[2].ID != n.ID {
		t.Fatal(err, e.Videos)
	}
	if err := e.Rename(n.ID, " Three "); err != nil || e.Videos[2].Name != "Three" || e.Rename(n.ID, " ") == nil {
		t.Error(err, e.Videos)
	}

	// Another long one has taken its place. One in Premiere has its name from there
	e.Drop(whole)
	e.Add(Long, "New", "t1", 9)
	if e.Back(whole, "") == nil {
		t.Error("two long ones")
	}
	if _, err := e.Another(e.Videos[0].ID); err == nil || e.Rename(e.Videos[0].ID, "Mine") == nil {
		t.Error("it is a timeline")
	}
	for range mostOff + 5 {
		v, _ := e.Add(Short, "More", "", 0)
		e.Drop(v.ID)
	}
	if len(e.Off) != mostOff {
		t.Error(len(e.Off))
	}
}

func TestWhatAPostMayHold(t *testing.T) {
	_, e := begun(t)
	v, _ := e.Add(Short, "One", "s1", 30)
	for _, p := range []Post{{Title: strings.Repeat("a", 101)}, {Words: strings.Repeat("a", 5001)}, {Places: []string{"Friendster"}}} {
		if v.Write(p, "", false) == nil {
			t.Fatalf("%.40v", p)
		}
	}
	v.Write(Post{Title: "a <b>", Places: []string{"YouTube"}}, "", false)
	if v.Approve(true, then) == nil {
		t.Fatal("YouTube refuses that")
	}
	v.Write(Post{Title: "a <b>", Places: []string{"TikTok"}}, "", false)
	if err := v.Approve(true, then); err != nil {
		t.Fatal(err)
	}
}

func TestTakingOverMakesTheAILookAgain(t *testing.T) {
	_, e := begun(t)
	e.Add(Long, "Main", "t1", 60)
	e.Add(Short, "By hand", "", 0)
	e.Pause(true)
	if !e.Paused || e.Videos[0].Stale {
		t.Fatal("not yet")
	}
	e.Pause(false)
	if e.Paused || !e.Videos[0].Stale || e.Videos[1].Stale {
		t.Fatalf("%+v", e.Videos)
	}
}

func TestAFileHalfMadeWhenStudioClosedSaysSo(t *testing.T) {
	s, e := begun(t)
	s.Change(e.ID, func(e *Edit) error { v, _ := e.Add(Short, "One", "s1", 30); v.State = Making; return nil })
	got, _ := Open(filepath.Dir(s.path)).Now()
	if got.Videos[0].State != Failed || got.Videos[0].Why == "" {
		t.Fatalf("%+v", got.Videos[0])
	}
}

func TestAFolderThatMoved(t *testing.T) {
	s, e := begun(t)
	from, to := filepath.Join("/shoots", "Bike"), filepath.Join("/projects", "Bike review")
	s.Change(e.ID, func(e *Edit) error {
		e.File = filepath.Join(from, "Bike.prproj")
		e.Videos = []Video{{ID: "v", XML: filepath.Join(from, "Finished", "a.xml"), File: filepath.Join("/shoots", "Bike 2", "a.mp4")}}
		return nil
	})
	if err := s.Moved(from, to); err != nil {
		t.Fatal(err)
	}
	got, ok := Open(filepath.Dir(s.path)).Of("p1")
	if !ok || got.File != filepath.Join(to, "Bike.prproj") || got.Videos[0].XML != filepath.Join(to, "Finished", "a.xml") {
		t.Errorf("%+v", got)
	}
	if got.Videos[0].File != filepath.Join("/shoots", "Bike 2", "a.mp4") {
		t.Error("another folder whose name begins the same")
	}
	if _, ok := s.Of(""); ok {
		t.Error("no project is not a project")
	}
}

func TestALongEditKeepsWhatWasDone(t *testing.T) {
	s, e := begun(t)
	for i := range 500 {
		if err := s.Change(e.ID, func(e *Edit) error { e.Did("Claude", fmt.Sprint("Cut ", i), then); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := Open(filepath.Dir(s.path)).Now()
	if n := len(got.Log); n != 501 || got.Log[0].What != "Cut 499" || got.Log[n-1].What != "Started this edit" {
		t.Fatalf("%d lines", n)
	}
}

func TestLongLogsNeverMakeTheFileTooBigToRead(t *testing.T) {
	s, _ := begun(t)
	f := s.kept
	f.Edits = nil
	for i := range mostEdits {
		e := Edit{ID: fmt.Sprint(i), Name: "x", App: Premiere}
		n := mostLog
		if i == 0 {
			n = 3 // a short one loses nothing
		}
		for range n {
			e.Did("Claude", strings.Repeat("日", 200), then)
		}
		f.Edits = append(f.Edits, e)
	}
	f.Now = "1"
	if err := s.save(f); err != nil {
		t.Fatal(err)
	}
	again := Open(filepath.Dir(s.path))
	if again.bad || len(again.kept.Edits) != mostEdits || len(again.kept.Edits[0].Log) != 3 || len(again.kept.Edits[1].Log) == 0 {
		t.Fatal("it can't be read back, or lost too much")
	}
	if len(f.Edits[1].Log) != mostLog {
		t.Fatal("what it was given was changed")
	}
}
