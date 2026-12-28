package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// Multicam's looks, kept in memory: enough of its API for the Looks page to be tried.

type look struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Project string       `json:"project"`
	Lights  map[string]m `json:"lights"`
}

func looks(mux *http.ServeMux) {
	var mu sync.Mutex
	set := func(kelvin int) map[string]m {
		return map[string]m{"key": {"on": true, "mode": "white", "kelvin": kelvin}, "back": {"on": true, "mode": "white", "kelvin": kelvin}, "strip": {"on": false, "mode": "colour", "kelvin": 6500}}
	}
	list, gone, ids := []look{{"evening", "Evening glow", "Bike review", set(3200)}, {"day", "Daylight", "", set(5600)}, {"night", "Night blue", "", set(4000)}}, map[string]look{}, 0
	next := func() string { ids++; return fmt.Sprint("n", ids) }
	handle := func(path string, do func(l *look, ask m) any) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			ask, id := m{}, r.PathValue("id")
			json.NewDecoder(r.Body).Decode(&ask)
			var l *look
			if i := slices.IndexFunc(list, func(x look) bool { return x.ID == id }); i >= 0 {
				l = &list[i]
			} else if id != "" && !strings.Contains(path, "removed") {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(m{"error": "That look isn't here any more"})
				return
			}
			ask["id"] = id
			json.NewEncoder(w).Encode(do(l, ask))
		})
	}
	handle("GET /api/lights", func(*look, m) any { return m{"lights": []m{}, "looks": list} })
	handle("POST /api/looks", func(_ *look, ask m) any {
		list = append(list, look{next(), ask["name"].(string), ask["project"].(string), set(4400)})
		return m{"id": list[len(list)-1].ID}
	})
	handle("POST /api/looks/{id}/use", func(*look, m) any { return m{} })
	handle("POST /api/looks/{id}/copy", func(l *look, ask m) any {
		it := look{next(), l.Name, ask["project"].(string), l.Lights}
		if it.Project == l.Project {
			it.Name += " (2)"
		}
		list = append(list, it)
		return m{"id": it.ID, "name": it.Name}
	})
	keep := func(l look) m {
		id := "gone-" + next()
		gone[id] = l
		return m{"undo": id}
	}
	handle("PATCH /api/looks/{id}", func(l *look, ask m) any {
		if ask["again"] == true {
			undo := keep(*l)
			l.Lights = set(4400)
			return undo
		}
		if name, ok := ask["name"].(string); ok {
			l.Name = name
		}
		if project, ok := ask["project"].(string); ok {
			l.Project = project
		}
		return m{}
	})
	handle("DELETE /api/looks/{id}", func(l *look, _ m) any {
		was := *l
		list = slices.DeleteFunc(list, func(x look) bool { return x.ID == was.ID })
		return keep(was)
	})
	handle("GET /api/removed", func(*look, m) any { return m{"removed": []m{}} })
	handle("POST /api/removed/{id}/state", func(*look, m) any { return m{} })
	handle("POST /api/removed/{id}/restore", func(_ *look, ask m) any {
		was := gone[ask["id"].(string)]
		list = append(slices.DeleteFunc(list, func(x look) bool { return x.ID == was.ID }), was)
		return m{}
	})
}
