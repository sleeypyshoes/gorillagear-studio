package interview

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// An interview is a shoot like any other: its folder has the shoot.json that every app in the suite reads, from the moment
// it is recorded. PiPrompter and AnySync add to it, and keep the name it has here.

// How far one person's recording has got.
const (
	Arrived = "arrived"
	Short   = "cut short"   // all there is of one that ended early
	Coming  = "coming"      // being sent
	Not     = "not arrived" // nothing of it came
)

// Own is one side's own recording of a take, or the copy of the call's sound.
type Own struct {
	Who    string `json:"who"`  // "guest", "host" or "call"
	Name   string `json:"name"` // theirs
	Take   int    `json:"take"`
	State  string `json:"state"`
	File   string `json:"file,omitempty"` // in the shoot's folder
	Sound  bool   `json:"sound_only,omitempty"`
	ByHand bool   `json:"by_hand,omitempty"` // a file they sent some other way
}

// About is what shoot.json says of the interview.
type About struct {
	Guest      string `json:"guest"`
	Host       string `json:"host"`
	Seconds    int    `json:"seconds"` // recorded, all the takes together
	Recordings []Own  `json:"recordings"`
}

func (t *Talk) seconds() int {
	sum := int64(0)
	for _, x := range t.Takes {
		sum += max(0, x.End-x.Start)
	}
	return int((sum + 500) / 1000)
}

func (t *Talk) about() About {
	a := About{Guest: t.Guest, Host: t.Host, Seconds: t.seconds(), Recordings: []Own{}}
	names := map[string]string{"guest": t.Guest, "host": t.Host, "call": folders["call"]}
	for i := range t.Takes {
		for _, who := range []string{"guest", "host", "call"} {
			came := false
			for _, p := range t.Pieces {
				if p.Who != who || p.Take != i+1 || p.Old {
					continue
				}
				came = true
				o := Own{Who: who, Name: names[who], Take: p.Take, State: Coming, File: p.File, Sound: strings.HasPrefix(p.Type, "audio/"), ByHand: p.Hand}
				if p.Done {
					o.State = Arrived
					if p.Cut {
						o.State = Short
					}
					if p.File == "" {
						o.State = Not
					}
				}
				a.Recordings = append(a.Recordings, o)
			}
			if !came {
				state := Not
				if who == "guest" && t.Takes[i].Guest || t.Phase == Recording && i == len(t.Takes)-1 {
					state = Coming
				}
				a.Recordings = append(a.Recordings, Own{Who: who, Name: names[who], Take: i + 1, State: state})
			}
		}
	}
	return a
}

type device struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
}

// index writes the interview's shoot.json, or brings it up to date. Nothing depends on it, so a failure is only noted. The lock is held.
func (r *Room) index() {
	t := r.talk
	if t == nil || t.Folder == "" || len(t.Takes) == 0 || !suite.Exists(t.Folder) {
		return
	}
	about := t.about()
	said, _ := json.Marshal(about)
	if now := t.Folder + string(said); now == r.told {
		return
	} else {
		r.told = now
	}
	err := suite.ChangeShared(filepath.Join(t.Folder, "shoot.json"), func(f map[string]json.RawMessage) error {
		set := func(key string, v any) {
			if _, there := f[key]; !there {
				f[key], _ = json.Marshal(v)
			}
		}
		began := time.UnixMilli(t.Takes[0].Start)
		set("format", "shoot")
		set("id", uuid())
		set("started", map[string]any{"at": began.Format("2006-01-02T15:04:05.000Z07:00"), "ts": began.UnixMilli()})
		set("fps", 25)
		set("made_by", map[string]string{"app": "studio"})
		set("clocks", struct{}{})
		set("takes", []int{})
		set("sessions", []int{})
		f["name"], _ = json.Marshal(t.Name)
		f["interview"], _ = json.Marshal(about)

		list := []json.RawMessage{}
		have := []string{}
		if json.Unmarshal(f["devices"], &list) == nil {
			for _, raw := range list {
				var d device
				json.Unmarshal(raw, &d)
				have = append(have, d.Folder)
			}
		}
		for _, o := range about.Recordings {
			folder := folders[o.Who]
			if o.File == "" || slices.Contains(have, folder) {
				continue
			}
			kind := "camera"
			if o.Sound {
				kind = "recorder"
			}
			raw, _ := json.Marshal(device{ID: o.Who, Kind: kind, Name: folder, Folder: folder})
			list, have = append(list, raw), append(have, folder)
		}
		f["devices"], _ = json.Marshal(list)
		return nil
	})
	if err != nil {
		r.told = ""
		log.Printf("the interview's shoot.json: %v", err)
	}
}

func uuid() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ---- A recording that came some other way

// What a phone or a computer saves a video or its sound as.
var byHand = []string{".mp4", ".mov", ".m4v", ".m4a", ".wav", ".webm", ".mkv"}

const replaced = ".replaced" // what was in the place of a file added by hand. AnySync doesn't look in it

