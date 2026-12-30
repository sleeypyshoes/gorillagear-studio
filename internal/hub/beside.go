package hub

import (
	"context"
	"crypto/rand"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// One machine is linked (link.go): the projects, the settings and the cameras are shared with it. Any number of others can be beside
// it, a phone or a tablet with the Studio app above all. Home shows them, their pages open from here and a device can be let in there.
// What they hold stays their own, and a shoot comes over with Fetch.

// Beside is such a machine, as it is kept in hub.json.
type Beside struct {
	ID      string `json:"id"` // ours for it: two iPads are both called "ipad"
	Name    string `json:"name"`
	Called  string `json:"called,omitempty"` // by a person: names.go
	Kind    string `json:"kind"`
	Form    string `json:"form,omitempty"`
	Address string `json:"address"`
	Token   string `json:"token,omitempty"` // what signs this machine in there
}

// besideShown is the same for a page.
type besideShown struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Called  string `json:"called,omitempty"`
	Kind    string `json:"kind"`
	Form    string `json:"form,omitempty"`
	Address string `json:"address,omitempty"`
}

func (h *Hub) besides(address bool) []besideShown {
	list := []besideShown{}
	for _, b := range h.snapshot().Beside {
		s := besideShown{ID: b.ID, Name: b.Name, Called: b.Called, Kind: b.Kind, Form: b.Form}
		if address {
			s.Address = b.Address
		}
		list = append(list, s)
	}
	return list
}

func isPhone(kind string) bool { return kind == "iphone" || kind == "android" }

// form is "phone" or "tablet" on one of those, as the app that Studio is part of says it, and nothing on any other machine.
func (h *Hub) form() string {
	if !h.onPhone() {
		return ""
	}
	if d := strings.ToLower(os.Getenv("GORILLAGEAR_DEVICE")); strings.Contains(d, "ipad") || d == "tablet" {
		return "tablet"
	}
	return "phone"
}

// changeSettings keeps a change to hub.json, and goes by it once it is kept.
func (h *Hub) changeSettings(change func(*Settings)) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.settings
	next.Beside = slices.Clone(next.Beside)
	change(&next)
	if err := suite.WriteJSON(h.settingsPath(), next); err != nil {
		return problem(http.StatusInternalServerError, "The setting couldn't be saved. Is the disk full?")
	}
	h.settings = next
	return nil
}

// machineAt is where a machine is reached, and what signs this one in there. "other" is the linked one.
func (h *Hub) machineAt(id string) (base, token string, err error) {
	s := h.snapshot()
	if id == "other" {
		if s.Link == "" {
			return "", "", problem(http.StatusNotFound, "No other machine is linked.")
		}
		return s.Link, s.LinkToken, nil
	}
	for _, b := range s.Beside {
		if b.ID == id {
			return b.Address, b.Token, nil
		}
	}
	return "", "", problem(http.StatusNotFound, "That machine isn't connected any more.")
}

// connected keeps a machine that let this one in: as the linked one if it is a computer or a Pi and there is none yet, else beside it.
// It says which.
func (h *Hub) connected(ctx context.Context, base, token string, p suite.Pong) (beside bool, err error) {
	s := h.snapshot()
	name, _ := called(p.Machine, "", "")
	if s.Link == base || s.Link == "" && !isPhone(p.Kind) || s.Link != "" && h.isLinked(ctx, s, base, p) {
		return false, h.changeSettings(func(s *Settings) {
			s.Link, s.LinkToken, s.LinkName, s.LinkKind, s.LinkCalled = base, token, p.Machine, p.Kind, chosenName(p.Called)
			s.Beside = without(s.Beside, base)
		})
	}
	again := ""
	if i := slices.IndexFunc(s.Beside, func(b Beside) bool { return b.Address == base }); i >= 0 {
		again = s.Beside[i].ID
	} else if i := slices.IndexFunc(s.Beside, func(b Beside) bool { // the same one at another address, unless that name is still there too
		return b.Name == name && b.Kind == p.Kind && !h.stillAt(ctx, b.Address, p.Machine, p.Kind)
	}); i >= 0 {
		again = s.Beside[i].ID
	}
	return true, h.changeSettings(func(s *Settings) {
		now := Beside{ID: again, Name: name, Called: chosenName(p.Called), Kind: p.Kind, Form: p.Form, Address: base, Token: token}
		if i := slices.IndexFunc(s.Beside, func(b Beside) bool { return b.ID == again }); i >= 0 {
			s.Beside[i] = now
			return
		}
		now.ID = strings.ToLower(rand.Text()[:8])
		s.Beside = append(s.Beside, now)
	})
}

