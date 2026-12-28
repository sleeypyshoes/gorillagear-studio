// Package interview runs a talk with one guest who joins by a link: who is
// there, the questions, passing each side what it needs to call the other,
// and the recordings each side makes and sends in as it goes.
//
// The picture and sound of the call go straight between the two browsers. The
// guest is only ever told what guestView holds, and the questions aren't in it.
package interview

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// How far an interview has got.
const (
	Invited   = "invited"   // nobody has come yet
	Knocking  = "knocking"  // the guest has agreed and is waiting to be let in
	Talking   = "talking"   // in the call
	Recording = "recording" // and being recorded
	Over      = "over"      // the call is done: what is left is sent in
)

const (
	linkFor      = 24 * time.Hour     // how long a link works that nobody uses
	sendFor      = 7 * 24 * time.Hour // and one whose guest still has something to send
	hold         = 10 * time.Second   // how long a page's question waits for news
	awayAfter    = 6 * time.Second    // a page that hasn't asked for this long isn't there
	maxQuestions = 100
	maxText      = 300
	maxMessage   = 140 // it has to be read at a glance
	maxTakes     = 50
	maxMail      = 200
	maxLetter    = 64 << 10
)

// Problem is an error in words for the person.
type Problem string

func (p Problem) Error() string { return string(p) }

const (
	ErrNone     = Problem("There’s no interview now.")
	ErrNotYours = Problem("This link isn’t letting you in at the moment.")
)

// Way is how the guest gets here.
type Way string

const (
	ByWiFi  Way = "wifi" // on the same network
	ByPoint Way = "own"  // from anywhere, by the person's own meeting point (internal/meet)
	ByLink  Way = "link" // from anywhere, by VDO.Ninja, which introduces their page to the call screen (web/interview-far.js)
)

type Take struct {
	Start int64 `json:"start"`
	End   int64 `json:"end,omitempty"`
	Guest bool  `json:"guest"` // the guest was there, so there is a recording of theirs to wait for
}

type Consent struct {
	Name string `json:"name"`
	At   int64  `json:"at"`
	To   string `json:"to"` // the words they agreed to
}

// Talk is one interview, as it is kept in its file.
type Talk struct {
	Version    int      `json:"version"`
	Key        string   `json:"key"`             // in the link
	Token      string   `json:"token,omitempty"` // of the browser that joined
	HostKey    string   `json:"host_key"`        // lets the host's end in by the same door, from a device that isn't this machine
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Guest      string   `json:"guest,omitempty"`
	Headphones bool     `json:"headphones,omitempty"`
	Port       int      `json:"port"`
	Used       int64    `json:"used"`
	Phase      string   `json:"phase"`
	Takes      []Take   `json:"takes"`
	Stopped    bool     `json:"stopped,omitempty"` // the guest stopped being recorded in this take
	Questions  []string `json:"questions"`
	At         int      `json:"at"`                // the question that is on now
	Message    string   `json:"message,omitempty"` // from the producer, on the call screen until it is dealt with
	Consent    *Consent `json:"consent,omitempty"`
	Folder     string   `json:"folder,omitempty"`
	Pieces     []*Piece `json:"recordings"`
	Cameras    bool     `json:"cameras,omitempty"` // Multicam's cameras recorded as well
	Filmed     []string `json:"filmed,omitempty"`  // what those cameras are called
	Synced     bool     `json:"synced,omitempty"`  // AnySync was asked to line it up
	Away       bool     `json:"away,omitempty"`    // the guest can be anywhere
	Way        Way      `json:"way,omitempty"`     // and which way they come. "" is from before there were three
	For        string   `json:"for,omitempty"`     // who the link is for, as the host calls them
}

type letter struct {
	N    int             `json:"n"`
	From string          `json:"from"`
	Data json.RawMessage `json:"data"`
	to   string
}

// seat is one side of the call: the page that is open there now.
type seat struct {
	page    string
	asking  int
	seen    time.Time
	letters []letter
	health  Health // as that page last said
	told    time.Time
}

func (s *seat) here(now time.Time) bool {
	return s.page != "" && (s.asking > 0 || now.Sub(s.seen) < awayAfter)
}

