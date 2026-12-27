package hub

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"io"
	"log"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
)

// ChatGPT, Gemini and Claude on the web can't be given a key: they send the
// person to a page to sign in, the OAuth way. Here that page asks for the key
// Studio showed. It is all behind the door for the internet, and it only ever
// sends anyone back to the AIs listed in goesBack, so a stranger's link can't
// carry a sign-in off somewhere else.

const (
	awayPath     = "/studio"
	resourceInfo = "/.well-known/oauth-protected-resource" + awayPath
	serverInfo   = "/.well-known/oauth-authorization-server"
	openIDInfo   = "/.well-known/openid-configuration"
	scope        = "suite"
	codeFor      = 2 * time.Minute
	mostCodes    = 20
	clientStart  = "gg-"
	longestForm  = 16 << 10
)

// goesBack is where a sign-in may end, by the addresses each company gives.
var goesBack = []struct {
	name string
	is   *regexp.Regexp
	keep bool // it wants to keep the same renewal, where the others swap it each time
}{
	{"ChatGPT", regexp.MustCompile(`^https://chatgpt\.com/(connector_platform_oauth_redirect|connector/oauth/[A-Za-z0-9_-]{1,200})$`), false},
	{"Claude", regexp.MustCompile(`^https://claude\.(ai|com)/api/mcp/auth_callback$`), false},
	{"Gemini", regexp.MustCompile(`^https://oauth-redirect\.googleusercontent\.com/[ra]/[A-Za-z0-9_-]{1,200}$`), true},
	{"Antigravity", regexp.MustCompile(`^https://antigravity\.google/oauth-callback$`), false},
}

func company(redirect string) (name string, keep, ok bool) {
	for _, g := range goesBack {
		if g.is.MatchString(redirect) {
			return g.name, g.keep, true
		}
	}
	return "", false, false
}

// A client's id is the addresses it registered, so there is no list to keep.
func clientID(redirects []string) string {
	return clientStart + base64.RawURLEncoding.EncodeToString([]byte(strings.Join(redirects, "\n")))
}

func registered(id string) []string {
	coded, ok := strings.CutPrefix(id, clientStart)
	data, err := base64.RawURLEncoding.DecodeString(coded)
	if !ok || err != nil || len(data) > 2000 {
		return nil
	}
	list := strings.Split(string(data), "\n")
	for _, r := range list {
		if _, _, ok := company(r); !ok {
			return nil
		}
	}
	return list
}

type signInCode struct {
	ai, client, redirect, challenge string
	until                           time.Time
}

// signIns holds the codes between the page and the AI fetching its pass. Each works once.
type signIns struct {
	mu    sync.Mutex
	codes map[string]signInCode
	now   func() time.Time
}

func (s *signIns) add(c signInCode) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	maps.DeleteFunc(s.codes, func(_ string, c signInCode) bool { return now.After(c.until) })
	if len(s.codes) >= mostCodes {
		return "", false
	}
	if s.codes == nil {
		s.codes = map[string]signInCode{}
	}
	code := rand.Text()
	c.until = now.Add(codeFor)
	s.codes[code] = c
	return code, true
}

func (s *signIns) take(code string) (signInCode, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.codes[code]
	delete(s.codes, code)
	return c, ok && !s.now().After(c.until)
}

var plainHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

// outside is this hub's address as the tunnel gives it. It is only ever told
// back to whoever sent it.
func outside(r *http.Request) string {
	if !plainHost.MatchString(r.Host) {
		return "https://invalid"
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return "http://" + r.Host // trying it out on the machine itself
	}
	return "https://" + strings.ToLower(r.Host)
}

func plainJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func oops(w http.ResponseWriter, status int, code, what string) {
	plainJSON(w, status, map[string]string{"error": code, "error_description": what})
}

