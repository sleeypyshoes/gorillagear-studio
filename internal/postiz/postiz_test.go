package postiz

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDrafts(t *testing.T) {
	var post struct {
		Type  string
		Posts []struct {
			Integration struct{ ID string }
			Value       []struct {
				Content string
				Image   []media
			}
			Settings map[string]any
		}
	}
	fail := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "a-key" {
			w.WriteHeader(401)
			io.WriteString(w, `{"msg":"Invalid API key"}`)
			return
		}
		switch r.Method + r.URL.Path {
		case "GET/api/public/v1/integrations":
			io.WriteString(w, `[{"id":"y","name":"Bikes","identifier":"youtube"},{"id":"t","name":"bikes","identifier":"tiktok-business"},{"id":"x","name":"X","identifier":"x"},{"id":"off","name":"Old","identifier":"facebook","disabled":true}]`)
		case "POST/api/public/v1/upload":
			f, h, err := r.FormFile("file")
			if err != nil || r.ContentLength < 0 {
				t.Error(err, r.ContentLength)
				return
			}
			if raw, _ := io.ReadAll(f); string(raw) != "a video" || h.Filename != "video.mp4" {
				t.Error(string(raw), h.Filename)
			}
			io.WriteString(w, `{"id":"m","path":"https://uploads/m.mp4"}`)
		case "POST/api/public/v1/posts":
			if fail == 1 {
				w.WriteHeader(400)
				io.WriteString(w, `{"msg":"No such channel"}`)
			} else if fail == 2 {
				panic(http.ErrAbortHandler)
			} else if err := json.NewDecoder(r.Body).Decode(&post); err != nil {
				t.Error(err)
			} else {
				io.WriteString(w, `[{"postId":"1"}]`)
			}
		default:
			t.Error(r.Method, r.URL)
		}
	}))
	defer s.Close()
	ctx := t.Context()
	at, err := CleanURL(s.URL + "/api/public/v1/")
	if err != nil {
		t.Fatal(err)
	}
	c := Client{at, "a-key"}
	list, err := c.Channels(ctx)
	if err != nil || len(list) != 2 || list[0].Place != "YouTube" || list[1].Place != "TikTok" {
		t.Fatal(list, err)
	}
	file := filepath.Join(t.TempDir(), "A name nobody needs.mp4")
	os.WriteFile(file, []byte("a video"), 0o600)
	d, gone := Draft{file, "Loud <brakes>", "One.\nTwo & three.", "#cycling #bikes", list}, 0
	if err := c.Send(ctx, d, func(n int) { gone = n }); err != nil || gone != 100 {
		t.Fatal(err, gone)
	}
	if post.Type != "draft" || len(post.Posts) != 2 {
		t.Fatalf("%+v", post)
	}
	y, k := post.Posts[0], post.Posts[1]
	if y.Integration.ID != "y" || y.Value[0].Content != "<p>One.</p><p>Two &amp; three.</p><p></p><p>#cycling #bikes</p>" || y.Value[0].Image[0].ID != "m" || y.Settings["type"] != "private" || len(y.Settings["tags"].([]any)) != 2 {
		t.Errorf("%+v", y)
	}
	if !strings.HasPrefix(k.Value[0].Content, "<p>Loud &lt;brakes&gt;</p>") || k.Settings["privacy_level"] != "SELF_ONLY" || k.Settings["__type"] != "tiktok-business" {
		t.Errorf("%+v", k)
	}
	fail = 1
	if err := c.Send(ctx, d, func(int) {}); err == nil || !strings.Contains(err.Error(), "No such channel") {
		t.Error(err)
	}
	fail = 2
	if err := c.Send(ctx, d, func(int) {}); !errors.Is(err, ErrUnsure) {
		t.Error("an answer that never came has to say so:", err)
	}
	c.Key = "another"
	if _, err := c.Channels(ctx); err == nil || !strings.Contains(err.Error(), "doesn’t accept that key") {
		t.Error(err)
	}
}

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{"": Cloud, "post.example.com/api": "https://post.example.com/api", "http://localhost:4007/api/": "http://localhost:4007/api", "http://post.example.com": "", "ftp://x": "", "https://a:b@x.com": ""} {
		if got, err := CleanURL(in); got != want || (err == nil) != (want != "") {
			t.Error(in, got, err)
		}
	}
}