// Room holds the one interview there can be at a time.
type Room struct {
	Dir   string                      // for what is remembered
	Roots func() []string             // where shoots are kept
	Free  func(string) (uint64, bool) // bytes left on a folder's drive
	Now   func() time.Time

	mu     sync.Mutex
	talk   *Talk
	host   seat
	guest  seat
	n      int           // of the last letter
	turn   int           // goes up with every change
	news   chan struct{} // closed at the next change
	writes sync.Mutex    // held while a piece is put on the drive
	told   string        // what shoot.json was last given
}

func (r *Room) path() string { return filepath.Join(r.Dir, "interview.json") }

// Open brings back the interview from before a restart.
func (r *Room) Open() {
	r.news, r.n = make(chan struct{}), int(r.now().Unix()) // higher than any page has read
	f, err := os.Open(r.path())
	if err != nil {
		return
	}
	defer f.Close()
	var t Talk
	if err := suite.ReadJSON(f, &t); err != nil || t.Version != 1 || t.Key == "" {
		log.Print("interview.json can't be used, so there is no interview")
		return
	}
	if t.HostKey == "" { // from before there was one
		t.HostKey = rand.Text()
	}
	r.talk = &t
}

// changed saves and wakes every page that waits for news. The lock is held.
func (r *Room) changed() error {
	r.turn++
	close(r.news)
	r.news = make(chan struct{})
	r.index()
	return r.save()
}

func (r *Room) save() error {
	if r.talk == nil {
		if err := os.Remove(r.path()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	return suite.WriteJSON(r.path(), r.talk)
}

func (r *Room) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func tidy(s string, most int) string {
	s = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f {
			return ' '
		}
		return c
	}, s)), " ")
	if c := []rune(s); len(c) > most {
		s = strings.TrimSpace(string(c[:most]))
	}
	return s
}

func questions(from []string) []string {
	out := []string{}
	for _, q := range from {
		if q = tidy(q, maxText); q != "" && len(out) < maxQuestions {
			out = append(out, q)
		}
	}
	return out
}

// Invite starts a new interview. One that still waits for something is only
// let go of if the person says so.
func (r *Room) Invite(name, host, guest string, ask []string, port int, letGo bool, way Way) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, host = tidy(name, 80), tidy(host, 60)
	if name == "" {
		return Problem("Give the interview a name first.")
	}
	if host == "" {
		return Problem("Say who the guest will be talking to.")
	}
	if r.root() == "" {
		return Problem("Studio doesn’t know where your shoots are kept yet. Add the folder in Settings first.")
	}
	if t := r.talk; t != nil && !letGo {
		if t.Phase != Over && t.Phase != Invited {
			return Problem("There’s an interview on now. End it first.")
		}
		if r.waiting() > 0 {
			return Problem("The last guest’s recording is still being sent. Wait for it, or finish without the rest.")
		}
	}
	r.finishAll()
	r.index()
	r.host, r.guest = seat{page: r.host.page, asking: r.host.asking, seen: r.host.seen}, seat{}
	r.talk = &Talk{Version: 1, Key: rand.Text()[:20], HostKey: rand.Text(), Name: name, Host: host, Port: port, Used: r.now().UnixMilli(), Phase: Invited, Away: way != ByWiFi, Way: way, For: tidy(guest, 60),
		Takes: []Take{}, Questions: questions(ask), Pieces: []*Piece{}}
	return r.changed()
}

func (r *Room) root() string {
	for _, f := range r.Roots() {
		if suite.Exists(f) {
			return f
		}
	}
	return ""
}

// Do is what the host's side can ask for.
type Do struct {
	Do        string   `json:"do"`
	At        int      `json:"at"`
	Questions []string `json:"questions"`
	Text      string   `json:"text"`
	Guest     string   `json:"guest"` // who to let in, for one that names them: nobody else gets in by it
}

