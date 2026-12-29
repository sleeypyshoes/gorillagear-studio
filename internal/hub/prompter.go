package hub

import (
	"context"
	"net/http"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// PiPrompter shows the same projects as this page, with their parts, so that somebody in front of the camera can add a script to
// one and film it. Studio keeps the list. PiPrompter is told all of it each time it changes, and changes it by asking here.

const thePrompter = "piprompter"

// TheirPart is a part as PiPrompter is told it.
type TheirPart struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Kind       string           `json:"kind"`
	Day        string           `json:"day,omitempty"`
	Script     *projects.Script `json:"script"` // null for none
	Recordings int              `json:"recordings"`
}

// TheirProject is a project as PiPrompter is told it.
type TheirProject struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Parts    []TheirPart `json:"parts"`
	Archived bool        `json:"archived"` // put away: PiPrompter shows it in its Archive
}

// TheirFilming is the part being filmed. From tells one press of Film this from the next, as each makes a recording of its own.
type TheirFilming struct {
	Project string `json:"project"`
	Part    string `json:"part"`
	From    int64  `json:"from"`
	Until   int64  `json:"until"`
}

// TheirList is everything PiPrompter is told: the newest project first.
type TheirList struct {
	Projects []TheirProject `json:"projects"`
	Filming  *TheirFilming  `json:"filming"`
	Bin      TheirBin       `json:"bin"`
}

// TheirBin is what PiPrompter is to leave out of its lists.
type TheirBin struct {
	Recordings map[string]string `json:"recordings"` // by the shoot's id: "deleted" or "archived"
	Projects   []string          `json:"projects"`   // the deleted ones. An archived one is in the list, and says so
	Parts      []TheirGonePart   `json:"parts"`
}

// TheirGonePart is a part that was deleted, whose script goes with it.
type TheirGonePart struct {
	ID     string           `json:"id"`
	Script *projects.Script `json:"script"`
}

func (h *Hub) prompterRoutes(mux *http.ServeMux) {
	// PiPrompter asks as it starts, for what changed while it was closed.
	mux.HandleFunc("GET /api/prompter/projects", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.theirList()
		answer(w, v, projectProblem(err))
	})
}

func (h *Hub) theirList() (TheirList, error) {
	v, err := h.running().Look(h.recordings())
	list := TheirList{Projects: []TheirProject{}, Bin: TheirBin{Projects: []string{}, Parts: []TheirGonePart{}}}
	if err != nil {
		return list, err
	}
	if list.Bin.Recordings, err = h.running().Hidden(); err != nil {
		return list, err
	}
	away, err := h.running().Away()
	if err != nil {
		return list, err
	}
	for _, a := range away {
		switch {
		case a.State != projects.Deleted:
		case a.Kind == "project":
			list.Bin.Projects = append(list.Bin.Projects, a.ID)
		case a.Kind == "part":
			list.Bin.Parts = append(list.Bin.Parts, TheirGonePart{a.ID, a.Script})
		}
	}
	for _, p := range v.Projects {
		t := TheirProject{ID: p.ID, Name: p.Name, Parts: []TheirPart{}, Archived: p.Archived}
		for _, x := range p.Parts {
			t.Parts = append(t.Parts, TheirPart{ID: x.ID, Name: x.Name, Kind: x.Kind, Day: x.Day, Script: x.Script, Recordings: len(x.Recordings)})
		}
		list.Projects = append(list.Projects, t)
	}
	if f := v.Filming; f != nil {
		list.Filming = &TheirFilming{Project: f.Project, Part: f.Part, From: f.From, Until: f.Ends()}
	}
	return list, nil
}

// tellPrompter gives PiPrompter the projects as they are now. If it isn't open, or is too old, it goes without: it asks when it starts.
func (h *Hub) tellPrompter(ctx context.Context) {
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	if a, ok := find(h.Apps(ctx), thePrompter); !ok || !a.Running {
		return
	}
	h.telling.Lock() // so that the newest is the last it hears
	defer h.telling.Unlock()
	if list, err := h.theirList(); err == nil {
		h.app(ctx, thePrompter, "PUT", "/projects/studio", list, nil)
	}
}

// tellAsks has PiPrompter show what an AI wants a yes for, for somebody who is looking at the prompter and not at Studio. An older one
// can't, and it is on Studio's own page all the same.
func (h *Hub) tellAsks() {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if a, ok := find(h.Apps(ctx), thePrompter); !ok || !a.Running {
		return
	}
	h.asking.Lock()
	defer h.asking.Unlock()
	h.app(ctx, thePrompter, "PUT", "/assist/asks", map[string]any{"asks": append(h.copying.asRequests(), h.asked.waiting()...)}, nil)
}
