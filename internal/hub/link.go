package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The other machine is the Pi when this is a computer, and the other way round.
// The hubs talk to each other directly, so one page can show both.

const linkTimeout = 3 * time.Second

func (h *Hub) checkLink(ctx context.Context, address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return "", nil
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Hostname() == "" {
		return "", problem(http.StatusBadRequest, "That isn't an address. It looks like autocue.local or 192.168.1.20.")
	}
	port := u.Port()
	if port == "" {
		port = strconv.Itoa(DefaultPort)
	}
	base := "http://" + net.JoinHostPort(u.Hostname(), port)
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	p, err := suite.Ping(ctx, base)
	if err != nil || p.ID != "hub" {
		return "", problem(http.StatusBadGateway, "No hub answered at %s. Is that machine on, and open to other devices?", u.Hostname())
	}
	if p.Machine == h.Machine {
		return "", problem(http.StatusBadRequest, "That's this machine.")
	}
	return base, nil
}

func (h *Hub) other(ctx context.Context, method, path string, send, get any) error {
	s := h.snapshot()
	link := s.Link
	if link == "" {
		return problem(http.StatusNotFound, "No other machine is linked.")
	}
	data, _ := json.Marshal(send)
	req, err := http.NewRequestWithContext(ctx, method, link+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.LinkToken != "" {
		req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: s.LinkToken})
	}
	res, err := suite.Client.Do(req)
	if err != nil {
		return problem(http.StatusBadGateway, "The other machine isn't answering.")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return otherProblem(res)
	}
	if suite.ReadJSON(res.Body, get) != nil {
		return problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	return nil
}

// otherProblem passes on what the other hub said. When it wants a PIN, the page
// asks for it.
func otherProblem(res *http.Response) error {
	var p struct {
		Error    string `json:"error"`
		NeedsPIN bool   `json:"needs_pin"`
	}
	if suite.ReadJSON(res.Body, &p) != nil || p.Error == "" {
		p.Error = otherCouldnt
	}
	if p.NeedsPIN {
		p.Error = otherNeedsPIN
	}
	return problem(http.StatusBadGateway, "%s", p.Error)
}

const otherCouldnt = "The other machine couldn't do that."

const otherNeedsPIN = "The other machine wants its PIN. Enter it in Settings."

func (h *Hub) otherState(ctx context.Context) (State, error) {
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	var st State
	err := h.other(ctx, "GET", "/api/state", nil, &st)
	st.Here, st.Settings = false, nil
	if err == nil {
		h.sayHello(ctx)
	}
	return st, err
}

// openOnOther gets a page of the other machine ready. enter: the window is on this machine, so it may use this machine's
// sign-in there. Somebody at another device has to enter the PIN of that machine themselves.
func (h *Hub) openOnOther(ctx context.Context, id, view string, enter bool) (Opened, error) {
	var to Opened
	ask := map[string]any{"mode": "window", "view": view, "enter": enter}
	if err := h.other(ctx, "POST", "/api/apps/"+url.PathEscape(id)+"/open", ask, &to); err != nil {
		return Opened{}, err
	}
	// Only ever open a page on the machine that was linked.
	base := h.snapshot().Link
	link, _ := url.Parse(base)
	page, err := url.Parse(to.URL)
	if err != nil || link == nil || page.Scheme != "http" || page.Hostname() != link.Hostname() {
		return Opened{}, problem(http.StatusBadGateway, "The other machine's answer wasn't understood.")
	}
	if to.Enter != "" {
		to.Enter = enterAt(base, to.Enter)
	}
	return to, nil
}
