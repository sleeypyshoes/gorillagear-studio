package interview

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// A recording is made in a browser, which keeps every piece until this side
// has it on its drive. Pieces come in order and go straight onto the end of
// the file, so one that is cut off is still good up to there, and nothing has
// to be put together afterwards. Where the file ends is kept in the
// interview's own file, and only counts once the piece is safely written.

const (
	MaxPiece  = 64 << 20
	leastFree = 2 << 30
	nearFull  = 512 << 20
	eachTake  = 20 // recordings one side can make in a take: a new one each time its page is opened again
	coming    = ".coming"
)

// Piece is one recording, of one side, as far as it has come.
type Piece struct {
	ID   string `json:"id"`
	Who  string `json:"who"` // "guest", "host" or "call"
	Take int    `json:"take"`
	Type string `json:"type"` // as the browser calls it
	Have int    `json:"have"` // pieces
	Made int    `json:"made"` // pieces there are so far
	Size int64  `json:"size"`
	Done bool   `json:"done"`
	Cut  bool   `json:"cut"` // it ends early
	File string `json:"file,omitempty"`
	Hand bool   `json:"by_hand,omitempty"`  // a file that was sent some other way (AddFile)
	Old  bool   `json:"replaced,omitempty"` // by one of those
}

func copies(from []*Piece) []*Piece {
	out := make([]*Piece, len(from))
	for i, p := range from {
		c := *p
		out[i] = &c
	}
	return out
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

var pieceID = regexp.MustCompile(`^(guest|host|call)-([1-9][0-9]?)-[a-z0-9]{6,12}$`)

func (r *Room) find(id string) *Piece {
	if r.talk != nil {
		for _, p := range r.talk.Pieces {
			if p.ID == id {
				return p
			}
		}
	}
	return nil
}

// may says whether a side may send that recording. The guest only sends their own.
func may(s Side, id string) (who string, take int, ok bool) {
	m := pieceID.FindStringSubmatch(id)
	if m == nil || (m[1] == "guest") != (s == GuestSide) {
		return "", 0, false
	}
	take, _ = strconv.Atoi(m[2])
	return m[1], take, true
}

// Got says how much of a recording is here, so that its browser goes on from there.
func (r *Room) Got(s Side, id string) (Piece, error) {
	if _, _, ok := may(s, id); !ok {
		return Piece{}, ErrNotYours
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil {
		return Piece{}, ErrNone
	}
	if p := r.find(id); p != nil {
		return *p, nil
	}
	return Piece{ID: id}, nil
}

// Add takes piece n of a recording. One that is here already is fine.
func (r *Room) Add(s Side, id string, n, made int, kind, sum string, data []byte) (Piece, error) {
	who, take, ok := may(s, id)
	if !ok {
		return Piece{}, ErrNotYours
	}
	if got := sha256.Sum256(data); len(data) == 0 || hex.EncodeToString(got[:]) != sum {
		return Piece{}, Problem("That piece was damaged on its way.")
	}
	r.writes.Lock()
	defer r.writes.Unlock()

	r.mu.Lock()
	t := r.talk
	if t == nil || take > len(t.Takes) || t.Folder == "" {
		r.mu.Unlock()
		return Piece{}, ErrNone
	}
	p := r.find(id)
	if p == nil {
		of := 0
		for _, x := range t.Pieces {
			if x.Who == who && x.Take == take {
				of++
			}
		}
		if of >= eachTake || !strings.HasPrefix(kind, "video/mp4") && !strings.HasPrefix(kind, "audio/mp4") {
			r.mu.Unlock()
			return Piece{}, Problem("That recording can’t be taken.")
		}
		p = &Piece{ID: id, Who: who, Take: take, Type: tidy(kind, 80)}
		if n == 0 {
			t.Pieces = append(t.Pieces, p)
		}
	}
	if p.Done || n < p.Have || n > p.Have {
		now := *p
		r.mu.Unlock()
		return now, nil
	}
	folder, at := t.Folder, p.Size
	r.mu.Unlock()

	if free, ok := r.Free(folder); ok && free < nearFull {
		return Piece{}, Problem("There’s no room left where the interview is kept.")
	}
	if err := write(filepath.Join(folder, coming, id+".mp4"), at, data); err != nil {
		log.Print(err)
		return Piece{}, Problem("That couldn’t be saved. It will be tried again.")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk != t || p.Done {
		return Piece{}, ErrNone
	}
	p.Have, p.Size, p.Made = n+1, at+int64(len(data)), max(p.Made, made, n+1)
	t.Used = r.now().UnixMilli()
	return *p, r.save()
}

func write(path string, at int64, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteAt(data, at)
	return errors.Join(err, f.Sync(), f.Close())
}

// End is a browser saying that a recording has no more pieces than that.
func (r *Room) End(s Side, id string, of int, cut bool) (Piece, error) {
	if _, _, ok := may(s, id); !ok {
		return Piece{}, ErrNotYours
	}
	r.writes.Lock()
	defer r.writes.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk == nil {
		return Piece{}, ErrNone
	}
	p := r.find(id)
	if p == nil {
		return Piece{ID: id, Done: of == 0}, nil
	}
	if p.Done || p.Have < of {
		return *p, nil
	}
	if err := r.finish(p, cut); err != nil {
		log.Print(err)
		return Piece{}, Problem("That couldn’t be saved. It will be tried again.")
	}
	return *p, r.changed()
}

var folders = map[string]string{"guest": "Guest", "host": "Host", "call": "Call copy"}

// finish gives a recording its name and place. The lock is held.
func (r *Room) finish(p *Piece, cut bool) error {
	t := r.talk
	from, dir := filepath.Join(t.Folder, coming, p.ID+".mp4"), filepath.Join(t.Folder, folders[p.Who])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.Truncate(from, p.Size); errors.Is(err, fs.ErrNotExist) {
		p.Done, p.Cut = true, true // moved or taken away by hand: there is nothing left to wait for
		return nil
	} else if err != nil {
		return err
	}
	for i := 1; ; i++ {
		name := fmt.Sprintf("%s %d", folders[p.Who], p.Take)
		if i > 1 {
			name += fmt.Sprintf(" part %d", i)
		}
		to := filepath.Join(dir, name+".mp4")
		if _, err := os.Lstat(to); err == nil && i < 100 {
			continue
		}
		if err := os.Rename(from, to); err != nil {
			return err
		}
		// A clip's own time is when it ended, near enough: a late upload would look like another day.
		if end := t.Takes[p.Take-1].End; end > 0 {
			os.Chtimes(to, time.Time{}, time.UnixMilli(end))
		}
		p.Done, p.Cut, p.File = true, cut, folders[p.Who]+"/"+filepath.Base(to)
		break
	}
	os.Remove(filepath.Join(t.Folder, coming)) // only goes once it's empty
	return nil
}

// finishAll keeps what has come of the rest. The lock is held.
func (r *Room) finishAll() {
	if r.talk == nil {
		return
	}
	for _, p := range r.talk.Pieces {
		if !p.Done {
			if err := r.finish(p, true); err != nil {
				log.Print(err)
			}
		}
	}
}

// waiting counts the recordings that haven't all come: those that have begun
// to, and a guest's that hasn't. The lock is held.
func (r *Room) waiting() int {
	n, t := 0, r.talk
	if t == nil {
		return 0
	}
	came := map[int]bool{}
	for _, p := range t.Pieces {
		if !p.Done {
			n++
		}
		if p.Who == "guest" {
			came[p.Take] = true
		}
	}
	for i, take := range t.Takes {
		if take.Guest && !came[i+1] {
			n++
		}
	}
	return n
}
