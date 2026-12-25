package hub

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const (
	chatGPT  = "https://chatgpt.com/connector_platform_oauth_redirect"
	gemini   = "https://oauth-redirect.googleusercontent.com/r/some-project"
	awayHost = "my-pi.example.ts.net"
	awayBase = "https://" + awayHost + "/studio"
	verifier = "a-long-enough-verifier-that-nobody-would-guess-0123456789"
)

func s256(v string) string {
	s := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(s[:])
}

// away asks the door for the internet, as a tunnel would.
func away(h *Hub, method, path, data string, head ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(data))
	r.Host, r.RemoteAddr = awayHost, here
	r.Header.Set("Tailscale-Funnel-Request", "?1")
	for i := 0; i+1 < len(head); i += 2 {
		r.Header.Set(head[i], head[i+1])
	}
	w := httptest.NewRecorder()
	h.awayHandler().ServeHTTP(w, r)
	return w
}

var formKind = []string{"Content-Type", "application/x-www-form-urlencoded"}

func fields(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	got := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(w.Code, w.Body)
	}
	return got
}

func internetHub(t *testing.T, can string) (*Hub, string) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, can)
	if err := h.connections().SetAway(true); err != nil {
		t.Fatal(err)
	}
	return h, key
}

func registerAt(t *testing.T, h *Hub, redirect string) string {
	t.Helper()
	w := away(h, "POST", "/studio/register", `{"client_name":"x","redirect_uris":["`+redirect+`"]}`)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	return fields(t, w)["client_id"].(string)
}

func wish(client, redirect string) url.Values {
	return url.Values{"response_type": {"code"}, "client_id": {client}, "redirect_uri": {redirect}, "state": {"st&te"},
		"code_challenge": {s256(verifier)}, "code_challenge_method": {"S256"}, "resource": {awayBase}}
}

// allow types the key on the page, and gives where that leads.
func allow(h *Hub, q url.Values, key string) (*httptest.ResponseRecorder, url.Values) {
	q.Set("key", key)
	w := away(h, "POST", "/studio/authorize", q.Encode(), append(formKind, "Origin", "https://"+awayHost)...)
	to, _ := url.Parse(w.Header().Get("Location"))
	return w, to.Query()
}

func swapCode(h *Hub, client, redirect, code, verifier string) *httptest.ResponseRecorder {
	return away(h, "POST", "/studio/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {client}, "redirect_uri": {redirect},
		"code": {code}, "code_verifier": {verifier}, "resource": {awayBase}}.Encode(), formKind...)
}

func renew(h *Hub, client, renewal string) *httptest.ResponseRecorder {
	return away(h, "POST", "/studio/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {renewal}}.Encode(), formKind...)
}

func signIn(t *testing.T, h *Hub, redirect, key string) (client, pass, renewal string) {
	t.Helper()
	client = registerAt(t, h, redirect)
	_, back := allow(h, wish(client, redirect), key)
	w := swapCode(h, client, redirect, back.Get("code"), verifier)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body, back)
	}
	got := fields(t, w)
	return client, got["access_token"].(string), got["refresh_token"].(string)
}

func reach(h *Hub, pass string) int {
	return away(h, "POST", "/studio", list, "Authorization", "Bearer "+pass).Code
}

