package hub

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/rescue"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Rescue footage: getting lost clips back from a card, and repairing videos that won't play (internal/rescue). Studio does the
// work itself and goes on with no page open. A card is only ever read. One card and one video at a time.

const (
	rescueAt      = "/api/rescue"
	rescuedFolder = "Rescued"
	mostListed    = 400 // files and folders shown of one folder
	mostGood      = 12  // videos that a repair tries to learn from
	keepsFree     = 2 << 30

	busyRescuing = "Studio is rescuing footage. Try again once it has finished."
)

// Where a card is up to.
const (
	resIdle    = ""
	resLooking = "looking"
	resFound   = "found"
	resNothing = "nothing"
	resSaving  = "saving"
	resSaved   = "saved"
	resCopying = "copying"
)

type rescues struct {
	mu     sync.Mutex
	phase  string
	stop   context.CancelFunc // of what is being done now
	turn   int                // counts what was begun, so that one that was stopped changes nothing afterwards
	from   rescue.Drive
	card   rescue.Card
	found  rescue.Found
	done   int64
	all    int64
	clips  int // found, or saved, so far
	of     int
	wrong  string
	saved  *rescueSaved
	folder string // chosen for this one, or ""

	fix     string // the broken video that is being repaired
	fixStop context.CancelFunc
	fixTurn int
	fixDone int64
	fixAll  int64
	fixed   *rescueFixed

	drives  func() ([]rescue.Drive, bool) // replaced in tests
	cards   []rescue.Drive
	can     bool
	carded  time.Time
	looking sync.Mutex
}

func (s *rescues) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.phase == resLooking || s.phase == resSaving || s.phase == resCopying || s.fix != ""
}

type rescueCard struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Place string `json:"place"`
	Size  int64  `json:"size"`
	Opens bool   `json:"opens"`
	Kind  string `json:"camera"`
}

type rescueClip struct {
	N       int     `json:"n"`
	Time    string  `json:"time"` // by the clock, or "" if nothing says
	Seconds float64 `json:"seconds"`
	From    float64 `json:"from"`
	Bytes   int64   `json:"bytes"`
	Whole   bool    `json:"whole"`
	Camera  string  `json:"camera"`
	Film    bool    `json:"film"` // it can be shown already
}

type rescueDay struct {
	Day   string       `json:"day"` // 2026-12-28, or "" if nothing says
	Clips []rescueClip `json:"clips"`
}

type rescueSaved struct {
	Folder string   `json:"folder"`
	Where  string   `json:"where"` // the same in words
	Whole  int      `json:"whole"`
	Parts  int      `json:"parts"`
	Copies int      `json:"copies"`
	Wrong  int      `json:"wrong"` // clips with damaged frames
	Failed int      `json:"failed"`
	Second string   `json:"second"` // where the second copy is
	Bytes  int64    `json:"bytes"`
	files  []string // all of them
}

type rescueFixed struct {
	Name    string  `json:"name"`
	Problem string  `json:"problem,omitempty"`
	Empty   bool    `json:"empty,omitempty"`
	Folder  string  `json:"folder"`
	File    string  `json:"file"`
	Seconds float64 `json:"seconds"`
	Sound   bool    `json:"sound"`
	InStep  bool    `json:"in_step"`
	NoSound bool    `json:"no_sound"` // it has some, which couldn't be put back
	Used    string  `json:"used"`
	path    string
}

type rescuePage struct {
	Phase   string       `json:"phase"`
	Can     bool         `json:"can"` // cards can be read on this kind of machine
	Cards   []rescueCard `json:"cards"`
	Card    *rescueCard  `json:"card"`
	Done    int64        `json:"done"`
	All     int64        `json:"all"`
	Clips   int          `json:"clips"`
	Of      int          `json:"of"`
	Problem string       `json:"problem"`
	Days    []rescueDay  `json:"days"`
	Unknown int          `json:"unknown"` // starts of clips that couldn't be put together
	Bad     int          `json:"bad"`
	Where   string       `json:"where"` // where they would be saved
	Free    uint64       `json:"free"`
	Saved   *rescueSaved `json:"saved"`
	Fixing  string       `json:"fixing"`
	FixDone int64        `json:"fix_done"`
	FixAll  int64        `json:"fix_all"`
	Fixed   *rescueFixed `json:"fixed"`
	Rest    bool         `json:"rest"`   // the card is still open, for clips that were not saved
	Choose  bool         `json:"choose"` // files and folders can be chosen on this page: it is on the machine itself
	Folders bool         `json:"folders"`
	Machine string       `json:"machine"`
}