func (r *Room) Do(d Do) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.talk
	if t == nil {
		return ErrNone
	}
	now := r.now()
	switch d.Do {
	case "letin":
		if t.Phase != Knocking {
			return Problem("Nobody is waiting to come in.")
		}
		if d.Guest != "" && !strings.EqualFold(strings.TrimSpace(d.Guest), t.Guest) {
			return Problem("It’s " + t.Guest + " who is waiting, not " + tidy(d.Guest, 60) + ".")
		}
		t.Phase = Talking
	case "refuse":
		if t.Phase != Knocking {
			return Problem("Nobody is waiting to come in.")
		}
		if len(t.Takes) > 0 { // their recordings come in by that place
			return Problem("They’ve been recorded, so their page has to stay. End the interview instead.")
		}
		t.Phase, t.Token, t.Guest, t.Consent, r.guest = Invited, "", "", nil, seat{}
	case "remove": // back to waiting outside, from where they can be let in again
		if t.Phase != Talking && t.Phase != Recording {
			return Problem("Nobody is in the call.")
		}
		r.stop(now)
		t.Phase, t.Message = Knocking, ""
	case "record":
		switch {
		case t.Phase == Recording:
			return nil
		case t.Phase != Talking:
			return Problem("Let your guest in first.")
		case !r.host.here(now):
			return Problem("Open the call screen first. It’s what records your side.")
		case !r.guest.here(now):
			return Problem("Your guest’s page isn’t answering. Wait for them to come back.")
		case len(t.Takes) >= maxTakes:
			return Problem("That’s as many recordings as one interview can hold.")
		}
		if err := r.folder(now); err != nil {
			return err
		}
		t.Phase, t.Stopped = Recording, false
		t.Takes = append(t.Takes, Take{Start: now.UnixMilli(), Guest: true})
	case "stop":
		r.stop(now)
	case "end":
		if t.Phase != Talking && t.Phase != Recording && (t.Phase != Knocking || len(t.Takes) == 0) {
			return Problem("The call hasn’t begun.")
		}
		r.stop(now)
		t.Phase, t.Used, t.Message = Over, now.UnixMilli(), ""
	case "finish": // without what hasn't come
		if t.Phase != Over {
			return Problem("End the interview first.")
		}
		r.finishAll()
		for i := range t.Takes {
			t.Takes[i].Guest = false
		}
	case "close":
		if t.Phase == Recording || t.Phase == Talking || t.Phase == Knocking || r.waiting() > 0 {
			return Problem("There’s an interview on now. End it first.")
		}
		r.talk, r.guest = nil, seat{}
	case "question":
		if d.At >= 0 && d.At < len(t.Questions) {
			t.At = d.At
		} else if t.Message == "" {
			return nil // already at the first or the last
		}
		t.Message = "" // going on is how the host says it was read
	case "message": // with no text it is taken off
		if t.Phase != Talking && t.Phase != Recording {
			return Problem("The call hasn’t begun.")
		}
		t.Message = tidy(d.Text, maxMessage)
	case "questions":
		on := ""
		if t.At < len(t.Questions) {
			on = t.Questions[t.At]
		}
		t.Questions = questions(d.Questions)
		if i := slices.Index(t.Questions, on); i >= 0 {
			t.At = i
		}
		t.At = max(0, min(t.At, len(t.Questions)-1))
	default:
		return Problem("That wasn’t understood.")
	}
	return r.changed()
}

func (r *Room) stop(now time.Time) {
	if t := r.talk; t.Phase == Recording {
		t.Takes[len(t.Takes)-1].End, t.Phase = now.UnixMilli(), Talking
	}
}

// Note keeps something the hub did for this interview.
func (r *Room) Note(change func(*Talk)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil {
		return ErrNone
	}
	change(r.talk)
	return r.changed()
}

const badInName = `<>:"/\|?*.`

// NewFolder makes a place among the shoots for a recording with that name, begun now.
func NewFolder(root, name string, now time.Time, space func(string) (uint64, bool)) (string, error) {
	if root == "" {
		return "", Problem("The folder for your shoots isn’t there. Is its drive plugged in?")
	}
	if free, ok := space(root); ok && free < leastFree {
		return "", Problem("There’s less than 2 GB left where your shoots are kept. Make some room first.")
	}
	name = strings.Map(func(c rune) rune {
		if strings.ContainsRune(badInName, c) {
			return ' '
		}
		return c
	}, name)
	base := strings.TrimSpace(now.Format("2006-01-02 1504 ") + strings.Join(strings.Fields(name), " "))
	for i := 1; i < 100; i++ {
		dir := filepath.Join(root, base)
		if i > 1 {
			dir += fmt.Sprintf(" (%d)", i)
		}
		err := os.Mkdir(dir, 0o755)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			log.Print(err)
			return "", Problem("A folder for the recording couldn’t be made where your shoots are kept.")
		}
		return dir, nil
	}
	return "", Problem("There are too many recordings with that name today.")
}

