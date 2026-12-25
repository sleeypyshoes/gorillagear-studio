package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Where the two companies with their own type answer. Replaced in tests.
var (
	claudeURL = "https://api.anthropic.com"
	geminiURL = "https://generativelanguage.googleapis.com/v1beta/openai"
)

const (
	claudeVersion = "2026-10-21"
	maxReply      = 1 << 20
	longest       = 20 * time.Minute // a model on a small computer is slow
)

// A redirect could carry the key to somewhere else, so none is followed.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Problem is something the person can put right. It never holds the key or
// the provider's own words, which can repeat part of it.
type Problem string

func (p Problem) Error() string { return string(p) }

// Turn is one message in a conversation.
type Turn struct {
	Role string `json:"role"` // user or assistant
	Text string `json:"content"`
}

func (p Provider) base() string {
	switch p.Type {
	case Claude:
		return claudeURL + "/v1"
	case Gemini:
		return geminiURL
	}
	return p.URL
}

func (p Provider) request(ctx context.Context, method, path, key string, body any, headers ...string) (*http.Response, error) {
	if p.Type != Claude && p.Type != Gemini && p.Type != Compatible {
		return nil, Problem("This version of the hub doesn't support that AI yet.")
	}
	var data io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		data = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base()+path, data)
	if err != nil {
		return nil, Problem("The address for " + p.Name + " doesn't look right.")
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Type == Claude {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", claudeVersion)
	} else if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, tooLong(ctx, p)
		}
		return nil, Problem(p.Name + " isn't answering. Check the connection, or that it's running.")
	}
	if res.StatusCode/100 == 2 {
		return res, nil
	}
	defer res.Body.Close()
	return nil, refused(p, res.StatusCode)
}

func tooLong(ctx context.Context, p Provider) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Problem(p.Name + " took too long to answer.")
	}
	return ctx.Err()
}

func refused(p Provider, status int) error {
	switch {
	case status == 401 || status == 403:
		return Problem(p.Name + " didn't accept the key.")
	case status == 402:
		return Problem(p.Name + " says there's a problem with billing on your account.")
	case status == 404:
		return Problem(p.Name + " can't find that model or address.")
	case status == 429:
		return Problem(p.Name + " says you've reached a limit or run out of credit. Try again later, or check your account.")
	case status >= 500:
		return Problem(p.Name + " is having trouble at the moment. Try again in a few minutes.")
	}
	return Problem(fmt.Sprintf("%s refused the request (error %d).", p.Name, status))
}

// notText are models in a company's list that don't write text.
var notText = regexp.MustCompile(`embed|image|imagen|audio|tts|whisper|transcri|realtime|moderation|dall-e|sora|veo|live|speech|lyria|robotics|computer-use`)

// Models asks which models the key may use, which also shows that it works.
// It costs nothing.
func Models(ctx context.Context, p Provider, key string) ([]string, error) {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	path := "/models"
	if p.Type == Claude {
		path += "?limit=1000"
	}
	res, err := p.request(ctx, "GET", path, key, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&list) != nil {
		return nil, Problem(p.Name + " answered, but not the way an AI service does. Check the address.")
	}
	names := []string{}
	for _, m := range list.Data {
		if id := strings.TrimPrefix(m.ID, "models/"); id != "" && !notText.MatchString(id) {
			names = append(names, id)
		}
	}
	if len(names) == 0 {
		return nil, Problem(p.Name + " has no models ready to use.")
	}
	return names, nil
}

// Good first choices, best first, as of December 2026. The person can pick any
// other, and one that has been retired is passed over.
var (
	best = []string{"claude-opus-5-6", "claude-opus-5-5", "gemini-4-argon", "gemini-3.8-flash", "gpt-6.2-sol", "gpt-6.3-astra"}
	fast = []string{"claude-haiku-5-5", "claude-haiku-4-5", "gemini-3.8-flash", "gemini-3.6-flash", "gpt-6-luna"}
)

// Pick chooses the two models to start with.
func Pick(models []string) (quick, strong string) {
	first := func(want []string) string {
		for _, w := range want {
			if slices.Contains(models, w) {
				return w
			}
		}
		return models[0]
	}
	return first(fast), first(best)
}

// fallsBack are the Claude models that can hand a request they decline to
// another Claude model.
var fallsBack = regexp.MustCompile(`^claude-(opus-5(-[56])?|sonnet-5-[56]|fable-5-[12])$`)

// Ask sends a conversation and gives the whole reply. It streams, so that a long
// answer isn't cut off for taking its time.
func Ask(ctx context.Context, p Provider, key, model string, turns []Turn) (string, error) {
	ctx, stop := context.WithTimeout(ctx, longest)
	defer stop()
	ask, path := map[string]any{"model": model, "stream": true, "messages": turns}, "/chat/completions"
	var headers []string
	if p.Type == Claude {
		ask["max_tokens"], path = 64000, "/messages"
		if fallsBack.MatchString(model) {
			ask["fallbacks"] = "default"
			headers = []string{"anthropic-beta", "server-side-fallback-2026-07-01"}
		}
	}
	res, err := p.request(ctx, "POST", path, key, ask, headers...)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	read := compatibleEvent
	if p.Type == Claude {
		read = claudeEvent
	}
	var text strings.Builder
	end := ""
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if data = strings.TrimSpace(data); !ok || data == "" || data == "[DONE]" {
			continue
		}
		more, reason, err := read([]byte(data))
		if err != nil {
			return "", Problem(p.Name + " stopped part way through. Try again.")
		}
		text.WriteString(more)
		if reason != "" {
			end = reason
		}
		if text.Len() > maxReply {
			return "", Problem(p.Name + " wrote far too much. Try a smaller idea.")
		}
	}
	if ctx.Err() != nil {
		return "", tooLong(ctx, p)
	}
	switch end {
	case "":
		return "", Problem(p.Name + " stopped part way through. Try again.")
	case "refusal", "content_filter":
		return "", Problem(p.Name + " declined to make that.")
	case "max_tokens", "length", "model_context_window_exceeded":
		return "", Problem(p.Name + " ran out of room before it finished. Try a smaller idea, or a different model.")
	}
	return text.String(), nil
}

func claudeEvent(data []byte) (text, end string, err error) {
	var e struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
			Stop string `json:"stop_reason"`
		} `json:"delta"`
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return "", "", err
	}
	switch {
	case e.Type == "error":
		return "", "", errors.New("error")
	case e.Type == "content_block_delta" && e.Delta.Type == "text_delta":
		return e.Delta.Text, "", nil
	case e.Type == "message_delta":
		return "", e.Delta.Stop, nil
	}
	return "", "", nil
}

func compatibleEvent(data []byte) (text, end string, err error) {
	var e struct {
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			Delta struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"delta"`
			End string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &e); err != nil {
		return "", "", err
	}
	if len(e.Error) > 0 && string(e.Error) != "null" {
		return "", "", errors.New("error")
	}
	if len(e.Choices) == 0 {
		return "", "", nil
	}
	c := e.Choices[0]
	if c.Delta.Refusal != "" {
		return "", "refusal", nil
	}
	return c.Delta.Content, c.End, nil
}