type rescueAsk struct {
	Do    string `json:"do"`
	Card  string `json:"card"`
	Path  string `json:"path"` // a file or folder
	Good  string `json:"good"`
	Clips []int  `json:"clips"`
	What  string `json:"what"`
}

func (h *Hub) rescueRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+rescueAt, func(w http.ResponseWriter, r *http.Request) { answer(w, h.rescuePage(r), nil) })
	mux.HandleFunc("GET "+rescueAt+"/film/{n}", h.rescueFilm)
	mux.HandleFunc("GET "+rescueAt+"/files", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.rescueFiles(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST "+rescueAt, func(w http.ResponseWriter, r *http.Request) {
		var ask rescueAsk
		var v any = struct{}{}
		err := body(r, &ask)
		if err == nil {
			v, err = h.rescueDo(r, ask)
		}
		answer(w, v, err)
	})
}

func (h *Hub) rescueDo(r *http.Request, ask rescueAsk) (any, error) {
	here, done := isLocal(r) && !h.onPhone(), struct{}{}
	if !here && (ask.Path != "" || ask.Good != "") {
		return nil, problem(http.StatusForbidden, "Choose files and folders on %s itself.", h.Machine)
	}
	switch ask.Do {
	case "look":
		return done, h.lookAtCard(ask.Card, ask.Path)
	case "stop":
		h.stopRescue()
		return done, nil
	case "again":
		return done, h.dropCard()
	case "back": // to the clips, if not all of them were saved
		h.rescue.mu.Lock()
		defer h.rescue.mu.Unlock()
		if h.rescue.phase != resSaved || h.rescue.card == nil {
			return nil, problem(http.StatusConflict, "Look at the card again first.")
		}
		h.rescue.phase, h.rescue.wrong = resFound, ""
		return done, nil
	case "folder":
		folder, err := cleanFolder(ask.Path)
		if err == nil {
			err = h.notOnTheCard(folder)
		}
		if err == nil {
			h.rescue.mu.Lock()
			h.rescue.folder = folder
			h.rescue.mu.Unlock()
		}
		return done, err
	case "save":
		return done, h.saveClips(ask.Clips)
	case "copy":
		return done, h.copyRescued(ask.Path)
	case "repair":
		return done, h.repairVideo(ask.Path, ask.Good)
	case "stopfix":
		h.rescue.mu.Lock()
		defer h.rescue.mu.Unlock()
		if h.rescue.fixStop != nil {
			h.rescue.fixStop()
		}
		h.rescue.fixTurn++
		h.rescue.fix = ""
		return done, nil
	case "fixed":
		h.rescue.mu.Lock()
		defer h.rescue.mu.Unlock()
		h.rescue.fixed = nil
		return done, nil
	case "show":
		return h.showRescued(r, ask.What)
	}
	return nil, problem(http.StatusBadRequest, "That wasn't understood.")
}

func (h *Hub) showRescued(r *http.Request, what string) (any, error) {
	if !h.showsFolders(r) {
		return nil, problem(http.StatusConflict, "That only opens on the machine the clips are on.")
	}
	h.rescue.mu.Lock()
	path := ""
	switch s := &h.rescue; {
	case what == "saved" && s.saved != nil:
		path = s.saved.Folder
	case what == "second" && s.saved != nil:
		path = s.saved.Second
	case what == "fixed" && s.fixed != nil:
		path = s.fixed.path
	case what == "folder" && s.fixed != nil:
		path = s.fixed.Folder
	}
	h.rescue.mu.Unlock()
	if path == "" {
		return nil, problem(http.StatusNotFound, "That has moved or gone.")
	}
	return h.showFolder(path)
}

// ---- The page

func shownCard(d rescue.Drive) rescueCard {
	return rescueCard{d.ID, d.Name, d.Place, d.Size, d.Opens, d.Camera}
}

// cardsNow lists the cards, looked for again every few seconds while somebody chooses one.
func (h *Hub) cardsNow() ([]rescue.Drive, bool) {
	s := &h.rescue
	s.looking.Lock()
	defer s.looking.Unlock()
	if time.Since(s.carded) > 4*time.Second {
		if h.onPhone() {
			s.cards, s.can = nil, false
		} else {
			s.cards, s.can = s.drives()
		}
		s.carded = time.Now()
	}
	return s.cards, s.can
}

