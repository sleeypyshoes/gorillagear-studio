package hub

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Studios on one network find each other: this one asks each address beside its own whether a Studio is there, as the phone apps do.
// It only looks while somebody has a page open that shows what it finds, and only at home addresses.

const (
	searchAgain = 20 * time.Second
	knock       = 1200 * time.Millisecond
	atOnce      = 64
)

// Found is another Studio on this network.
type Found struct {
	Name    string `json:"name"`
	Called  string `json:"called,omitempty"`
	Kind    string `json:"kind"`
	Form    string `json:"form,omitempty"`
	Address string `json:"address"`
	Linked  bool   `json:"linked"`
}

type finder struct {
	mu   sync.Mutex
	at   time.Time
	list []Found
	port int // set in tests
}

// beside lists the other addresses a home router hands out next to this machine's own.
func beside(nets []net.Addr) []string {
	var list []string
	for _, a := range nets {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := n.IP.To4()
		// a single address is a tunnel, not a network
		if ones, _ := n.Mask.Size(); ip == nil || !ip.IsPrivate() || ones > 30 {
			continue
		}
		for i := 1; i < 255; i++ {
			at := net.IPv4(ip[0], ip[1], ip[2], byte(i))
			if !at.Equal(ip) && n.Contains(at) && !slices.Contains(list, at.String()) {
				list = append(list, at.String())
			}
		}
	}
	return list[:min(len(list), 4*254)]
}