func TestSigningInFromTheInternet(t *testing.T) {
	h, key := internetHub(t, connect.Look)

	// It is told where to sign in, and each address it is given answers.
	w := away(h, "POST", "/studio", list)
	if w.Code != 401 || !strings.Contains(w.Header().Get("WWW-Authenticate"), `resource_metadata="https://`+awayHost+resourceInfo+`"`) {
		t.Fatal(w.Code, w.Header())
	}
	about := fields(t, away(h, "GET", resourceInfo, ""))
	if about["resource"] != awayBase || about["authorization_servers"].([]any)[0] != awayBase {
		t.Error(about)
	}
	for _, at := range []string{"/.well-known/oauth-authorization-server/studio", "/.well-known/openid-configuration/studio", "/studio/.well-known/openid-configuration"} {
		if got := fields(t, away(h, "GET", at, "")); got["issuer"] != awayBase || got["registration_endpoint"] != awayBase+"/register" {
			t.Error(at, got)
		}
	}

	client := registerAt(t, h, chatGPT)
	q := wish(client, chatGPT)
	page := away(h, "GET", "/studio/authorize?"+q.Encode(), "")
	contains(t, "the page", page.Body.String(), "Let ChatGPT use your Studio?", "chatgpt.com", `value="st&amp;te"`)
	contains(t, "its rules", page.Header().Get("Content-Security-Policy"), "default-src 'none'", "frame-ancestors 'none'")

	if w, _ := allow(h, wish(client, chatGPT), "ggs_nope"); w.Code != 403 || w.Header().Get("Location") != "" {
		t.Error("a wrong key", w.Code)
	}
	w, back := allow(h, wish(client, chatGPT), " "+key+" ")
	if w.Code != 303 || back.Get("state") != "st&te" || back.Get("iss") != awayBase || strings.Contains(w.Header().Get("Location"), key) {
		t.Fatal(w.Code, w.Header())
	}
	code := back.Get("code")
	got := fields(t, swapCode(h, client, chatGPT, code, verifier))
	pass, _ := got["access_token"].(string)
	if reach(h, pass) != 200 {
		t.Error("signed in, but it can't get in", got)
	}
	if w := swapCode(h, client, chatGPT, code, verifier); w.Code != 400 {
		t.Error("a code worked twice", w.Body)
	}

	// The pass is for this door only, and may do what the connection may.
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+pass); code != 401 {
		t.Error("it opened the other door", code)
	}
	if body := away(h, "POST", "/studio", list, "Authorization", "Bearer "+pass).Body.String(); strings.Contains(body, "record_cameras") {
		t.Error("it may only look", body)
	}
	data, _ := os.ReadFile(filepath.Join(h.Dir, "connector.json"))
	for _, secret := range []string{key, pass, got["refresh_token"].(string)} {
		if strings.Contains(string(data), secret) {
			t.Error("a secret was kept as it is")
		}
	}
	if _, body := ask(h, here, "GET", "/api/connector", ""); strings.Contains(body, "sign_ins") || strings.Contains(body, "sha256") {
		t.Error("a page is told about sign-ins", body)
	}

	// Taking the connection away ends it at once.
	now, _ := h.connections().Settings()
	h.connections().Remove(now.AIs[0].ID)
	if reach(h, pass) != 401 {
		t.Error("removed, but it still gets in")
	}
	if w := renew(h, client, got["refresh_token"].(string)); w.Code != 400 || fields(t, w)["error"] != "invalid_grant" {
		t.Error("removed, but it could carry on", w.Body)
	}
}