func (h *Hub) rescuePage(r *http.Request) rescuePage {
	s := &h.rescue
	var cards []rescue.Drive
	can := runtime.GOOS != "darwin" && !h.onPhone()
	s.mu.Lock()
	phase := s.phase
	s.mu.Unlock()
	if phase == resIdle {
		cards, can = h.cardsNow()
	}
	folder, where := h.rescueInto()
	s.mu.Lock()
	defer s.mu.Unlock()
	p := rescuePage{Phase: s.phase, Can: can, Cards: []rescueCard{}, Done: s.done, All: s.all, Clips: s.clips, Of: s.of, Problem: s.wrong, Days: []rescueDay{},
		Unknown: s.found.Unknown, Bad: s.found.Bad, Where: where, Saved: s.saved, Fixing: filepath.Base(s.fix), FixDone: s.fixDone, FixAll: s.fixAll, Fixed: s.fixed,
		Rest: s.card != nil, Choose: isLocal(r) && !h.onPhone(), Folders: h.showsFolders(r), Machine: h.Machine}
	if s.fix == "" {
		p.Fixing = ""
	}
	for _, d := range cards {
		p.Cards = append(p.Cards, shownCard(d))
	}
	if s.phase != resIdle {
		c := shownCard(s.from)
		p.Card = &c
	}
	if s.phase == resFound {
		p.Days = daysOf(s.found.Clips)
		p.Free, _, _ = suite.Space(nearestThere(folder))
	}
	return p
}

// daysOf puts the clips by the day they were filmed: a card can hold more than one person's.
func daysOf(clips []*rescue.Clip) []rescueDay {
	days := []rescueDay{}
	for n, c := range clips {
		day, clock := "", ""
		if t := c.Started; !t.IsZero() {
			if !c.Local {
				t = t.Local()
			}
			day, clock = t.Format("2006-01-02"), t.Format("15:04")
		}
		i := slices.IndexFunc(days, func(d rescueDay) bool { return d.Day == day })
		if i < 0 {
			days = append(days, rescueDay{Day: day})
			i = len(days) - 1
		}
		days[i].Clips = append(days[i].Clips, rescueClip{n, clock, c.Seconds, c.From, c.Bytes, c.Whole, c.Camera, c.Whole})
	}
	slices.SortStableFunc(days, func(a, b rescueDay) int { return cmp.Compare(b.Day, a.Day) }) // newest first, and those that don't say last
	return days
}

// rescueFilm gives a found clip to the page before it is saved: its small copy, if it has one.
func (h *Hub) rescueFilm(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	h.rescue.mu.Lock()
	var film interface {
		Read([]byte) (int, error)
		Seek(int64, int) (int64, error)
	}
	if phase := h.rescue.phase; err == nil && n >= 0 && n < len(h.rescue.found.Clips) && phase == resFound {
		if f := h.rescue.found.Clips[n].Film(); f != nil {
			film = f
		}
	}
	h.rescue.mu.Unlock()
	if film == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, film)
}

// ---- A card

func cardProblem(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, rescue.ErrNotAllowed):
		return problem(http.StatusForbidden, "This machine doesn't let Studio read a card directly. Put the card in a Windows computer that has Studio.")
	case errors.Is(err, rescue.ErrNoDrive), errors.Is(err, fs.ErrNotExist):
		return problem(http.StatusNotFound, "That card isn't there any more. Put it in again.")
	case errors.Is(err, rescue.ErrUnreadable):
		return problem(http.StatusConflict, "Nothing on this card can be read. Try another card reader, then a data recovery company if it really matters.")
	}
	log.Print("rescue: ", err)
	return problem(http.StatusConflict, "The card stopped answering. Take it out, put it in again, and look once more.")
}

