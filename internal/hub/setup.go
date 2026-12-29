package hub

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// One set-up on two linked machines: the cameras, lights, moving kit and scenes that were set up on one come along to the other.
// One machine uses them at a time, as most of them only listen to one. Multicam puts two set-ups together and lets go of the
// cameras (docs/carry.md there). Studio knows the other machine, says whose turn it is, and brings the set-up over.
//
// Whose turn it is has a number, which goes up each time. The highest one is true, whichever machine hears of it last. Only the
// machine that has the link can start a conversation, so the other one says that it asks for a turn, and is given it.

const (
	usedFile   = "cameras-used.json" // Multicam reads this one too
	setupEvery = 5 * time.Second
	setupLater = 30 * time.Second // when that didn't work
	maxSetup   = 24 << 20         // a LUT, as text
	metLately  = 20 * time.Second
)

// Used says which machine uses the cameras and lights.
type Used struct {
	Turn  int    `json:"turn"` // 0: nobody ever said, so each uses its own
	Here  bool   `json:"here"`
	Name  string `json:"name"`            // of the machine that does
	Asks  bool   `json:"asks,omitempty"`  // this one wants the next turn
	Late  bool   `json:"late,omitempty"`  // this one took its turn without the other, which may know more
	Given string `json:"given,omitempty"` // which set-up of this machine has arrived on the other
}

// Setup is what the page needs to know of this.
type Setup struct {
	Used
	Other  string `json:"other"`            // the other machine's name, once it is known
	Needs  string `json:"needs,omitempty"`  // "pin" or "update", of the other machine
	Error  string `json:"error,omitempty"`  // why it can't be done now
	Moving bool   `json:"moving,omitempty"` // it is being done
}

type setup struct {
	doing sync.Mutex // held while this machine talks to the other about it, or carries a set-up over
	key   *ecdh.PrivateKey

	mu      sync.Mutex
	other   string    // who was met last
	met     time.Time // and when it came by itself
	needs   string
	problem string
	moving  bool
	refused string // why the other machine didn't give the turn that was asked for
	notes   []string
	mergeAt time.Time // when to try again to bring a late one up to date
}

// meeting is what two machines tell each other.
type meeting struct {
	Name    string `json:"name"`
	Used    Used   `json:"used"`
	Open    bool   `json:"open"`              // Multicam is
	Key     []byte `json:"key,omitempty"`     // to lock what is sent here with
	Arrived string `json:"arrived,omitempty"` // the set-up that did
	Refused string `json:"refused,omitempty"`
}

// parcel is a set-up on its way.
type parcel struct {
	Key       []byte `json:"key"`
	Sealed    []byte `json:"sealed,omitempty"`
	MineFirst bool   `json:"mine_first,omitempty"` // the one it goes to knows best
}

// everything is what is in it.
type everything struct {
	Setup   json.RawMessage `json:"setup"`
	Plugins []kitPlugin     `json:"plugins"`
}

type kitPlugin struct {
	Plugin plugins.Plugin `json:"plugin"`
	Code   string         `json:"code"`
}

