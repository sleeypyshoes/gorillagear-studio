package hub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The cameras of one machine in the Cameras of another. Multicam does it, on both ends: the one that has the camera says who may use it
// and shows when somebody does (docs/lending.md there). Studio knows the machines and is signed in there, so what the two say to each
// other goes through it, and no sign-in is ever given to Multicam:
//
//	Multicam here -> /api/borrow/<machine>/... on this Studio -> /api/lend/... on the other one -> /lend/... of the Multicam there

const (
	borrowMark  = "X-Studio-Borrow"  // a page of another website can't send a header of its own, so it can't look through a camera
	lendName    = "X-Studio-Name"    // what the machine that borrows is called
	lendWho     = "X-Studio-Who"     // and which one it is, as this Studio knows it
	lendPower   = "X-Studio-Power"   // the battery of the machine that lends, in per cent
	borrowCalls = "X-Studio-Machine" // the name of the machine that is meant, for when its id is another now
	lendCalled  = "X-Studio-Called"  // in the answer: what that machine is called now
	lentLately  = 2 * time.Minute    // Multicam isn't closed as unused this soon after
)

type machineToBorrow struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Form string `json:"form,omitempty"`
}

// plainName is what to call a machine: a phone's own name is only its model.
func plainName(name, kind, form string) string {
	tablet := form == "tablet" || form == "" && strings.Contains(strings.ToLower(name), "ipad")
	switch {
	case kind == "iphone" && tablet:
		return "iPad"
	case kind == "iphone":
		return "iPhone"
	case kind == "android" && tablet:
		return "Android tablet"
	case kind == "android":
		return "Android phone"
	}
	return name
}

// lendsAs is what this machine is called on the others: as somebody named it, or plainly.
func (h *Hub) lendsAs() string {
	return cmp.Or(h.snapshot().Called, plainName(h.Machine, h.Kind, h.form()))
}

// toBorrowFrom is every machine this one is connected to.
func (h *Hub) toBorrowFrom() []machineToBorrow {
	s, list := h.snapshot(), []machineToBorrow{}
	if s.Link != "" {
		name := s.LinkName
		if u, err := url.Parse(s.Link); name == "" && err == nil {
			name = u.Hostname()
		}
		list = append(list, machineToBorrow{"other", cmp.Or(s.LinkCalled, plainName(name, s.LinkKind, "")), s.LinkKind, ""})
	}
	for _, b := range s.Beside {
		list = append(list, machineToBorrow{b.ID, cmp.Or(b.Called, plainName(b.Name, b.Kind, b.Form)), b.Kind, b.Form})
	}
	return list
}

// lender is the machine that is meant. One that was beside this one may be the linked one now, or the other way round, and one may have
// another name by now. Another machine in its place has no camera by that id, and asks before it lets anybody in.
func (h *Hub) lender(id, name string) (string, error) {
	list := h.toBorrowFrom()
	if slices.ContainsFunc(list, func(m machineToBorrow) bool { return m.ID == id && (id != "other" || name == "" || m.Name == name) }) {
		return id, nil
	}
	var same []string
	for _, m := range list {
		if name != "" && m.Name == name {
			same = append(same, m.ID)
		}
	}
	if len(same) == 1 {
		return same[0], nil
	}
	if slices.ContainsFunc(list, func(m machineToBorrow) bool { return m.ID == id }) {
		return id, nil
	}
	return "", problem(http.StatusGone, "%s isn't connected to this machine any more. Add it again on Studio's Home.", orThat(name))
}

func orThat(name string) string {
	if name == "" {
		return "That machine"
	}
	return name
}

var lendingTransport = &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
	MaxIdleConnsPerHost: 4, IdleConnTimeout: 20 * time.Second}

type lendingAt struct{} // in a request's context: where it goes

type lendingTo struct {
	base     *url.URL
	id, name string // of the machine
	called   string // now
	token    string
	path     string
}