// lookAtCard begins to look for lost clips, on a card by its id or in a file that is a copy of a whole card.
func (h *Hub) lookAtCard(id, path string) error {
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase == resLooking || s.phase == resSaving || s.phase == resCopying {
		return problem(http.StatusConflict, "Studio is still busy with a card.")
	}
	s.close()
	var card rescue.Card
	var size int64
	var err error
	if path != "" {
		path = strings.Trim(strings.TrimSpace(path), `"`)
		s.from = rescue.Drive{Name: filepath.Base(path)}
		if !filepath.IsAbs(path) {
			return problem(http.StatusBadRequest, "There's no file at %s", path)
		}
		card, size, err = rescue.OpenCopy(path)
	} else {
		list, _ := s.drives()
		i := slices.IndexFunc(list, func(d rescue.Drive) bool { return d.ID == id })
		if i < 0 {
			return cardProblem(rescue.ErrNoDrive)
		}
		s.from = list[i]
		card, size, err = rescue.Open(id)
	}
	if err != nil {
		return cardProblem(err)
	}
	s.card, s.from.Size = card, size
	ctx, turn := s.begin(resLooking, size)
	go func() {
		found, err := rescue.Look(ctx, card, size, func(done, _ int64, clips int) {
			s.now(turn, func() { s.done, s.clips = done, clips })
		})
		if !s.now(turn, func() {
			s.phase, s.found, s.stop = resFound, found, nil
			if err != nil {
				s.wrong, s.phase = cardProblem(err).Error(), resIdle
			} else if len(found.Clips) == 0 {
				s.phase = resNothing
			}
			if s.phase != resFound {
				s.closeCard()
			}
		}) {
			card.Close() // stopped, and nothing else has it
		}
	}()
	return nil
}

// begin and now are called with the lock, and without it.
func (s *rescues) begin(phase string, all int64) (context.Context, int) {
	ctx, stop := context.WithCancel(context.Background())
	s.phase, s.stop, s.done, s.all, s.clips, s.of, s.wrong = phase, stop, 0, all, 0, 0, ""
	s.turn++
	return ctx, s.turn
}

func (s *rescues) now(turn int, do func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.turn != turn {
		return false
	}
	do()
	return true
}

func (s *rescues) closeCard() {
	if s.card != nil {
		s.card.Close()
		s.card = nil
	}
}

func (s *rescues) close() {
	s.closeCard()
	s.phase, s.found, s.saved, s.wrong, s.folder, s.from = resIdle, rescue.Found{}, nil, "", "", rescue.Drive{}
}

func (h *Hub) stopRescue() {
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop == nil {
		return
	}
	s.stop()
	s.stop = nil
	switch s.phase {
	case resLooking:
		s.turn++
		s.card = nil // what is looking closes it, once it isn't reading any more
		s.close()
	case resSaving, resCopying:
		s.wrong = "Stopping" // what is saved so far is kept: the work says so itself when it ends
	}
}

func (h *Hub) dropCard() error {
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		return problem(http.StatusConflict, "Studio is still busy with a card.")
	}
	s.close()
	return nil
}

// rescueInto is the folder that clips are saved in, and how it is called.
func (h *Hub) rescueInto() (string, string) {
	h.rescue.mu.Lock()
	folder := h.rescue.folder
	h.rescue.mu.Unlock()
	if folder == "" {
		home, _ := os.UserHomeDir()
		if easy := easyPlace(h.Kind, home); easy != "" {
			folder = filepath.Dir(easy)
		} else if place := h.projectsPlace(); place != "" {
			folder = filepath.Dir(place) // on the drive that is recorded to
		} else if have := suite.ShootFolders(h.Dir); len(have) > 0 {
			folder = filepath.Dir(have[0])
		} else {
			folder = filepath.Join(home, "Videos")
		}
	}
	return filepath.Join(folder, rescuedFolder), filepath.Base(folder) + ", " + rescuedFolder
}

// nearestThere is the folder, or the first one around it that exists: how much is free is only known of those.
func nearestThere(folder string) string {
	for !suite.Exists(folder) && filepath.Dir(folder) != folder {
		folder = filepath.Dir(folder)
	}
	return folder
}

func within(folder, place string) bool {
	if place == "" {
		return false
	}
	if real, err := filepath.EvalSymlinks(nearestThere(folder)); err == nil {
		folder = real
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.VolumeName(folder), filepath.VolumeName(place))
	}
	rel, err := filepath.Rel(place, folder)
	return err == nil && filepath.IsLocal(rel)
}

// notOnTheCard keeps everything off the card itself: writing there is what destroys the rest.
func (h *Hub) notOnTheCard(folder string) error {
	h.rescue.mu.Lock()
	place := h.rescue.from.Place
	h.rescue.mu.Unlock()
	if within(folder, place) {
		return problem(http.StatusConflict, "That's on the card itself. Saving there could write over the clips. Choose another place.")
	}
	return nil
}