func (h *Hub) setupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/setup/here", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Force bool `json:"force"`
		}
		err := body(r, &ask)
		var said Carried
		if err == nil {
			// Leaving the page must not stop it halfway.
			ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
			defer stop()
			said, err = h.useHere(ctx, ask.Force)
		}
		answer(w, said, saved(plainRefusal(err)))
	})
	mux.HandleFunc("POST /api/setup/settings", h.settingsRoute)
	// A set-up has the keys of the lights and the passwords of cameras in it. So these are only for a machine that was signed in
	// with the PIN, also while the PIN is off.
	other := func(do func(r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if err := h.signedIn(r); err != nil {
				answer(w, nil, err)
				return
			}
			v, err := do(r)
			answer(w, v, saved(plainRefusal(err)))
		}
	}
	mux.HandleFunc("POST /api/setup/meet", other(func(r *http.Request) (any, error) {
		var m meeting
		if err := body(r, &m); err != nil {
			return nil, err
		}
		return h.met(r.Context(), m)
	}))
	mux.HandleFunc("POST /api/setup/give", other(func(r *http.Request) (any, error) {
		var p parcel
		if err := body(r, &p); err != nil {
			return nil, err
		}
		if err := h.openCameras(r.Context()); err != nil {
			return nil, problem(http.StatusFailedDependency, "%s", err)
		}
		sent, _, err := h.pack(r.Context(), p.Key)
		return sent, err
	}))
	mux.HandleFunc("POST /api/setup/take", other(func(r *http.Request) (any, error) {
		var p parcel
		if json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxSetup)).Decode(&p) != nil {
			return nil, problem(http.StatusBadRequest, "That wasn't understood.")
		}
		notes, _, err := h.unpack(r.Context(), p)
		if err != nil {
			return nil, err
		}
		h.setup.mu.Lock()
		h.setup.notes = notes
		h.setup.mu.Unlock()
		if p.MineFirst {
			err = h.changeUsed(func(u *Used) { u.Late = false })
		}
		return struct{}{}, err
	}))
	// The pictures of scenes and the LUTs, which come after the rest.
	mux.HandleFunc("GET /api/setup/files", other(func(r *http.Request) (any, error) { return h.setupFiles(r.Context()) }))
	mux.HandleFunc("GET /api/setup/file", other(func(r *http.Request) (any, error) { return h.setupFile(r.Context(), r.URL.Query().Get("name")) }))
	mux.HandleFunc("POST /api/setup/file", other(func(r *http.Request) (any, error) {
		var f carriedFile
		if json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxSetup)).Decode(&f) != nil {
			return nil, problem(http.StatusBadRequest, "That wasn't understood.")
		}
		return struct{}{}, h.multicam(r.Context(), "POST", "/api/setup/file", f, nil)
	}))
}

// signedIn is stricter than the guard, which lets everyone on the network in while the PIN is off.
func (h *Hub) signedIn(r *http.Request) error {
	if isLocal(r) {
		return nil
	}
	if c, err := r.Cookie(suite.CookieName); err == nil {
		if in, err := suite.LetIn(h.Dir, c.Value); in && err == nil {
			return nil
		}
	}
	return needsPIN{}
}

// ---- Whose turn it is

func (h *Hub) used() Used {
	u := Used{Here: true}
	if err := suite.ReadShared(filepath.Join(h.Dir, usedFile), &u); err != nil {
		u = Used{Here: true}
	}
	if u.Here {
		u.Name = h.Machine
	}
	return u
}

func (h *Hub) changeUsed(change func(*Used)) error {
	return suite.ChangeShared(filepath.Join(h.Dir, usedFile), func(f map[string]json.RawMessage) error {
		u := Used{Here: true}
		if all, err := json.Marshal(f); err != nil || json.Unmarshal(all, &u) != nil {
			return errors.New(usedFile + " can't be read")
		}
		if u.Here {
			u.Name = h.Machine
		}
		change(&u)
		for name, v := range map[string]any{"turn": u.Turn, "here": u.Here, "name": u.Name, "asks": u.Asks, "late": u.Late, "given": u.Given} {
			f[name], _ = json.Marshal(v)
		}
		return nil
	})
}

// adopt takes over a later turn, and has Multicam do as it says. arrived: this machine's set-up that the other one has now.
func (h *Hub) adopt(ctx context.Context, turn int, name, arrived string) error {
	if turn <= h.used().Turn && arrived == "" {
		return nil
	}
	err := h.changeUsed(func(u *Used) {
		if turn > u.Turn {
			*u = Used{Turn: turn, Name: name, Here: name == h.Machine, Given: u.Given}
		}
		u.Given = cmp.Or(arrived, u.Given)
	})
	if err != nil {
		return err
	}
	return h.settleSetup(ctx)
}

