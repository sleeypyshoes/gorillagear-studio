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
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Copy my setup: what is set up on one of a person's machines is copied to another, accounts and keys too if they want that.
//
// The machine that gets it asks. Somebody at the one that gives it presses Allow, each time, after comparing a number on both
// screens. The number is made from a new key of each machine. The one that asks says first which key it will use, without showing
// it (commit), and shows it once it has the other's. So somebody in between, who has to use keys of their own, gets another number
// on one of the screens, and can't try keys until it fits. What is copied is locked with those same two keys.
//
// It is part of connecting two machines: one Allow lets a machine in and copies the set-up. Whichever of the two is set up gives it. If
// that is the machine that asks (gives), a yes is needed there too, that the numbers match, before anything leaves it.
//
// No key is ever shown on a page, given to an AI or written to the log. copyitems.go has what is copied, copysame.go what keeps it
// the same afterwards.

const (
	copyWaits  = 3 * time.Minute  // how long a question stands
	copyHere   = 15 * time.Second // and only while the other machine keeps asking after it
	copyLasts  = 15 * time.Minute // for what comes after the yes
	copyMost   = 3                // waiting at once
	copyFile   = "copy.json"      // which machines are kept the same. It has their keys, so it is this user's only
	beforeFile = "copy-before.json"
)

// The parts a person chooses from.
const (
	copyCameras  = "cameras"
	copyAfter    = "after"
	copyAccounts = "accounts"
	copyPlugins  = "plugins"
	copyRooms    = "rooms"
)

var copyGroups = []string{copyCameras, copyAfter, copyAccounts, copyPlugins, copyRooms}

// copyAsk is a machine that wants a copy, as the page of the one that gives it shows it.
type copyAsk struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Number   string   `json:"number"`
	Groups   []string `json:"groups"`
	Accounts []string `json:"accounts"` // their names
	Keep     bool     `json:"keep"`
	Gives    bool     `json:"gives"` // it wants to set this one up, instead of getting a copy
	Joins    bool     `json:"joins"` // and it isn't in yet: the same yes lets it in

	from, token  string
	commit       []byte
	key          *ecdh.PrivateKey
	theirs       *ecdh.PublicKey
	state        string // "", "waiting", "packing", "ready", "no" or "failed". For one that gives: "allowed", "putting", "done"
	why          string
	sealed       []byte
	got          *copied
	files        map[string]string // here already
	at, lookedAt time.Time
}

type copying struct {
	mu   sync.Mutex
	asks []*copyAsk           // here, by others
	no   map[string]time.Time // where a refused one came from
	get  *getting             // this machine's own
	stop context.CancelFunc

	doing sync.Mutex // held while something here is changed by a copy
	file  sync.Mutex // copy.json
}

// getting is how this machine's own copy is getting on.
type getting struct {
	Machine string   `json:"machine"`
	Name    string   `json:"name"`
	Gives   bool     `json:"gives"`             // this machine's set-up goes there
	State   string   `json:"state"`             // "asking", "number", "copying", "done" or "failed"
	Matched bool     `json:"matched,omitempty"` // for one that gives: the person said that the numbers are the same
	Number  string   `json:"number,omitempty"`
	Groups  []string `json:"groups"`
	Keep    bool     `json:"keep"`
	Error   string   `json:"error,omitempty"`
	Got     *copied  `json:"got,omitempty"`

	base, token string // where the other is
	is          suite.Pong
	joins       bool // it hasn't let this one in yet
}

// copied is what came of it.
type copied struct {
	Did      []string `json:"did"`
	Left     []string `json:"left"`     // for the person to do
	Using    string   `json:"using"`    // the machine that still uses the cameras
	Accounts bool     `json:"accounts"` // they came along
}

// luggage is what is sent, locked.
type luggage struct {
	Name    string                     `json:"name"`
	Cameras *everything                `json:"cameras,omitempty"`
	Files   map[string]string          `json:"files,omitempty"` // pictures and LUTs, which are fetched afterwards
	Uses    bool                       `json:"uses,omitempty"`  // that machine uses the cameras now
	Items   map[string]json.RawMessage `json:"items"`
	Groups  []string                   `json:"groups"`
	Failed  map[string]string          `json:"failed,omitempty"` // by group: why it couldn't be given
}

// ---- The two keys

func sealer(mine *ecdh.PrivateKey, theirs *ecdh.PublicKey, asks, gives []byte, use string) (cipher.AEAD, []byte, error) {
	secret, err := mine.ECDH(theirs)
	if err != nil {
		return nil, nil, err
	}
	key, err := hkdf.Key(sha256.New, secret, slices.Concat(asks, gives), "gorillagear studio copy 1 "+use, 32)
	if err != nil {
		return nil, nil, err
	}
	lock, err := lockWith(key)
	return lock, key, err
}