// isLinked: whether the machine at base is the one that is linked already, at this address or another. A Pi that is starting again, or has
// a new address, doesn't answer at the old one, so its name counts too. The person has just let this machine in there.
func (h *Hub) isLinked(ctx context.Context, s Settings, base string, p suite.Pong) bool {
	return s.LinkToken != "" && h.knowsUs(ctx, base, s.LinkToken) || h.stillAt(ctx, s.Link, p.Machine, p.Kind) || s.LinkName == p.Machine && s.LinkKind == p.Kind
}

func without(list []Beside, address string) []Beside {
	return slices.DeleteFunc(slices.Clone(list), func(b Beside) bool { return b.Address == address })
}

// nameLinked keeps what the linked machine is called, once it has answered.
func (h *Hub) nameLinked(link string, m Machine) {
	if s := h.snapshot(); s.Link != link || m.Name == "" || s.LinkName == m.Name && s.LinkKind == m.Kind {
		return
	}
	if err := h.changeSettings(func(s *Settings) {
		if s.Link == link {
			s.LinkName, s.LinkKind = m.Name, m.Kind
		}
	}); err != nil {
		log.Print(err)
	}
}

// oneEach takes a machine off the list of those beside this one if it is the linked one, come back at another address. It has to be
// shown to be: two kits can both be called "autocue".
func (h *Hub) oneEach(id string) {
	s := h.snapshot()
	i := slices.IndexFunc(s.Beside, func(b Beside) bool { return b.ID == id })
	if s.Link == "" || i < 0 || isPhone(s.Beside[i].Kind) {
		return
	}
	b := s.Beside[i]
	key := b.Address + " " + s.Link
	if at, ok := h.compared.Load(key); ok && time.Since(at.(time.Time)) < lookForIt {
		return
	}
	h.compared.Store(key, time.Now())
	ctx, cancel := context.WithTimeout(context.Background(), 3*linkTimeout)
	defer cancel()
	there, err := suite.Ping(ctx, s.Link)
	same := b.Address == s.Link
	if s.LinkToken != "" {
		// Each machine has a list of its own. A proof is for a number, so one that is known by its name is asked at the other's.
		same = same || h.knowsUs(ctx, b.Address, s.LinkToken) || b.Token != "" && h.knowsUs(ctx, s.Link, b.Token)
	} else if here, e := suite.Ping(ctx, b.Address); err == nil && e == nil { // with no PIN it says which process it is
		same = same || here.PID != 0 && here.PID == there.PID && here.Machine == there.Machine && here.Kind == there.Kind
	}
	if !same {
		return
	}
	if err := h.changeSettings(func(now *Settings) {
		if now.Link != s.Link { // changed meanwhile
			return
		}
		if err != nil {
			now.Link = b.Address
		}
		now.Beside = without(now.Beside, b.Address)
	}); err != nil {
		log.Print(err)
	}
}

func (h *Hub) stillAt(ctx context.Context, base, machine, kind string) bool {
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	p, err := suite.Ping(ctx, base)
	return err == nil && p.ID == "hub" && p.Machine == machine && p.Kind == kind
}

// letGo takes a machine off again. Its list of devices keeps this one until somebody there signs it out.
func (h *Hub) letGo(r *http.Request, id string) error {
	if !isLocal(r) {
		return problem(http.StatusForbidden, "Change that on the machine itself.")
	}
	return h.changeSettings(func(s *Settings) {
		if id == "other" {
			s.Link, s.LinkToken, s.LinkName, s.LinkKind, s.LinkCalled = "", "", "", "", ""
			return
		}
		s.Beside = slices.DeleteFunc(s.Beside, func(b Beside) bool { return b.ID == id })
	})
}

const lookForIt = time.Minute // between two looks for one that is gone: most of the time it is only closed

