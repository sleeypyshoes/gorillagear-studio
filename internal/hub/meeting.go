package hub

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/meet"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A guest from anywhere, by the meeting point in the person's own Cloudflare
// account (internal/meet). Studio calls out to it for as long as there is an
// interview with such a guest, and at no other time.

type meetingLine struct {
	mu      sync.Mutex
	stop    context.CancelFunc // of the line that is open now
	key     string             // the interview it is for
	up      bool
	checked string          // "ok" once the link opened from the internet with a certificate browsers trust, or why it didn't
	since   time.Time       // when it was opened, or lost
	making  bool            // one is being set up
	servers json.RawMessage // what browsers find each other by
	till    time.Time       // and how long those are good for
	cloud   func(key string) meet.Cloud
}

func (h *Hub) meetingFile() string { return filepath.Join(h.interviewDir(), "meeting.json") }

func (h *Hub) point() (p meet.Point, ok bool) {
	f, err := os.Open(h.meetingFile())
	if err != nil {
		return p, false
	}
	defer f.Close()
	return p, suite.ReadJSON(f, &p) == nil && p.URL != "" && p.Secret != ""
}

type meetingState struct {
	Set     bool   `json:"set"`
	Account string `json:"account,omitempty"`
	Relay   bool   `json:"relay"`
	Why     string `json:"relay_problem,omitempty"`
	KeyPage string `json:"key_page"`
	Making  bool   `json:"making"`
}

func (h *Hub) meetingState() meetingState {
	p, ok := h.point()
	h.calling.mu.Lock()
	defer h.calling.mu.Unlock()
	return meetingState{Set: ok, Account: p.Account, Relay: p.RelayID != "", Why: p.RelayWhy, KeyPage: meet.TokenPage, Making: h.calling.making}
}

// awayLink is the link for a guest from anywhere, or why there is none.
func (h *Hub) awayLink(key string) (link, why string) {
	p, ok := h.point()
	if !ok {
		return "", "The meeting point isn’t set up on this machine any more. Cancel this one, then set it up again."
	}
	h.calling.mu.Lock()
	defer h.calling.mu.Unlock()
	if !h.calling.up && time.Since(h.calling.since) > 12*time.Second {
		why = "This machine can’t reach the meeting point, so nobody can open the link. Is it on the internet? Studio keeps trying."
	}
	return p.URL + "/i/" + key, why
}