func (h *Hub) lookAround(ctx context.Context) []Found {
	f := &h.finder
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Since(f.at) < searchAgain {
		return f.list
	}
	port, turns := DefaultPort, make(chan struct{}, atOnce)
	if f.port != 0 {
		port = f.port
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	list := []Found{}
	for _, host := range beside(h.networks()) {
		wg.Add(1)
		turns <- struct{}{}
		go func() {
			defer func() { <-turns; wg.Done() }()
			at := net.JoinHostPort(host, strconv.Itoa(port))
			c, err := (&net.Dialer{Timeout: knock}).DialContext(ctx, "tcp", at)
			if err != nil {
				return
			}
			c.Close()
			ctx, cancel := context.WithTimeout(ctx, linkTimeout)
			defer cancel()
			p, err := suite.Ping(ctx, "http://"+at)
			if err != nil || p.ID != "hub" || p.Machine == h.Machine {
				return
			}
			name, _ := called(p.Machine, "", "")
			mu.Lock()
			defer mu.Unlock()
			// one with a cable and Wi-Fi answers at both, but two iPads have one name
			if isPhone(p.Kind) || !slices.ContainsFunc(list, func(o Found) bool { return o.Name == name }) {
				list = append(list, Found{Name: name, Called: chosenName(p.Called), Kind: p.Kind, Form: p.Form, Address: "http://" + at})
			}
		}()
	}
	wg.Wait()
	if ctx.Err() == nil {
		slices.SortFunc(list, func(a, b Found) int { return strings.Compare(a.Name, b.Name) })
		f.list, f.at = list, time.Now()
	}
	return list
}

func (h *Hub) found(r *http.Request) ([]Found, error) {
	if !h.mayLetIn(r) {
		return nil, problem(http.StatusForbidden, "That's shown on the machine itself.")
	}
	list := slices.Clone(h.lookAround(r.Context()))
	if link := h.snapshot().Link; link != "" {
		ctx, cancel := context.WithTimeout(r.Context(), linkTimeout)
		defer cancel()
		// It may be linked by its name, and is found by its number
		if p, err := suite.Ping(ctx, link); err == nil {
			for i := range list {
				list[i].Linked = list[i].Name == p.Machine
			}
		} else { // starting again, or at another address: it isn't a new one
			s := h.snapshot()
			for i, f := range list {
				list[i].Linked = f.Address == link || f.Name == s.LinkName && s.LinkToken != "" && h.knowsUs(r.Context(), f.Address, s.LinkToken)
			}
		}
	}
	for i, f := range list {
		list[i].Linked = f.Linked || slices.ContainsFunc(h.snapshot().Beside, func(b Beside) bool { return b.Address == f.Address })
	}
	return list, nil
}

// joining is this machine asking another Studio to let it in, instead of a person typing the PIN there.
type joining struct {
	mu          sync.Mutex
	base, token string
	is          suite.Pong
}

// joinOther asks, and says how it is getting on. Once somebody there presses Allow the two are connected. With its PIN nobody has to.
func (h *Hub) joinOther(r *http.Request, address, pin string, copies bool) (Asked, error) {
	var st Asked
	j := &h.joining
	j.mu.Lock()
	defer j.mu.Unlock()
	method, send := "GET", []byte(nil)
	if address != "" {
		base, is, err := h.checkLink(r.Context(), address)
		if err != nil {
			return st, err
		}
		if pin != "" {
			token, err := h.signInTo(r, base, pin)
			if err != nil {
				return st, err
			}
			st.State, st.Machine = "in", is.Machine
			st.Beside, err = h.connected(r.Context(), base, token, is)
			st.ID = h.idAt(base)
			if err == nil && copies {
				var there Asked // an older one doesn't say
				if askAt(r.Context(), base, token, "/api/ask", map[string]any{"name": h.Machine, "kind": h.asDevice(), "copy": true}, &there) == nil {
					st.Copies, st.SetUp = there.Copies, there.SetUp
				}
			}
			return st, err
		}
		j.is = is
		if base != j.base {
			j.base, j.token = base, ""
		}
		method = "POST"
		send, _ = json.Marshal(map[string]any{"name": h.Machine, "kind": h.asDevice(), "copy": copies})
	} else if j.base == "" {
		return st, nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), linkTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, j.base+"/api/ask", strings.NewReader(string(send)))
	if err != nil {
		return st, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GORILLAGEAR Studio")
	if j.token != "" {
		req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: j.token})
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		return st, problem(http.StatusBadGateway, "The other machine isn't answering.")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound {
		return st, problem(http.StatusConflict, "Studio there is too old to be asked. Enter its PIN instead, or update it.")
	}
	if res.StatusCode != http.StatusOK {
		return st, otherProblem(res)
	}
	for _, c := range res.Cookies() {
		if c.Name == suite.CookieName && keyShape.MatchString(c.Value) {
			j.token = c.Value
		}
	}
	if suite.ReadJSON(res.Body, &st) != nil {
		return st, problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	if st.State == "in" {
		if st.Beside, err = h.connected(r.Context(), j.base, j.token, j.is); err != nil {
			return st, err
		}
		st.ID = h.idAt(j.base)
		j.base, j.token = "", ""
	}
	return st, nil
}

// idAt is what a connected machine is called here, by its address: "other" for the linked one.
func (h *Hub) idAt(base string) string {
	s := h.snapshot()
	if s.Link == base {
		return "other"
	}
	for _, b := range s.Beside {
		if b.Address == base {
			return b.ID
		}
	}
	return ""
}

func (h *Hub) finderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/found", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.found(r)
		answer(w, map[string]any{"studios": v}, err)
	})
	join := func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Address string `json:"address"`
			PIN     string `json:"pin"`
			Copy    bool   `json:"copy"`
		}
		var v Asked
		err := error(nil)
		if !isLocal(r) {
			err = problem(http.StatusForbidden, "Connect the two on the machine itself.")
		} else if r.Method == http.MethodPost {
			if err = body(r, &ask); err == nil && strings.TrimSpace(ask.Address) == "" {
				err = problem(http.StatusBadRequest, "Type its address first.")
			}
		}
		if err == nil {
			v, err = h.joinOther(r, ask.Address, ask.PIN, ask.Copy)
			v.HereSetUp = v.Copies && h.isSetUp(r.Context())
		}
		answer(w, v, err)
	}
	mux.HandleFunc("GET /api/join", join)
	mux.HandleFunc("POST /api/join", join)
}