func roomFor(folder string, bytes int64) error {
	free, _, err := suite.Space(nearestThere(folder))
	if err == nil && free < uint64(bytes)+keepsFree {
		return problem(http.StatusConflict, "There isn't enough room there. It needs %s, and %s is free.", inGB(uint64(bytes)+keepsFree), inGB(free))
	}
	return nil
}

func inGB(n uint64) string { return strconv.FormatUint((n+999_999_999)/1_000_000_000, 10) + " GB" }

func writeProblem(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return ""
	case errors.Is(err, fs.ErrPermission):
		return "Studio may not write in that folder. Choose another one."
	case errors.Is(err, syscall.EFBIG):
		return "That drive can't hold files this large. Choose another one."
	case errors.Is(err, rescue.ErrCopy):
		return "A copy didn't come out the same, so it was taken away. Try another drive."
	}
	log.Print("rescue: ", err)
	return "It stopped part way. Is the card still in, and is there room on the drive?"
}

func (h *Hub) saveClips(want []int) error {
	folder, where := h.rescueInto()
	if err := h.notOnTheCard(folder); err != nil {
		return err
	}
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != resFound {
		return problem(http.StatusConflict, "There are no clips to save. Look at the card first.")
	}
	var clips []*rescue.Clip
	bytes := int64(0)
	slices.Sort(want)
	for _, n := range slices.Compact(want) {
		if n < 0 || n >= len(s.found.Clips) {
			return problem(http.StatusBadRequest, "That wasn't understood.")
		}
		clips = append(clips, s.found.Clips[n])
		bytes += s.found.Clips[n].Bytes
	}
	if len(clips) == 0 {
		return problem(http.StatusBadRequest, "Choose at least one clip.")
	}
	if err := roomFor(folder, bytes); err != nil {
		return err
	}
	now := time.Now()
	folder = filepath.Join(folder, now.Format("2006-01-02"))
	for n, base := 2, folder; suite.Exists(folder); n++ {
		folder = base + " " + strconv.Itoa(n)
	}
	ctx, turn := s.begin(resSaving, bytes)
	s.of = len(clips)
	out := &rescueSaved{Folder: folder, Where: where + ", " + filepath.Base(folder)}
	go func() {
		var last error
		for i, c := range clips {
			s.now(turn, func() { s.clips = i + 1 })
			saved, err := c.Save(ctx, folder, func(n int64) { s.now(turn, func() { s.done += n }) })
			if saved.File != "" { // also if something was wrong afterwards
				out.files = append(out.files, saved.File)
				out.Bytes += c.Bytes
				if c.Whole {
					out.Whole++
				} else {
					out.Parts++
				}
				if saved.Wrong > 0 {
					out.Wrong++
				}
				if saved.Copy != "" {
					out.Copies++
					out.files = append(out.files, saved.Copy)
				}
			}
			if ctx.Err() != nil {
				break
			}
			if err != nil {
				last = err
				if saved.File == "" {
					out.Failed++
				}
				if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EFBIG) || roomFor(folder, 0) != nil {
					break // the next would fail too
				}
			}
		}
		s.now(turn, func() {
			s.stop, s.wrong, s.phase = nil, "", resSaved
			if last != nil {
				s.wrong = writeProblem(last)
			}
			if len(out.files) == 0 {
				s.phase = resFound // it can be tried again
				return
			}
			s.saved = out
			if ctx.Err() == nil && last == nil && len(clips) == len(s.found.Clips) {
				s.found = rescue.Found{}
				s.closeCard()
			}
		})
	}()
	return nil
}

// copyRescued makes the second copy, on another drive.
func (h *Hub) copyRescued(to string) error {
	to, err := cleanFolder(to)
	if err != nil {
		return err
	}
	if err := h.notOnTheCard(to); err != nil {
		return err
	}
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase != resSaved || s.saved == nil {
		return problem(http.StatusConflict, "There's nothing to copy yet.")
	}
	if sameDrive(to, s.saved.Folder) {
		return problem(http.StatusConflict, "That's the same drive. A second copy only helps on another one.")
	}
	if err := roomFor(to, s.saved.Bytes); err != nil {
		return err
	}
	ctx, turn := s.begin(resCopying, s.saved.Bytes*2)
	into := filepath.Join(to, rescuedFolder, filepath.Base(s.saved.Folder))
	files, from := s.saved.files, s.saved.Folder
	go func() {
		_, err := rescue.CopyTo(ctx, files, from, into, func(n int64) { s.now(turn, func() { s.done += n }) })
		s.now(turn, func() {
			s.phase, s.stop, s.wrong = resSaved, nil, ""
			if err != nil {
				s.wrong = writeProblem(err)
			} else {
				s.saved.Second = into
			}
		})
	}()
	return nil
}

