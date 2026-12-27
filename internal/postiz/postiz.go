// Package postiz puts finished videos in a person's Postiz (postiz.com, or one they run themselves) as drafts. It never publishes or
// schedules anything: the person does that in Postiz.
package postiz

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	Cloud  = "https://api.postiz.com"
	Site   = "https://platform.postiz.com" // where the person finishes them
	Most   = 1 << 30                       // bytes a video may have
	answer = 30 * time.Second
)

// Problem is something to tell the person as it is.
type Problem string

func (p Problem) Error() string { return string(p) }

// ErrUnsure is an answer that never came: the drafts may be there all the same.
var ErrUnsure = Problem("Postiz didn’t say whether it has them. Look there before you send them again.")

type Client struct {
	URL string // with no /public/v1
	Key string
}

// Channel is an account the person has connected in Postiz.
type Channel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Place string `json:"place"` // as on the Editor page
	kind  string
}

var places = map[string]string{"youtube": "YouTube", "tiktok": "TikTok", "tiktok-business": "TikTok", "instagram": "Instagram", "instagram-standalone": "Instagram", "facebook": "Facebook"}

// Draft is one video for some of the channels.
type Draft struct {
	File               string
	Title, Words, Tags string
	Channels           []Channel
}

// CleanURL is the address of a Postiz the person runs, "" being Postiz's own.
func CleanURL(text string) (string, error) {
	text = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(text), "/"), "/public/v1")
	if text == "" {
		return Cloud, nil
	}
	if !strings.Contains(text, "://") {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "http" && u.Scheme != "https" {
		return "", Problem("That address doesn’t look right. It’s the one Postiz calls its backend URL.")
	}
	if u.Scheme == "http" && !nearby(u.Hostname()) {
		return "", Problem("An address on the internet has to start with https://")
	}
	return u.String(), nil
}

func nearby(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return host == "localhost" || strings.HasSuffix(strings.ToLower(host), ".local")
}

// The key goes to the address it was given for, and nowhere that sends it on to.
var web = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Client) do(ctx context.Context, method, path, kind string, body io.Reader, size int64, into any) error {
	r, err := http.NewRequestWithContext(ctx, method, c.URL+"/public/v1"+path, body)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", c.Key)
	if body != nil {
		r.Header.Set("Content-Type", kind)
		r.ContentLength = size
	}
	res, err := web.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return refused(res.StatusCode, raw)
	}
	if json.Unmarshal(raw, into) != nil {
		return Problem("That address answered, but not as Postiz does. Check it.")
	}
	return nil
}

func refused(status int, raw []byte) error {
	var said struct {
		Msg     string `json:"msg"`
		Message any    `json:"message"`
		Error   string `json:"error"`
	}
	json.Unmarshal(raw, &said)
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		if strings.Contains(said.Msg, "subscription") {
			return Problem("Postiz says this account has no plan. Its API needs one.")
		}
		return Problem("Postiz doesn’t accept that key. Copy it again from its Settings, Developers, Public API.")
	case http.StatusRequestEntityTooLarge:
		return Problem("That video is too big for Postiz. Upload it by hand.")
	case http.StatusTooManyRequests:
		return Problem("Postiz has had enough for now. Try again in an hour.")
	}
	why := said.Msg
	if text, ok := said.Message.(string); ok && why == "" {
		why = text
	}
	if why = cmp.Or(why, said.Error); why != "" && status < 500 {
		return Problem("Postiz said: " + cut(why, 200))
	}
	return Problem(fmt.Sprintf("Postiz isn’t working right now (%d). Try again later.", status))
}

// Channels are the ones a video can go to. It is also the way to try a key.
func (c Client) Channels(ctx context.Context) ([]Channel, error) {
	ctx, cancel := context.WithTimeout(ctx, answer)
	defer cancel()
	var got []struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Identifier string `json:"identifier"`
		Disabled   bool   `json:"disabled"`
	}
	if err := reached(c.do(ctx, "GET", "/integrations", "", nil, 0, &got)); err != nil {
		return nil, err
	}
	list := []Channel{}
	for _, g := range got {
		if place := places[g.Identifier]; place != "" && !g.Disabled {
			list = append(list, Channel{g.ID, g.Name, place, g.Identifier})
		}
	}
	return list, nil
}

func reached(err error) error {
	var p Problem
	if err == nil || errors.As(err, &p) || errors.Is(err, context.Canceled) {
		return err
	}
	return Problem("Postiz can’t be reached. Check the internet, and the address if it’s your own.")
}

