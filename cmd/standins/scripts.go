package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The prompter's scripts, kept in memory: enough of its API for the Scripts page to be tried.

type script struct {
	Title    string   `json:"title"`
	Filename string   `json:"filename"`
	Source   string   `json:"source"`
	Path     []string `json:"path"`
	Project  string   `json:"project"`
	Edited   int64    `json:"edited"`
	Words    int      `json:"words"`
	text     string
}

func scripts(mux *http.ServeMux) {
	var mu sync.Mutex
	list, gone, before, known := []*script{}, map[string]*script{}, map[string]string{}, []m{}
	add := func(name, text, project string) *script {
		title := name
		for n := 1; slices.ContainsFunc(list, func(s *script) bool { return s.Title == title }); n++ {
			title = strings.TrimSpace(name + " copy " + strings.Repeat("again ", n-1))
		}
		s := &script{Title: title, Filename: title + ".md", Source: "saved", Path: []string{}, Project: project, Edited: time.Now().Unix() - int64(100-len(list)), text: text}
		list = append(list, s)
		return s
	}
	add("Intro", "# Intro\n\nCrisps are older than you think.", "")
	add("Why I bought it", "It was on offer.", "")
	add("Verdict", strings.Repeat("Buy it now. ", 60), "")
	find := func(name string) *script {
		if i := slices.IndexFunc(list, func(s *script) bool { return s.Filename == name }); i >= 0 {
			return list[i]
		}
		return nil
	}
	drop := func(s *script) { list = slices.DeleteFunc(list, func(x *script) bool { return x == s }) }
	handle := func(path string, do func(r *http.Request, ask map[string]string) any) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			ask, any_ := map[string]string{}, m{}
			json.NewDecoder(r.Body).Decode(&any_)
			for k, v := range any_ {
				ask[k] = fmt.Sprint(v)
			}
			said := do(r, ask)
			if said == nil {
				w.WriteHeader(http.StatusConflict)
				said = m{"error": "There's no script like that"}
			}
			json.NewEncoder(w).Encode(said)
		})
	}
	handle("GET /scripts", func(*http.Request, map[string]string) any {
		for _, s := range list {
			s.Words = len(strings.Fields(strings.ReplaceAll(s.text, "#", "")))
		}
		return m{"projects": known, "scripts": list}
	})
	mux.HandleFunc("PUT /projects/studio", func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Projects []struct{ ID, Name string }
		}
		json.NewDecoder(r.Body).Decode(&got)
		mu.Lock()
		defer mu.Unlock()
		known = []m{}
		for _, p := range got.Projects {
			known = append(known, m{"id": "here-" + p.ID, "name": p.Name, "studio": p.ID})
		}
		fmt.Fprint(w, "{}")
	})
	handle("POST /scripts", func(_ *http.Request, ask map[string]string) any {
		return add(ask["name"], ask["text"], ask["project"])
	})
	handle("POST /scripts/open", func(*http.Request, map[string]string) any { return m{} })
	mux.HandleFunc("GET /scripts/download", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if s := find(r.URL.Query().Get("filename")); s != nil {
			io.WriteString(w, s.text)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	handle("GET /scripts/find", func(r *http.Request, _ map[string]string) any {
		found, q := []m{}, strings.ToLower(r.URL.Query().Get("q"))
		for _, s := range list {
			for _, line := range strings.Split(s.text, "\n") {
				if strings.Contains(strings.ToLower(line), q) {
					found = append(found, m{"filename": s.Filename, "source": s.Source, "line": line[:min(len(line), 90)]})
					break
				}
			}
		}
		return m{"found": found}
	})
	var from time.Time // when what is playing would have started from the top
	const lasts = 20.0
	handle("POST /assist/do", func(_ *http.Request, ask map[string]string) any {
		if ask["do"] == "play" {
			at, _ := strconv.ParseFloat(ask["at"], 64)
			switch ask["what"] {
			case "read":
				from = time.Now().Add(-time.Duration(at * float64(time.Second)))
			case "stop":
				from = time.Time{}
			}
			now := time.Since(from).Seconds()
			if from.IsZero() || now > lasts {
				return m{"playing": false}
			}
			said := m{"playing": true, "at": now, "of": lasts}
			if ask["shape"] != "" {
				bars := make([]int, 160)
				for i := range bars {
					bars[i] = 20 + i*37%80
				}
				said["shape"] = bars
			}
			return said
		}
		s := find(ask["filename"])
		if s == nil {
			return nil
		}
		switch ask["do"] {
		case "put_script":
			s.Project = ask["project"]
		case "copy_script":
			project, ok := ask["project"]
			if !ok {
				project = s.Project
			}
			s = add(s.Title, s.text, project)
		case "restore_script":
			s.text = before[ask["before"]]
		case "edit_script":
			kept := ""
			if ask["text"] != "" {
				kept = fmt.Sprint(len(before), ".md")
				before[kept], s.text = s.text, ask["text"]
			}
			if ask["name"] != "" {
				s.Title, s.Filename = ask["name"], ask["name"]+".md"
			}
			return m{"title": s.Title, "filename": s.Filename, "source": s.Source, "before": kept}
		}
		return s
	})
	// Every recording that is asked about has its sound here
	mux.HandleFunc("POST /bin/about", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Recordings []string }
		json.NewDecoder(r.Body).Decode(&ask)
		about := m{}
		for _, id := range ask.Recordings {
			about[id] = m{"stamp": id, "name": id}
		}
		json.NewEncoder(w).Encode(m{"recordings": about, "scripts": []string{}})
	})
	handle("POST /bin", func(_ *http.Request, ask map[string]string) any {
		if ask["do"] == "restore" {
			if s := gone[ask["id"]]; s != nil {
				list = append(list, s)
			}
			return m{}
		}
		if ask["kind"] == "recording" {
			return m{"id": ask["id"]}
		}
		s := find(ask["id"])
		if s == nil {
			return nil
		}
		id := fmt.Sprint("gone", len(gone))
		gone[id] = s
		drop(s)
		return m{"id": id}
	})
}