// ---- A video that won't play

var filmed = []string{".mp4", ".mov", ".m4v", ".insv", ".lrf", ".lrv"}

func isFilm(name string) bool { return slices.Contains(filmed, strings.ToLower(filepath.Ext(name))) }

func (h *Hub) repairVideo(path, good string) error {
	path, good = strings.Trim(strings.TrimSpace(path), `"`), strings.Trim(strings.TrimSpace(good), `"`)
	if !filepath.IsAbs(path) || good != "" && !filepath.IsAbs(good) || !isFilm(path) {
		return problem(http.StatusBadRequest, "Choose a video first. Studio can repair MP4 and MOV.")
	}
	state, err := rescue.State(path)
	if err != nil {
		return problem(http.StatusNotFound, "That video can't be read. Has it moved?")
	}
	s := &h.rescue
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fix != "" {
		return problem(http.StatusConflict, "Studio is still repairing the last one.")
	}
	if state == rescue.Fine {
		return problem(http.StatusConflict, "Nothing is missing from this one, so there's nothing to repair. If it won't play, try VLC, or make a new copy from the card.")
	}
	s.fixed = &rescueFixed{Name: filepath.Base(path), Folder: filepath.Dir(path)}
	if state != rescue.Broken {
		s.fixed.Empty, s.fixed.Problem = state == rescue.Empty, "This isn't a kind of video that Studio can repair."
		if state == rescue.Empty {
			s.fixed.Problem = "The file is the right size, but it's empty inside."
		}
		return nil
	}
	ctx, stop := context.WithCancel(context.Background())
	s.fixTurn++
	turn := s.fixTurn
	s.fix, s.fixStop, s.fixDone, s.fixAll, s.fixed = path, stop, 0, 0, nil
	go func() {
		defer stop()
		from := []string{good}
		if good == "" {
			from = h.goodOnes(path)
		}
		r, err := rescue.Repair(ctx, path, from, func(done, all int64) {
			s.mu.Lock()
			if s.fixTurn == turn {
				s.fixDone, s.fixAll = done, all
			}
			s.mu.Unlock()
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fixTurn != turn {
			if err == nil {
				os.Remove(r.File) // it was stopped just as it finished
			}
			return
		}
		s.fix = ""
		f := &rescueFixed{Name: filepath.Base(path), Folder: filepath.Dir(path)}
		s.fixed = f
		switch {
		case errors.Is(err, rescue.ErrNeedsGood):
			f.Problem = "Studio needs a good video from the same camera, at the same settings, to learn from."
			if good != "" {
				f.Problem = "That good video isn't like this one. Choose one from the same camera, at the same settings."
			}
		case err != nil:
			f.Problem = cmp.Or(writeProblem(err), "It was stopped.")
		default:
			f.File, f.path, f.Seconds, f.Sound, f.NoSound = filepath.Base(r.File), r.File, r.Seconds, r.Sound, r.HadOne
			f.InStep = r.Sound && r.Apart < 0.5 && r.Apart > -0.5
			f.Used = filepath.Base(r.Used)
			if r.Used == "" {
				f.Used = ""
			}
		}
	}()
	return nil
}

// goodOnes are videos to learn from: the nearest in time in the same folder, and then the newest recordings.
func (h *Hub) goodOnes(path string) []string {
	type one struct {
		path  string
		apart time.Duration
	}
	var near, far []one
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	add := func(list *[]one, p string, e fs.DirEntry) {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && isFilm(p) && p != path && strings.EqualFold(filepath.Ext(p), filepath.Ext(path)) {
			*list = append(*list, one{p, info.ModTime().Sub(st.ModTime()).Abs()})
		}
	}
	in, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range in {
		add(&near, filepath.Join(filepath.Dir(path), e.Name()), e)
	}
	for _, folder := range suite.ShootFolders(h.Dir) {
		seen := 0
		_ = filepath.WalkDir(folder, func(p string, e fs.DirEntry, err error) error {
			if seen++; seen > 20_000 {
				return fs.SkipAll
			}
			if err == nil && !e.IsDir() && filepath.Dir(p) != filepath.Dir(path) {
				add(&far, p, e)
			}
			return nil
		})
	}
	var out []string
	for _, list := range [][]one{near, far} {
		slices.SortFunc(list, func(a, b one) int { return cmp.Compare(a.apart, b.apart) })
		for _, v := range list[:min(len(list), 60)] {
			if len(out) >= mostGood {
				break
			}
			if state, _ := rescue.State(v.path); state == rescue.Fine {
				out = append(out, v.path)
			}
		}
	}
	return out
}

// ---- Choosing a file or a folder, on the machine itself

type rescueEntry struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Folder bool   `json:"folder"`
	Bytes  int64  `json:"bytes,omitempty"`
	At     int64  `json:"at,omitempty"`
	State  string `json:"state,omitempty"` // of a video: fine, broken, empty
}

type rescueList struct {
	In      string        `json:"in"` // "" for the places to begin at
	Up      string        `json:"up"`
	Top     bool          `json:"top"` // there is nothing above but those places
	Entries []rescueEntry `json:"entries"`
	More    bool          `json:"more"`
}

func (h *Hub) rescueFiles(r *http.Request) (rescueList, error) {
	out := rescueList{Entries: []rescueEntry{}}
	if !isLocal(r) || h.onPhone() {
		return out, problem(http.StatusForbidden, "Choose files and folders on %s itself.", h.Machine)
	}
	in := r.URL.Query().Get("in")
	if key := r.URL.Query().Get("shoot"); key != "" {
		i := slices.IndexFunc(h.listed(), func(s shoots.Shoot) bool { return s.Key == key })
		if i < 0 {
			return out, problem(http.StatusNotFound, "That recording has moved or gone.")
		}
		in = h.listed()[i].Dir
	}
	if in == "" {
		out.Entries = h.rescuePlaces()
		return out, nil
	}
	in, err := cleanFolder(in)
	if err != nil {
		return out, err
	}
	list, err := os.ReadDir(in)
	if err != nil {
		return out, problem(http.StatusForbidden, "That folder can't be opened.")
	}
	out.In, out.Up = in, filepath.Dir(in)
	out.Top = out.Up == in
	for _, e := range list {
		path := filepath.Join(in, e.Name())
		st, err := os.Stat(path) // a folder can be a link
		if err != nil || strings.HasPrefix(e.Name(), ".") || strings.HasPrefix(e.Name(), "$") || !st.IsDir() && !(st.Mode().IsRegular() && isFilm(e.Name())) {
			continue
		}
		one := rescueEntry{Name: e.Name(), Path: path, Folder: st.IsDir()}
		if !one.Folder {
			one.Bytes, one.At = st.Size(), st.ModTime().UnixMilli()
		}
		out.Entries = append(out.Entries, one)
	}
	slices.SortStableFunc(out.Entries, func(a, b rescueEntry) int {
		if a.Folder != b.Folder {
			if a.Folder {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	if len(out.Entries) > mostListed {
		out.Entries, out.More = out.Entries[:mostListed], true
	}
	until := time.Now().Add(2 * time.Second) // a drive on the network can be slow
	for i := range out.Entries {
		if e := &out.Entries[i]; !e.Folder && time.Now().Before(until) {
			e.State, _ = rescue.State(e.Path)
		}
	}
	return out, nil
}

// rescuePlaces are where people keep videos, and the drives.
func (h *Hub) rescuePlaces() []rescueEntry {
	out := []rescueEntry{}
	add := func(name, path string) {
		if suite.Exists(path) && !slices.ContainsFunc(out, func(e rescueEntry) bool { return e.Path == path }) {
			out = append(out, rescueEntry{Name: name, Path: path, Folder: true})
		}
	}
	for _, f := range suite.ShootFolders(h.Dir) {
		add("Your shoots, "+filepath.Base(f), f)
	}
	home, _ := os.UserHomeDir()
	for _, name := range []string{"Videos", "Movies", "Desktop", "Downloads"} {
		add(name, filepath.Join(home, name))
	}
	if runtime.GOOS == "windows" {
		for l := 'C'; l <= 'Z'; l++ {
			add("Drive "+string(l)+":", string(l)+`:\`)
		}
		return out
	}
	for _, pattern := range []string{"/Volumes/*", "/media/*/*", "/mnt/*"} {
		drives, _ := filepath.Glob(pattern)
		for _, d := range drives {
			add(filepath.Base(d), d)
		}
	}
	add("This machine", home)
	return out
}
