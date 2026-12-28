package meet

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// cloudflare stands in for the real one, with what an account holds.
type cloudflare struct {
	blind   bool   // the key can't see the account
	lacks   string // the key may not do what is under this path
	t       *testing.T
	home    string // its part of workers.dev
	scripts map[string]map[string]any
	relays  map[string]bool
	open    map[string]bool
	noRelay bool
	asked   []string
}

func (c *cloudflare) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	say := func(status int, result any, wrong string) {
		w.WriteHeader(status)
		out := map[string]any{"success": status < 300, "result": result, "errors": []any{}}
		if wrong != "" {
			out["errors"] = []any{map[string]any{"code": 1, "message": wrong}}
		}
		json.NewEncoder(w).Encode(out)
	}
	path := strings.TrimPrefix(r.URL.Path, "/accounts/acc")
	c.asked = append(c.asked, r.Method+" "+path)
	if r.Header.Get("Authorization") != "Bearer good" {
		say(403, nil, "Authentication error")
		return
	}
	if c.lacks != "" && strings.HasPrefix(path, c.lacks) {
		say(403, nil, "Authentication error")
		return
	}
	name := strings.TrimPrefix(path, "/workers/scripts/")
	switch {
	case path == "/accounts" && c.blind:
		say(200, []any{}, "")
	case path == "/accounts":
		say(200, []any{map[string]string{"id": "acc", "name": "Sam’s account"}}, "")
	case r.Method == "GET" && path == "/workers/subdomain":
		if c.home == "" {
			say(404, nil, "no subdomain")
			return
		}
		say(200, map[string]string{"subdomain": c.home}, "")
	case r.Method == "PUT" && path == "/workers/subdomain":
		var a map[string]string
		json.NewDecoder(r.Body).Decode(&a)
		c.home = a["subdomain"]
		say(200, a, "")
	case path == "/calls/turn_keys":
		if c.noRelay {
			say(403, nil, "Authentication error")
			return
		}
		c.relays["relay"+name] = true
		say(200, map[string]string{"uid": "relay" + name, "secret": "k1"}, "")
	case strings.HasPrefix(path, "/calls/turn_keys/"):
		delete(c.relays, strings.TrimPrefix(path, "/calls/turn_keys/"))
		say(200, nil, "")
	case strings.HasSuffix(name, "/subdomain"):
		c.open[strings.TrimSuffix(name, "/subdomain")] = true
		say(200, nil, "")
	case r.Method == "DELETE":
		delete(c.scripts, name)
		say(200, nil, "")
	case r.Method == "PUT":
		_, p, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		m, got := multipart.NewReader(r.Body, p["boundary"]), map[string]any{}
		for {
			part, err := m.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(part)
			if part.FormName() == "metadata" {
				json.Unmarshal(data, &got)
			} else if part.Header.Get("Content-Type") != "application/javascript+module" || part.FormName() != "worker.js" || !strings.Contains(string(data), "class Room") {
				c.t.Error("the code went up wrong:", part.Header)
			}
		}
		c.scripts[name] = got
		say(200, nil, "")
	}
}

func TestSetUp(t *testing.T) {
	c := &cloudflare{t: t, scripts: map[string]map[string]any{}, relays: map[string]bool{}, open: map[string]bool{}}
	s := httptest.NewServer(c)
	defer s.Close()
	up := func(_ context.Context, at string) bool { return true }
	set := func(key string, before Point) (Point, error) {
		return Cloud{At: s.URL, Key: key, Up: up}.SetUp(context.Background(), before)
	}
	var words Problem
	for _, key := range []string{"", "two words", "bad"} {
		if _, err := set(key, Point{}); !errors.As(err, &words) {
			t.Errorf("%q: %v", key, err)
		}
	}
	// Two keys that lack something: what's missing is named, and the same key will do
	c.blind = true
	if _, err := set("good", Point{}); err == nil || !strings.Contains(err.Error(), "Account Settings, Read") || !strings.Contains(err.Error(), "don’t need a new key") {
		t.Error(err)
	}
	c.blind, c.lacks = false, "/workers"
	if _, err := set("good", Point{}); err == nil || !strings.Contains(err.Error(), "Workers Scripts, Edit") || !strings.Contains(err.Error(), "don’t need a new key") {
		t.Error(err)
	}
	c.lacks = ""
	one, err := set(" good\n", Point{})
	if err != nil {
		t.Fatal(err)
	}
	if one.URL != "https://"+one.Name+"."+c.home+".workers.dev" || !c.open[one.Name] || len(one.Secret) < 40 || one.RelayID == "" || one.Account != "Sam’s account" {
		t.Errorf("%+v", one)
	}
	about, _ := json.Marshal(c.scripts[one.Name])
	for _, want := range []string{`"main_module":"worker.js"`, `"new_sqlite_classes":["Room"]`, `"class_name":"Room"`, one.Secret} {
		if !strings.Contains(string(about), want) {
			t.Error("missing", want, "in", string(about))
		}
	}
	// Again, without the relay: the first is taken away, and it says why there is no relay
	c.noRelay = true
	two, err := set("good", one)
	if err != nil || two.Name == one.Name || len(c.scripts) != 1 || c.scripts[two.Name] == nil || two.RelayID != "" || two.RelayWhy == "" {
		t.Errorf("%+v %v %v", two, err, c.scripts)
	}
	// One that never answers isn't left there
	up = func(context.Context, string) bool { return false }
	ctx, stop := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer stop()
	if _, err := (Cloud{At: s.URL, Key: "good", Up: up}).SetUp(ctx, two); !errors.As(err, &words) || len(c.scripts) != 1 || c.scripts[two.Name] == nil {
		t.Error(err, c.scripts)
	}
}

func TestLine(t *testing.T) {
	point := make(chan *websocket.Conn, 4)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/studio-line/KEY" || r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(403)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		point <- c
		<-r.Context().Done()
	}))
	defer s.Close()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(201)
		io.WriteString(w, r.Method+" "+r.URL.String()+" "+r.Header.Get("X-Guest")+" "+string(body))
	})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	ups := make(chan bool, 10)
	go Line(ctx, Point{URL: s.URL, Secret: "secret"}, "KEY", h, func(up bool, _ error) { ups <- up })
	ask := func(c *websocket.Conn, a asked) (got answered) {
		data, _ := json.Marshal(a)
		c.Write(ctx, websocket.MessageText, data)
		_, data, err := c.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		json.Unmarshal(data, &got)
		return
	}
	c := <-point
	got := ask(c, asked{N: "1", Method: "POST", Path: "/i/KEY/join?a=1", Headers: map[string]string{"x-guest": "me"}, Body: "{}"})
	body, _ := base64.StdEncoding.DecodeString(got.Body)
	if got.N != "1" || got.Status != 201 || got.Headers["Content-Type"] != "text/plain" || !strings.HasSuffix(string(body), "/i/KEY/join?a=1 me {}") {
		t.Errorf("%+v %s", got, body)
	}
	if got := ask(c, asked{N: "2", Method: "GET", Path: "/api/state"}); got.Status != 400 {
		t.Error("something besides the guest's page was asked for:", got)
	}
	c.CloseNow() // it is opened again by itself
	c = <-point
	if got := ask(c, asked{N: "3", Method: "GET", Path: "/i/KEY"}); got.Status != 201 {
		t.Error(got)
	}
	if !<-ups || <-ups || !<-ups {
		t.Error("it wasn't said whether it's up")
	}
}