// settleSetup has Multicam look at whose turn it is. It does so by itself too, a moment later.
func (h *Hub) settleSetup(ctx context.Context) error {
	if a, ok := find(h.Apps(ctx), cameras); !ok || !a.Running {
		return nil
	}
	if err := h.multicam(ctx, "POST", "/api/setup/settle", struct{}{}, nil); err != nil {
		log.Printf("telling Multicam who uses the cameras: %v", err)
	}
	return nil
}

func (h *Hub) meetingNow(ctx context.Context) meeting {
	a, _ := find(h.Apps(ctx), cameras)
	return meeting{Name: h.Machine, Used: h.used(), Open: a.Running, Key: h.setup.key.PublicKey().Bytes()}
}

// met answers the other machine, which came by.
func (h *Hub) met(ctx context.Context, m meeting) (meeting, error) {
	if m.Name == "" || m.Used.Name == "" {
		return m, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	s := &h.setup
	s.mu.Lock()
	s.other, s.met = m.Name, time.Now()
	s.mu.Unlock()
	if m.Refused != "" {
		if err := h.changeUsed(func(u *Used) { u.Asks = false }); err != nil {
			return m, err
		}
		s.mu.Lock()
		s.refused = m.Refused
		s.mu.Unlock()
	}
	err := h.adopt(ctx, m.Used.Turn, m.Used.Name, m.Arrived)
	return h.meetingNow(ctx), err
}

// visit goes to the other machine, with a turn to tell it of if there is one. Both then know the same.
func (h *Hub) visit(ctx context.Context, tell meeting) (meeting, error) {
	mine := h.meetingNow(ctx)
	tell.Name, tell.Open = mine.Name, mine.Open
	if tell.Used.Turn == 0 {
		tell.Used = mine.Used
	}
	var theirs meeting
	if err := h.toOther(ctx, "POST", "/api/setup/meet", tell, &theirs); err != nil {
		return theirs, err
	}
	s := &h.setup
	s.mu.Lock()
	s.other = theirs.Name
	s.mu.Unlock()
	return theirs, h.adopt(ctx, theirs.Used.Turn, theirs.Used.Name, "")
}

// ---- Use them here

// Carried is how that went. Ask: it can only be done without the other machine, if the person says so.
type Carried struct {
	OK    bool     `json:"ok"`
	Ask   string   `json:"ask,omitempty"`
	Notes []string `json:"notes,omitempty"` // what is left for the person to do
}

var (
	errAway     = errors.New("the other machine isn't answering")
	errOlder    = problem(http.StatusConflict, "Studio on the other machine is too old for this. Update it there first.")
	errOtherPIN = problem(http.StatusConflict, "The other machine has to know this one first. Turn on its PIN there, then enter it here, in Settings, Cameras and lights.")
)

func (h *Hub) useHere(ctx context.Context, force bool) (Carried, error) {
	s := &h.setup
	if force {
		err := h.changeUsed(func(u *Used) { *u = Used{Turn: u.Turn + 1, Here: true, Name: h.Machine, Late: true, Given: u.Given} })
		if err == nil {
			err = h.settleSetup(ctx)
		}
		return Carried{OK: err == nil}, err
	}
	u := h.used()
	if u.Here && u.Turn > 0 {
		return Carried{OK: true}, h.settleSetup(ctx)
	}
	s.mu.Lock()
	other, lately := s.other, time.Since(s.met) < metLately
	s.mu.Unlock()
	if !u.Here {
		other = u.Name
	}
	away := Carried{OK: true, Ask: cmp.Or(other, "The other machine") + " isn't answering, so it can't be told. If its Multicam is still open, close it there first."}
	var notes []string
	var err error
	switch {
	case h.snapshot().Link != "":
		s.doing.Lock()
		defer s.doing.Unlock()
		notes, err = h.fetchSetup(ctx)
	case lately:
		notes, err = h.askForTurn(ctx, u.Turn)
	case u.Here:
		return Carried{}, problem(http.StatusConflict, "No other machine is linked yet. That's in Settings, Wi-Fi and devices.")
	default:
		return away, nil
	}
	if errors.Is(err, errAway) {
		return away, nil
	}
	if p := (Problem{}); errors.As(err, &p) && p.Status == http.StatusFailedDependency { // it would never be possible then
		return Carried{OK: true, Ask: p.Text + " So what was set up there can't come along now."}, nil
	}
	return Carried{OK: err == nil, Notes: notes}, err
}

func (h *Hub) isMoving(on bool) {
	h.setup.mu.Lock()
	h.setup.moving = on
	h.setup.mu.Unlock()
}

// fetchSetup brings the other machine's set-up here, and takes the turn. This is the machine with the link.
func (h *Hub) fetchSetup(ctx context.Context) ([]string, error) {
	h.isMoving(true)
	defer h.isMoving(false)
	theirs, err := h.visit(ctx, meeting{})
	if err != nil {
		return nil, err
	}
	notes, given, err := h.fetch(ctx, false)
	if err != nil {
		return nil, err
	}
	// The other one lets go before this one takes over. If its answer gets lost, the next visit finds that it did.
	next := Used{Turn: max(h.used().Turn, theirs.Used.Turn) + 1, Name: h.Machine}
	if _, err = h.visit(ctx, meeting{Used: next, Arrived: given}); err != nil {
		return nil, err
	}
	if err = h.adopt(ctx, next.Turn, next.Name, ""); err != nil {
		return nil, err
	}
	go h.fetchFiles()
	return notes, nil
}

func (h *Hub) fetch(ctx context.Context, mineFirst bool) ([]string, string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	var got parcel
	if err := h.toOther(ctx, "POST", "/api/setup/give", parcel{Key: key.PublicKey().Bytes()}, &got); err != nil {
		return nil, "", err
	}
	got.MineFirst = mineFirst
	return h.unpackWith(ctx, key, got)
}

// handOver gives the turn to the other machine, which asked for it. This is the machine with the link.
func (h *Hub) handOver(ctx context.Context, theirs meeting) error {
	h.isMoving(true)
	defer h.isMoving(false)
	given, err := h.send(ctx, theirs, false)
	if err != nil {
		return err
	}
	if err := h.adopt(ctx, max(h.used().Turn, theirs.Used.Turn)+1, theirs.Name, given); err != nil {
		return err
	}
	if _, err = h.visit(ctx, meeting{}); err != nil {
		return err
	}
	go h.sendFiles()
	return nil
}

func (h *Hub) send(ctx context.Context, theirs meeting, theirsFirst bool) (string, error) {
	sent, given, err := h.pack(ctx, theirs.Key)
	if err != nil {
		return "", err
	}
	sent.MineFirst = theirsFirst
	return given, h.toOther(ctx, "POST", "/api/setup/take", sent, &struct{}{})
}

// askForTurn waits for the other machine, which has the link, to come by and give it.
func (h *Hub) askForTurn(ctx context.Context, before int) ([]string, error) {
	s := &h.setup
	s.mu.Lock()
	s.refused, s.notes, s.moving = "", nil, true
	s.mu.Unlock()
	defer h.isMoving(false)
	if err := h.changeUsed(func(u *Used) { u.Asks = true }); err != nil {
		return nil, err
	}
	for until := time.Now().Add(50 * time.Second); time.Now().Before(until) && ctx.Err() == nil; time.Sleep(200 * time.Millisecond) {
		u := h.used()
		s.mu.Lock()
		refused, notes := s.refused, s.notes
		s.mu.Unlock()
		if refused != "" {
			return nil, problem(http.StatusConflict, "%s", refused)
		}
		if u.Here && u.Turn > before {
			return notes, nil
		}
	}
	return nil, cmp.Or(h.changeUsed(func(u *Used) { u.Asks = false }), errAway)
}

// ---- By itself, on the machine that has the link

func (h *Hub) keepSetup(stop <-chan struct{}) {
	wait := setupEvery
	for {
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
		if wait = setupEvery; h.snapshot().Link != "" && h.setup.doing.TryLock() {
			if h.lookIn() != nil {
				wait = setupLater
			}
			h.setup.doing.Unlock()
		}
	}
}

// lookIn asks the other machine how things are, and does what is left to do.
func (h *Hub) lookIn() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s := &h.setup
	theirs, err := h.visit(ctx, meeting{})
	s.mu.Lock()
	s.needs, s.problem = "", ""
	switch {
	case errors.Is(err, errOtherPIN):
		s.needs = "pin"
	case errors.Is(err, errOlder):
		s.needs = "update"
	case err != nil && !errors.Is(err, errAway):
		s.problem = err.Error()
	}
	due := time.Now().After(s.mergeAt)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	mine := h.used()
	// Both went on without the other, as often. The next number settles it.
	if mine.Here && theirs.Used.Here && mine.Turn == theirs.Used.Turn && mine.Turn > 0 {
		if err := h.changeUsed(func(u *Used) { u.Turn++ }); err != nil {
			return err
		}
		mine.Turn++
		if theirs, err = h.visit(ctx, meeting{}); err != nil {
			return err
		}
	}
	if theirs.Used.Asks {
		if err := h.handOver(ctx, theirs); err != nil {
			text := err.Error()
			if errors.Is(err, errAway) {
				return err
			}
			_, err = h.visit(ctx, meeting{Refused: text})
			return err
		}
		return nil
	}
	// One went on without the other. What was new on the other comes along once both are open.
	if a, ok := find(h.Apps(ctx), cameras); !due || !ok || !a.Running || !theirs.Open {
		return nil
	}
	switch {
	case mine.Here && mine.Late && !theirs.Used.Here:
		var given string
		if _, given, err = h.fetch(ctx, true); err == nil {
			if err = h.changeUsed(func(u *Used) { u.Late = false }); err == nil {
				_, err = h.visit(ctx, meeting{Arrived: given})
			}
			go h.fetchFiles()
		}
	case theirs.Used.Here && theirs.Used.Late && !mine.Here:
		var given string
		if given, err = h.send(ctx, theirs, true); err == nil {
			err = h.adopt(ctx, 0, "", given)
			go h.sendFiles()
		}
	}
	if err != nil {
		log.Printf("bringing two set-ups together: %v", err)
		s.mu.Lock()
		s.mergeAt = time.Now().Add(time.Minute)
		s.mu.Unlock()
	}
	return nil
}