// borrow passes on what Multicam on this machine asks of the cameras of another one.
func (h *Hub) borrow(w http.ResponseWriter, r *http.Request) {
	called, err := url.PathUnescape(r.Header.Get(borrowCalls))
	if err != nil {
		called = ""
	}
	id, err := h.lender(r.PathValue("machine"), called)
	if err == nil && (!isLocal(r) || r.Header.Get(borrowMark) == "") {
		err = problem(http.StatusForbidden, "Only for Multicam on this machine.")
	}
	var to lendingTo
	if err == nil {
		var base string
		if base, to.token, err = h.machineAt(id); err == nil {
			to.base, err = url.Parse(base)
		}
	}
	if err != nil {
		answer(w, nil, err)
		return
	}
	to.id, to.name, to.path = id, called, "/api/lend"+path.Clean("/"+r.PathValue("rest"))
	for _, m := range h.toBorrowFrom() {
		if m.ID == id {
			to.called = m.Name
		}
	}
	h.borrowing.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), lendingAt{}, to)))
}

func (h *Hub) borrowProxy() http.Handler {
	return &httputil.ReverseProxy{
		Transport:     lendingTransport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			to := p.In.Context().Value(lendingAt{}).(lendingTo)
			p.SetURL(to.base)
			p.Out.URL.Path, p.Out.URL.RawPath, p.Out.Host = to.path, "", to.base.Host
			for _, own := range []string{"Cookie", "Origin", "Referer", borrowMark, borrowCalls, lendWho} {
				p.Out.Header.Del(own)
			}
			p.Out.Header.Set(lendName, url.PathEscape(h.lendsAs()))
			if to.token != "" {
				p.Out.AddCookie(&http.Cookie{Name: suite.CookieName, Value: to.token})
			}
		},
		ModifyResponse: func(res *http.Response) error {
			res.Header.Del("Set-Cookie")
			res.Header.Set(lendCalled, url.PathEscape(res.Request.Context().Value(lendingAt{}).(lendingTo).called))
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			to := r.Context().Value(lendingAt{}).(lendingTo)
			go h.findAgain(to.id) // its router may have given it another address
			answer(w, nil, problem(http.StatusBadGateway, "%s isn't answering. Open Studio on it to use its cameras.", orThat(to.name)))
		},
	}
}

// asksAs is how Multicam knows another machine: by its sign-in, or with no PIN by where it is.
func (h *Hub) asksAs(r *http.Request) string {
	if token := tokenOf(r); token != "" {
		if in, err := suite.LetIn(h.Dir, token); in && err == nil {
			return "signed-" + suite.TokenMark(token)
		}
	}
	return "at-" + from(r).String()
}

// lent is for this machine's own screens: who asks for its cameras and who uses them, the answer, and a small picture of one in use.
func (h *Hub) lent(w http.ResponseWriter, r *http.Request) {
	a, ok := find(h.Apps(r.Context()), cameras)
	if !ok || !a.Running || a.Port == 0 || !h.lending() { // nobody asked lately, so Multicam needn't be either
		answer(w, map[string]any{"asks": []string{}, "using": []string{}}, nil)
		return
	}
	at := "/api/lending"
	if cam := r.PathValue("camera"); cam != "" {
		at = "/stream/" + cam
	}
	var body []byte
	if r.Method == http.MethodPost {
		var said struct{ Do, ID string }
		body, _ = io.ReadAll(io.LimitReader(r.Body, 4096))
		if json.Unmarshal(body, &said) != nil || said.ID == "" {
			answer(w, nil, problem(http.StatusBadRequest, "That answer wasn't understood."))
			return
		}
		if !isLocal(r) && said.ID == h.asksAs(r) {
			answer(w, nil, problem(http.StatusForbidden, "The machine that asks can't answer itself. Press Allow on %s.", h.name()))
			return
		}
	}
	proxy := &httputil.ReverseProxy{
		Transport:     suite.Client.Transport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(&url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port))})
			p.Out.URL.Path, p.Out.URL.RawPath, p.Out.URL.RawQuery = at, "", ""
			if at != "/api/lending" {
				p.Out.URL.RawQuery = "q=light&fps=8"
			}
			for _, own := range []string{"Cookie", "Origin", "Referer"} {
				p.Out.Header.Del(own)
			}
			if body != nil {
				p.Out.Body, p.Out.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
				p.Out.Header.Set("X-Requested-With", "studio")
			}
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				answer(w, nil, problem(http.StatusBadGateway, "The cameras on %s aren't answering.", h.name()))
			}
		},
	}
	proxy.ServeHTTP(w, r)
}

