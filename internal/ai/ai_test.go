package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const key = "sk-very-secret"

func read(t *testing.T, s Store, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(s.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSettingsAndKeysStayApart(t *testing.T) {
	s := Store{t.TempDir()}
	if now, err := s.Settings(); err != nil || len(now.Providers) != 0 {
		t.Fatal("nothing set up is fine", err)
	}
	p := Provider{ID: "claude", Type: Claude, Name: "Claude", Fast: "f", Best: "b"}
	if err := s.Save(p, key); err != nil {
		t.Fatal(err)
	}
	s.SetDefault("claude")
	s.SetFeature("piprompter.tidy", "local")
	if strings.Contains(read(t, s, settingsFile), key) || !strings.Contains(read(t, s, keysFile), key) {
		t.Error("the key is in the wrong file")
	}
	if info, _ := os.Stat(filepath.Join(s.Dir, keysFile)); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Error("others can read the keys", info.Mode())
	}
	now, _ := s.Settings()
	if got, ok := now.For("hub.build"); !ok || got.ID != "claude" {
		t.Error("the default isn't used", got)
	}
	if got, ok := now.For("piprompter.tidy"); ok {
		t.Error("moved to another AI by itself", got)
	}
	if err := s.Remove("claude"); err != nil || s.HasKey("claude") || strings.Contains(read(t, s, keysFile), key) {
		t.Error("the key is still there", err)
	}
	if now, _ = s.Settings(); now.Default != "" || len(now.Providers) != 0 || now.Features["piprompter.tidy"] != "local" {
		t.Error("got", now)
	}
}

func TestKeepsWhatOtherAppsWrote(t *testing.T) {
	s := Store{t.TempDir()}
	os.WriteFile(filepath.Join(s.Dir, settingsFile), []byte(`{"version":1,"extra":7,"providers":[{"id":"claude","type":"anthropic","colour":"red","fast":"old"}]}`), 0o600)
	if err := s.Save(Provider{ID: "claude", Type: Claude, Name: "Claude", Fast: "new", Best: "b"}, ""); err != nil {
		t.Fatal(err)
	}
	got := read(t, s, settingsFile)
	for _, want := range []string{`"extra": 7`, `"red"`, `"new"`} {
		if !strings.Contains(got, want) {
			t.Errorf("lost %s in %s", want, got)
		}
	}
	os.WriteFile(filepath.Join(s.Dir, keysFile), []byte(`{broken`), 0o600)
	if s.SetKey("x", "y") == nil || read(t, s, keysFile) != "{broken" {
		t.Error("wrote over a damaged file")
	}
}

func TestAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"127.0.0.1:11434":               "http://127.0.0.1:11434/v1",
		"http://192.168.1.4:1234/":      "http://192.168.1.4:1234/v1",
		"studio-pc.local:11434/v1":      "http://studio-pc.local:11434/v1",
		"https://openrouter.ai/api/v1/": "https://openrouter.ai/api/v1",
		"http://example.com/v1":         "",
		"http://8.8.8.8":                "",
		"https://me:pw@example.com":     "",
		"file:///etc/passwd":            "",
		"":                              "",
	} {
		if got, err := CleanURL(in); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	if NewID("My PC!") != "my-pc" || NewID("AssemblyAI") != "assemblyai-ai" || NewID("★") != "ai" {
		t.Error("ids")
	}
}

func serve(t *testing.T, do http.HandlerFunc) Provider {
	t.Helper()
	srv := httptest.NewServer(do)
	old := claudeURL
	claudeURL = srv.URL
	t.Cleanup(func() { srv.Close(); claudeURL = old })
	return Provider{ID: "x", Type: Compatible, Name: "Local", URL: srv.URL + "/v1"}
}

func TestAskClaude(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var ask map[string]any
		json.Unmarshal(body, &ask)
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != key || r.Header.Get("anthropic-version") == "" || r.Header.Get("Authorization") != "" ||
			ask["fallbacks"] != "default" || r.Header.Get("anthropic-beta") == "" || ask["stream"] != true {
			t.Errorf("asked wrongly: %s %v %s", r.URL, r.Header, body)
		}
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\"}\n\n"+
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"hmm\"}}\n\n"+
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Hel\"}}\n\n"+
			"data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"lo\"}}\n\n"+
			"data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n")
	})
	got, err := Ask(t.Context(), Provider{Type: Claude, Name: "Claude"}, key, "claude-opus-5-6", []Turn{{"user", "hi"}})
	if err != nil || got != "Hello" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestAskCompatible(t *testing.T) {
	stream := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+key {
				t.Error("asked wrongly", r.URL, r.Header)
			}
			io.WriteString(w, s)
		}
	}
	word := "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"},\"finish_reason\":null}]}\n\n"
	for name, c := range map[string][3]string{
		"whole":    {word + "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: {\"choices\":[],\"usage\":{}}\n\ndata: [DONE]\n\n", "Hello", ""},
		"cut off":  {word, "", "part way"},
		"too long": {word + "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n", "", "ran out of room"},
		"declined": {word + "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"content_filter\"}]}\n\n", "", "declined"},
		"error":    {word + "data: {\"error\":{\"message\":\"no\"}}\n\n", "", "part way"},
	} {
		got, err := Ask(t.Context(), serve(t, stream(c[0])), key, "m", []Turn{{"user", "hi"}})
		if got != c[1] || (c[2] == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
}

func TestProblemsNeverShowTheKey(t *testing.T) {
	for _, status := range []int{400, 401, 402, 404, 429, 500, 529} {
		p := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "Bad key "+key, status) })
		if _, err := Ask(t.Context(), p, key, "m", nil); err == nil || strings.Contains(err.Error(), key) {
			t.Error(status, err)
		}
	}
	// A redirect must not carry the key anywhere.
	asked := 0
	p := serve(t, func(w http.ResponseWriter, r *http.Request) { asked++; http.Redirect(w, r, "/elsewhere", 307) })
	if _, err := Ask(t.Context(), p, key, "m", nil); err == nil || asked != 1 {
		t.Error("followed a redirect", err, asked)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := Ask(ctx, p, key, "m", nil); err == nil {
		t.Error("carried on after being stopped")
	}
}

func TestModels(t *testing.T) {
	p := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"models/gemini-3.8-flash"},{"id":"models/gemini-embedding-2"},{"id":"other"}]}`)
	})
	got, err := Models(t.Context(), p, "")
	if err != nil || strings.Join(got, " ") != "gemini-3.8-flash other" {
		t.Error(got, err)
	}
	if f, b := Pick([]string{"llama", "gpt-6-luna", "gpt-6.2-sol"}); f != "gpt-6-luna" || b != "gpt-6.2-sol" {
		t.Error(f, b)
	}
	if f, b := Pick([]string{"llama"}); f != "llama" || b != "llama" {
		t.Error(f, b)
	}
}