func (h *Hub) setupState() *Setup {
	s, linked := &h.setup, h.snapshot().Link != ""
	st := &Setup{Used: h.used()}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !linked && s.other == "" && st.Turn == 0 {
		return nil
	}
	st.Other, st.Moving = s.other, s.moving
	if linked {
		st.Needs, st.Error = s.needs, s.problem
	}
	return st
}

// ---- The set-up itself

// multicam asks the Multicam on this machine.
func (h *Hub) multicam(ctx context.Context, method, path string, send, get any) error {
	err := plainRefusal(h.appUpTo(ctx, maxSetup, cameras, method, path, send, get))
	var p Problem
	if errors.As(err, &p) {
		p.Text = strings.TrimPrefix(p.Text, "Multicam said: ")
		return p
	}
	return err
}

func (h *Hub) openCameras(ctx context.Context) error {
	if h.updating.busy() {
		return problem(http.StatusConflict, "Studio on %s is being updated. Try again in a few minutes.", h.Machine)
	}
	h.starting.Lock()
	defer h.starting.Unlock()
	a, ok := find(h.Apps(ctx), cameras)
	if !ok || !a.Installed {
		return problem(http.StatusConflict, "There is no Multicam on %s.", h.Machine)
	}
	_, err := h.startQuietly(ctx, a)
	return err
}