// Send uploads the video once, and makes a draft of it for each channel.
func (c Client) Send(ctx context.Context, d Draft, sent func(percent int)) error {
	file, err := c.upload(ctx, d.File, sent)
	if err != nil {
		return reached(err)
	}
	posts := []any{}
	for _, to := range d.Channels {
		posts = append(posts, map[string]any{
			"integration": map[string]any{"id": to.ID},
			"value":       []any{map[string]any{"content": content(to, d), "image": []any{file}}},
			"settings":    settings(to, d),
		})
	}
	raw, err := json.Marshal(map[string]any{"type": "draft", "shortLink": false, "date": time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339), "tags": []any{}, "posts": posts})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*answer)
	defer cancel()
	var made []any
	err = c.do(ctx, "POST", "/posts", "application/json", bytes.NewReader(raw), int64(len(raw)), &made)
	var p Problem
	if err != nil && !errors.As(err, &p) {
		return ErrUnsure
	}
	return err
}

type media struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func (c Client) upload(ctx context.Context, path string, sent func(int)) (got media, err error) {
	f, err := os.Open(path)
	if err != nil {
		return got, Problem("The video’s file isn’t where it was. Make it again.")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return got, err
	}
	if st.Size() > Most {
		return got, Problem("It’s bigger than the 1 GB Postiz takes. Upload it by hand.")
	}
	// Its size is said beforehand, which some servers insist on, so the form's two ends are made around the file.
	var ends bytes.Buffer
	form := multipart.NewWriter(&ends)
	if _, err := form.CreateFormFile("file", "video"+strings.ToLower(filepath.Ext(path))); err != nil {
		return got, err
	}
	n := ends.Len()
	form.Close()
	head, tail := ends.Bytes()[:n], ends.Bytes()[n:]
	body := io.MultiReader(bytes.NewReader(head), &counted{f: io.LimitReader(f, st.Size()), all: st.Size(), say: sent}, bytes.NewReader(tail))
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	if err = c.do(ctx, "POST", "/upload", form.FormDataContentType(), body, int64(ends.Len())+st.Size(), &got); err == nil && (got.ID == "" || got.Path == "") {
		err = Problem("Postiz took the video, but didn’t say where it is. Try again.")
	}
	return got, err
}

// counted says how much of a file has gone.
type counted struct {
	f         io.Reader
	all, gone int64
	last      int
	say       func(int)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.f.Read(p)
	c.gone += int64(n)
	if now := int(c.gone * 100 / max(1, c.all)); now != c.last {
		c.last = now
		c.say(now)
	}
	return n, err
}

// content is the words, a paragraph to a line, as Postiz's own editor keeps them. TikTok and Instagram have no place for a title.
func content(to Channel, d Draft) string {
	parts := []string{d.Words, d.Tags}
	if to.Place == "TikTok" || to.Place == "Instagram" || d.Words == "" && d.Tags == "" {
		parts = []string{d.Title, d.Words, d.Tags}
	}
	text := ""
	for _, p := range parts {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		if text != "" {
			text += "\n\n"
		}
		text += p
	}
	out := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r", ""), "\n") {
		out += "<p>" + html.EscapeString(line) + "</p>"
	}
	return out
}

// settings are only to begin with: a draft posted by mistake is seen by nobody else, on the places that allow that.
func settings(to Channel, d Draft) map[string]any {
	set := map[string]any{"__type": to.kind}
	switch to.Place {
	case "YouTube":
		tags, long := []any{}, 0
		for _, t := range strings.Fields(d.Tags) {
			if t = strings.Trim(t, "#,"); t != "" && long+utf8.RuneCountInString(t) <= 500 {
				long += utf8.RuneCountInString(t)
				tags = append(tags, map[string]any{"value": t, "label": t})
			}
		}
		set["title"], set["type"], set["tags"] = d.Title, "private", tags
	case "TikTok":
		set["title"], set["privacy_level"], set["content_posting_method"], set["autoAddMusic"] = cut(d.Title, 90), "SELF_ONLY", "DIRECT_POST", "no"
		for _, off := range []string{"duet", "stitch", "comment", "brand_content_toggle", "brand_organic_toggle"} {
			set[off] = false
		}
	case "Instagram":
		set["post_type"] = "post"
	case "Facebook":
		set["title"] = d.Title
	}
	return set
}

func cut(text string, most int) string {
	if r := []rune(text); len(r) > most {
		return string(r[:most])
	}
	return text
}