// folder makes the interview's place among the shoots, once.
func (r *Room) folder(now time.Time) error {
	t := r.talk
	if t.Folder != "" && suite.Exists(t.Folder) {
		return nil
	}
	dir, err := NewFolder(r.root(), t.Name, now, r.Free)
	if err != nil {
		return err
	}
	t.Folder = dir
	if c := t.Consent; c != nil {
		said := fmt.Sprintf("%s agreed on %s:\n\n%s\n", c.Name, time.UnixMilli(c.At).Format("2 January 2006 at 15:04"), c.To)
		if err := os.WriteFile(filepath.Join(dir, "Consent.txt"), []byte(said), 0o644); err != nil {
			return Problem("Your guest’s consent couldn’t be saved, so nothing was recorded.")
		}
	}
	return nil
}

func (t *Talk) id() string {
	sum := sha256.Sum256([]byte("interview " + t.Key))
	return hex.EncodeToString(sum[:6])
}

// Words are what the guest agrees to.
func (t *Talk) Words() string {
	return fmt.Sprintf("I agree to be recorded for “%s”. My picture and voice are saved on this device, then sent to %s. %s also keeps a copy of the call’s sound as it happens.", t.Name, t.Host, t.Host)
}

// ---- The guest's side

// Live says whether the door for guests has to be open, and on which port.
func (r *Room) Live() (port int, open bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.talk
	if t == nil {
		return 0, false
	}
	lasts := linkFor
	if t.Phase == Over {
		if r.waiting() == 0 && !r.guest.here(r.now()) {
			return 0, false
		}
		lasts = sendFor
	}
	return t.Port, r.now().Sub(time.UnixMilli(t.Used)) < lasts
}

// Comes says which way the guest comes, "" when there is no interview.
func (r *Room) Comes() Way {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil {
		return ""
	}
	return r.talk.way()
}

func (t *Talk) way() Way {
	if t.Way == "" && t.Away {
		return ByPoint
	} else if t.Way == "" {
		return ByWiFi
	}
	return t.Way
}

// Knows says whether a link is this interview's.
func (r *Room) Knows(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.known(key)
}

func (r *Room) SetPort(port int) error { return r.Note(func(t *Talk) { t.Port = port }) }

// known finds the interview by its link. The lock is held.
func (r *Room) known(key string) bool { return r.talk != nil && same(key, r.talk.Key) }

// Welcome is what a link shows before anyone joins.
type Welcome struct {
	Name  string `json:"name"`
	Host  string `json:"host"`
	Words string `json:"words"`
	Taken bool   `json:"taken"` // by another browser
	Mine  bool   `json:"mine"`  // by this one
	Over  bool   `json:"over"`
	Guest string `json:"guest,omitempty"` // only to the one who gave it
	Away  bool   `json:"away"`            // not on the same network: recordings go straight across to the call screen
}

func (r *Room) Welcome(key, token string) (Welcome, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.known(key) {
		return Welcome{}, ErrNone
	}
	t := r.talk
	w := Welcome{Name: t.Name, Host: t.Host, Words: t.Words(), Over: t.Phase == Over, Away: t.Away, Mine: t.Token != "" && same(token, t.Token)}
	w.Taken = t.Token != "" && !w.Mine
	if w.Mine {
		w.Guest = t.Guest
	}
	return w, nil
}

// Join is the guest, having agreed. The token it gives is what their browser
// shows from then on: a link that is passed on lets nobody else in.
func (r *Room) Join(key, name string, agreed, headphones bool) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.known(key) {
		return "", ErrNone
	}
	t := r.talk
	if name = tidy(name, 60); name == "" {
		return "", Problem("Type your name first.")
	}
	if !agreed {
		return "", Problem("Tick the box first, if you agree.")
	}
	if t.Phase != Invited || t.Token != "" {
		return "", ErrNotYours
	}
	t.Token, t.Guest, t.Headphones, t.Phase = rand.Text(), name, headphones, Knocking
	t.Consent = &Consent{Name: name, At: r.now().UnixMilli(), To: t.Words()}
	t.Used = r.now().UnixMilli()
	return t.Token, r.changed()
}

func (r *Room) mine(key, token string) bool {
	return r.known(key) && r.talk.Token != "" && same(token, r.talk.Token)
}

// Mine says whether this is the browser that joined.
func (r *Room) Mine(key, token string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mine(key, token)
}

// Hosts says whether this key is the host's.
func (r *Room) Hosts(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.talk != nil && r.talk.HostKey != "" && same(key, r.talk.HostKey)
}