// pack is this machine's set-up, locked with the key of the one that gets it, and what Multicam calls it.
func (h *Hub) pack(ctx context.Context, to []byte) (parcel, string, error) {
	peer, err := ecdh.X25519().NewPublicKey(to)
	if err != nil {
		return parcel{}, "", problem(http.StatusBadRequest, "That wasn't understood.")
	}
	all, given, err := h.gather(ctx)
	if err != nil {
		return parcel{}, "", err
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return parcel{}, "", err
	}
	lock, err := lockBetween(key, peer, key.PublicKey(), peer)
	if err != nil {
		return parcel{}, "", err
	}
	plain, err := json.Marshal(all)
	if err != nil {
		return parcel{}, "", err
	}
	return parcel{Key: key.PublicKey().Bytes(), Sealed: lock.Seal(nil, nil, plain, nil)}, given, nil
}

// gather is this machine's set-up, open, and what Multicam calls it. It must be locked before it goes anywhere.
func (h *Hub) gather(ctx context.Context) (all everything, given string, err error) {
	if err := h.openCameras(ctx); err != nil {
		return all, "", err
	}
	if err := h.multicam(ctx, "POST", "/api/setup/give", struct{}{}, &all.Setup); err != nil {
		return all, "", err
	}
	var set struct {
		Given   string `json:"given"`
		Devices []struct {
			Plugin string `json:"plugin"`
		} `json:"devices"`
		Cameras []struct {
			Driver string `json:"driver"`
		} `json:"cameras"`
	}
	if json.Unmarshal(all.Setup, &set) != nil {
		return all, "", problem(http.StatusBadGateway, "Multicam's answer wasn't understood.")
	}
	var needed []string
	for _, d := range set.Devices {
		needed = append(needed, d.Plugin)
	}
	for _, c := range set.Cameras {
		if id, ok := strings.CutPrefix(c.Driver, "kit:"); ok {
			needed = append(needed, id)
		}
	}
	for _, id := range slices.Compact(slices.Sorted(slices.Values(needed))) {
		if d, err := h.store().Draft(id); err == nil && d.Kit != nil {
			all.Plugins = append(all.Plugins, kitPlugin{d.Plugin, d.Code})
		}
	}
	return all, set.Given, nil
}