// lend passes on what another machine asks of the cameras of this one. Whether it may is Multicam's to say.
func (h *Hub) lend(w http.ResponseWriter, r *http.Request) {
	name, _ := url.PathUnescape(r.Header.Get(lendName))
	if name == "" || !h.nearby(r) {
		answer(w, nil, problem(http.StatusForbidden, "Only for another machine with Studio on it, on the same network."))
		return
	}
	who := h.asksAs(r)
	name, _ = called(name, "", "")
	a, ok := find(h.Apps(r.Context()), cameras)
	if !ok || !a.Running || a.Port == 0 {
		ctx, stop := context.WithTimeout(r.Context(), 40*time.Second)
		defer stop()
		if err := h.openCameras(ctx); err != nil {
			answer(w, nil, err)
			return
		}
		h.forgetApps()
		if a, ok = find(h.Apps(ctx), cameras); !ok || a.Port == 0 {
			answer(w, nil, problem(http.StatusBadGateway, "The cameras on %s didn't open.", h.name()))
			return
		}
	}
	h.lentAt.Store(time.Now().UnixMilli())
	defer func() { h.lentAt.Store(time.Now().UnixMilli()) }() // a picture goes on for as long as it is looked at
	h.lentNow.Add(1)
	defer h.lentNow.Add(-1)
	to := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(a.Port))}
	proxy := &httputil.ReverseProxy{
		Transport:     suite.Client.Transport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(to)
			p.Out.URL.Path, p.Out.URL.RawPath, p.Out.Host = "/lend"+path.Clean("/"+r.PathValue("rest")), "", to.Host
			for _, own := range []string{"Cookie", "Origin", "Referer"} { // the sign-in stays here
				p.Out.Header.Del(own)
			}
			p.Out.Header.Set(lendWho, who)
			p.Out.Header.Set(lendName, url.PathEscape(name))
		},
		ModifyResponse: func(res *http.Response) error {
			res.Header.Del("Set-Cookie")
			if r.PathValue("rest") == "cameras" {
				if p := h.status(r.Context(), suite.ShootFolders(h.Dir)).Power; p != nil && p.Battery != nil {
					res.Header.Set(lendPower, strconv.Itoa(*p.Battery))
				}
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				answer(w, nil, problem(http.StatusBadGateway, "The cameras on %s aren't answering.", h.name()))
			}
		},
	}
	proxy.ServeHTTP(w, r)
}

// lending says whether another machine is using this one's cameras, or was a moment ago.
func (h *Hub) lending() bool {
	return h.lentNow.Load() > 0 || time.Since(time.UnixMilli(h.lentAt.Load())) < lentLately
}

func (h *Hub) lendRoutes(mux *http.ServeMux) {
	h.borrowing = h.borrowProxy()
	mux.HandleFunc("GET /api/borrow", func(w http.ResponseWriter, r *http.Request) {
		var err error
		if !isLocal(r) || r.Header.Get(borrowMark) == "" {
			err = problem(http.StatusForbidden, "Only for Multicam on this machine.")
		}
		answer(w, map[string]any{"name": h.lendsAs(), "machines": h.toBorrowFrom()}, err)
	})
	mux.HandleFunc("GET /api/lending", h.lent)
	mux.HandleFunc("POST /api/lending", h.lent)
	mux.HandleFunc("GET /api/lending/{camera}", h.lent)
	for _, method := range []string{"GET", "POST"} {
		mux.HandleFunc(method+" /api/borrow/{machine}/{rest...}", h.borrow)
		mux.HandleFunc(method+" /api/lend/{rest...}", h.lend)
	}
}
