// Package meet lets a guest who isn't on the home network reach an interview.
// A small meeting point on the internet (worker.js), in the person's own
// Cloudflare account, passes on what the guest's page asks. Studio calls out
// to it, so nothing at home is opened. The call and the recordings don't go
// that way: the two browsers find each other and send them straight across, or
// through Cloudflare's relay, which can't see into them, where a network is in
// the way.
package meet

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Point is a meeting point, as it is kept in its file.
type Point struct {
	URL       string `json:"url"`
	Secret    string `json:"secret"` // lets this Studio, and nobody else, answer there
	Name      string `json:"name"`   // of the Worker in the account
	Account   string `json:"account"`
	RelayID   string `json:"relay_id,omitempty"` // "" when there is no relay: a few networks won't let a call through
	RelayKey  string `json:"relay_key,omitempty"`
	MadeAt    int64  `json:"made_at"`
	RelayWhy  string `json:"relay_problem,omitempty"`
	AccountID string `json:"account_id"`
}

const (
	most   = 4 << 20 // of one letter, either way
	atOnce = 32
)

type asked struct {
	N       string            `json:"n"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

type answered struct {
	N       string            `json:"n"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"` // base64
}

// Line keeps a line open to the meeting point for one interview, and has h
// answer what comes along it, until ctx is done. told hears whether it is up.
func Line(ctx context.Context, p Point, key string, h http.Handler, told func(up bool, err error)) {
	for wait := time.Second; ctx.Err() == nil; {
		began := time.Now()
		err := line(ctx, p, key, h, func() { told(true, nil) })
		if ctx.Err() != nil {
			return
		}
		told(false, err)
		if time.Since(began) > time.Minute {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = min(wait*2, 30*time.Second)
	}
}

func line(ctx context.Context, p Point, key string, h http.Handler, up func()) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	dial, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, res, err := websocket.Dial(dial, p.URL+"/studio-line/"+key, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + p.Secret}}})
	if err != nil {
		if res != nil {
			return fmt.Errorf("the meeting point answered %d", res.StatusCode)
		}
		return err
	}
	defer c.CloseNow()
	c.SetReadLimit(most)
	up()
	go func() { // a line that has gone quiet may have gone
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(25 * time.Second):
			}
			ping, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.Ping(ping)
			cancel()
			if err != nil {
				stop()
				return
			}
		}
	}()
	host := ""
	if u, err := url.Parse(p.URL); err == nil {
		host = u.Host
	}
	turns := make(chan struct{}, atOnce)
	var all sync.WaitGroup
	defer all.Wait()
	defer stop()
	for {
		_, data, err := c.Read(ctx)
		if err != nil {
			return err
		}
		var a asked
		if json.Unmarshal(data, &a) != nil {
			continue
		}
		select {
		case turns <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		all.Add(1)
		go func() {
			defer all.Done()
			defer func() { <-turns }()
			if out, err := json.Marshal(answer(ctx, h, host, a)); err == nil {
				c.Write(ctx, websocket.MessageText, out)
			}
		}()
	}
}

func answer(ctx context.Context, h http.Handler, host string, a asked) answered {
	no := answered{N: a.N, Status: http.StatusBadRequest}
	if !strings.HasPrefix(a.Path, "/i/") {
		return no
	}
	status, head, body, err := Ask(ctx, h, a.Method, "https://"+host+a.Path, a.Headers, a.Body)
	if err != nil {
		return no
	}
	out := answered{N: a.N, Status: status, Headers: map[string]string{}, Body: base64.StdEncoding.EncodeToString(body)}
	for k := range head {
		out.Headers[k] = head.Get(k)
	}
	return out
}

// Ask has h answer a question that came some other way than over http.
func Ask(ctx context.Context, h http.Handler, method, url string, headers map[string]string, body string) (status int, head http.Header, out []byte, err error) {
	r, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return 0, nil, nil, err
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := &kept{head: http.Header{}, status: http.StatusOK}
	h.ServeHTTP(w, r)
	return w.status, w.head, w.body.Bytes(), nil
}

// kept is an answer that is put together before it goes.
type kept struct {
	head   http.Header
	body   bytes.Buffer
	status int
}

func (k *kept) Header() http.Header         { return k.head }
func (k *kept) Write(b []byte) (int, error) { return k.body.Write(b) }
func (k *kept) WriteHeader(status int)      { k.status = status }

// ---- What the two browsers find each other by

// Stun only tells a browser its own address. It is free, and needs no account.
var Stun = json.RawMessage(`[{"urls":["stun:stun.cloudflare.com:3478"]}]`)

const relayAt = "https://rtc.live.cloudflare.com/v1/turn/keys/"

// Servers gives what a browser is told to find the other end by. The name and password for the relay in it last a day.
func Servers(ctx context.Context, p Point) (json.RawMessage, error) {
	if p.RelayID == "" {
		return Stun, nil
	}
	r, err := http.NewRequestWithContext(ctx, "POST", relayAt+url.PathEscape(p.RelayID)+"/credentials/generate-ice-servers", strings.NewReader(`{"ttl":86400}`))
	if err != nil {
		return Stun, err
	}
	r.Header.Set("Authorization", "Bearer "+p.RelayKey)
	r.Header.Set("Content-Type", "application/json")
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(r)
	if err != nil {
		return Stun, err
	}
	defer res.Body.Close()
	var got struct {
		Servers json.RawMessage `json:"iceServers"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return Stun, err
	}
	if res.StatusCode/100 != 2 || json.Unmarshal(data, &got) != nil || !bytes.HasPrefix(bytes.TrimSpace(got.Servers), []byte("[")) {
		return Stun, errors.New("Cloudflare's relay answered " + res.Status)
	}
	return got.Servers, nil
}
