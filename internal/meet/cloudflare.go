package meet

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

//go:embed worker.js
var worker []byte

// TokenPage is where Cloudflare makes the key that SetUp needs, with what it may do filled in already.
var TokenPage = "https://dash.cloudflare.com/profile/api-tokens?" + url.Values{
	"permissionGroupKeys": {`[{"key":"workers_scripts","type":"edit"},{"key":"account_settings","type":"read"}]`},
	"accountId":           {"*"}, "zoneId": {"all"}, "name": {"GORILLAGEAR Studio"}}.Encode()

// Problem is an error in words for the person.
type Problem string

func (p Problem) Error() string { return string(p) }

// Cloud talks to Cloudflare with a key that is used here and never kept.
type Cloud struct {
	At  string // "" for Cloudflare itself
	Key string
	Up  func(ctx context.Context, url string) bool // whether the new meeting point answers
}

type refused struct {
	status int
	said   string
}

func (r *refused) Error() string { return r.said }

func (c Cloud) ask(ctx context.Context, method, path, kind string, body []byte, into any) error {
	at := c.At
	if at == "" {
		at = "https://api.cloudflare.com/client/v4"
	}
	r, err := http.NewRequestWithContext(ctx, method, at+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.Key)
	if body != nil {
		r.Header.Set("Content-Type", kind)
	}
	res, err := (&http.Client{Timeout: 40 * time.Second}).Do(r)
	if err != nil {
		return Problem("Cloudflare can’t be reached. Is this machine on the internet?")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return Problem("Cloudflare’s answer was cut short. Try again.")
	}
	var got struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	json.Unmarshal(data, &got)
	if res.StatusCode/100 != 2 || !got.Success {
		said := res.Status
		if len(got.Errors) > 0 {
			said = got.Errors[0].Message
		}
		return &refused{res.StatusCode, said}
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(got.Result, into)
}

func (c Cloud) json(ctx context.Context, method, path string, send, into any) error {
	body, err := json.Marshal(send)
	if err != nil {
		return err
	}
	return c.ask(ctx, method, path, "application/json", body, into)
}

// lacks is for a key that Cloudflare knows, but that may not do what is asked. Its permissions can be changed without making another.
func lacks(may, doing string, err error) error {
	var r *refused
	if errors.As(err, &r) && (r.status == 401 || r.status == 403) {
		return Problem("That key works, but it’s missing a permission for " + doing + ": " + may + ". " + sameKey)
	}
	return inWords(doing, err)
}

const sameKey = "You don’t need a new key. In Cloudflare, under My Profile, API Tokens, edit the one you made, add that and save it. Then press Set it up again here, with the same key."

func inWords(doing string, err error) error {
	var p Problem
	var r *refused
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &r) && (r.status == 401 || r.status == 403 || r.status == 400 && strings.Contains(strings.ToLower(r.said), "auth")):
		return Problem("Cloudflare didn’t accept that key for " + doing + ". Make a new one with the button above, and copy the whole of it.")
	case errors.As(err, &r):
		return Problem("Cloudflare couldn’t finish " + doing + ". It said: " + r.said)
	}
	return Problem("Cloudflare gave an answer Studio doesn’t know, for " + doing + ".")
}

const scripts = "Account, Workers Scripts, Edit"

