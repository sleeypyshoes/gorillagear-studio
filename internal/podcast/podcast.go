// Package podcast keeps a podcast recorded in one room: who is there and with
// which microphone and camera, what has been recorded, and its chapters.
// PiPrompter records the sound and Multicam the pictures; the hub asks them.
package podcast

import (
	"cmp"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
)

// How far a podcast has got.
const (
	None      = ""          // only what was chosen last time is kept
	Ready     = "ready"     // people are being given their microphones, or it's about to begin
	Recording = "recording" //
	Over      = "over"      // stopped. More can still be recorded
)

const (
	MostPeople    = 8 // as in PiPrompter's room.py
	maxQuestions  = 100
	maxMarks      = 200
	maxText       = 300
	changedMind   = 5000 // ms: another question pressed this soon takes the last one's place
	FirstChapter  = "Welcome"
	leastChapters = 3 // what YouTube asks for
	leastSeconds  = 10
)

// Problem is an error in words for the person.
type Problem string

func (p Problem) Error() string { return string(p) }

type Person struct {
	Name    string `json:"name"`
	Channel int    `json:"channel"` // which input of the device. People can share one
	Camera  string `json:"camera"`  // Multicam's id for it, "" for none
}

// Setup is what the person chooses, remembered for the next one.
type Setup struct {
	Name      string   `json:"name"`
	Device    string   `json:"device"`
	People    []Person `json:"people"`
	Wide      string   `json:"wide"` // the camera of the whole room
	Questions []string `json:"questions"`
	Chapters  bool     `json:"chapters"`
	Sound     bool     `json:"sound"` // make the sound-only version
	Music     bool     `json:"music"`
}

// File is one person's sound of one take, as PiPrompter tells it.
type File struct {
	Name    string  `json:"name"`
	File    string  `json:"file"` // in the podcast's folder
	Seconds float64 `json:"seconds"`
	Started float64 `json:"started"` // seconds since 1970
	Problem string  `json:"problem"`
}

type Take struct {
	Start int64  `json:"start"` // ms since 1970
	End   int64  `json:"end,omitempty"`
	Files []File `json:"files"`
}

// Mark is where a chapter begins.
type Mark struct {
	At       int64  `json:"at"` // ms since 1970
	Name     string `json:"name"`
	Question bool   `json:"question,omitempty"` // it came from pressing one
}

// Show is one podcast, as it is kept in its file.
type Show struct {
	Version int    `json:"version"`
	Setup   Setup  `json:"setup"`
	Phase   string `json:"phase"`
	Folder  string `json:"folder,omitempty"`
	Takes   []Take `json:"takes"`
	Marks   []Mark `json:"marks"`
	At      int    `json:"at"`                // the question that is on now, -1 before the first
	Cameras bool   `json:"cameras,omitempty"` // Multicam's recorded as well
	Rolling bool   `json:"rolling,omitempty"` // and are to be stopped
	Synced  bool   `json:"synced,omitempty"`
	Made    string `json:"made,omitempty"`     // the sound-only version's file
	MadeOf  string `json:"made_of,omitempty"`  // what it was made of (Mix.Of)
	Seconds int    `json:"made_len,omitempty"` // how long it is
}

// Mics is each microphone once, as PiPrompter knows them: those who share one are one there, by all their names. Who of them
// talks can't be heard, so the camera is the room's, or else the first that one of them has.
func (s Setup) Mics() []Person {
	mics, names := []Person{}, [][]string{}
	for _, p := range s.People {
		i := slices.IndexFunc(mics, func(m Person) bool { return m.Channel == p.Channel })
		if i < 0 {
			mics, names = append(mics, p), append(names, []string{p.Name})
			continue
		}
		names[i] = append(names[i], p.Name)
		mics[i].Camera = cmp.Or(s.Wide, mics[i].Camera, p.Camera)
	}
	for i, all := range names {
		if last := len(all) - 1; last > 0 {
			mics[i].Name = strings.Join(all[:last], ", ") + " and " + all[last]
		}
	}
	return mics
}