func (h *Hub) unpack(ctx context.Context, p parcel) ([]string, string, error) {
	return h.unpackWith(ctx, h.setup.key, p)
}

// unpackWith puts another machine's set-up with the one here.
func (h *Hub) unpackWith(ctx context.Context, key *ecdh.PrivateKey, p parcel) ([]string, string, error) {
	var all everything
	broken := problem(http.StatusBadRequest, "The set-up didn't arrive whole. Try again.")
	from, err := ecdh.X25519().NewPublicKey(p.Key)
	if err != nil {
		return nil, "", broken
	}
	lock, err := lockBetween(key, from, from, key.PublicKey())
	if err != nil {
		return nil, "", broken
	}
	plain, err := lock.Open(nil, nil, p.Sealed, nil)
	if err != nil || json.Unmarshal(plain, &all) != nil {
		return nil, "", broken
	}
	return h.joinSetup(ctx, all, p.MineFirst)
}

// joinSetup joins another machine's set-up with the one here.
func (h *Hub) joinSetup(ctx context.Context, all everything, mineFirst bool) ([]string, string, error) {
	if err := h.openCameras(ctx); err != nil {
		return nil, "", err
	}
	for _, x := range all.Plugins {
		d := plugins.Draft{Plugin: x.Plugin, Code: x.Code}
		if d.Kit == nil || d.HTML != "" {
			continue
		}
		if err := h.store().Keep(d); err != nil {
			log.Printf("a plug-in from the other machine wasn't kept: %v", err)
		}
	}
	var said struct {
		Notes []string `json:"notes"`
	}
	err := h.multicam(ctx, "POST", "/api/setup/take", map[string]any{"setup": all.Setup, "mine_first": mineFirst}, &said)
	var set struct {
		Given string `json:"given"`
	}
	json.Unmarshal(all.Setup, &set)
	return said.Notes, set.Given, err
}