// StopMine is the guest's own button: they are recorded no more in this take.
func (r *Room) StopMine() error {
	return r.Note(func(t *Talk) {
		if t.Phase == Recording {
			t.Stopped = true
		}
	})
}

// ---- What the pages are told

// Side is one end of the call.
type Side bool

const (
	HostSide  Side = true
	GuestSide Side = false
)

func (r *Room) seats(s Side) (mine, theirs *seat) {
	if s == HostSide {
		return &r.host, &r.guest
	}
	return &r.guest, &r.host
}

// News is what each page of the call waits for.
type News struct {
	ID      string   `json:"id"` // which interview this is, though not how to get in
	Turn    int      `json:"turn"`
	Now     int64    `json:"now"` // by this machine's clock
	Phase   string   `json:"phase"`
	Take    int      `json:"take"`
	Since   int64    `json:"since,omitempty"` // when this take began
	Stopped bool     `json:"stopped"`         // the guest stopped being recorded
	Name    string   `json:"name"`
	Host    string   `json:"host"`
	Guest   string   `json:"guest"`
	Peer    string   `json:"peer"`             // the page at the other end, "" when it isn't there
	Across  string   `json:"across,omitempty"` // the page at the other end that recordings go straight to or from, for a guest from away
	Moved   bool     `json:"moved"`
	Letters []letter `json:"letters"`

	// Only for the host's side.
	Questions []string `json:"questions,omitempty"`
	At        int      `json:"at"`
	Message   string   `json:"message,omitempty"`
	Sending   []*Piece `json:"sending,omitempty"`
	Waiting   int      `json:"waiting"` // recordings that haven't all come
	Away      bool     `json:"away"`
	Filmed    []string `json:"filmed,omitempty"` // Multicam's cameras that record as well
	Folder    string   `json:"folder,omitempty"` // what the interview's folder is called
}

// Sit takes a side's place for a page that has just opened. An older one there is told it has moved.
func (r *Room) Sit(s Side, page string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil && s == GuestSide {
		return ErrNone
	}
	mine, _ := r.seats(s)
	*mine = seat{page: tidy(page, 40), seen: r.now()}
	return r.changed()
}

// Wait answers with the news once there is any since that turn, or after a while.
func (r *Room) Wait(ctx context.Context, s Side, page string, since, read int) (News, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	mine, theirs := r.seats(s)
	if mine.page == "" && page != "" && r.talk != nil { // Studio was started again meanwhile
		*mine = seat{page: tidy(page, 40)}
	}
	if page != mine.page || page == "" {
		return News{Moved: true, Letters: []letter{}}, nil
	}
	mine.letters = slices.DeleteFunc(mine.letters, func(l letter) bool { return l.N <= read })
	came := !mine.here(r.now())
	mine.asking++
	if came { // the other end hears that this page is back
		r.turn++
		close(r.news)
		r.news = make(chan struct{})
		since = -1
	}
	defer func() {
		if mine, _ := r.seats(s); mine.page == page {
			mine.asking, mine.seen = max(0, mine.asking-1), r.now()
		}
	}()
	end := time.NewTimer(hold)
	defer end.Stop()
	look := time.NewTicker(time.Second) // a page that goes away doesn't say so
	defer look.Stop()
	there := theirs.here(r.now())
	for waiting := true; waiting && r.turn == since && theirs.here(r.now()) == there; {
		news := r.news
		r.mu.Unlock()
		select {
		case <-news:
		case <-look.C:
		case <-end.C:
			waiting = false
		case <-ctx.Done():
			waiting = false
		}
		r.mu.Lock()
	}
	return r.tell(s, page), nil
}

func (r *Room) tell(s Side, page string) News {
	mine, theirs := r.seats(s)
	n := News{Turn: r.turn, Now: r.now().UnixMilli(), Moved: mine.page != page, Letters: []letter{}}
	t := r.talk
	if t == nil || n.Moved {
		return n
	}
	n.ID, n.Phase, n.Take, n.Name, n.Host, n.Guest, n.Stopped = t.id(), t.Phase, len(t.Takes), t.Name, t.Host, t.Guest, t.Stopped
	if t.Phase == Recording {
		n.Since = t.Takes[len(t.Takes)-1].Start
	}
	if (t.Phase == Talking || t.Phase == Recording) && theirs.here(r.now()) {
		n.Peer = theirs.page
	}
	if t.across() && theirs.here(r.now()) {
		n.Across = theirs.page
	}
	for _, l := range mine.letters {
		if l.to == page {
			n.Letters = append(n.Letters, l)
		}
	}
	if s == HostSide {
		n.Questions, n.At, n.Message, n.Sending = t.Questions, t.At, t.Message, copies(t.Pieces)
		n.Waiting, n.Away, n.Filmed = r.waiting(), t.Away, t.Filmed
		if t.Folder != "" {
			n.Folder = filepath.Base(t.Folder)
		}
	}
	return n
}

