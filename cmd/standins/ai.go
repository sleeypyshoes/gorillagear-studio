package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

//go:embed clock.html
var clock string

// fakeAI answers like a local model with an OpenAI-style address, so the AI
// page can be tried without a key. Whatever it's asked for, it makes a clock,
// or says it can't if the idea mentions the internet.
func fakeAI(addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"stand-in-large"},{"id":"stand-in-small"}]}`)
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Messages []struct{ Content string }
		}
		if json.NewDecoder(r.Body).Decode(&ask) != nil || len(ask.Messages) == 0 {
			http.Error(w, "no messages", http.StatusBadRequest)
			return
		}
		reply := "Here it is:\n\n```html\n" + clock + "\n```\n"
		_, want, _ := strings.Cut(ask.Messages[0].Content, "What it should do:")
		want, _, _ = strings.Cut(want, "## What to send back")
		if strings.Contains(want, "weather") {
			reply = "A plug-in can't look anything up on the internet, so it can't show the weather."
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, word := range strings.SplitAfter(reply, "\n") {
			line, _ := json.Marshal(m{"choices": []m{{"delta": m{"content": word}}}})
			fmt.Fprintf(w, "data: %s\n\n", line)
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				log.Print("The stand-in AI was stopped")
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	})
	log.Fatal(http.ListenAndServe(addr, mux))
}
