package hub

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A device can ask to come in instead of typing the PIN. Somebody on this machine, or on a device that is in, presses Allow. The
// same question goes to PiPrompter, which fills the screen of a prompter: whichever is answered first counts.

const (
	asksFor    = 2 * time.Minute  // how long a question stands
	stillHere  = 10 * time.Second // and only while the device keeps asking after it
	notAgain   = 2 * time.Minute  // after a No
	mostAsking = 5
	mostAsks   = 12 // in ten minutes, for everyone together
)

// Asker is a device that waits to be let in. Both screens show the number, so the right one is let in.
type Asker struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Number int    `json:"number"`

	token, from  string
	copies       bool // it asks with a copy of the set-up (copysetup.go), and shows as that
	at, lookedAt time.Time
}

type askers struct {
	mu     sync.Mutex
	list   []*Asker
	no     map[string]time.Time // tokens that were refused
	lately []time.Time
	now    func() time.Time
}

func (a *askers) tidy() {
	now := a.now()
	a.list = slices.DeleteFunc(a.list, func(d *Asker) bool { return now.Sub(d.at) > asksFor || now.Sub(d.lookedAt) > stillHere })
	a.lately = slices.DeleteFunc(a.lately, func(t time.Time) bool { return now.Sub(t) > 10*time.Minute })
	for t, at := range a.no {
		if now.Sub(at) > notAgain {
			delete(a.no, t)
		}
	}
}

func (a *askers) add(token, from, name, kind string) (Asker, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tidy()
	if i := a.find(token); i >= 0 {
		return *a.list[i], false, nil
	}
	if _, refused := a.no[token]; refused {
		return Asker{}, false, problem(http.StatusTooManyRequests, "Someone pressed Not now. Try again in a couple of minutes, or enter the PIN.")
	}
	if len(a.list) >= mostAsking || len(a.lately) >= mostAsks || slices.ContainsFunc(a.list, func(d *Asker) bool { return d.from == from }) {
		return Asker{}, false, problem(http.StatusTooManyRequests, "Too many devices are asking just now. Try again in a few minutes, or enter the PIN.")
	}
	number := 0
	for number == 0 || slices.ContainsFunc(a.list, func(d *Asker) bool { return d.Number == number }) {
		n, _ := rand.Int(rand.Reader, big.NewInt(90))
		number = int(n.Int64()) + 10
	}
	d := &Asker{ID: strings.ToLower(rand.Text()[:12]), Name: name, Kind: kind, Number: number, token: token, from: from, at: a.now(), lookedAt: a.now()}
	a.list, a.lately = append(a.list, d), append(a.lately, a.now())
	return *d, true, nil
}

func (a *askers) find(token string) int {
	return slices.IndexFunc(a.list, func(d *Asker) bool { return d.token == token })
}

// look is a device asking how it is getting on.
func (a *askers) look(token string) (d Asker, waiting, refused bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tidy()
	if i := a.find(token); i >= 0 {
		a.list[i].lookedAt = a.now()
		return *a.list[i], true, false
	}
	_, refused = a.no[token]
	return Asker{}, false, refused
}

// numbered takes the number PiPrompter gave the same device, so that both cards show one.
func (a *askers) numbered(token string, number int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i := a.find(token); i >= 0 && number > 0 {
		a.list[i].Number = number
	}
}

// withCopy: whether the question waits for the one about the set-up, and shows as that.
func (a *askers) withCopy(token string, copies bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i := a.find(token); i >= 0 {
		a.list[i].copies = copies
	}
	return copies
}

func (a *askers) take(match func(*Asker) bool, refuse bool) (Asker, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tidy()
	i := slices.IndexFunc(a.list, match)
	if i < 0 {
		return Asker{}, false
	}
	d := *a.list[i]
	a.list = slices.Delete(a.list, i, i+1)
	if refuse {
		if a.no == nil {
			a.no = map[string]time.Time{}
		}
		a.no[d.token] = a.now()
	}
	return d, true
}