func TestASignInCannotBeCarriedOff(t *testing.T) {
	h, key := internetHub(t, connect.Do)
	for _, bad := range []string{"https://evil.example/cb", "https://chatgpt.com.evil.example/connector_platform_oauth_redirect", "http://chatgpt.com/connector_platform_oauth_redirect",
		"https://chatgpt.com/connector/oauth/a/../../x", "https://chatgpt.com/connector_platform_oauth_redirect?x=1", chatGPT + `\nhttps://evil.example`, "http://localhost:99/cb", ""} {
		if w := away(h, "POST", "/studio/register", `{"redirect_uris":["`+bad+`"]}`); w.Code != 400 {
			t.Error("registered", bad, w.Body)
		}
		// and not with an id made up by hand either
		w, _ := allow(h, wish(clientID([]string{bad}), bad), key)
		if w.Code != 400 || w.Header().Get("Location") != "" {
			t.Error("sent to", bad, w.Code)
		}
	}
	client, other := registerAt(t, h, chatGPT), registerAt(t, h, gemini)
	if w, _ := allow(h, wish(other, chatGPT), key); w.Header().Get("Location") != "" {
		t.Error("one AI's id with another's address")
	}
	for name, change := range map[string]func(url.Values){
		"no PKCE":            func(q url.Values) { q.Del("code_challenge") },
		"plain PKCE":         func(q url.Values) { q.Set("code_challenge_method", "plain") },
		"another address":    func(q url.Values) { q.Set("resource", "https://evil.example/studio") },
		"not for a code":     func(q url.Values) { q.Set("response_type", "token") },
		"the person says no": func(q url.Values) { q.Set("no", "1") },
	} {
		q := wish(client, chatGPT)
		change(q)
		if _, back := allow(h, q, key); back.Get("code") != "" || back.Get("error") == "" || back.Get("iss") == "" {
			t.Error(name, back)
		}
	}
	code := func() string { _, back := allow(h, wish(client, chatGPT), key); return back.Get("code") }
	for name, w := range map[string]*httptest.ResponseRecorder{
		"the wrong verifier": swapCode(h, client, chatGPT, code(), "guess"),
		"another AI":         swapCode(h, other, gemini, code(), verifier),
		"another address":    swapCode(h, client, "https://chatgpt.com/connector/oauth/x", code(), verifier),
	} {
		if w.Code != 400 {
			t.Error(name, w.Code, w.Body)
		}
	}
	if w := away(h, "POST", "/studio/authorize", wish(client, chatGPT).Encode()+"&key="+key, append(formKind, "Origin", "https://evil.example")...); w.Code != 403 {
		t.Error("another website posted the form", w.Code)
	}
	late := code()
	now := time.Now().Add(codeFor + time.Second)
	h.signIns.now = func() time.Time { return now }
	if w := swapCode(h, client, chatGPT, late, verifier); w.Code != 400 {
		t.Error("an old code", w.Body)
	}
	if w := away(h, "GET", "/studio/authorize?"+url.Values{"redirect_uri": {`https://x/"><script>`}}.Encode(), ""); strings.Contains(w.Body.String(), "<script") {
		t.Error("the page can be written into")
	}
}

func TestASignInIsRenewed(t *testing.T) {
	h, key := internetHub(t, connect.Do)
	now := time.Now()
	h.signIns.now = func() time.Time { return now }
	client, pass, renewal := signIn(t, h, chatGPT, key)
	now = now.Add(connect.PassFor + time.Second)
	if reach(h, pass) != 401 {
		t.Error("the pass never ends")
	}
	got := fields(t, renew(h, client, renewal))
	next, _ := got["refresh_token"].(string)
	if next == renewal || reach(h, got["access_token"].(string)) != 200 {
		t.Fatal(got)
	}
	if reach(h, renewal) != 401 {
		t.Error("a renewal is no pass")
	}
	if w := renew(h, registerAt(t, h, gemini), next); w.Code != 400 {
		t.Error("another AI used it", w.Body)
	}
	now = now.Add(2 * time.Minute)
	if w := renew(h, client, renewal); w.Code != 400 {
		t.Error("the old renewal still works", w.Body)
	}
	if w := renew(h, client, next); w.Code != 200 {
		t.Error(w.Body)
	} else {
		next = fields(t, w)["refresh_token"].(string)
	}

	// Google asks to keep the same one.
	theirs, _, keep := signIn(t, h, gemini, key)
	if got := fields(t, renew(h, theirs, keep)); got["refresh_token"] != keep {
		t.Error(got)
	}
	away(h, "POST", "/studio/revoke", url.Values{"token": {keep}}.Encode(), formKind...)
	if w := renew(h, theirs, keep); w.Code != 400 {
		t.Error("signed out, but it carried on", w.Body)
	}

	now = now.Add(91 * 24 * time.Hour)
	if w := renew(h, client, next); w.Code != 400 {
		t.Error("not used for three months, but it works", w.Body)
	}
}