// AddFile takes the guest's own recording of a take from a file they kept and sent by hand. It takes the place of what came of
// that take before, which is put aside in the same folder and not deleted.
func (r *Room) AddFile(take int, name string, from io.Reader) error {
	ext := strings.ToLower(filepath.Ext(name))
	if !slices.Contains(byHand, ext) {
		return Problem("Choose the video or sound file your guest saved, such as an MP4 or a MOV.")
	}
	r.mu.Lock()
	t := r.talk
	why := ""
	switch {
	case t == nil:
		why = string(ErrNone)
	case t.Phase != Over:
		why = "End the interview first."
	case take < 1 || take > len(t.Takes) || t.Folder == "":
		why = "There’s no such recording in this interview."
	case !suite.Exists(t.Folder):
		why = "The interview’s folder isn’t there. Is its drive plugged in?"
	}
	r.mu.Unlock()
	if why != "" {
		return Problem(why)
	}

	folder, dir := t.Folder, filepath.Join(t.Folder, folders["guest"])
	hold := filepath.Join(folder, coming)
	if err := os.MkdirAll(hold, 0o755); err != nil {
		return err
	}
	part, err := os.CreateTemp(hold, "added-*"+ext)
	if err != nil {
		return err
	}
	defer func() { os.Remove(part.Name()); os.Remove(hold) }()
	size := int64(0)
	buf := make([]byte, 4<<20)
	for {
		if free, ok := r.Free(folder); ok && free < nearFull {
			part.Close()
			return Problem("There’s no room left where the interview is kept.")
		}
		n, rerr := io.ReadFull(from, buf)
		if _, err := part.Write(buf[:n]); err != nil {
			part.Close()
			return err
		}
		size += int64(n)
		if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
			break
		} else if rerr != nil {
			part.Close()
			return Problem("That file didn’t arrive whole. Try again.")
		}
	}
	if err := cmp.Or(part.Sync(), part.Close()); err != nil {
		return err
	}
	if size == 0 {
		return Problem("That file is empty.")
	}

	r.writes.Lock()
	defer r.writes.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.talk != t {
		return ErrNone
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	aside := filepath.Join(folder, replaced)
	for _, p := range t.Pieces {
		if p.Who != "guest" || p.Take != take || p.Old {
			continue
		}
		if !p.Done {
			if err := r.finish(p, true); err != nil {
				return err
			}
		}
		if p.File != "" {
			if err := os.MkdirAll(aside, 0o755); err != nil {
				return err
			}
			to, err := freeName(aside, filepath.Base(p.File))
			if err == nil {
				err = os.Rename(filepath.Join(folder, filepath.FromSlash(p.File)), to)
			}
			if err != nil && !os.IsNotExist(err) {
				return err
			}
			p.File = replaced + "/" + filepath.Base(to)
		}
		p.Old = true
	}
	to, err := freeName(dir, fmt.Sprintf("%s %d%s", folders["guest"], take, ext))
	if err != nil {
		return err
	}
	if err := os.Rename(part.Name(), to); err != nil {
		return err
	}
	if end := t.Takes[take-1].End; end > 0 {
		os.Chtimes(to, time.Time{}, time.UnixMilli(end))
	}
	kind := "video/mp4"
	if ext == ".m4a" || ext == ".wav" {
		kind = "audio/mp4"
	}
	t.Pieces = append(t.Pieces, &Piece{ID: "hand-" + strings.ToLower(rand.Text()[:10]), Who: "guest", Take: take, Type: kind, Size: size, Done: true, Hand: true,
		File: folders["guest"] + "/" + filepath.Base(to)})
	t.Takes[take-1].Guest = false // there is nothing more to wait for
	t.Synced = false              // the timeline is to be made again with it
	return r.changed()
}

func freeName(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	for i := 1; i < 100; i++ {
		to := filepath.Join(dir, name)
		if i > 1 {
			to = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), i, ext))
		}
		if _, err := os.Lstat(to); os.IsNotExist(err) {
			return to, nil
		}
	}
	return "", fmt.Errorf("no free name for %s", name)
}

// ---- How each end is doing

// Health is how one end of the call is, as its own page sees it.
type Health struct {
	Picture   bool    `json:"camera"` // there is one
	Sound     bool    `json:"microphone"`
	Muted     bool    `json:"muted,omitempty"`
	FPS       float64 `json:"frames_a_second,omitempty"`
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	Peak      float64 `json:"loudest_db"` // of the last few seconds
	Quiet     bool    `json:"too_quiet,omitempty"`
	Connected bool    `json:"connected"` // the call is through to the other end
	Outside   bool    `json:"camera_records_itself,omitempty"`
}

const healthFor = 20 * time.Second

func (r *Room) Fare(s Side, h Health) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	mine, _ := r.seats(s)
	mine.health, mine.told = h, r.now()
	return nil
}

func (s *seat) faring(now time.Time) *Health {
	if s.told.IsZero() || now.Sub(s.told) > healthFor || !s.here(now) {
		return nil
	}
	h := s.health
	return &h
}
