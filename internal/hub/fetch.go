package hub

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Fetched says how far the fetching of a project from the linked machine has
// got, as PiPrompter on this machine says it.
type Fetched struct {
	Going      bool   `json:"going"`
	Project    string `json:"project,omitempty"` // Studio's id for it
	Done       int64  `json:"done"`
	Total      int64  `json:"total"`
	Rate       int64  `json:"rate"` // bytes a second
	Said       string `json:"said,omitempty"`
	Error      string `json:"error,omitempty"`
	Recordings int    `json:"recordings"`
	Scripts    int    `json:"scripts"`
}

// givesFrom is what a machine tells the one linked to it, so that one can fetch
// from its PiPrompter.
type givesFrom struct {
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
	Port      int  `json:"port"`
}

// theirPrompter is where PiPrompter answers on the linked machine. The files
// go straight from that PiPrompter to the one here.
func (h *Hub) theirPrompter(ctx context.Context) (string, error) {
	link, err := url.Parse(h.snapshot().Link)
	if h.snapshot().Link == "" || err != nil || link.Hostname() == "" {
		return "", problem(http.StatusNotFound, "No other machine is linked. Link one in Settings first.")
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	var a givesFrom
	if err := h.other(ctx, "GET", "/api/fetch/from", nil, &a); err != nil {
		var p Problem
		if errors.As(err, &p) && p.Text == otherCouldnt { // a Studio from before Fetch has nothing there
			return "", problem(http.StatusConflict, "Studio on the other machine is too old to fetch from. Update it there.")
		}
		return "", err
	}
	if !a.Installed {
		return "", problem(http.StatusConflict, "Prompter isn't on the other machine.")
	}
	if !a.Running || a.Port <= 0 || a.Port > 65535 {
		return "", problem(http.StatusConflict, "Prompter isn't open on the other machine. Open it there, then fetch.")
	}
	return "http://" + net.JoinHostPort(link.Hostname(), strconv.Itoa(a.Port)), nil
}

// fetch begins fetching a project's recordings, scripts and edit from the
// linked machine. Nothing there is changed, and nothing here is replaced that
// was changed here.
func (h *Hub) fetchProject(ctx context.Context, id string) (Fetched, error) {
	var got Fetched
	if _, _, err := h.projectNow(id); err != nil {
		return got, projectProblem(err)
	}
	from, err := h.theirPrompter(ctx)
	if err != nil {
		return got, err
	}
	err = h.app(ctx, "piprompter", "POST", "/fetch", map[string]string{"from": from, "project": id}, &got)
	return got, plainRefusal(err)
}

func (h *Hub) fetching(ctx context.Context) (Fetched, error) {
	var got Fetched
	return got, plainRefusal(h.app(ctx, "piprompter", "GET", "/fetch", nil, &got))
}

func (h *Hub) fetchRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/projects/{id}/fetch", func(w http.ResponseWriter, r *http.Request) {
		got, err := h.fetchProject(r.Context(), r.PathValue("id"))
		answer(w, got, err)
	})
	// The machine linked to this one asks where PiPrompter answers here
	mux.HandleFunc("GET /api/fetch/from", func(w http.ResponseWriter, r *http.Request) {
		a, _ := find(h.Apps(r.Context()), "piprompter")
		answer(w, givesFrom{a.Installed, a.Running, a.Port}, nil)
	})
	mux.HandleFunc("GET /api/projects/fetch", func(w http.ResponseWriter, r *http.Request) {
		got, err := h.fetching(r.Context())
		answer(w, got, err)
	})
}

// fetchTools lets an AI press Fetch, and ask how far it has got.
func (a asker) fetchTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "fetch_project", Title: "Fetch a project from the linked machine",
			Description: "Bring a project's finished recordings, its scripts and its edit from the other, linked machine to this one, so it can be carried on here. It runs in the background: call it again with no project to see how far it has got. Nothing on the other machine is changed, and nothing changed here is replaced. Both machines need Prompter open.",
			Input:       object{"project": text("The project's id, from list_projects. Leave it out to ask how far a fetch has got")}, Do: withArgs(a.fetchProject)},
	}
}

func (a asker) fetchProject(ctx context.Context, args struct {
	Project string `json:"project"`
}) (any, error) {
	refuse := func(err error) error {
		var p Problem
		if errors.As(err, &p) {
			return mcp.Refusal(p.Error())
		}
		return err
	}
	if args.Project == "" {
		got, err := a.fetching(ctx)
		return got, refuse(err)
	}
	got, err := a.Hub.fetchProject(ctx, args.Project)
	return a.did("Fetch "+a.projectName(args.Project)+" from the other machine", got, refuse(err))
}
