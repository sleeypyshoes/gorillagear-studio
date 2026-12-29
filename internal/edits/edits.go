// Package edits keeps track of the edits: what has been done to each in the
// person's editing app, the videos that came out of it, and the words each one
// goes out with. It is all in one file in the shared folder. Nothing here talks
// to an editing app, and nothing here can publish anything.
package edits

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Where an edit is made. Studio can only run Premiere.
const (
	Premiere = "premiere"
	Resolve  = "resolve"
	FinalCut = "finalcut"
)

// Kinds of video.
const (
	Long  = "long"
	Short = "short"
)

// Steps of an edit, in the order they are usually done.
const (
	Cut       = "cut"
	Graphics  = "graphics"
	Sound     = "sound"
	Subtitles = "subtitles"
	Shorts    = "shorts"
)

var Steps = []string{Cut, Graphics, Sound, Subtitles, Shorts}

// How a step is getting on. Empty is not begun.
const (
	Now  = "now"
	Done = "done"
)

// How a video's file is getting on. Empty is not asked for.
const (
	Waiting = "waiting"
	Making  = "making"
	Made    = "made"
	Failed  = "failed"
)

// Places a video can go out to.
var Places = []string{"YouTube", "TikTok", "Instagram", "Facebook"}

const (
	mostEdits  = 100
	mostVideos = 60
	mostLog    = 1000    // lines of one edit
	logRoom    = 2 << 20 // bytes for every edit's lines: a file over 4 MB can't be read back
	mostTitle  = 100     // letters: YouTube's own
	mostWords  = 5000    // bytes: the same
	mostTags   = 500
	mostNote   = 120
)

// Problem is something the person can put right, in words for them.
type Problem string

func (p Problem) Error() string { return string(p) }

const errGone = Problem("That isn’t there any more.")