func (a *askers) waiting() []Asker {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tidy()
	list := []Asker{}
	for _, d := range a.list {
		if !d.copies {
			list = append(list, *d)
		}
	}
	return list
}

// PiPrompter knows a device by a key of this shape, and so do we: then one yes, in either, is a yes in both.
var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func newKey() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func tokenOf(r *http.Request) string {
	if c, err := r.Cookie(suite.CookieName); err == nil {
		return c.Value
	}
	return ""
}

var deviceKinds = []string{"phone", "tablet", "handheld", "computer", "pi"}

// called tidies what a device says it is. It is only ever shown, never trusted.
func called(name, kind, agent string) (string, string) {
	name = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < ' ' || c == 0x7f || c >= 0x202a && c <= 0x202e || c >= 0x2066 && c <= 0x2069 {
			return ' '
		}
		return c
	}, name)), " ")
	if name = short(name, 40); name == "" {
		name = deviceName(agent)
	}
	if !slices.Contains(deviceKinds, kind) {
		kind = ""
	}
	return name, kind
}

// Asked is how a device that asked is getting on: "in", "waiting", "no", or "" for not asking.
type Asked struct {
	State     string `json:"state"`
	Number    int    `json:"number,omitempty"`
	Machine   string `json:"machine"`
	Called    string `json:"called,omitempty"`      // to show, if a person named it
	Beside    bool   `json:"beside,omitempty"`      // connected, but with projects and settings of its own
	ID        string `json:"id,omitempty"`          // once connected: what this machine calls it
	Copies    bool   `json:"copies,omitempty"`      // it knows how to copy a set-up,
	SetUp     bool   `json:"set_up,omitempty"`      // and has one
	HereSetUp bool   `json:"here_set_up,omitempty"` // and so has the one that asks
}

func (h *Hub) askIn(w http.ResponseWriter, r *http.Request) (Asked, error) {
	st := Asked{Machine: h.Machine, Called: h.snapshot().Called}
	var ask struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Copy bool   `json:"copy"` // another Studio, which goes on to ask for a copy
	}
	if err := body(r, &ask); err != nil {
		return st, err
	}
	if !h.nearby(r) {
		return st, problem(http.StatusForbidden, "From further away, enter the PIN.")
	}
	if ask.Copy {
		st.Copies, st.SetUp = true, h.isSetUp(r.Context())
	}
	// With no PIN it is in already. Where nobody has chosen, or the files are damaged, mayEnter says what is wrong.
	err := h.mayEnter(r)
	if isLocal(r) || err == nil {
		st.State = "in"
		return st, nil
	}
	if n := (needsPIN{}); !errors.As(err, &n) {
		return st, err
	}
	token := tokenOf(r)
	if !keyShape.MatchString(token) {
		token = newKey()
	}
	name, kind := called(ask.Name, ask.Kind, r.UserAgent())
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	d, isNew, err := h.askers.add(token, from, name, kind)
	if err != nil {
		return st, err
	}
	http.SetCookie(w, deviceCookie(token))
	if h.askers.withCopy(token, ask.Copy) {
		st.State = "waiting"
		return st, nil
	} else if isNew || d.copies {
		go h.passToPrompter(d)
	}
	st.State, st.Number = "waiting", d.Number
	return st, nil
}

func (h *Hub) askedIn(r *http.Request) Asked {
	st, token := Asked{Machine: h.Machine, Called: h.snapshot().Called}, tokenOf(r)
	if isLocal(r) || h.mayEnter(r) == nil {
		st.State = "in"
		// PiPrompter may have let it in, which knows its name but not what it is
		if d, ok := h.askers.take(func(d *Asker) bool { return d.token == token }, false); ok {
			suite.NoteDevice(h.Dir, token, suite.Note{Kind: d.Kind, Address: d.from})
		}
		return st
	}
	d, waiting, refused := h.askers.look(token)
	if waiting && d.copies {
		st.State = "waiting"
	} else if waiting {
		st.State, st.Number = "waiting", d.Number
	} else if refused {
		st.State = "no"
	}
	return st
}