func lockWith(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func promise(key, salt []byte) []byte {
	sum := sha256.Sum256(slices.Concat([]byte("gorillagear studio copy promise 1"), key, salt))
	return sum[:]
}

// numberOf is what both screens show.
func numberOf(asks, gives, salt []byte) string {
	sum := sha256.Sum256(slices.Concat([]byte("gorillagear studio copy number 1"), asks, gives, salt))
	n := binary.BigEndian.Uint64(sum[:]) % 1_000_000
	return fmt.Sprintf("%03d %03d", n/1000, n%1000)
}

// ---- The machine that gives it

func (c *copying) tidy() {
	now := time.Now()
	c.asks = slices.DeleteFunc(c.asks, func(a *copyAsk) bool {
		if a.state == "" || a.state == "waiting" {
			return now.Sub(a.at) > copyWaits || now.Sub(a.lookedAt) > copyHere
		}
		return now.Sub(a.at) > copyLasts
	})
	for at, t := range c.no {
		if now.Sub(t) > notAgain {
			delete(c.no, at)
		}
	}
}

func (c *copying) find(id string) *copyAsk {
	c.tidy()
	for _, a := range c.asks {
		if a.ID == id && id != "" {
			return a
		}
	}
	return nil
}

func (c *copying) waiting() []copyAsk {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tidy()
	list := []copyAsk{}
	for _, a := range c.asks {
		if a.state == "waiting" {
			list = append(list, copyAsk{ID: a.ID, Name: a.Name, Kind: a.Kind, Number: a.Number, Groups: a.Groups, Accounts: a.Accounts, Keep: a.Keep, Gives: a.Gives, Joins: a.Joins})
		}
	}
	return list
}

type copyHello struct {
	Name   string   `json:"name"`
	Kind   string   `json:"kind"`
	Commit []byte   `json:"commit"`
	Groups []string `json:"groups"`
	Keep   bool     `json:"keep"`
	Gives  bool     `json:"gives,omitempty"`
}

type copyKey struct {
	ID   string `json:"id"`
	Key  []byte `json:"key"`
	Salt []byte `json:"salt,omitempty"`
}

var errCopyGone = problem(http.StatusGone, "That question isn't standing any more. Start again.")

func (h *Hub) copyAsked(r *http.Request) (copyKey, error) {
	var ask copyHello
	if err := body(r, &ask); err != nil {
		return copyKey{}, err
	}
	groups := chosenGroups(ask.Groups)
	if len(ask.Commit) != sha256.Size || len(groups) == 0 {
		return copyKey{}, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return copyKey{}, err
	}
	name, _ := called(ask.Name, "", "")
	a := &copyAsk{ID: rand.Text(), Name: name, Kind: short(ask.Kind, 20), Groups: groups, Accounts: []string{}, Keep: ask.Keep, Gives: ask.Gives, from: from(r).String(), commit: ask.Commit, key: key,
		at: time.Now(), lookedAt: time.Now()}
	if !isLocal(r) || tokenOf(r) != "" {
		if d, waiting, _ := h.askers.look(tokenOf(r)); waiting {
			a.Joins, a.token, a.Name, a.Kind = true, d.token, d.Name, d.Kind
		}
	}
	if !ask.Gives && slices.Contains(groups, copyAccounts) {
		a.Accounts = h.copySummary(r.Context()).Accounts
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tidy()
	if _, refused := c.no[a.from]; refused {
		return copyKey{}, problem(http.StatusTooManyRequests, "Someone pressed Not now on %s. Try again in a couple of minutes.", h.name())
	}
	// One that starts again has one question, not two.
	c.asks = slices.DeleteFunc(c.asks, func(o *copyAsk) bool {
		return o.from == a.from && o.Name == a.Name && (o.state == "" || o.state == "waiting")
	})
	still := 0
	for _, o := range c.asks {
		if o.state == "" || o.state == "waiting" {
			still++
		}
	}
	if still >= copyMost {
		return copyKey{}, problem(http.StatusTooManyRequests, "Too many devices are asking %s just now. Try again in a few minutes.", h.name())
	}
	c.asks = append(c.asks, a)
	return copyKey{ID: a.ID, Key: key.PublicKey().Bytes()}, nil
}

func chosenGroups(groups []string) []string {
	return slices.DeleteFunc(slices.Clone(copyGroups), func(g string) bool { return !slices.Contains(groups, g) })
}

// copyShown is the asking machine showing its key, which has to be the one it promised.
func (h *Hub) copyShown(r *http.Request) (any, error) {
	var ask copyKey
	if err := body(r, &ask); err != nil {
		return nil, err
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.find(ask.ID)
	if a == nil || a.state != "" {
		return nil, errCopyGone
	}
	key, err := ecdh.X25519().NewPublicKey(ask.Key)
	if err != nil || len(ask.Salt) != 32 || subtle.ConstantTimeCompare(promise(ask.Key, ask.Salt), a.commit) != 1 {
		c.asks = slices.DeleteFunc(c.asks, func(o *copyAsk) bool { return o == a })
		return nil, problem(http.StatusBadRequest, "The two devices didn't agree, so nothing was copied. Start again.")
	}
	a.theirs, a.state, a.Number = key, "waiting", numberOf(ask.Key, a.key.PublicKey().Bytes(), ask.Salt)
	go h.copyOnPrompter(a.ID)
	return struct{}{}, nil
}

// copyLook is how the question is getting on.
type copyLook struct {
	State  string `json:"state"`
	Why    string `json:"why,omitempty"`
	Sealed []byte `json:"sealed,omitempty"`
	// For one that gives: how it went, and which pictures are there already
	Got   *copied           `json:"got,omitempty"`
	Files map[string]string `json:"files,omitempty"`
}

func (h *Hub) copyLooked(r *http.Request) (copyLook, error) {
	var ask copyKey
	if err := body(r, &ask); err != nil {
		return copyLook{}, err
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.find(ask.ID)
	if a == nil {
		return copyLook{}, errCopyGone
	}
	a.lookedAt = time.Now()
	return copyLook{a.state, a.why, a.sealed, a.got, a.files}, nil
}

func (h *Hub) copyAllowed(r *http.Request) error {
	var ask struct {
		ID   string `json:"id"`
		Yes  bool   `json:"yes"`
		Keys bool   `json:"keys"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !h.mayLetIn(r) {
		return problem(http.StatusForbidden, "Press that on the machine itself, or on a device that's already in.")
	}
	return h.copyAnswer(ask.ID, ask.Yes, ask.Keys, from(r).String(), isLocal(r))
}

func (h *Hub) copyAnswer(id string, yes, keys bool, by string, local bool) error {
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.find(id)
	if a == nil || a.state != "waiting" {
		return errCopyGone
	}
	// It is signed in here, but the yes has to come from somebody at this end.
	if !local && by == a.from {
		return problem(http.StatusForbidden, "Press Allow on %s itself, or on another device that's already in.", h.name())
	}
	if !yes {
		if a.state = "no"; c.no == nil {
			c.no = map[string]time.Time{}
		}
		c.no[a.from] = time.Now()
		if a.Joins {
			h.askers.take(func(d *Asker) bool { return d.token == a.token }, true)
		}
		return nil
	}
	if a.Joins {
		if err := suite.AllowDevice(h.Dir, a.token, a.Name, a.Kind); err != nil {
			return saved(err)
		}
		h.askers.take(func(d *Asker) bool { return d.token == a.token }, false)
	}
	if !keys {
		a.Groups = slices.DeleteFunc(slices.Clone(a.Groups), func(g string) bool { return g == copyAccounts })
	}
	a.at = time.Now()
	if a.Gives {
		a.state = "allowed"
		return nil
	}
	a.state = "packing"
	go h.copyPack(a, a.Groups)
	return nil
}

// copyOnPrompter shows the question on PiPrompter's screens too, which can fill this one, for as long as it stands.
func (h *Hub) copyOnPrompter(id string) {
	h.tellAsks()
	for still := true; still; {
		select {
		case <-h.closed:
			return
		case <-time.After(time.Second):
		}
		still = slices.ContainsFunc(h.copying.waiting(), func(a copyAsk) bool { return a.ID == id })
	}
	h.tellAsks()
}

// asRequests is the same question in the shape that PiPrompter knows.
func (c *copying) asRequests() []request {
	list := []request{}
	for _, a := range c.waiting() {
		what := "have a copy of your setup"
		if a.Gives {
			what = "set this device up the way it is"
		} else if len(a.Accounts) > 0 {
			what += ", accounts and keys too"
		}
		if a.Joins {
			what = "connect and " + what
		}
		list = append(list, request{ID: a.ID, By: a.Name, What: what, Note: "Say yes only if it shows the number " + a.Number + ".", Asked: time.Now().UnixMilli()})
	}
	return list
}

// copyPack gets it ready for the machine that asked, which can take as long as starting an app.
func (h *Hub) copyPack(a *copyAsk, groups []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	asks, gives := a.theirs.Bytes(), a.key.PublicKey().Bytes()
	sealed, err := h.copySeal(ctx, a.key, a.theirs, asks, gives, groups)
	if err == nil && a.Keep {
		err = h.keepWith(ctx, a.key, a.theirs, asks, gives, copyPeer{ID: a.ID, Name: a.Name, Kind: a.Kind, Groups: groups})
	}
	h.copying.mu.Lock()
	defer h.copying.mu.Unlock()
	if err != nil {
		log.Printf("packing the set-up: %v", err)
		a.state, a.why = "failed", "It couldn't be put together on "+h.name()+". Try again."
		return
	}
	a.state, a.sealed, a.at = "ready", sealed, time.Now()
}

// copySeal gets everything together, locked.
func (h *Hub) copySeal(ctx context.Context, key *ecdh.PrivateKey, theirs *ecdh.PublicKey, asks, gives []byte, groups []string) ([]byte, error) {
	l := luggage{Name: h.Machine, Groups: groups}
	l.Items, l.Failed = h.copyItems(ctx, groups, true)
	if slices.Contains(groups, copyCameras) && h.usable(ctx, cameras, true) {
		if all, _, err := h.gather(ctx); err != nil {
			l.Failed[copyCameras] = sayWhy(err)
		} else {
			l.Cameras, l.Uses = &all, h.used().Here
			if files, err := h.setupFiles(ctx); err == nil {
				l.Files = files.Files
			}
		}
	}
	plain, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	lock, _, err := sealer(key, theirs, asks, gives, "parcel")
	if err != nil {
		return nil, err
	}
	return lock.Seal(nil, nil, plain, []byte("setup")), nil
}

// keepWith has the two kept the same from now on, with a key of their own for it.
func (h *Hub) keepWith(ctx context.Context, key *ecdh.PrivateKey, theirs *ecdh.PublicKey, asks, gives []byte, p copyPeer) error {
	if !keepable(p.Groups) {
		return nil
	}
	_, same, err := sealer(key, theirs, asks, gives, "same")
	if err != nil {
		return err
	}
	if _, _, err := h.marked(ctx, p.Groups); err != nil { // what changes after this is a change
		return err
	}
	p.Key = same
	return h.changeCopies(func(k *copies) { k.add(p) })
}

func (h *Hub) copyOpen(sealed []byte, key *ecdh.PrivateKey, theirs *ecdh.PublicKey, asks, gives []byte, groups []string) (l luggage, lock cipher.AEAD, err error) {
	if lock, _, err = sealer(key, theirs, asks, gives, "parcel"); err != nil {
		return l, nil, err
	}
	plain, err := lock.Open(nil, nil, sealed, []byte("setup"))
	if err != nil || json.Unmarshal(plain, &l) != nil {
		return l, nil, problem(http.StatusBadGateway, "It didn't arrive whole, so nothing was changed. Try again.")
	}
	l.Groups = slices.DeleteFunc(chosenGroups(l.Groups), func(x string) bool { return !slices.Contains(groups, x) })
	return l, lock, nil
}

// copyGiven is a machine that was allowed to, setting this one up.
func (h *Hub) copyGiven(r *http.Request) (any, error) {
	var ask struct {
		ID     string `json:"id"`
		Sealed []byte `json:"sealed"`
	}
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2*maxSetup)).Decode(&ask) != nil {
		return nil, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.find(ask.ID)
	if a == nil || !a.Gives || a.state != "allowed" {
		return nil, errCopyGone
	}
	asks, gives := a.theirs.Bytes(), a.key.PublicKey().Bytes()
	l, _, err := h.copyOpen(ask.Sealed, a.key, a.theirs, asks, gives, a.Groups)
	if err != nil {
		return nil, err
	}
	a.state, a.at = "putting", time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		got, err := h.copyPutIn(ctx, a.Name, l, a.ID)
		if err == nil && a.Keep {
			err = h.keepWith(ctx, a.key, a.theirs, asks, gives, copyPeer{ID: a.ID, Name: a.Name, Kind: a.Kind, Groups: l.Groups})
		}
		files, _ := h.setupFiles(ctx)
		c.mu.Lock()
		defer c.mu.Unlock()
		if a.state, a.got, a.files, a.at = "done", got, files.Files, time.Now(); err != nil {
			a.state, a.why = "failed", sayWhy(err)
		}
	}()
	return struct{}{}, nil
}

// copyFileGiven takes one picture or LUT from it, afterwards.
func (h *Hub) copyFileGiven(r *http.Request) error {
	var ask struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Sealed []byte `json:"sealed"`
	}
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 2*maxSetup)).Decode(&ask) != nil {
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	c := &h.copying
	c.mu.Lock()
	a := c.find(ask.ID)
	ok := a != nil && a.Gives && a.state == "done" && slices.Contains(a.Groups, copyCameras)
	c.mu.Unlock()
	if !ok {
		return errCopyGone
	}
	lock, _, err := sealer(a.key, a.theirs, a.theirs.Bytes(), a.key.PublicKey().Bytes(), "parcel")
	if err != nil {
		return err
	}
	data, err := lock.Open(nil, nil, ask.Sealed, []byte("file "+ask.Name))
	if err != nil {
		return problem(http.StatusForbidden, "That isn't from the device it says it is.")
	}
	return h.multicam(r.Context(), "POST", "/api/setup/file", carriedFile{ask.Name, data}, nil)
}

// copyFileAsked gives one picture or LUT, locked like the rest.
func (h *Hub) copyFileAsked(r *http.Request) (copyLook, error) {
	var ask struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := body(r, &ask); err != nil {
		return copyLook{}, err
	}
	c := &h.copying
	c.mu.Lock()
	a := c.find(ask.ID)
	ok := a != nil && !a.Gives && a.state == "ready" && slices.Contains(a.Groups, copyCameras)
	c.mu.Unlock()
	if !ok {
		return copyLook{}, errCopyGone
	}
	f, err := h.setupFile(r.Context(), ask.Name)
	if err != nil {
		return copyLook{}, err
	}
	lock, _, err := sealer(a.key, a.theirs, a.theirs.Bytes(), a.key.PublicKey().Bytes(), "parcel")
	if err != nil {
		return copyLook{}, err
	}
	return copyLook{State: "ready", Sealed: lock.Seal(nil, nil, f.Data, []byte("file "+ask.Name))}, nil
}

func (h *Hub) copyDropped(r *http.Request) error {
	var ask copyKey
	if err := body(r, &ask); err != nil {
		return err
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asks = slices.DeleteFunc(c.asks, func(a *copyAsk) bool { return a.ID == ask.ID })
	return nil
}

// ---- The machine that gets it

// askSlow asks another machine something that can take a while, such as starting an app there.
func (h *Hub) askSlow(ctx context.Context, id, path string, send, get any) error {
	base, token, err := h.machineAt(id)
	if err != nil {
		return err
	}
	return askAt(ctx, base, token, path, send, get)
}

func askAt(ctx context.Context, base, token, path string, send, get any) error {
	data, err := json.Marshal(send)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: token})
	res, err := slow.Do(req)
	if err != nil {
		return errAway
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return problem(http.StatusConflict, "Studio there is too old for this. Update it there first.")
	case http.StatusGone:
		return errCopyGone
	default:
		return otherProblem(res)
	}
	all, err := io.ReadAll(io.LimitReader(res.Body, 2*maxSetup+1))
	if err != nil || len(all) > 2*maxSetup || json.Unmarshal(all, get) != nil {
		return problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	return nil
}

func (h *Hub) copyStart(r *http.Request) error {
	var ask struct {
		Machine string   `json:"machine"` // one that is connected, or "" for the one that is being asked to let this one in
		Gives   bool     `json:"gives"`
		Groups  []string `json:"groups"` // none: everything
		Keep    bool     `json:"keep"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !isLocal(r) {
		return problem(http.StatusForbidden, "Do that on %s itself, as accounts are copied.", h.name())
	}
	if ask.Groups == nil {
		ask.Groups = copyGroups
	}
	groups := chosenGroups(ask.Groups)
	if len(groups) == 0 {
		return problem(http.StatusBadRequest, "Choose at least one thing to copy.")
	}
	g := &getting{Machine: ask.Machine, State: "asking", Gives: ask.Gives, Groups: groups, Keep: ask.Keep}
	if ask.Machine == "" {
		j := &h.joining
		j.mu.Lock()
		g.base, g.token, g.is, g.joins = j.base, j.token, j.is, true
		j.mu.Unlock()
		if g.base == "" || g.token == "" {
			return problem(http.StatusConflict, "That device isn't being connected any more. Start again.")
		}
		g.Name, _ = called(g.is.Machine, "", "")
	} else {
		var err error
		if g.Name, _, err = h.copyFrom(ask.Machine); err != nil {
			return err
		}
		if g.base, g.token, err = h.machineAt(ask.Machine); err != nil {
			return err
		}
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.get != nil && c.get.State == "copying" {
		return problem(http.StatusConflict, "Something is being copied already.")
	}
	if c.stop != nil {
		c.stop()
	}
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Minute)
	c.get, c.stop = g, stop
	go func() {
		defer stop()
		got, err := h.copyDo(ctx, g)
		h.saysCopy(g, func() {
			if g.State, g.Got = "done", got; err != nil {
				g.State, g.Error = "failed", sayWhy(err)
			}
		})
	}()
	return nil
}

// copyMatched is the person here saying that both screens show the same number, before anything leaves this machine.
func (h *Hub) copyMatched(r *http.Request) error {
	var ask struct {
		Keys bool `json:"keys"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !isLocal(r) {
		return problem(http.StatusForbidden, "Do that on %s itself, as accounts are copied.", h.name())
	}
	c := &h.copying
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.get == nil || !c.get.Gives || c.get.State != "number" {
		return errCopyGone
	}
	if c.get.Matched = true; !ask.Keys {
		c.get.Groups = slices.DeleteFunc(slices.Clone(c.get.Groups), func(g string) bool { return g == copyAccounts })
	}
	return nil
}

func (h *Hub) saysCopy(g *getting, change func()) {
	h.copying.mu.Lock()
	defer h.copying.mu.Unlock()
	change()
}

// copyFrom is a machine's name and kind.
func (h *Hub) copyFrom(id string) (name, kind string, err error) {
	if _, _, err = h.machineAt(id); err != nil {
		return "", "", err
	}
	s := h.snapshot()
	if id == "other" {
		return cmp.Or(s.LinkName, "The other machine"), s.LinkKind, nil
	}
	i := slices.IndexFunc(s.Beside, func(b Beside) bool { return b.ID == id })
	if i < 0 {
		return "", "", problem(http.StatusNotFound, "That machine isn't connected any more.")
	}
	return s.Beside[i].Name, s.Beside[i].Kind, nil
}

func sayWhy(err error) string {
	var p Problem
	if errors.As(plainRefusal(err), &p) {
		return p.Text
	}
	if errors.Is(err, errAway) {
		return "The other machine isn't answering. Is it on, with Studio open?"
	}
	log.Printf("copying a set-up: %v", err)
	return "Something went wrong. Try again."
}

// copyDo asks the other machine, waits for the yes, and copies.
func (h *Hub) copyDo(ctx context.Context, g *getting) (*copied, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	mine, salt := key.PublicKey().Bytes(), make([]byte, 32)
	rand.Read(salt)
	tell := func(ctx context.Context, path string, send, get any) error {
		return askAt(ctx, g.base, g.token, path, send, get)
	}
	var theirs copyKey
	if err := tell(ctx, "/api/copy/ask", copyHello{h.Machine, h.Kind, promise(mine, salt), g.Groups, g.Keep, g.Gives}, &theirs); err != nil {
		return nil, err
	}
	peer, err := ecdh.X25519().NewPublicKey(theirs.Key)
	if err != nil {
		return nil, problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	if err := tell(ctx, "/api/copy/show", copyKey{theirs.ID, mine, salt}, &struct{}{}); err != nil {
		return nil, err
	}
	h.saysCopy(g, func() { g.State, g.Number = "number", numberOf(mine, theirs.Key, salt) })
	// wait looks until the other machine says one of these.
	wait := func(until ...string) (copyLook, error) {
		for misses := 0; ; {
			select {
			case <-ctx.Done():
				ctx, stop := context.WithTimeout(context.Background(), linkTimeout)
				defer stop()
				tell(ctx, "/api/copy/drop", copyKey{ID: theirs.ID}, &struct{}{})
				return copyLook{}, problem(http.StatusConflict, "It was stopped.")
			case <-h.closed:
				return copyLook{}, errAway
			case <-time.After(copyEvery):
			}
			var look copyLook
			err := tell(ctx, "/api/copy/look", copyKey{ID: theirs.ID}, &look)
			switch {
			case ctx.Err() != nil:
				continue
			case errors.Is(err, errAway):
				if misses++; misses < 5 {
					continue
				}
				return look, err
			case errors.Is(err, errCopyGone):
				return look, problem(http.StatusGone, "Nobody pressed Allow on %s in time. Start again.", g.Name)
			case err != nil:
				return look, err
			case look.State == "no":
				return look, problem(http.StatusForbidden, "Somebody pressed Not now on %s. Nothing was copied.", g.Name)
			case look.State == "failed":
				return look, problem(http.StatusBadGateway, "%s", look.Why)
			}
			misses = 0
			if look.State != "waiting" && g.joins { // let in by the same yes
				if err := h.copyConnected(ctx, g); err != nil {
					return look, err
				}
			}
			if look.State == "packing" || look.State == "ready" {
				h.saysCopy(g, func() { g.State = "copying" })
			}
			if slices.Contains(until, look.State) {
				return look, nil
			}
		}
	}
	keep := func(ctx context.Context, groups []string, got *copied) {
		if !g.Keep {
			return
		}
		_, kind, _ := h.copyFrom(g.Machine)
		if err := h.keepWith(ctx, key, peer, mine, theirs.Key, copyPeer{ID: theirs.ID, Name: g.Name, Kind: kind, Groups: groups, Machine: g.Machine}); err != nil {
			log.Print(err)
			got.Left = append(got.Left, "They couldn't be kept the same from now on. Copy again to try that once more.")
		}
	}
	if g.Gives {
		return h.copyGive(ctx, g, theirs.ID, key, peer, mine, theirs.Key, tell, wait, keep)
	}
	look, err := wait("ready")
	if err != nil {
		return nil, err
	}
	l, lock, err := h.copyOpen(look.Sealed, key, peer, mine, theirs.Key, g.Groups)
	if err != nil {
		return nil, err
	}
	// From here on nothing stops it halfway.
	ctx = context.WithoutCancel(ctx)
	got, err := h.copyPutIn(ctx, g.Name, l, theirs.ID)
	if err != nil {
		return nil, err
	}
	keep(ctx, l.Groups, got)
	if len(l.Files) == 0 {
		return got, nil
	}
	go h.copyFiles(func(ctx context.Context) (from, to carriedFiles, err error) {
		to, err = h.setupFiles(ctx)
		return carriedFiles{l.Files}, to, err
	}, func(ctx context.Context, name string) error {
		var f copyLook
		if err := tell(ctx, "/api/copy/file", map[string]string{"id": theirs.ID, "name": name}, &f); err != nil {
			return err
		}
		data, err := lock.Open(nil, nil, f.Sealed, []byte("file "+name))
		if err != nil {
			return err
		}
		return h.multicam(ctx, "POST", "/api/setup/file", carriedFile{name, data}, nil)
	})
	return got, nil
}

// copyGive sets the other machine up like this one. It takes a yes on both: there, that it may be changed, and here, that the numbers
// are the same, so that the keys go to the right one.
func (h *Hub) copyGive(ctx context.Context, g *getting, id string, key *ecdh.PrivateKey, peer *ecdh.PublicKey, asks, gives []byte,
	tell func(context.Context, string, any, any) error, wait func(...string) (copyLook, error), keep func(context.Context, []string, *copied)) (*copied, error) {
	if _, err := wait("allowed"); err != nil {
		return nil, err
	}
	var groups []string
	for {
		var matched bool
		h.saysCopy(g, func() {
			if matched, groups = g.Matched, g.Groups; matched {
				g.State = "copying"
			}
		})
		if matched {
			break
		}
		if _, err := wait("allowed"); err != nil { // so that it hears when it is stopped
			return nil, err
		}
	}
	sealed, err := h.copySeal(ctx, key, peer, asks, gives, groups)
	if err != nil {
		return nil, err
	}
	if err := tell(ctx, "/api/copy/put", map[string]any{"id": id, "sealed": sealed}, &struct{}{}); err != nil {
		return nil, err
	}
	look, err := wait("done")
	if err != nil {
		return nil, err
	}
	got := look.Got
	if got == nil {
		got = &copied{Did: []string{}, Left: []string{}}
	}
	keep(context.WithoutCancel(ctx), groups, got)
	if slices.Contains(groups, copyCameras) && h.usable(ctx, cameras, false) {
		lock, _, err := sealer(key, peer, asks, gives, "parcel")
		if err != nil {
			return nil, err
		}
		go h.copyFiles(func(ctx context.Context) (from, to carriedFiles, err error) {
			from, err = h.setupFiles(ctx)
			return from, carriedFiles{look.Files}, err
		}, func(ctx context.Context, name string) error {
			f, err := h.setupFile(ctx, name)
			if err != nil {
				return err
			}
			return tell(ctx, "/api/copy/putfile", map[string]any{"id": id, "name": name, "sealed": lock.Seal(nil, nil, f.Data, []byte("file "+name))}, &struct{}{})
		})
	}
	return got, nil
}

// copyConnected keeps the machine that has just let this one in.
func (h *Hub) copyConnected(ctx context.Context, g *getting) error {
	h.joining.mu.Lock()
	defer h.joining.mu.Unlock()
	if _, err := h.connected(ctx, g.base, g.token, g.is); err != nil {
		return err
	}
	id := h.idAt(g.base)
	if id == "" {
		return errAway
	}
	h.saysCopy(g, func() { g.Machine, g.joins = id, false })
	return nil
}

var copyEvery = time.Second

// before is what was here, for Put it back.
type before struct {
	Version int                        `json:"version"`
	From    string                     `json:"from"`
	At      int64                      `json:"at"`
	Peer    string                     `json:"peer"`
	Cameras bool                       `json:"cameras"`
	Items   map[string]json.RawMessage `json:"items"` // null: it wasn't here
}

func (h *Hub) copyPutIn(ctx context.Context, theirName string, l luggage, peer string) (*copied, error) {
	h.copying.doing.Lock()
	defer h.copying.doing.Unlock()
	got := &copied{Did: []string{}, Left: []string{}}
	has := func(group string) bool { return slices.Contains(l.Groups, group) }
	for item := range l.Items { // only what was asked for
		if !has(groupOf(item)) {
			delete(l.Items, item)
		}
	}
	was := before{Version: 1, From: theirName, At: time.Now().UnixMilli(), Peer: peer, Items: map[string]json.RawMessage{}}
	mine, unknown := h.copyItems(ctx, l.Groups, true)
	for item := range l.Items {
		// What can't be read here couldn't be put back either.
		if why := unknown[groupOf(item)]; why != "" && mine[item] == nil {
			l.Failed = noted(l.Failed, groupOf(item), why)
			delete(l.Items, item)
			continue
		}
		was.Items[item] = mine[item]
	}
	if l.Cameras != nil && has(copyCameras) {
		if err := h.openCameras(ctx); err != nil {
			l.Failed, l.Cameras = noted(l.Failed, copyCameras, sayWhy(err)), nil
		} else if err := h.multicam(ctx, "POST", "/api/setup/remember", struct{}{}, nil); err != nil {
			l.Failed, l.Cameras = noted(l.Failed, copyCameras, sayWhy(err)), nil
		} else {
			was.Cameras = true
		}
	}
	if err := suite.WriteJSON(filepath.Join(h.Dir, beforeFile), was); err != nil {
		return nil, problem(http.StatusInternalServerError, "What is here now couldn't be kept, so nothing was changed. Is the disk full?")
	}
	put, failed := h.putItems(ctx, l.Items)
	h.markCopied(ctx, l.Groups, put)
	if has(copyAfter) && slices.Contains(put, "after") {
		got.Did = append(got.Did, "After filming is set as it is on "+theirName)
	}
	var accounts []string
	added, rooms := 0, 0
	for _, item := range put {
		if groupOf(item) == copyRooms {
			rooms++
		} else if groupOf(item) == copyPlugins && was.Items[item] == nil {
			added++
		} else if name := accountName(item, l.Items[item]); name != "" && !slices.Contains(accounts, name) {
			accounts = append(accounts, name)
		}
	}
	if len(accounts) > 0 {
		got.Accounts = true
		got.Did = append(got.Did, "Signed in: "+strings.Join(accounts, ", "))
	}
	if l.Cameras != nil {
		notes, _, err := h.joinSetup(ctx, *l.Cameras, false)
		if err != nil {
			l.Failed = noted(l.Failed, copyCameras, sayWhy(err))
		} else {
			got.Did = append(got.Did, listOf(countKit(l.Cameras.Setup), "The cameras and lights")+", beside what was here")
			got.Left = append(got.Left, notes...)
			// One machine uses them at a time, and that one does now.
			if l.Uses && h.used().Turn == 0 {
				if err := h.adopt(ctx, 1, l.Name, ""); err != nil {
					log.Print(err)
				}
			}
			if u := h.used(); !u.Here {
				got.Using = u.Name
			}
		}
	}
	if rooms > 0 {
		got.Did = append(got.Did, plural(rooms, "3D room")+" from the room builder")
	}
	if added > 0 {
		got.Did = append(got.Did, plural(added, "plug-in")+" added")
		got.Left = append(got.Left, "Switch on the plug-ins you want here, in Settings, Plug-ins. What one may do is agreed to on each device.")
	}
	for _, group := range copyGroups {
		if why := cmp.Or(l.Failed[group], failed[group]); why != "" && has(group) {
			got.Left = append(got.Left, copyNames[group]+" didn't come along, or not all of it. "+why)
		}
	}
	return got, nil
}

var copyNames = map[string]string{copyCameras: "Cameras and lights", copyAfter: "After filming", copyAccounts: "Accounts and keys", copyPlugins: "Plug-ins", copyRooms: "3D rooms"}

func noted(m map[string]string, group, why string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[group] = why
	return m
}

func listOf(list []string, none string) string {
	if len(list) == 0 {
		return none
	}
	return strings.Join(list, ", ")
}

// copyBack puts back what was here before the last copy.
func (h *Hub) copyBack(ctx context.Context) error {
	h.copying.doing.Lock()
	defer h.copying.doing.Unlock()
	path := filepath.Join(h.Dir, beforeFile)
	var was before
	if err := suite.ReadShared(path, &was); err != nil || was.Version != 1 {
		return problem(http.StatusNotFound, "There is nothing to put back.")
	}
	// It would all come over again.
	if err := h.changeCopies(func(k *copies) { k.drop(was.Peer) }); err != nil {
		return err
	}
	put, gone := map[string]json.RawMessage{}, []string{}
	for item, v := range was.Items {
		if v == nil || string(v) == "null" {
			gone = append(gone, item)
		} else {
			put[item] = v
		}
	}
	_, failed := h.putItems(ctx, put)
	if err := h.removeItems(ctx, gone); err != nil {
		failed = noted(failed, copyAccounts, sayWhy(err))
	}
	if was.Cameras {
		if err := h.openCameras(ctx); err != nil {
			failed = noted(failed, copyCameras, sayWhy(err))
		} else if err := h.multicam(ctx, "POST", "/api/setup/back", struct{}{}, nil); err != nil {
			failed = noted(failed, copyCameras, sayWhy(err))
		}
	}
	for _, group := range copyGroups {
		if failed[group] != "" { // so that it can be tried again
			return problem(http.StatusConflict, "%s couldn't be put back. %s", copyNames[group], failed[group])
		}
	}
	return removeFile(path)
}

// accountsOff signs this machine out of everything, for one that is hired out or given away.
func (h *Hub) accountsOff(ctx context.Context) error {
	h.copying.doing.Lock()
	defer h.copying.doing.Unlock()
	if err := h.changeCopies(func(k *copies) { k.Peers = nil }); err != nil {
		return err
	}
	// What was here before the last copy has keys in it too.
	if err := removeFile(filepath.Join(h.Dir, beforeFile)); err != nil {
		return err
	}
	return h.removeAccounts(ctx)
}

// ---- What the page shows

type copySource struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Form   string `json:"form,omitempty"`
	Called string `json:"called,omitempty"`
}

type copyKept struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Groups []string `json:"groups"`
	At     int64    `json:"at,omitempty"`
	Error  string   `json:"error,omitempty"`
}

type copyState struct {
	Here        bool         `json:"here"`
	Machine     string       `json:"machine"`
	From        []copySource `json:"from"`
	Get         *getting     `json:"get,omitempty"`
	Kept        []copyKept   `json:"kept"`
	Back        string       `json:"back,omitempty"`         // the machine that was copied from, if that can be undone
	OfferCalled string       `json:"offer_called,omitempty"` // the same, by the name a person gave it
	Offer       string       `json:"offer,omitempty"`        // the linked machine, if nobody has said yet whether the two are to be the same
}

func (h *Hub) copyState(r *http.Request) copyState {
	s := h.snapshot()
	st := copyState{Here: isLocal(r), Machine: h.Machine, From: []copySource{}, Kept: []copyKept{}}
	if s.Link != "" {
		st.From = append(st.From, copySource{"other", cmp.Or(s.LinkName, "The other machine"), s.LinkKind, "", s.LinkCalled})
	}
	for _, b := range s.Beside {
		st.From = append(st.From, copySource{b.ID, b.Name, b.Kind, b.Form, b.Called})
	}
	if !h.mayLetIn(r) {
		return st
	}
	h.copying.mu.Lock()
	if h.copying.get != nil {
		g := *h.copying.get
		st.Get = &g
	}
	h.copying.mu.Unlock()
	k := h.copiesNow()
	if s.Link != "" && s.LinkName != "" && st.Here && !slices.Contains(k.Asked, s.LinkName) && !slices.ContainsFunc(k.Peers, func(p copyPeer) bool { return p.Name == s.LinkName }) {
		st.Offer, st.OfferCalled = s.LinkName, s.LinkCalled
	}
	for _, p := range k.Peers {
		st.Kept = append(st.Kept, copyKept{p.ID, p.Name, p.Groups, p.At, p.Error})
	}
	var was before
	if suite.ReadShared(filepath.Join(h.Dir, beforeFile), &was) == nil {
		st.Back = was.From
	}
	return st
}

func (h *Hub) copyRoutes(mux *http.ServeMux) {
	// Between machines. None of them gives anything away before somebody here pressed Allow.
	near := func(do func(r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !h.nearby(r) {
				answer(w, nil, problem(http.StatusForbidden, "That only works on the same network."))
				return
			}
			v, err := do(r)
			answer(w, v, saved(plainRefusal(err)))
		}
	}
	mux.HandleFunc("POST /api/copy/ask", near(func(r *http.Request) (any, error) { return h.copyAsked(r) }))
	mux.HandleFunc("POST /api/copy/show", near(h.copyShown))
	mux.HandleFunc("POST /api/copy/look", near(func(r *http.Request) (any, error) { return h.copyLooked(r) }))
	mux.HandleFunc("POST /api/copy/file", near(func(r *http.Request) (any, error) { return h.copyFileAsked(r) }))
	mux.HandleFunc("POST /api/copy/drop", near(func(r *http.Request) (any, error) { return struct{}{}, h.copyDropped(r) }))
	mux.HandleFunc("POST /api/copy/put", near(h.copyGiven))
	mux.HandleFunc("POST /api/copy/putfile", near(func(r *http.Request) (any, error) { return struct{}{}, h.copyFileGiven(r) }))
	mux.HandleFunc("POST /api/copy/same", near(func(r *http.Request) (any, error) { return h.sameAsked(r) }))

	// For the page. what: names and numbers only.
	mux.HandleFunc("GET /api/copy", near(func(r *http.Request) (any, error) { return h.copyState(r), nil }))
	mux.HandleFunc("POST /api/copy/what", near(func(r *http.Request) (any, error) {
		var ask struct {
			Machine string `json:"machine"`
		}
		if err := body(r, &ask); err != nil {
			return nil, err
		}
		if ask.Machine == "this" {
			return h.copySummary(r.Context()), nil
		}
		if !isLocal(r) {
			return nil, problem(http.StatusForbidden, "Do that on %s itself.", h.name())
		}
		var there copySummary
		err := h.askSlow(r.Context(), ask.Machine, "/api/copy/what", map[string]string{"machine": "this"}, &there)
		if errors.Is(err, errAway) {
			err = problem(http.StatusBadGateway, "%s", sayWhy(err))
		}
		return there, err
	}))
	mux.HandleFunc("POST /api/copy/allow", near(func(r *http.Request) (any, error) { return struct{}{}, h.copyAllowed(r) }))
	mux.HandleFunc("POST /api/copy/match", near(func(r *http.Request) (any, error) { return struct{}{}, h.copyMatched(r) }))
	mux.HandleFunc("POST /api/copy/start", near(func(r *http.Request) (any, error) { return struct{}{}, h.copyStart(r) }))
	own := func(do func(r *http.Request) error) http.HandlerFunc {
		return near(func(r *http.Request) (any, error) {
			if !h.mayLetIn(r) {
				return nil, problem(http.StatusForbidden, "Do that on %s itself.", h.name())
			}
			return struct{}{}, do(r)
		})
	}
	// Stops it, or puts away how it went.
	mux.HandleFunc("POST /api/copy/stop", own(func(r *http.Request) error {
		c := &h.copying
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.get != nil && c.get.State == "copying" {
			return problem(http.StatusConflict, "It is being copied now, so it can't be stopped. You can put it back afterwards.")
		}
		if c.stop != nil {
			c.stop()
		}
		c.get, c.stop = nil, nil
		return nil
	}))
	mux.HandleFunc("POST /api/copy/back", own(func(r *http.Request) error {
		ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Minute)
		defer stop()
		return h.copyBack(ctx)
	}))
	mux.HandleFunc("POST /api/copy/notnow", own(func(r *http.Request) error {
		var ask struct {
			Name string `json:"name"` // one that is only being connected. None: the linked one
		}
		if err := body(r, &ask); err != nil {
			return err
		}
		name := cmp.Or(short(ask.Name, 40), h.snapshot().LinkName)
		return h.changeCopies(func(k *copies) {
			if !slices.Contains(k.Asked, name) {
				k.Asked = append(k.Asked, name)
			}
		})
	}))
	mux.HandleFunc("POST /api/copy/unsame", own(func(r *http.Request) error {
		var ask copyKey
		if err := body(r, &ask); err != nil {
			return err
		}
		return h.changeCopies(func(k *copies) {
			for _, p := range k.Peers {
				if p.ID == ask.ID && !slices.Contains(k.Asked, p.Name) { // so it isn't offered straight away
					k.Asked = append(k.Asked, p.Name)
				}
			}
			k.drop(ask.ID)
		})
	}))
	mux.HandleFunc("POST /api/copy/off", own(func(r *http.Request) error {
		var ask struct {
			Machine string `json:"machine"`
		}
		if err := body(r, &ask); err != nil {
			return err
		}
		ctx, stop := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
		defer stop()
		if ask.Machine == "this" {
			return h.accountsOff(ctx)
		}
		err := h.askSlow(ctx, ask.Machine, "/api/copy/off", map[string]string{"machine": "this"}, &struct{}{})
		if errors.Is(err, errAway) {
			err = problem(http.StatusBadGateway, "%s", sayWhy(err))
		}
		return err
	}))
}