// across says whether the two pages may find each other for the recordings, which goes on after the call.
func (t *Talk) across() bool {
	return t.Away && t.Token != "" && t.Phase != Invited && (t.Phase != Knocking || len(t.Takes) > 0)
}

// Post passes a letter to the other side's page: what the browsers need to find each other.
func (r *Room) Post(s Side, page, to string, data json.RawMessage) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil || r.talk.Phase != Talking && r.talk.Phase != Recording && !r.talk.across() {
		return ErrNotYours
	}
	mine, theirs := r.seats(s)
	if page != mine.page || to != theirs.page {
		return nil // for a page that has gone
	}
	if len(theirs.letters) >= maxMail || len(data) > maxLetter {
		return Problem("That’s too much at once.")
	}
	r.n++
	theirs.letters = append(theirs.letters, letter{N: r.n, From: page, Data: data, to: to})
	r.turn++
	close(r.news)
	r.news = make(chan struct{})
	return nil
}

// View is for Studio's own page.
type View struct {
	ID         string   `json:"id"`
	Phase      string   `json:"phase"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Guest      string   `json:"guest"`
	Headphones bool     `json:"headphones"`
	Here       bool     `json:"guest_here"`
	Screen     bool     `json:"screen"` // the call screen is open
	Takes      []Take   `json:"takes"`
	Stopped    bool     `json:"stopped"`
	Questions  []string `json:"questions"`
	At         int      `json:"at"`
	Message    string   `json:"message"`
	Sending    []*Piece `json:"recordings"`
	Waiting    int      `json:"waiting"` // recordings that haven't all come
	Cameras    bool     `json:"cameras"`
	Filmed     []string `json:"filmed,omitempty"`
	Synced     bool     `json:"synced"`
	Now        int64    `json:"now"`
	Seconds    int      `json:"seconds"`                // recorded so far, without the take that is going
	GuestIs    *Health  `json:"guest_health,omitempty"` // how that end is, if its page has said lately
	HostIs     *Health  `json:"host_health,omitempty"`

	Key     string `json:"-"`
	HostKey string `json:"-"`
	Port    int    `json:"-"`
	Folder  string `json:"-"`
	Away    bool   `json:"away"`
	Way     Way    `json:"way"`
	For     string `json:"for"`
	Until   int64  `json:"until"` // when the link stops working, if nobody uses it
}

// Look is nil when there is no interview.
func (r *Room) Look() *View {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, now := r.talk, r.now()
	if t == nil {
		return nil
	}
	return &View{ID: t.id(), Phase: t.Phase, Name: t.Name, Host: t.Host, Guest: t.Guest, Headphones: t.Headphones, Here: r.guest.here(now), Screen: r.host.here(now),
		Takes: slices.Clone(t.Takes), Stopped: t.Stopped, Questions: slices.Clone(t.Questions), At: t.At, Message: t.Message, Sending: copies(t.Pieces), Waiting: r.waiting(),
		Cameras: t.Cameras, Filmed: t.Filmed, Synced: t.Synced, Now: now.UnixMilli(), Key: t.Key, HostKey: t.HostKey, Port: t.Port, Folder: t.Folder, Away: t.Away,
		Way: t.way(), For: t.For, Until: t.Used + linkFor.Milliseconds(), Seconds: t.seconds(), GuestIs: r.guest.faring(now), HostIs: r.host.faring(now)}
}

// About is who is in the interview and what has come of each recording.
func (r *Room) About() *About {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil {
		return nil
	}
	a := r.talk.about()
	return &a
}

// ScreenOpen says whether the host's end of the call is there.
func (r *Room) ScreenOpen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.host.here(r.now())
}

// Busy says whether something would be lost if Studio closed now.
func (r *Room) Busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.talk != nil && r.talk.Phase == Recording
}