// settleMeeting opens or shuts the line to the meeting point as the interview needs.
func (h *Hub) settleMeeting(open bool) {
	m, key := &h.calling, ""
	if v := h.guests.room.Look(); open && v != nil && v.Way == interview.ByPoint {
		key = v.Key
	}
	p, ok := h.point()
	if !ok {
		key = ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.key == key {
		return
	}
	if m.stop != nil {
		m.stop()
	}
	m.stop, m.key, m.up, m.since, m.checked = nil, key, false, time.Now(), ""
	if key == "" {
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	m.stop = stop
	files, _ := fs.Sub(webFiles, "web")
	door := &interview.Door{Room: h.guests.room, Files: files, Find: h.findEachOther}
	go meet.Line(ctx, p, key, door.Away(interview.ByPoint), func(up bool, err error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.key != key || ctx.Err() != nil {
			return
		}
		if m.up != up {
			m.up, m.since = up, time.Now()
		}
		if up && m.checked != "ok" {
			go h.tryLink(ctx, p.URL+"/i/"+key, key)
		}
		if err != nil {
			log.Printf("The meeting point: %v", err)
		}
	})
}

// tryLink opens the guest's link as they will: from the internet, and only if its certificate is one that browsers trust.
func (h *Hub) tryLink(ctx context.Context, link, key string) {
	said := opens(ctx, link)
	h.calling.mu.Lock()
	defer h.calling.mu.Unlock()
	if h.calling.key == key && ctx.Err() == nil {
		h.calling.checked = said
	}
}

// opens tries it a few times, and gives "ok" or what is wrong.
func opens(ctx context.Context, link string) (said string) {
	for try := range 3 {
		if try > 0 {
			select {
			case <-ctx.Done():
				return said
			case <-time.After(3 * time.Second):
			}
		}
		if said = opensFromAway(ctx, link); said == "ok" {
			break
		}
	}
	return said
}

func opensFromAway(ctx context.Context, link string) string {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return "The link isn’t a proper address."
	}
	res, err := http.DefaultClient.Do(req)
	var untrusted *tls.CertificateVerificationError
	if errors.As(err, &untrusted) {
		return "Browsers may warn about this link: its certificate isn’t one they trust yet. A new address can take a few minutes."
	} else if err != nil {
		return "Studio couldn’t open the link itself just now. Try it on your phone, off your Wi-Fi, before you send it."
	}
	defer res.Body.Close()
	page, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK || !bytes.Contains(page, []byte("guest.js")) {
		return "The link opened, but not the guest’s page. Try it on your phone, off your Wi-Fi, before you send it."
	}
	return "ok"
}

func (h *Hub) linkChecked() string {
	h.calling.mu.Lock()
	defer h.calling.mu.Unlock()
	return h.calling.checked
}

// findEachOther is what either browser asks before the call. At home the two need nothing.
func (h *Hub) findEachOther(r *http.Request) (any, error) {
	type found struct {
		Servers json.RawMessage `json:"servers"`
	}
	p, ok := h.point()
	if !ok || h.guests.room.Comes() != interview.ByPoint {
		return found{json.RawMessage("[]")}, nil
	}
	m := &h.calling
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.servers == nil || time.Now().After(m.till) {
		got, err := meet.Servers(r.Context(), p)
		m.servers, m.till = got, time.Now().Add(6*time.Hour)
		if err != nil {
			log.Printf("The relay for the call: %v", err)
			m.till = time.Now().Add(time.Minute) // a direct call may still work
		}
	}
	return found{m.servers}, nil
}

func (h *Hub) setUpMeeting(r *http.Request) error {
	var ask struct {
		Key string `json:"key"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if h.awayNow() {
		return problem(http.StatusConflict, "There's a guest on now who came by it. Finish with them first.")
	}
	m := &h.calling
	m.mu.Lock()
	if m.making {
		m.mu.Unlock()
		return problem(http.StatusConflict, "It's being set up already.")
	}
	m.making = true
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.making = false; m.mu.Unlock() }()

	cloud := meet.Cloud{Key: ask.Key}
	if m.cloud != nil {
		cloud = m.cloud(ask.Key)
	}
	before, _ := h.point()
	// It goes on if the page is closed meanwhile: half of it would be left in their account.
	ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 4*time.Minute)
	defer stop()
	p, err := cloud.SetUp(ctx, before)
	var words meet.Problem
	if errors.As(err, &words) {
		return problem(http.StatusConflict, "%s", string(words))
	} else if err != nil {
		return err
	}
	if err := os.MkdirAll(h.interviewDir(), 0o700); err != nil {
		return saved(err)
	}
	if err := suite.WriteJSON(h.meetingFile(), p); err != nil {
		return saved(err)
	}
	os.Chmod(h.meetingFile(), 0o600)
	m.mu.Lock()
	m.servers = nil
	m.mu.Unlock()
	return nil
}

// awayNow says whether an interview is on, or being sent in, by the meeting point.
func (h *Hub) awayNow() bool {
	_, open := h.guests.room.Live()
	return open && h.guests.room.Comes() == interview.ByPoint
}

func (h *Hub) forgetMeeting() error {
	if h.awayNow() {
		return problem(http.StatusConflict, "There's a guest on now who came by it. Finish with them first.")
	}
	if err := os.Remove(h.meetingFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return saved(err)
	}
	return nil
}
