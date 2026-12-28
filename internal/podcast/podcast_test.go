package podcast

import (
	"slices"
	"strings"
	"testing"
)

func show(t *testing.T) *Show {
	t.Helper()
	s := &Show{At: -1}
	if err := s.Choose(Setup{Name: " Winter  rides ", Device: "Box", People: []Person{{"Sam", 1, "a"}, {"", 2, ""}}, Questions: []string{"Why?", " ", "How?", "When?"}, Chapters: true, Music: true}); err != nil {
		t.Fatal(err)
	}
	return s
}

// Two takes of a minute, the second an hour later, each person's file begun a little apart.
func recorded(t *testing.T) *Show {
	s := show(t)
	s.Begin(1_000_000)
	s.Ask(0, 1_020_500)
	s.Ask(1, 1_022_000) // pressed one too few
	s.Mark(1_040_500)
	s.End(1_060_600, []File{{"Sam", "Sam mic/1.wav", 60, 1000.5, ""}, {"Alex", "Alex mic/1.wav", 60, 1000.6, ""}})
	s.Begin(5_000_000)
	s.Ask(2, 5_030_000)
	s.End(5_060_000, []File{{"Sam", "Sam mic/2.wav", 60, 5000, ""}, {"Alex", "Alex mic/left.wav", 0, 0, "It stopped"}})
	return s
}

func TestChaptersFollowTheQuestions(t *testing.T) {
	s := recorded(t)
	text, problem := s.YouTube()
	want := "0:00 Welcome\n0:20 How?\n0:40 Chapter 3\n1:00 How?\n1:30 When?\n"
	if text != want || problem != "" {
		t.Errorf("%q %q", text, problem)
	}
	if err := s.Rename(2, " The  kit "); err != nil || s.Marks[2].Name != "The kit" {
		t.Error(err, s.Marks)
	}
	if err := s.Rename(3, ""); err != nil || len(s.Marks) != 4 {
		t.Error(err, s.Marks)
	}
	if s.Rename(0, "") == nil || s.Rename(9, "x") == nil {
		t.Error("the first chapter went, or one that isn't there was named")
	}
	s.Marks = s.Marks[:2]
	if _, problem := s.YouTube(); !strings.Contains(problem, "at least 3") {
		t.Error(problem)
	}
}

func TestTheMixPutsTheTakesOneAfterAnother(t *testing.T) {
	s := recorded(t)
	m := s.Mix("/music.wav")
	if len(m.Files) != 3 || m.Files[0].At != 0 || m.Files[1].At < 0.09 || m.Files[1].At > 0.11 || m.Files[2].At < 60 || m.Files[2].At > 60.2 || m.Intro != "/music.wav" {
		t.Errorf("%+v", m)
	}
	if of := m.Of(); of != s.Mix("/music.wav").Of() || of == s.Mix("/other.wav").Of() {
		t.Error("one mix can't be told from another")
	}
	s.Setup.Chapters, s.Setup.Music = false, false
	if m := s.Mix("/music.wav"); len(m.Chapters) != 0 || m.Intro != "" {
		t.Errorf("%+v", m)
	}
}

func TestChoosing(t *testing.T) {
	s := show(t)
	if s.Setup.Name != "Winter rides" || s.Setup.People[1].Name != "Person 2" || len(s.Setup.Questions) != 3 {
		t.Errorf("%+v", s.Setup)
	}
	s.Ask(1, 0)
	s.Begin(0)
	if s.Marks[0].Name != "How?" {
		t.Error("it began on a question, which is the first chapter:", s.Marks)
	}
	n := s.Setup
	n.People = []Person{{"Jo", 1, ""}, {"Alex", 2, "b"}}
	n.Questions = []string{"New?", "How?"}
	if err := s.Choose(n); err != nil || s.At != 1 || s.Setup.People[0].Name != "Jo" {
		t.Error(err, s.At)
	}
	n.People = n.People[:1]
	if s.Choose(n) == nil {
		t.Error("a microphone was taken away while it records")
	}
	if s.Choose(Setup{}) == nil || s.Choose(Setup{People: []Person{{"A", 0, ""}}}) == nil {
		t.Error("nobody there, or with no microphone")
	}
}

func TestLongOnesHaveHours(t *testing.T) {
	if got := clock(3725.9); got != "1:02:05" {
		t.Error(got)
	}
}

func TestPeopleWhoShareAMicrophoneAreOneRecording(t *testing.T) {
	s := Setup{People: []Person{{"Sam", 1, ""}, {"Alex", 2, "b"}, {"Jo", 1, "c"}, {"Kit", 1, "d"}}}
	if got := s.Mics(); !slices.Equal(got, []Person{{"Sam, Jo and Kit", 1, "c"}, {"Alex", 2, "b"}}) {
		t.Error(got)
	}
	s.Wide = "room" // who of the three talks isn't known, so it shows all of them
	if got := s.Mics(); got[0].Camera != "room" || got[1].Camera != "b" || s.People[0].Name != "Sam" {
		t.Error(got, s.People)
	}
}