// findAgain looks for a machine that doesn't answer where it was: a home router may have given it another address.
func (h *Hub) findAgain(id string) {
	if !h.lookingFor.TryLock() {
		return
	}
	defer h.lookingFor.Unlock()
	s := h.snapshot()
	all := s.Beside
	if id == "other" && s.LinkName != "" && s.LinkToken != "" { // it shares the projects and the settings, so never without a proof
		name, _ := called(s.LinkName, "", "")
		all = []Beside{{ID: id, Name: name, Kind: s.LinkKind, Address: s.Link, Token: s.LinkToken}}
	}
	i := slices.IndexFunc(all, func(b Beside) bool { return b.ID == id })
	if i < 0 || time.Since(h.lookedFor[id]) < lookForIt {
		return
	}
	if h.lookedFor == nil {
		h.lookedFor = map[string]time.Time{}
	}
	h.lookedFor[id] = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	b, at := all[i], []string{}
	for _, f := range h.lookAround(ctx) {
		if f.Name != b.Name || f.Kind != b.Kind || slices.ContainsFunc(all, func(o Beside) bool { return o.Address == f.Address }) {
			continue
		}
		// Anything on the network can say that name, so it has to show that it knows this machine before it gets the sign-in.
		if b.Token == "" || h.knowsUs(ctx, f.Address, b.Token) {
			at = append(at, f.Address)
		}
	}
	if len(at) != 1 { // none, or two alike and no way to tell
		return
	}
	if err := h.changeSettings(func(s *Settings) {
		if id == "other" {
			if s.Link == b.Address {
				s.Link, s.Beside = at[0], without(s.Beside, at[0])
			}
		} else if i := slices.IndexFunc(s.Beside, func(b Beside) bool { return b.ID == id }); i >= 0 {
			s.Beside[i].Address = at[0]
		}
	}); err != nil {
		log.Print(err)
	}
}

// knowsUs asks for a proof that the machine there has this sign-in on its list, without showing it the sign-in. The proof is for one
// question and one address, so it can't be got from the real machine by another one that stands in between.
func (h *Hub) knowsUs(ctx context.Context, base, token string) bool {
	u, err := url.Parse(base)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	nonce := rand.Text()
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/known?who="+suite.TokenMark(token)+"&n="+nonce, nil)
	if err != nil {
		return false
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var got struct {
		Proof string `json:"proof"`
	}
	return res.StatusCode == http.StatusOK && suite.ReadJSON(res.Body, &got) == nil && suite.SameProof(got.Proof, suite.TokenProof(token, nonce+" "+u.Hostname()))
}

// known answers that question, by the address the question came in at.
func (h *Hub) known(r *http.Request) (map[string]string, error) {
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	n, who := r.URL.Query().Get("n"), r.URL.Query().Get("who")
	if local == nil || !h.nearby(r) || len(n) < 20 || len(n) > 60 {
		return nil, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	host, _, err := net.SplitHostPort(local.String())
	if err != nil {
		return nil, err
	}
	proof, ok := suite.ProveKnown(h.Dir, who, n+" "+host)
	if !ok {
		return nil, problem(http.StatusNotFound, "It isn't on the list.")
	}
	return map[string]string{"proof": proof}, nil
}

// How the prompter and the cameras let other devices in. Each has a switch of its own, off from the start on a phone, where nobody would
// look for three: there they follow Studio's.
var othersToo = map[string]func(on bool) (path string, send any){
	thePrompter: func(on bool) (string, any) { return "/camera-access", map[string]any{"do": "others", "on": on} },
	"multicam":  func(on bool) (string, any) { return "/api/lan", map[string]any{"enabled": on} },
}

func (h *Hub) letOthers(ctx context.Context, id string, on bool) error {
	how, ok := othersToo[id]
	if !ok || !h.onPhone() {
		return nil
	}
	if was, told := h.toldOthers.Load(id); told && was == on {
		return nil
	}
	path, send := how(on)
	if err := h.app(ctx, id, "POST", path, send, &struct{}{}); err != nil {
		return err
	}
	h.toldOthers.Store(id, on)
	return nil
}

// partsToo has them follow Studio's switch once it is changed. They may still be starting.
func (h *Hub) partsToo(on bool) {
	if !h.onPhone() {
		return
	}
	for id := range othersToo {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if _, ok := h.waitFor(ctx, id, 75); !ok || h.openToNetwork(h.snapshot()) != on { // or changed again meanwhile
				return
			}
			if err := h.letOthers(ctx, id, on); err != nil {
				log.Printf("letting other devices use %s: %v", id, err)
			}
		}()
	}
}

func (h *Hub) besideRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/known", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.known(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/machines/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		answer(w, struct{}{}, h.letGo(r, r.PathValue("id")))
	})
}
