package hub

import (
	"bytes"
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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// AnySync's page answers its own machine only: it can read files, and has no PIN of its own. For the person's other devices
// Studio opens a port in front of it. Studio decides who comes in there, exactly as for its own page, and marks what it passes on,
// so that AnySync knows not to open things on this machine's screen or to go outside the folders footage is kept in
// (src/page/away.js there).

const (
	throughPort = 8071 // the first that is tried
	awayMark    = "X-Studio-Away"
	ownCookie   = "gg_through"
	throughSync = "anysync"
	practising  = "anysync's practice" // a second AnySync, on a port of its own
)

// through is one such port.
type through struct {
	mu     sync.Mutex
	port   int // where it listens
	to     int // where the page is on this machine, or 0
	server *http.Server
}

func (t *through) target() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.to
}

func (t *through) send(to int) {
	t.mu.Lock()
	t.to = to
	t.mu.Unlock()
}

type throughs struct {
	mu   sync.Mutex
	open map[string]*through
}

// letThrough opens the port in front of a page on this machine, if it isn't open, and says which it is.
func (h *Hub) letThrough(name string, to int) (int, error) {
	h.throughs.mu.Lock()
	defer h.throughs.mu.Unlock()
	if t := h.throughs.open[name]; t != nil {
		t.send(to)
		return t.port, nil
	}
	var l net.Listener
	err := errors.New("no port")
	for p := throughPort; err != nil && p < throughPort+9; p++ {
		l, err = net.Listen("tcp", ":"+strconv.Itoa(p))
	}
	if err != nil {
		return 0, err
	}
	t := &through{to: to, port: l.Addr().(*net.TCPAddr).Port}
	// No limit on how long an answer takes: a page listens for news as long as it is open.
	t.server = &http.Server{Handler: h.passOn(t), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	if h.throughs.open == nil {
		h.throughs.open = map[string]*through{}
	}
	h.throughs.open[name] = t
	go t.server.Serve(l)
	return t.port, nil
}

func (h *Hub) closeThroughs() {
	h.throughs.mu.Lock()
	defer h.throughs.mu.Unlock()
	for _, t := range h.throughs.open {
		t.server.Close()
	}
	h.throughs.open = nil
}

// mayPass is the guard of such a port. Unlike Studio's own, nothing of it is there before the PIN.
func (h *Hub) mayPass(r *http.Request) error {
	if !suite.DoorOpen(r) {
		return problem(http.StatusForbidden, "On a phone, Studio opens in its own app only.")
	}
	if !h.ourName(hostOnly(r)) {
		return problem(http.StatusForbidden, "Open Studio by its address or this machine's name.")
	}
	if !isLocal(r) {
		if !h.openToNetwork(h.snapshot()) {
			return problem(http.StatusForbidden, "This machine isn't open to other devices. Turn that on in its Settings.")
		}
		if err := h.mayEnter(r); err != nil {
			return err
		}
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameSite(r) {
		return problem(http.StatusForbidden, "That came from another website, so it was refused.")
	}
	// Over plain http a browser doesn't say which site a request is from. A cookie that it keeps from other sites does.
	if at := path.Clean("/" + r.URL.Path); at == "/media" || at == "/start.js" || strings.HasPrefix(at, "/api/") {
		if _, err := r.Cookie(ownCookie); err != nil {
			return problem(http.StatusForbidden, "Open Sync from Studio.")
		}
		if at == "/api/quit" {
			return problem(http.StatusForbidden, "Only Studio can do that.")
		}
	}
	return nil
}

type askedAs struct{} // in a request's context: the *http.Request as it came in

func (h *Hub) passOn(t *through) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport:     suite.Client.Transport,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0), // a device that went away isn't news
		Rewrite: func(p *httputil.ProxyRequest) {
			to := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(t.target()))}
			p.SetURL(to)
			p.Out.Host = to.Host
			if p.In.Header.Get("Origin") != "" {
				p.Out.Header.Set("Origin", to.String())
			}
			for _, own := range []string{"Cookie", "Referer", awayMark} { // the sign-in stays here
				p.Out.Header.Del(own)
			}
			if !isLocal(p.In) {
				p.Out.Header.Set(awayMark, "1")
			}
		},
		ModifyResponse: func(res *http.Response) error { return h.passBack(t, res) },
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if r.Context().Err() == nil {
				answer(w, nil, problem(http.StatusBadGateway, "Sync stopped. Open it again from Studio."))
			}
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		err := h.mayPass(r)
		if err == nil && t.target() == 0 {
			err = problem(http.StatusBadGateway, "Sync stopped. Open it again from Studio.")
		}
		if err != nil {
			answer(w, nil, err)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/" {
			http.SetCookie(w, &http.Cookie{Name: ownCookie, Value: "1", Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), askedAs{}, r)))
	})
}

// passBack puts right what the page says about where it is.
func (h *Hub) passBack(t *through, res *http.Response) error {
	in, _ := res.Request.Context().Value(askedAs{}).(*http.Request)
	if in == nil {
		return errors.New("an answer to nothing")
	}
	if csp := res.Header.Get("Content-Security-Policy"); csp != "" {
		if rest, _, ok := strings.Cut(csp, "frame-ancestors "); ok && frameHost.MatchString(hostOnly(in)) {
			res.Header.Set("Content-Security-Policy", rest+"frame-ancestors 'self' http://"+net.JoinHostPort(hostOnly(in), strconv.Itoa(h.Port())))
		}
	}
	if in.Method != http.MethodPost || res.StatusCode != http.StatusOK {
		return nil
	}
	switch in.URL.Path {
	case "/api/call/leave-practice":
		t.send(0) // its port is anyone's from now on
	case "/api/call/open-practice":
		data, err := io.ReadAll(io.LimitReader(res.Body, 4096))
		res.Body.Close()
		if err != nil {
			return err
		}
		var said struct {
			Value struct {
				Port int `json:"port"`
			} `json:"value"`
		}
		if json.Unmarshal(data, &said) != nil || said.Value.Port == 0 {
			return errors.New("the practice didn't say where it is")
		}
		if p, err := suite.Ping(in.Context(), suite.LocalURL(said.Value.Port)); err != nil || p.ID != throughSync {
			return errors.New("the practice isn't there")
		}
		if said.Value.Port, err = h.letThrough(practising, said.Value.Port); err != nil {
			return err
		}
		data, _ = json.Marshal(said)
		res.Body = io.NopCloser(bytes.NewReader(data))
		res.ContentLength = int64(len(data))
		res.Header.Set("Content-Length", strconv.Itoa(len(data)))
	}
	return nil
}

// pageFor is the address of one of an app's pages for whoever asks, through Studio if the app itself only answers this machine.
func (h *Hub) pageFor(r *http.Request, a suite.App, view, host string) (string, error) {
	local := isLocal(r)
	if a.HereOnly && !local {
		if !a.Through {
			return "", problem(http.StatusConflict, "This version of %s only opens on the machine itself.", a.Name)
		}
		port, err := h.letThrough(a.ID, a.Port)
		if err != nil {
			log.Printf("opening %s to other devices: %v", a.ID, err)
			return "", problem(http.StatusBadGateway, "%s couldn't be opened to other devices.", a.Name)
		}
		a.Port = port
	}
	return pageOf(a, view, host, local), nil
}
