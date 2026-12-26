package hub

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// A scene is the lights, the moving kit and the live camera, saved together. Multicam keeps the scenes and goes to them.
// Studio says which part of a running order has which, and tells Multicam the order, so a part can be chosen there too.

const cameras = "multicam"

// OrderPart is a part as Multicam is told it.
type OrderPart struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Scene     string `json:"scene"`
	SceneName string `json:"scene_name"`
}

// Order is a running order as Multicam is told it.
type Order struct {
	Project string      `json:"project"`
	Name    string      `json:"name"`
	Parts   []OrderPart `json:"parts"`
	Part    string      `json:"part"` // the one being filmed, or ""
}

// KnownScene is one of Multicam's scenes, as the page needs it. Picture is what to ask for as its picture, or "".
type KnownScene struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"`
	Picture string `json:"picture"`
	Saved   any    `json:"saved"` // changes with the picture
}

func (h *Hub) sceneRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/scenes", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.scenes(r.Context())
		answer(w, map[string][]KnownScene{"scenes": v}, plainRefusal(err))
	})
	mux.HandleFunc("GET /api/scenes/{id}/pictures/{what}", func(w http.ResponseWriter, r *http.Request) {
		var picture string
		path := "/api/scenes/" + url.PathEscape(r.PathValue("id")) + "/pictures/" + url.PathEscape(r.PathValue("what")) + ".jpg"
		if err := h.app(r.Context(), cameras, "GET", path, nil, &picture); err != nil || !strings.HasPrefix(picture, "\xff\xd8") {
			answer(w, nil, problem(http.StatusNotFound, "That scene has no picture."))
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "private, max-age=3600") // the page asks for another address once it's saved again
		w.Write([]byte(picture))
	})
	// Everything is ready for the page to open Get ready in Multicam.
	mux.HandleFunc("POST /api/projects/{id}/ready", func(w http.ResponseWriter, r *http.Request) {
		answer(w, struct{}{}, projectProblem(plainRefusal(h.tellOrder(r.Context(), r.PathValue("id")))))
	})
}

func (h *Hub) scenes(ctx context.Context) ([]KnownScene, error) {
	var got struct {
		Scenes []struct {
			KnownScene
			Live     string   `json:"live"`
			Pictures []string `json:"pictures"`
			Room     bool     `json:"room"`
		} `json:"scenes"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/scenes", nil, &got); err != nil {
		return nil, err
	}
	out := make([]KnownScene, 0, len(got.Scenes))
	for _, s := range got.Scenes {
		if s.Room {
			s.Picture = "room"
		}
		for i, camera := range s.Pictures {
			if i == 0 || camera == s.Live {
				s.Picture = camera
			}
		}
		out = append(out, s.KnownScene)
	}
	return out, nil
}

// tellOrder gives Multicam a project's running order, starting Multicam if it's closed.
func (h *Hub) tellOrder(ctx context.Context, project string) error {
	if h.updating.busy() {
		return problem(http.StatusConflict, "Studio is being updated. It comes back by itself.")
	}
	h.starting.Lock()
	a, ok := find(h.Apps(ctx), cameras)
	var err error
	if ok && a.Installed {
		_, err = h.startQuietly(ctx, a)
	}
	h.starting.Unlock()
	if err != nil {
		return err
	}
	h.ordering.Lock()
	defer h.ordering.Unlock()
	return h.putOrder(ctx, project)
}

func (h *Hub) putOrder(ctx context.Context, project string) error {
	p, part, err := h.running().Order(project)
	if err != nil {
		return err
	}
	order := Order{Project: p.ID, Name: p.Name, Parts: make([]OrderPart, 0, len(p.Parts)), Part: part}
	for _, x := range p.Parts {
		o := OrderPart{ID: x.ID, Name: x.Name}
		if x.Scene != nil {
			o.Scene, o.SceneName = x.Scene.ID, x.Scene.Name
		}
		order.Parts = append(order.Parts, o)
	}
	return h.app(ctx, cameras, "PUT", "/api/scenes/order", order, nil)
}

// setScene goes to the scene of a part that is being filmed now.
func (h *Hub) setScene(ctx context.Context, project, part string) (string, error) {
	if err := h.tellOrder(ctx, project); err != nil {
		return "", err
	}
	var said struct {
		Asks string `json:"asks"`
	}
	if err := h.app(ctx, cameras, "POST", "/api/scenes/part", map[string]any{"part": part, "tell": false}, &said); err != nil {
		return "", err
	}
	if said.Asks != "" {
		return "asks", nil
	}
	return "ready", nil
}

// orderChanged tells PiPrompter, in its own time, and Multicam again if the running order it has may be out of date.
// With an error, nothing changed.
func (h *Hub) orderChanged(err error) {
	if err != nil {
		return
	}
	go h.tellPrompter(context.Background())
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if a, ok := find(h.Apps(ctx), cameras); !ok || !a.Running {
			return
		}
		h.ordering.Lock()
		defer h.ordering.Unlock()
		var got struct {
			Order *Order `json:"order"`
		}
		if h.app(ctx, cameras, "GET", "/api/scenes", nil, &got) != nil || got.Order == nil {
			return
		}
		if err := h.putOrder(ctx, got.Order.Project); errors.Is(err, projects.ErrGone) {
			h.app(ctx, cameras, "PUT", "/api/scenes/order", map[string]any{}, nil)
		}
	}()
}