// SetUp makes a meeting point in the account the key is for. One this Studio had there before is taken away once the new one works.
func (c Cloud) SetUp(ctx context.Context, before Point) (Point, error) {
	if c.Key = strings.TrimSpace(c.Key); c.Key == "" || strings.ContainsAny(c.Key, " \t\r\n") || len(c.Key) > 400 {
		return Point{}, Problem("Paste the key from Cloudflare first, the whole of it.")
	}
	var accounts []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := c.ask(ctx, "GET", "/accounts", "", nil, &accounts); err != nil {
		return Point{}, inWords("finding your account", err)
	}
	if len(accounts) == 0 {
		return Point{}, Problem("That key can’t see your account. It’s missing a permission: Account, Account Settings, Read. " + sameKey)
	}
	if len(accounts) > 1 {
		return Point{}, Problem("That key is for more than one account. In Cloudflare, edit it and pick a single account under Account Resources, then try the same key again.")
	}
	in := "/accounts/" + url.PathEscape(accounts[0].ID)
	p := Point{Account: accounts[0].Name, AccountID: accounts[0].ID, Secret: rand.Text() + rand.Text(), Name: "studio-meeting-point-" + strings.ToLower(rand.Text()[:6]), MadeAt: time.Now().UnixMilli()}

	home, err := c.home(ctx, in)
	if err != nil {
		return Point{}, err
	}
	body, kind := c.upload(p.Secret)
	script := in + "/workers/scripts/" + p.Name
	if err := c.ask(ctx, "PUT", script, kind, body, nil); err != nil {
		return Point{}, lacks(scripts, "putting the meeting point there", err)
	}
	undo := func() { // nothing half made is left in their account
		later, stop := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer stop()
		c.ask(later, "DELETE", script+"?force=true", "", nil, nil)
	}
	if err := c.json(ctx, "POST", script+"/subdomain", map[string]any{"enabled": true, "previews_enabled": false}, nil); err != nil {
		undo()
		return Point{}, lacks(scripts, "giving it an address", err)
	}
	p.URL = "https://" + p.Name + "." + home + ".workers.dev"
	if !c.answers(ctx, p.URL) {
		undo()
		return Point{}, Problem("The meeting point was made, but it didn’t start to answer. A new account can need a few minutes. Try again with the same key.")
	}

	// The relay is for the few networks that won't let a call through. Without it the rest still works.
	var relay struct {
		ID     string `json:"uid"`
		Secret string `json:"secret"`
	}
	if err := c.json(ctx, "POST", in+"/calls/turn_keys", map[string]string{"name": p.Name}, &relay); err != nil {
		p.RelayWhy = lacks("Account, Realtime, Edit", "the relay", err).Error()
	} else {
		p.RelayID, p.RelayKey = relay.ID, relay.Secret
	}
	if before.Name != "" && before.AccountID == p.AccountID {
		c.ask(ctx, "DELETE", in+"/workers/scripts/"+url.PathEscape(before.Name)+"?force=true", "", nil, nil)
		if before.RelayID != "" && p.RelayID != "" {
			c.ask(ctx, "DELETE", in+"/calls/turn_keys/"+url.PathEscape(before.RelayID), "", nil, nil)
		}
	}
	return p, nil
}

// home is the account's own part of workers.dev. A new account has none yet.
func (c Cloud) home(ctx context.Context, in string) (string, error) {
	var has struct {
		Subdomain string `json:"subdomain"`
	}
	err := c.ask(ctx, "GET", in+"/workers/subdomain", "", nil, &has)
	if err == nil && has.Subdomain != "" {
		return has.Subdomain, nil
	}
	var r *refused
	if err != nil && (!errors.As(err, &r) || r.status != http.StatusNotFound) {
		return "", lacks(scripts, "looking for your address", err)
	}
	if err := c.json(ctx, "PUT", in+"/workers/subdomain", map[string]string{"subdomain": "studio-" + strings.ToLower(rand.Text()[:10])}, &has); err != nil {
		return "", lacks(scripts, "making your address", err)
	}
	return has.Subdomain, nil
}

func (c Cloud) upload(secret string) (body []byte, kind string) {
	about, _ := json.Marshal(map[string]any{
		"main_module": "worker.js", "compatibility_date": "2026-01-01",
		"bindings": []map[string]string{
			{"type": "durable_object_namespace", "name": "ROOMS", "class_name": "Room"},
			{"type": "secret_text", "name": "SECRET", "text": secret}},
		"migrations": map[string]any{"new_tag": "v1", "new_sqlite_classes": []string{"Room"}},
	})
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	part := func(name, file, kind string, data []byte) {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, name, file))
		h.Set("Content-Type", kind)
		w, _ := m.CreatePart(h)
		w.Write(data)
	}
	part("metadata", "metadata.json", "application/json", about)
	part("worker.js", "worker.js", "application/javascript+module", worker)
	m.Close()
	return b.Bytes(), m.FormDataContentType()
}

// answers waits for a new address to start working, which takes a while the first time.
func (c Cloud) answers(ctx context.Context, at string) bool {
	up := c.Up
	if up == nil {
		up = func(ctx context.Context, at string) bool {
			r, err := http.NewRequestWithContext(ctx, "GET", at+"/", nil)
			if err != nil {
				return false
			}
			res, err := (&http.Client{Timeout: 8 * time.Second}).Do(r)
			if err != nil {
				return false
			}
			res.Body.Close()
			return res.StatusCode == http.StatusOK
		}
	}
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(2 * time.Second) {
		if up(ctx, at) {
			return true
		}
	}
	return false
}