func (h *Hub) signInRoutes(mux *http.ServeMux) {
	resource := func(w http.ResponseWriter, r *http.Request) {
		me := outside(r) + awayPath
		plainJSON(w, http.StatusOK, map[string]any{"resource": me, "resource_name": "GORILLAGEAR Studio", "authorization_servers": []string{me},
			"scopes_supported": []string{scope}, "bearer_methods_supported": []string{"header"}})
	}
	server := func(w http.ResponseWriter, r *http.Request) {
		me := outside(r) + awayPath
		plainJSON(w, http.StatusOK, map[string]any{"issuer": me, "authorization_endpoint": me + "/authorize", "token_endpoint": me + "/token",
			"registration_endpoint": me + "/register", "revocation_endpoint": me + "/revoke", "scopes_supported": []string{scope},
			"response_types_supported": []string{"code"}, "response_modes_supported": []string{"query"},
			"grant_types_supported": []string{"authorization_code", "refresh_token"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"}, "revocation_endpoint_auth_methods_supported": []string{"none"},
			"authorization_response_iss_parameter_supported": true})
	}
	// Each AI looks in its own order, some with the path at the end and some with it in front.
	mux.HandleFunc("GET "+resourceInfo, resource)
	mux.HandleFunc("GET "+awayPath+"/.well-known/oauth-protected-resource", resource)
	for _, at := range []string{serverInfo + awayPath, openIDInfo + awayPath, awayPath + serverInfo, awayPath + openIDInfo} {
		mux.HandleFunc("GET "+at, server)
	}
	mux.HandleFunc("POST "+awayPath+"/register", h.register)
	mux.HandleFunc("GET "+awayPath+"/authorize", h.authorize)
	mux.HandleFunc("POST "+awayPath+"/authorize", h.authorize)
	mux.HandleFunc("POST "+awayPath+"/token", h.token)
	mux.HandleFunc("POST "+awayPath+"/revoke", h.revoke)
}

func (h *Hub) register(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Redirects []string `json:"redirect_uris"`
		Name      string   `json:"client_name"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, longestForm)).Decode(&ask) != nil {
		oops(w, http.StatusBadRequest, "invalid_client_metadata", "That wasn't understood.")
		return
	}
	// The ones it may not use are left out, and the answer says which are left.
	ask.Redirects = slices.DeleteFunc(ask.Redirects, func(u string) bool { _, _, ok := company(u); return !ok })
	id := clientID(ask.Redirects)
	if len(ask.Redirects) == 0 || registered(id) == nil {
		oops(w, http.StatusBadRequest, "invalid_redirect_uri", "Studio only lets ChatGPT, Claude and Gemini sign in.")
		return
	}
	plainJSON(w, http.StatusCreated, map[string]any{"client_id": id, "client_id_issued_at": h.signIns.now().Unix(), "client_name": short(ask.Name, 80),
		"redirect_uris": ask.Redirects, "token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "scope": scope})
}

//go:embed signin.html
var signInFiles embed.FS

var signInPage = template.Must(template.ParseFS(signInFiles, "signin.html"))

type signInView struct {
	Style   template.CSS
	Theme   string
	Problem string // a dead end: nothing to type
	Name    string // who is asking
	Host    string // where it goes afterwards
	Wrong   string
	Fields  map[string]string
}

func (h *Hub) showSignIn(w http.ResponseWriter, status int, v signInView, back string) {
	// Only the colours: the fonts are behind the other door.
	style, _ := webFiles.ReadFile("web/theme.css")
	style = bytes.Join(slices.DeleteFunc(bytes.Split(style, []byte("\n")), func(l []byte) bool { return !bytes.HasPrefix(l, []byte("[data-gg-theme=")) }), nil)
	v.Style, v.Theme = template.CSS(style), h.theme()
	action := "'self'"
	if u, err := url.Parse(back); err == nil && back != "" {
		action += " https://" + u.Host
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action "+action)
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.WriteHeader(status)
	if err := signInPage.Execute(w, v); err != nil {
		log.Print(err)
	}
}

var challenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// authorize is the page where the person types the key.
func (h *Hub) authorize(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, longestForm)
	if r.ParseForm() != nil {
		h.showSignIn(w, http.StatusBadRequest, signInView{Problem: "That link wasn’t understood."}, "")
		return
	}
	q := r.URL.Query()
	if r.Method == http.MethodPost {
		q = r.PostForm
	}
	redirect, client := q.Get("redirect_uri"), q.Get("client_id")
	name, _, known := company(redirect)
	if !known || !slices.Contains(registered(client), redirect) {
		// Never sent back: the address can't be trusted.
		h.showSignIn(w, http.StatusBadRequest, signInView{Problem: "Studio doesn’t know who sent you here, so it stopped. Start again from ChatGPT, Claude or Gemini."}, "")
		return
	}
	me := outside(r) + awayPath
	back := func(with url.Values) {
		with.Set("iss", me)
		if s := q.Get("state"); s != "" {
			with.Set("state", s)
		}
		http.Redirect(w, r, redirect+"?"+with.Encode(), http.StatusSeeOther)
	}
	fail := func(code, what string) { back(url.Values{"error": {code}, "error_description": {what}}) }
	switch wants := q.Get("resource"); {
	case q.Get("response_type") != "code":
		fail("unsupported_response_type", "Only code")
		return
	case !challenge.MatchString(q.Get("code_challenge")) || q.Get("code_challenge_method") != "S256":
		fail("invalid_request", "PKCE with S256 is needed")
		return
	case wants != "" && strings.TrimSuffix(wants, "/") != me:
		fail("invalid_target", "That isn't this Studio's address")
		return
	}
	to, _ := url.Parse(redirect)
	view := signInView{Name: name, Host: to.Host, Fields: map[string]string{}}
	for _, f := range []string{"response_type", "client_id", "redirect_uri", "state", "code_challenge", "code_challenge_method", "resource"} {
		if q.Has(f) {
			view.Fields[f] = q.Get(f)
		}
	}
	if r.Method != http.MethodPost {
		h.showSignIn(w, http.StatusOK, view, redirect)
		return
	}
	if q.Has("no") {
		fail("access_denied", "The person said no")
		return
	}
	who, ok := h.connections().Who(strings.TrimSpace(q.Get("key")))
	if !ok {
		view.Wrong = "That isn’t one of this Studio’s keys. Copy it again, or connect a new AI in Studio: Settings, Accounts and AI."
		h.showSignIn(w, http.StatusForbidden, view, redirect)
		return
	}
	code, ok := h.signIns.add(signInCode{ai: who.ID, client: client, redirect: redirect, challenge: q.Get("code_challenge")})
	if !ok {
		fail("temporarily_unavailable", "Too many sign-ins at once")
		return
	}
	back(url.Values{"code": {code}})
}

// form reads a form sent by a program, with the client's id from wherever it put it.
func form(w http.ResponseWriter, r *http.Request) (url.Values, bool) {
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, longestForm))
	f, bad := url.ParseQuery(string(data))
	if kind != "application/x-www-form-urlencoded" || err != nil || bad != nil {
		oops(w, http.StatusBadRequest, "invalid_request", "That wasn't understood.")
		return nil, false
	}
	if id, _, ok := r.BasicAuth(); ok && f.Get("client_id") == "" {
		if plain, err := url.QueryUnescape(id); err == nil {
			f.Set("client_id", plain)
		}
	}
	return f, true
}

func (h *Hub) token(w http.ResponseWriter, r *http.Request) {
	f, ok := form(w, r)
	if !ok {
		return
	}
	if wants := f.Get("resource"); wants != "" && strings.TrimSuffix(wants, "/") != outside(r)+awayPath {
		oops(w, http.StatusBadRequest, "invalid_target", "That isn't this Studio's address.")
		return
	}
	client := f.Get("client_id")
	list := registered(client)
	if list == nil {
		oops(w, http.StatusUnauthorized, "invalid_client", "Register first.")
		return
	}
	var pass, renewal string
	var err error
	switch f.Get("grant_type") {
	case "authorization_code":
		c, ok := h.signIns.take(f.Get("code"))
		made := sha256.Sum256([]byte(f.Get("code_verifier")))
		if !ok || c.client != client || c.redirect != f.Get("redirect_uri") ||
			subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(made[:])), []byte(c.challenge)) != 1 {
			oops(w, http.StatusBadRequest, "invalid_grant", "That code doesn't work, or doesn't any more.")
			return
		}
		pass, renewal, err = h.connections().SignIn(c.ai, client, h.signIns.now())
	case "refresh_token":
		_, keep, _ := company(list[0])
		pass, renewal, err = h.connections().Renew(f.Get("refresh_token"), client, !keep, h.signIns.now())
	default:
		oops(w, http.StatusBadRequest, "unsupported_grant_type", "Only authorization_code and refresh_token.")
		return
	}
	if err == connect.ErrSignIn {
		oops(w, http.StatusBadRequest, "invalid_grant", "That sign-in is over. Connect again.")
		return
	}
	if err != nil {
		log.Print(err)
		oops(w, http.StatusInternalServerError, "server_error", "Studio couldn't keep the sign-in.")
		return
	}
	plainJSON(w, http.StatusOK, map[string]any{"access_token": pass, "token_type": "Bearer", "expires_in": int(connect.PassFor.Seconds()),
		"refresh_token": renewal, "scope": scope})
}

func (h *Hub) revoke(w http.ResponseWriter, r *http.Request) {
	f, ok := form(w, r)
	if !ok {
		return
	}
	if err := h.connections().SignOut(f.Get("token")); err != nil {
		log.Print(err)
		oops(w, http.StatusServiceUnavailable, "temporarily_unavailable", "Try again.")
		return
	}
	w.WriteHeader(http.StatusOK)
}