// lockBetween makes the lock that only two keys together can make. It keeps a set-up from whoever listens on the Wi-Fi. It can't
// tell that the other machine is the right one: the sign-in is for that.
func lockBetween(mine *ecdh.PrivateKey, theirs, sender, receiver *ecdh.PublicKey) (cipher.AEAD, error) {
	secret, err := mine.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, slices.Concat(sender.Bytes(), receiver.Bytes()), "gorillagear studio set-up 1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// toOther asks the other machine something about the set-up, which can take as long as starting Multicam there.
func (h *Hub) toOther(ctx context.Context, method, path string, send, get any) error {
	s := h.snapshot()
	data, err := json.Marshal(send)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, s.Link+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: s.LinkToken})
	res, err := slow.Do(req)
	if err != nil {
		return errAway
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return errOlder
	case http.StatusUnauthorized:
		return errOtherPIN
	default:
		err := otherProblem(res)
		if p := (Problem{}); errors.As(err, &p) && res.StatusCode == http.StatusFailedDependency {
			return Problem{res.StatusCode, p.Text}
		}
		return err
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSetup+1))
	if err != nil || len(body) > maxSetup || json.Unmarshal(body, get) != nil {
		return problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	return nil
}

// ---- Pictures and LUTs

type carriedFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

type carriedFiles struct {
	Files map[string]string `json:"files"` // and what tells whether two are the same
}

func (h *Hub) setupFiles(ctx context.Context) (f carriedFiles, err error) {
	err = h.multicam(ctx, "GET", "/api/setup/files", nil, &f)
	return f, err
}

func (h *Hub) setupFile(ctx context.Context, name string) (carriedFile, error) {
	var data string
	err := h.multicam(ctx, "GET", "/api/setup/file?name="+url.QueryEscape(name), nil, &data)
	return carriedFile{name, []byte(data)}, err
}

func (h *Hub) fetchFiles() {
	h.copyFiles(func(ctx context.Context) (from, to carriedFiles, err error) {
		if err = h.toOther(ctx, "GET", "/api/setup/files", nil, &from); err == nil {
			to, err = h.setupFiles(ctx)
		}
		return from, to, err
	}, func(ctx context.Context, name string) error {
		var f carriedFile
		if err := h.toOther(ctx, "GET", "/api/setup/file?name="+url.QueryEscape(name), nil, &f); err != nil {
			return err
		}
		return h.multicam(ctx, "POST", "/api/setup/file", carriedFile{name, f.Data}, nil)
	})
}

func (h *Hub) sendFiles() {
	h.copyFiles(func(ctx context.Context) (from, to carriedFiles, err error) {
		if from, err = h.setupFiles(ctx); err == nil {
			err = h.toOther(ctx, "GET", "/api/setup/files", nil, &to)
		}
		return from, to, err
	}, func(ctx context.Context, name string) error {
		f, err := h.setupFile(ctx, name)
		if err != nil {
			return err
		}
		return h.toOther(ctx, "POST", "/api/setup/file", f, &struct{}{})
	})
}

// copyFiles copies what is missing or different, one at a time. Everything works without them, so what fails is left out.
func (h *Hub) copyFiles(both func(context.Context) (from, to carriedFiles, err error), one func(context.Context, string) error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	from, to, err := both(ctx)
	if err != nil {
		log.Printf("the pictures of the scenes: %v", err)
		return
	}
	for name, sum := range from.Files {
		if to.Files[name] == sum {
			continue
		}
		if err := one(ctx, name); err != nil {
			log.Printf("a picture of a scene, or a LUT: %v", err)
		}
	}
}
