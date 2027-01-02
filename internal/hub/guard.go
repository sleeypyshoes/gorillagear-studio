package hub

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const csp = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self'; media-src 'self'; font-src 'self'; connect-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// guard decides who may talk to the hub. With no PIN the network it is on is trusted,
// but other websites open in someone's browser never are.
func (h *Hub) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", withApps(r))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")

		if !suite.DoorOpen(r) {
			answer(w, nil, problem(http.StatusForbidden, "On a phone, Studio opens in its own app only."))
			return
		}
		// A website can point its own name at this machine. It can't use an
		// address or this machine's name.
		if !h.ourName(hostOnly(r)) {
			answer(w, nil, problem(http.StatusForbidden, "Open the hub by its address or this machine's name."))
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if !sameSite(r) || kind != "application/json" && !isPiece(r, kind) {
				answer(w, nil, problem(http.StatusForbidden, "That came from another website, so it was refused."))
				return
			}
		}
		if !isLocal(r) {
			if !h.openToNetwork(h.snapshot()) {
				answer(w, nil, problem(http.StatusForbidden, "This machine isn't open to other devices. Turn that on in its Settings."))
				return
			}
			if r.URL.Path == "/mcp" {
				// An AI has its own key in place of the PIN, and comes from the internet by its own door.
				if !h.nearby(r) {
					answer(w, nil, problem(http.StatusForbidden, "This address is for this machine's own network."))
					return
				}
			} else if !beforePIN(r) {
				if err := h.mayEnter(r); err != nil {
					answer(w, nil, err)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// withApps lets the page show the apps in frames: they are this machine too, on ports of their own.
func withApps(r *http.Request) string {
	if r.URL.Path == "/interview.html" { // the call screen finds a guest from anywhere by VDO.Ninja (far.go)
		return strings.Replace(csp, "connect-src 'self'", "connect-src 'self' wss://wss.vdo.ninja https://turnservers.vdo.ninja", 1)
	}
	if strings.HasPrefix(r.URL.Path, "/room/pinball/") { // the room's pinball game is a page of its own, which only the room shows, in a frame
		return strings.Replace(csp, "frame-ancestors 'none'", "frame-ancestors 'self'", 1)
	}
	host := hostOnly(r)
	if !frameHost.MatchString(host) {
		return csp
	}
	if r.URL.Path == "/room/" && r.URL.Query().Get("for") == "shoot" { // the 3D room, which Multicam's Room page shows
		return strings.Replace(csp, "frame-ancestors 'none'", "frame-ancestors 'self' http://"+host+":*", 1)
	}
	return strings.Replace(csp, "frame-src 'self'", "frame-src 'self' http://"+host+":*", 1)
}

var frameHost = regexp.MustCompile(`^[A-Za-z0-9.-]+$`)

func (h *Hub) ourName(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	return net.ParseIP(host) != nil || host == "localhost" || host == h.Machine || host == h.Machine+".local"
}

func sameSite(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // not a browser
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}