func Tidy(s string, most int) string {
	s = strings.Join(strings.FieldsFunc(s, func(c rune) bool { return c <= ' ' || c == 0x7f }), " ")
	if c := []rune(s); len(c) > most {
		s = strings.TrimSpace(string(c[:most]))
	}
	return s
}

// Choose takes a new set-up. While it records, the microphones stay as they are.
func (s *Show) Choose(n Setup) error {
	n.Name, n.Device = Tidy(n.Name, 80), strings.TrimSpace(n.Device)
	if len(n.People) == 0 || len(n.People) > MostPeople {
		return Problem(fmt.Sprintf("There can be from 1 to %d people.", MostPeople))
	}
	n.People = slices.Clone(n.People)
	for i := range n.People {
		p := &n.People[i]
		p.Name = cmp.Or(Tidy(p.Name, 40), fmt.Sprintf("Person %d", i+1))
		if p.Channel < 1 || p.Channel > 64 {
			return Problem("Choose a microphone for " + p.Name + ".")
		}
	}
	qs := []string{}
	for _, q := range n.Questions {
		if q = Tidy(q, maxText); q != "" && len(qs) < maxQuestions {
			qs = append(qs, q)
		}
	}
	n.Questions = qs
	if s.Phase == Recording {
		was := s.Setup
		if n.Device != was.Device || !slices.EqualFunc(n.People, was.People, func(a, b Person) bool { return a.Channel == b.Channel }) {
			return Problem("Stop recording before you change the microphones.")
		}
	}
	on := ""
	if s.At >= 0 && s.At < len(s.Setup.Questions) {
		on = s.Setup.Questions[s.At]
	}
	s.Setup, s.At = n, slices.Index(n.Questions, on)
	return nil
}

func (s *Show) Begin(now int64) {
	s.Takes, s.Phase = append(s.Takes, Take{Start: now, Files: []File{}}), Recording
	name := FirstChapter
	if len(s.Takes) > 1 {
		name = fmt.Sprintf("Part %d", len(s.Takes))
	}
	if s.At >= 0 && s.At < len(s.Setup.Questions) {
		name = s.Setup.Questions[s.At]
	}
	s.mark(Mark{At: now, Name: name})
}

func (s *Show) End(now int64, files []File) {
	if s.Phase != Recording {
		return
	}
	t := &s.Takes[len(s.Takes)-1]
	t.End, s.Phase = now, Over
	t.Files = append(t.Files, files...)
}

func (s *Show) mark(m Mark) {
	if s.Setup.Chapters && len(s.Marks) < maxMarks {
		s.Marks = append(s.Marks, m)
	}
}

// Ask goes to a question. While it records, that also begins a chapter.
func (s *Show) Ask(i int, now int64) {
	if i < 0 || i >= len(s.Setup.Questions) || i == s.At {
		return
	}
	s.At = i
	if s.Phase != Recording {
		return
	}
	if n := len(s.Marks); n > 0 && s.Marks[n-1].Question && now-s.Marks[n-1].At < changedMind {
		s.Marks[n-1].Name = s.Setup.Questions[i]
		return
	}
	s.mark(Mark{At: now, Name: s.Setup.Questions[i], Question: true})
}

func (s *Show) Mark(now int64) error {
	if s.Phase != Recording {
		return Problem("Chapters are marked while it records.")
	}
	s.mark(Mark{At: now, Name: fmt.Sprintf("Chapter %d", len(s.Marks)+1)})
	return nil
}

// Rename names a chapter. One with no name is taken out, but for the first: a list of chapters has to begin at the beginning.
func (s *Show) Rename(i int, name string) error {
	if i < 0 || i >= len(s.Marks) {
		return Problem("That chapter isn’t there any more.")
	}
	if name = Tidy(name, 100); name != "" {
		s.Marks[i].Name = name
	} else if i > 0 {
		s.Marks = slices.Delete(s.Marks, i, i+1)
	} else {
		return Problem("The first chapter needs a name.")
	}
	return nil
}