// mayLetIn is for this machine and for devices that are in themselves, on this machine's own network.
func (h *Hub) mayLetIn(r *http.Request) bool { return h.nearby(r) && h.signedIn(r) == nil }

func (h *Hub) letIn(r *http.Request, id string, yes bool) error {
	if !h.mayLetIn(r) {
		return problem(http.StatusForbidden, "Press that on the machine itself, or on a device that's already in.")
	}
	d, ok := h.askers.take(func(d *Asker) bool { return d.ID == id }, !yes)
	if !ok {
		return problem(http.StatusGone, "It isn't asking any more.")
	}
	if !yes {
		return nil
	}
	return saved(suite.AllowDevice(h.Dir, d.token, d.Name, d.Kind))
}

// passToPrompter puts the question on PiPrompter's screens too, and keeps it there for as long as it stands here. If PiPrompter isn't
// open, or somebody is reading, it is on Studio's pages all the same.
func (h *Hub) passToPrompter(d Asker) {
	ctx, stop := context.WithTimeout(context.Background(), asksFor+5*time.Second)
	defer stop()
	a, ok := find(h.Apps(ctx), thePrompter)
	if !ok || !a.Running {
		return
	}
	at := suite.LocalURL(a.Port) + "/camera-access"
	say := func(send any) (me string, number int) {
		method, data := "GET", []byte(nil)
		if send != nil {
			method = "POST"
			data, _ = json.Marshal(send)
		}
		req, err := http.NewRequestWithContext(ctx, method, at, bytes.NewReader(data))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: d.token})
		res, err := suite.Client.Do(req)
		if err != nil {
			return
		}
		defer res.Body.Close()
		var got struct {
			Me     string `json:"me"`
			Number int    `json:"number"`
		}
		if res.StatusCode == http.StatusOK {
			suite.ReadJSON(res.Body, &got)
		}
		return got.Me, got.Number
	}
	me, number := say(map[string]string{"do": "ask", "name": d.Name, "from": d.from})
	if me != "waiting" {
		return
	}
	h.askers.numbered(d.token, number)
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.closed:
			return
		case <-time.After(time.Second):
		}
		if !slices.ContainsFunc(h.askers.waiting(), func(w Asker) bool { return w.ID == d.ID }) {
			say(map[string]string{"do": "cancel"}) // answered here, or it went away
			return
		}
		if me, _ = say(nil); me == "no" {
			h.askers.take(func(w *Asker) bool { return w.ID == d.ID }, true)
			return
		}
	}
}

func (h *Hub) letInRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/ask", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.askIn(w, r)
		answer(w, v, err)
	})
	mux.HandleFunc("GET /api/ask", func(w http.ResponseWriter, r *http.Request) { answer(w, h.askedIn(r), nil) })
	mux.HandleFunc("POST /api/ask/{id}", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Yes     bool   `json:"yes"`
			Machine string `json:"machine"`
		}
		err := body(r, &ask)
		if err == nil && ask.Machine != "" && ask.Machine != "this" {
			// This machine is in there, so it is only for those who are in here themselves.
			if !h.mayLetIn(r) {
				err = problem(http.StatusForbidden, "Press that on the machine itself.")
			} else {
				ctx, cancel := context.WithTimeout(r.Context(), linkTimeout)
				defer cancel()
				var link, token string
				if link, token, err = h.machineAt(ask.Machine); err == nil {
					err = askStudio(ctx, link, token, "POST", "/api/ask/"+r.PathValue("id"), map[string]bool{"yes": ask.Yes}, &struct{}{})
				}
			}
		} else if err == nil {
			err = h.letIn(r, r.PathValue("id"), ask.Yes)
		}
		answer(w, struct{}{}, err)
	})
}