type Step struct {
	State string `json:"state,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Line is one thing that was done. With nobody's name, it was the person.
type Line struct {
	At   int64  `json:"at"`
	What string `json:"what"`
	By   string `json:"by,omitempty"`
}

// Lane is one track of a timeline, as pieces in seconds.
type Lane struct {
	Name   string       `json:"name"`
	Kind   string       `json:"kind"` // video, graphics or sound
	Pieces [][2]float64 `json:"pieces"`
}

// Post is what a video goes out with.
type Post struct {
	Title  string   `json:"title"`
	Words  string   `json:"words"`
	Tags   string   `json:"tags"`
	Places []string `json:"places"`
}

type Video struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Timeline string  `json:"timeline,omitempty"` // in Premiere
	Seconds  float64 `json:"seconds,omitempty"`
	Gone     bool    `json:"gone,omitempty"`  // its timeline isn't in the project any more
	Stale    bool    `json:"stale,omitempty"` // the person may have changed it, and the AI hasn't looked since
	Picture  int64   `json:"picture,omitempty"`

	Post     Post   `json:"post"`
	By       string `json:"by,omitempty"`   // the AI that wrote it
	Hand     bool   `json:"hand,omitempty"` // the person has put their own words in
	Approved int64  `json:"approved,omitempty"`

	XML     string `json:"xml,omitempty"`
	State   string `json:"state,omitempty"`
	Percent int    `json:"percent,omitempty"`
	Why     string `json:"why,omitempty"`
	File    string `json:"file,omitempty"`
	Old     bool   `json:"old,omitempty"` // the timeline has changed since its file was made
	Posted  int64  `json:"posted,omitempty"`

	Sending     string   `json:"sending,omitempty"` // to Postiz: waiting, making or failed
	SendPercent int      `json:"send_percent,omitempty"`
	SendWhy     string   `json:"send_why,omitempty"`
	Sent        int64    `json:"sent,omitempty"`
	SentTo      []string `json:"sent_to,omitempty"`
}

type Edit struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Project string          `json:"project,omitempty"` // Studio's
	App     string          `json:"app"`
	File    string          `json:"file,omitempty"`   // the editing app's project
	Helper  string          `json:"helper,omitempty"` // the connected AI, or nobody
	Named   string          `json:"named,omitempty"`  // and its name
	Started int64           `json:"started"`
	Last    int64           `json:"last,omitempty"` // when an AI last did something in it
	Paused  bool            `json:"paused,omitempty"`
	Ready   bool            `json:"ready,omitempty"`
	Steps   map[string]Step `json:"steps"`
	Log     []Line          `json:"log"`           // newest first
	Lanes   []Lane          `json:"lanes"`         // of the long video, when it was last looked at
	Videos  []Video         `json:"videos"`        // the long one first
	Off     []Video         `json:"off,omitempty"` // taken off the list, newest last, so that it can be put back
	Brought *Brought        `json:"brought,omitempty"`
}

// Brought is which of Studio's timeline files was last brought into the editing app, and as what there.
type Brought struct {
	File      string   `json:"file"` // its name, without the folder
	Made      int64    `json:"made"`
	Timelines []string `json:"timelines"`
	By        string   `json:"by,omitempty"`        // the AI that asked for it
	Subtitled []string `json:"subtitled,omitempty"` // the ones that came with a subtitle track
	Inside    []string `json:"inside,omitempty"`    // the ones where subtitles show from a timeline inside
}

type file struct {
	Version int    `json:"version"`
	Now     string `json:"now"` // the one on the page
	Edits   []Edit `json:"edits"`
}

// Store is the shared folder's edits.
type Store struct {
	path string
	now  func() time.Time

	mu   sync.Mutex
	kept file
	bad  bool // the file was made by a newer Studio, or is damaged: it is left alone
}

func Open(dir string) *Store {
	s := &Store{path: filepath.Join(dir, "edits.json"), now: time.Now, kept: file{Version: 1}}
	f, err := os.Open(s.path)
	if err != nil {
		return s
	}
	defer f.Close()
	var got file
	if err := suite.ReadJSON(f, &got); err != nil || got.Version != 1 {
		log.Print("edits.json can't be used, so the Editor page can't keep anything")
		s.bad = true
		return s
	}
	for i := range got.Edits {
		for j := range got.Edits[i].Videos {
			v := &got.Edits[i].Videos[j]
			if v.State == Waiting || v.State == Making {
				v.State, v.Why = Failed, "Studio was closed before it was made. Make it again."
			}
			if v.Sending == Waiting || v.Sending == Making {
				v.Sending, v.SendWhy = Failed, "Studio was closed before it was sent. Look in Postiz before you send it again."
			}
		}
	}
	s.kept = got
	return s
}

func (e Edit) copy() Edit {
	steps := map[string]Step{}
	for k, v := range e.Steps {
		steps[k] = v
	}
	e.Steps = steps
	e.Log, e.Lanes, e.Videos = append([]Line{}, e.Log...), append([]Lane{}, e.Lanes...), append([]Video{}, e.Videos...)
	e.Off = slices.Clone(e.Off)
	for i := range e.Videos {
		e.Videos[i].Post.Places = append([]string{}, e.Videos[i].Post.Places...)
	}
	return e
}

// Now is the edit on the page.
func (s *Store) Now() (Edit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(func(e Edit) bool { return e.ID == s.kept.Now })
}

func (s *Store) Get(id string) (Edit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(func(e Edit) bool { return e.ID == id })
}

// In is the edit of one project of the editing app. The one on the page comes first.
func (s *Store) In(path string) (Edit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if path == "" {
		return Edit{}, false
	}
	if e, ok := s.find(func(e Edit) bool { return e.ID == s.kept.Now && e.File == path }); ok {
		return e, true
	}
	return s.find(func(e Edit) bool { return e.File == path })
}

// Of is the edit of one of Studio's projects.
func (s *Store) Of(project string) (Edit, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(func(e Edit) bool { return project != "" && e.Project == project })
}

// Moved is for when a folder has another place or name now: what was in it is still found.
func (s *Store) Moved(from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	from, to = filepath.Clean(from), filepath.Clean(to)
	some := false
	swap := func(path *string) {
		if in, err := filepath.Rel(from, *path); *path != "" && err == nil && in != "." && filepath.IsLocal(in) {
			*path, some = filepath.Join(to, in), true
		}
	}
	f := s.kept
	f.Edits = slices.Clone(f.Edits)
	for i := range f.Edits {
		e := f.Edits[i].copy()
		swap(&e.File)
		for j := range e.Videos {
			swap(&e.Videos[j].File)
			swap(&e.Videos[j].XML)
		}
		f.Edits[i] = e
	}
	if !some {
		return nil
	}
	return s.save(f)
}

func (s *Store) find(is func(Edit) bool) (Edit, bool) {
	if i := slices.IndexFunc(s.kept.Edits, is); i >= 0 {
		return s.kept.Edits[i].copy(), true
	}
	return Edit{}, false
}

// Named is one line of the list of edits.
type Named struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Started int64  `json:"started"`
	Videos  int    `json:"videos"`
}

func (s *Store) List() []Named {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []Named{}
	for _, e := range s.kept.Edits {
		list = append(list, Named{e.ID, e.Name, e.Started, len(e.Videos)})
	}
	slices.SortStableFunc(list, func(a, b Named) int { return cmp.Compare(b.Started, a.Started) })
	return list
}

func (s *Store) save(f file) error {
	if s.bad {
		return Problem("edits.json in Studio’s folder can’t be read, so nothing can be kept here. Update Studio, or move that file away.")
	}
	f.Edits = shorter(f.Edits, logRoom)
	if err := suite.WriteJSON(s.path, f); err != nil {
		return err
	}
	s.kept = f
	return nil
}

// shorter leaves out the oldest lines of the longest logs, until they all fit.
func shorter(all []Edit, room int) []Edit {
	size := func(l []Line) (n int) {
		for _, x := range l {
			n += len(x.What) + len(x.By) + 100 // the rest of a line in the file
		}
		return n
	}
	sizes, total := make([]int, len(all)), 0
	for i, e := range all {
		sizes[i] = size(e.Log)
		total += sizes[i]
	}
	if total <= room {
		return all
	}
	all = slices.Clone(all)
	for total > room {
		i := slices.Index(sizes, slices.Max(sizes))
		all[i].Log = all[i].Log[:len(all[i].Log)*9/10]
		total -= sizes[i]
		sizes[i] = size(all[i].Log)
		total += sizes[i]
	}
	return all
}

func id() string { return strings.ToLower(rand.Text()[:12]) }

// Start puts an edit on the page: the one this project has already, with
// whatever was changed about it, or a new one.
func (s *Store) Start(n Edit) (Edit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n.Name = cut(n.Name, 80); n.Name == "" {
		return n, Problem("Choose what to edit first.")
	}
	if !slices.Contains([]string{Premiere, Resolve, FinalCut}, n.App) {
		return n, Problem("Choose where you edit first.")
	}
	f := s.kept
	f.Edits = slices.Clone(f.Edits)
	i := slices.IndexFunc(f.Edits, func(e Edit) bool {
		return n.Project != "" && e.Project == n.Project || n.Project == "" && n.File != "" && e.File == n.File
	})
	if i >= 0 {
		e := f.Edits[i].copy()
		e.App, e.Helper, e.Named, e.Paused = n.App, n.Helper, n.Named, false
		if n.File != "" {
			e.File = n.File
		}
		f.Edits[i] = e
	} else {
		n.ID, n.Started, n.Steps = id(), s.now().UnixMilli(), map[string]Step{}
		n.Log = []Line{{At: n.Started, What: "Started this edit"}}
		f.Edits = append(f.Edits, n)
		if over := len(f.Edits) - mostEdits; over > 0 {
			f.Edits = f.Edits[over:]
		}
		i = len(f.Edits) - 1
	}
	f.Now = f.Edits[i].ID
	return f.Edits[i].copy(), s.save(f)
}

// Show puts another edit on the page, or none.
func (s *Store) Show(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.find(func(e Edit) bool { return e.ID == id }); !ok && id != "" {
		return errGone
	}
	f := s.kept
	f.Now = id
	return s.save(f)
}

// Change saves what it did to an edit, unless it says no.
func (s *Store) Change(id string, do func(*Edit) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.kept.Edits, func(e Edit) bool { return e.ID == id })
	if i < 0 {
		return errGone
	}
	e := s.kept.Edits[i].copy()
	if err := do(&e); err != nil {
		return err
	}
	f := s.kept
	f.Edits = slices.Clone(f.Edits)
	f.Edits[i] = e
	return s.save(f)
}

// ---- What happens to an edit

// cut keeps so many letters of something, on one line.
func cut(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}

// Did notes one thing that was done.
func (e *Edit) Did(by, what string, at time.Time) {
	e.Log = append([]Line{{at.UnixMilli(), cut(what, 200), by}}, e.Log...)
	e.Log = e.Log[:min(len(e.Log), mostLog)]
}

// Work notes that an AI has got to a step. The one it was on is then done.
func (e *Edit) Work(step, state, note string, at time.Time) error {
	if !slices.Contains(Steps, step) {
		return Problem("The steps are " + strings.Join(Steps, ", ") + ".")
	}
	if state != Now && state != Done && state != "" {
		return Problem("A step is now or done.")
	}
	if state == Now {
		for k, v := range e.Steps {
			if k != step && v.State == Now {
				v.State = Done
				e.Steps[k] = v
			}
		}
		e.Ready = false
	}
	if note = cut(note, mostNote); note == "" {
		note = e.Steps[step].Note
	}
	e.Steps[step] = Step{state, note}
	e.Last = at.UnixMilli()
	return nil
}

// Finish says that the AI has done all it was asked to.
func (e *Edit) Finish() {
	for k, v := range e.Steps {
		if v.State == Now {
			v.State = Done
			e.Steps[k] = v
		}
	}
	e.Ready = true
}

func (e *Edit) video(is func(Video) bool) *Video {
	if i := slices.IndexFunc(e.Videos, is); i >= 0 {
		return &e.Videos[i]
	}
	return nil
}

func (e *Edit) Video(id string) *Video {
	return e.video(func(v Video) bool { return v.ID == id })
}

// On is the video made on a timeline.
func (e *Edit) On(timeline string) *Video {
	return e.video(func(v Video) bool { return timeline != "" && v.Timeline == timeline })
}

func (e *Edit) Long() *Video {
	return e.video(func(v Video) bool { return v.Kind == Long })
}

// Add puts a video on the list. There is one long one: another takes its
// place, and keeps the words that were written for it.
func (e *Edit) Add(kind, name, timeline string, seconds float64) (*Video, error) {
	if kind != Long && kind != Short {
		return nil, Problem("A video is long or short.")
	}
	if name = cut(name, 80); name == "" {
		return nil, Problem("Give it a name first.")
	}
	if v := e.On(timeline); v != nil {
		if v.Kind != kind {
			return nil, Problem("That timeline is on the list already.")
		}
		v.Name, v.Seconds, v.Gone = name, seconds, false
		return v, nil
	}
	if v := e.Long(); v != nil && kind == Long {
		v.Name, v.Timeline, v.Seconds, v.Gone, v.Picture, v.XML = name, timeline, seconds, false, 0, ""
		v.Changed()
		return v, nil
	}
	if len(e.Videos) >= mostVideos {
		return nil, Problem("There’s no room for another video.")
	}
	n := Video{ID: id(), Kind: kind, Name: name, Timeline: timeline, Seconds: seconds, Post: Post{Places: []string{"YouTube"}}}
	if kind == Long {
		e.Videos = append([]Video{n}, e.Videos...)
		return &e.Videos[0], nil
	}
	e.Videos = append(e.Videos, n)
	return &e.Videos[len(e.Videos)-1], nil
}

// Drop takes a video off the list. Its timeline and files stay.
func (e *Edit) Drop(id string) error {
	i := slices.IndexFunc(e.Videos, func(v Video) bool { return v.ID == id })
	if i < 0 {
		return errGone
	}
	e.Off = append(e.Off, e.Videos[i])
	e.Off = e.Off[max(0, len(e.Off)-mostOff):]
	e.Videos = slices.Delete(e.Videos, i, i+1)
	return nil
}

const mostOff = 20

// Back puts a video that was taken off on the list again, with its words, before another one or last.
func (e *Edit) Back(id, before string) error {
	i := slices.IndexFunc(e.Off, func(v Video) bool { return v.ID == id })
	if i < 0 {
		return errGone
	}
	v := e.Off[i]
	switch {
	case v.Kind == Long && e.Long() != nil:
		return Problem("There is another long one on the list now.")
	case e.On(v.Timeline) != nil:
		return Problem("That timeline is on the list already.")
	case len(e.Videos) >= mostVideos:
		return Problem("There’s no room for another video.")
	}
	if v.State == Waiting || v.State == Making { // nobody is making it any more
		v.State = ""
	}
	if v.Sending == Waiting || v.Sending == Making {
		v.Sending = ""
	}
	at := slices.IndexFunc(e.Videos, func(x Video) bool { return x.ID == before })
	if v.Kind == Long {
		at = 0
	} else if at < 0 {
		at = len(e.Videos)
	}
	e.Off, e.Videos = slices.Delete(e.Off, i, i+1), slices.Insert(e.Videos, at, v)
	return nil
}

var errInPremiere = Problem("That one is a timeline in Premiere. Change it there, and it follows here.")

// Rename is for a video that was put on the list by hand. The name of a timeline is read from Premiere.
func (e *Edit) Rename(id, name string) error {
	v := e.Video(id)
	if v == nil {
		return errGone
	} else if v.Timeline != "" {
		return errInPremiere
	} else if name = cut(name, 80); name == "" {
		return Problem("Give it a name first.")
	}
	v.Name = name
	return nil
}

// Another is a short with the same words, after the one it is made from. They aren't approved.
func (e *Edit) Another(of string) (*Video, error) {
	i := slices.IndexFunc(e.Videos, func(v Video) bool { return v.ID == of })
	if i < 0 {
		return nil, errGone
	} else if e.Videos[i].Timeline != "" {
		return nil, errInPremiere
	} else if len(e.Videos) >= mostVideos {
		return nil, Problem("There’s no room for another video.")
	}
	was := e.Videos[i]
	n := Video{ID: id(), Kind: Short, Name: cut(was.Name, 75) + " copy", Seconds: was.Seconds, Post: was.Post, By: was.By, Hand: was.Hand}
	n.Post.Places = slices.Clone(was.Post.Places)
	e.Videos = slices.Insert(e.Videos, i+1, n)
	return &e.Videos[i+1], nil
}

// Changed is for when the picture or sound of a video isn't what it was. What
// was approved was the old one.
func (v *Video) Changed() {
	v.Approved = 0
	v.Aged()
}

// Aged is for when the timeline isn't what its file was made of, or is being made of.
func (v *Video) Aged() { v.Old = v.File != "" || v.State == Making }

// Pause leaves the timelines to the person.
func (e *Edit) Pause(on bool) {
	e.Paused = on
	if !on {
		for i := range e.Videos {
			e.Videos[i].Stale = e.Videos[i].Timeline != ""
		}
	}
}

// Write puts words to a video. An AI's never go over the person's own, unless
// they asked it to. Whoever changes them, the post has to be approved again.
func (v *Video) Write(p Post, by string, replace bool) error {
	p.Title, p.Words, p.Tags = strings.Join(strings.Fields(p.Title), " "), strings.TrimSpace(strings.ReplaceAll(p.Words, "\r\n", "\n")), strings.Join(strings.Fields(p.Tags), " ")
	switch {
	case utf8.RuneCountInString(p.Title) > mostTitle:
		return Problem(fmt.Sprintf("The title can have %d letters at most.", mostTitle))
	case len(p.Words) > mostWords:
		return Problem("The description is too long. YouTube takes about 5,000 letters.")
	case len(p.Tags) > mostTags:
		return Problem("That’s too many hashtags.")
	}
	to := []string{}
	for _, place := range Places {
		if slices.Contains(p.Places, place) {
			to = append(to, place)
		}
	}
	if len(to) < len(p.Places) {
		return Problem("The places are " + strings.Join(Places, ", ") + ".")
	}
	p.Places = to
	old := v.Post
	same := old.Title == p.Title && old.Words == p.Words && old.Tags == p.Tags
	if same && slices.Equal(old.Places, p.Places) {
		return nil
	}
	if by != "" && v.Hand && !same && !replace {
		return Problem("The person has written this one themself.")
	}
	if by != "" {
		v.By = by
		v.Hand = v.Hand && same
	} else if !same {
		v.Hand = true
	}
	v.Post, v.Approved = p, 0
	return nil
}

// Approve is the person's yes to a post. Only ever theirs.
func (v *Video) Approve(yes bool, at time.Time) error {
	if !yes {
		v.Approved = 0
		return nil
	}
	switch {
	case v.Post.Title == "":
		return Problem("It needs a title first.")
	case len(v.Post.Places) == 0:
		return Problem("Choose where it goes first.")
	case slices.Contains(v.Post.Places, "YouTube") && strings.ContainsAny(v.Post.Title+v.Post.Words+v.Post.Tags, "<>"):
		return Problem("YouTube doesn’t take < or > in a title or description. Take them out first.")
	}
	v.Approved = at.UnixMilli()
	return nil
}