// span is when a take's sound began, in seconds since 1970, and how long it is.
func (t Take) span() (began, long float64) {
	began, end := float64(t.Start)/1000, float64(max(t.End, t.Start))/1000
	some := false
	for _, f := range t.Files {
		if f.Started > 0 && f.Seconds > 0 {
			if !some {
				began, end, some = f.Started, f.Started+f.Seconds, true
			}
			began, end = min(began, f.Started), max(end, f.Started+f.Seconds)
		}
	}
	return began, end - began
}

// Length is of all the takes, one after another, in seconds.
func (s *Show) Length() float64 {
	all := 0.0
	for _, t := range s.Takes {
		_, long := t.span()
		all += long
	}
	return all
}

type Chapter struct {
	At   float64 `json:"at"` // seconds from the start, with the takes one after another
	Name string  `json:"name"`
}

// Chapters are the marks in order, each at its place in the whole podcast.
func (s *Show) Chapters() []Chapter {
	out := []Chapter{}
	for _, m := range s.Marks {
		at, before := 0.0, 0.0
		for _, t := range s.Takes {
			began, long := t.span()
			if m.At >= t.Start {
				at = before + max(0, float64(m.At)/1000-began)
				if t.End > 0 {
					at = min(at, before+long)
				}
			}
			before += long
		}
		out = append(out, Chapter{at, m.Name})
	}
	if len(out) > 0 {
		out[0].At = 0
	}
	return out
}

func clock(seconds float64) string {
	s := int(seconds)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// YouTube is the chapters as its description wants them, and why it won't take them, if it won't.
func (s *Show) YouTube() (text, problem string) {
	var b strings.Builder
	list := s.Chapters()
	if len(list) < leastChapters {
		problem = fmt.Sprintf("YouTube only shows chapters when there are at least %d.", leastChapters)
	}
	for i, c := range list {
		fmt.Fprintf(&b, "%s %s\n", clock(c.At), c.Name)
		next := s.Length()
		if i+1 < len(list) {
			next = list[i+1].At
		}
		if int(next)-int(c.At) < leastSeconds && problem == "" {
			problem = fmt.Sprintf("YouTube wants every chapter to be at least %d seconds long. “%s” is shorter.", leastSeconds, c.Name)
		}
	}
	return b.String(), problem
}

type Part struct {
	File string  `json:"file"`
	At   float64 `json:"at"`
	Who  string  `json:"who"`
}

// Mix is what PiPrompter makes the sound-only version from.
type Mix struct {
	Folder   string    `json:"folder"`
	Name     string    `json:"name"`
	Files    []Part    `json:"files"`
	Chapters []Chapter `json:"chapters"`
	Intro    string    `json:"intro,omitempty"`
	Outro    string    `json:"outro,omitempty"`
}

func (s *Show) Mix(music string) Mix {
	m := Mix{Folder: s.Folder, Name: cmp.Or(s.Setup.Name, "Podcast"), Files: []Part{}, Chapters: []Chapter{}}
	before := 0.0
	for _, t := range s.Takes {
		began, long := t.span()
		for _, f := range t.Files {
			if f.Started > 0 && f.Seconds > 0 {
				m.Files = append(m.Files, Part{f.File, before + f.Started - began, f.Name})
			}
		}
		before += long
	}
	if s.Setup.Chapters {
		m.Chapters = s.Chapters()
	}
	if s.Setup.Music {
		m.Intro, m.Outro = music, music
	}
	return m
}

// Of tells one mix from another, to know when the one that was made is out of date.
func (m Mix) Of() string {
	b, _ := json.Marshal(m)
	h := fnv.New64a()
	h.Write(b)
	return fmt.Sprintf("%016x", h.Sum64())
}
