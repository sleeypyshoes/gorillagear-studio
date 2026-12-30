package hub

import (
	"errors"
	"net/http"
	"slices"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// The projects for AnySync, which shows them in Shoots and a whole one on its timeline. It asks here, so that it never has to
// know how Studio keeps its projects or its folders. On this machine only, as it is given where the footage is.

// syncSince is the first AnySync that can show a project.
const syncSince = "0.23.0"

type syncProject struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Archived bool       `json:"archived"`
	Pictures bool       `json:"pictures"` // a camera filmed some of it
	Parts    []syncPart `json:"parts"`
}

type syncPart struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Number     int             `json:"number"`
	Recordings []syncRecording `json:"recordings"`
	Kind       string          `json:"kind"`
}

type syncRecording struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Started  int64  `json:"started"`
	Dir      string `json:"dir"` // "" if it isn't on this machine now
	Status   string `json:"status"`
	Pictures bool   `json:"pictures"`
	Edited   bool   `json:"edited"` // it has a timeline, so it is on the project's
}

// hasPictures says whether a camera was on a recording. A folder copied in by hand is taken to have some.
func hasPictures(s shoots.Shoot) bool {
	return s.Clips > 0 || slices.ContainsFunc(s.Devices, func(d shoots.Device) bool { return d.Kind == "camera" })
}

func (h *Hub) syncProjects() ([]syncProject, error) {
	list := h.recordings()
	v, err := h.running().Look(list)
	if err != nil {
		return nil, err
	}
	at := map[string]shoots.Shoot{}
	for _, s := range list {
		if _, had := at[projects.ID(s)]; !had {
			at[projects.ID(s)] = s
		}
	}
	out := []syncProject{}
	for _, p := range v.Projects {
		sp := syncProject{ID: p.ID, Name: p.Name, Archived: p.Archived, Parts: []syncPart{}}
		for i, part := range p.Parts {
			to := syncPart{ID: part.ID, Name: part.Name, Kind: part.Kind, Number: i + 1, Recordings: []syncRecording{}}
			for _, rec := range part.Recordings {
				s := at[rec.ID]
				r := syncRecording{ID: rec.ID, Name: rec.Name, Started: rec.Started, Dir: s.Dir, Status: rec.Status, Pictures: hasPictures(s), Edited: s.Dir != "" && timeline.Has(s.Dir)}
				sp.Pictures = sp.Pictures || r.Pictures
				to.Recordings = append(to.Recordings, r)
			}
			sp.Parts = append(sp.Parts, to)
		}
		out = append(out, sp)
	}
	return out, nil
}

// syncTimeline is the whole of a project as it is now, every part in order, laid out flat.
func (h *Hub) syncTimeline(id string) (timeline.Flat, error) {
	p, dirs, err := h.projectNow(id)
	if err != nil {
		return timeline.Flat{}, projectProblem(err)
	}
	parts := []timeline.Part{}
	for i, part := range p.Parts {
		t := timeline.Part{Number: i + 1, Name: part.Name}
		for _, rec := range part.Recordings {
			t.Folders = append(t.Folders, dirs[rec.ID])
		}
		parts = append(parts, t)
	}
	f, err := timeline.Flatten(p.Name, parts)
	if errors.Is(err, timeline.ErrNone) {
		return f, problem(http.StatusConflict, "Nothing in this project is edited yet. Open a recording to sync it, or press Ready to edit in Studio.")
	}
	return f, err
}

func (h *Hub) syncRoutes(mux *http.ServeMux) {
	here := func(give func(r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !isLocal(r) {
				answer(w, nil, problem(http.StatusForbidden, "Only a program on this machine can ask for that."))
				return
			}
			v, err := give(r)
			answer(w, v, err)
		}
	}
	mux.HandleFunc("GET /api/sync/projects", here(func(*http.Request) (any, error) {
		list, err := h.syncProjects()
		return object{"projects": list}, projectProblem(err)
	}))
	mux.HandleFunc("GET /api/sync/projects/{id}", here(func(r *http.Request) (any, error) { return h.syncTimeline(r.PathValue("id")) }))
}

// showsInSync says why a project can't be opened in AnySync here, or nil if it can.
func (h *Hub) showsInSync(apps []suite.App) error {
	a, ok := find(apps, "anysync")
	if !ok || !a.Installed {
		return problem(http.StatusConflict, "AnySync isn't on this machine.")
	}
	if a.Version != "" && older(a.Version, syncSince) {
		return problem(http.StatusConflict, "AnySync needs an update first, to %s or newer.", syncSince)
	}
	return nil
}
