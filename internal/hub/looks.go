package hub

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// The Looks page. Multicam keeps the looks, each with the name of a project at most. Studio remembers which project or folder each
// is in, and the order (internal/projects/listed.go), and gives Multicam the project's name, so that its own page has them there too.

const lookKind = "look"

const longestLookProject = 40 // what Multicam takes

// listedLook is a look as the page shows it. Theirs is the name of a project that only Multicam knows.
type listedLook struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Project string `json:"project"`
	Theirs  string `json:"theirs,omitempty"`
	Folder  string `json:"folder"`
	At      int    `json:"at"`
	Lights  int    `json:"lights"`           // how many are on in it
	Kelvin  int    `json:"kelvin,omitempty"` // if they are all the same white
	Moving  bool   `json:"moving,omitempty"` // it has an animation
}

func (l listedLook) id() string { return l.ID }

func (l listedLook) in() string { return cmp.Or(l.Project, l.Folder) }

// lookProject is a project's name as Multicam keeps it.
func lookProject(name string) string {
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > longestLookProject {
		name = strings.TrimSpace(string(r[:longestLookProject]))
	}
	return name
}

func (h *Hub) listedLooks(ctx context.Context) ([]listedLook, error) {
	var got struct {
		Looks []struct {
			ID, Name, Project string
			Lights            map[string]struct {
				On     bool
				Mode   string
				Kelvin int
			}
			Animation any
		}
	}
	list := []listedLook{}
	if err := h.app(ctx, cameras, "GET", "/api/lights", nil, &got); err != nil {
		return list, err
	}
	at, err := h.running().Listed(lookKind)
	if err != nil {
		return list, err
	}
	v, err := h.running().Look(nil)
	if err != nil {
		return list, err
	}
	for _, x := range got.Looks {
		l := listedLook{ID: x.ID, Name: x.Name, Moving: x.Animation != nil}
		same := true
		for _, light := range x.Lights {
			if !light.On {
				continue
			}
			l.Lights++
			same = same && light.Mode == "white" && (l.Lights == 1 || l.Kelvin == light.Kelvin)
			l.Kelvin = light.Kelvin
		}
		if !same {
			l.Kelvin = 0
		}
		l.Project, l.Folder, l.Theirs = lookPlace(v, at.In[x.ID], x.Project)
		list = append(list, l)
	}
	inOrder(list, at, listedLook.id, listedLook.in, func(l listedLook) string { return l.Name }, func(l *listedLook, n int) { l.At = n })
	return list, nil
}

// lookPlace is where a look is. What Multicam says is newer when it names another project of Studio's, or none: it can be changed
// there too. A name that is nobody's is a project that has been renamed since, or one that only Multicam has.
func lookPlace(v projects.View, in, theirs string) (project, folder, only string) {
	kept := slices.IndexFunc(v.Projects, func(p projects.Shown) bool { return p.ID == in })
	named := func(p projects.Shown) bool { return !p.Archived && strings.EqualFold(lookProject(p.Name), theirs) }
	switch {
	case theirs == "" && kept < 0:
		return "", in, ""
	case theirs == "":
		return "", "", ""
	case kept >= 0 && named(v.Projects[kept]):
		return in, "", ""
	}
	if i := slices.IndexFunc(v.Projects, named); i >= 0 {
		return v.Projects[i].ID, "", ""
	}
	if kept >= 0 {
		return in, "", ""
	}
	return "", in, theirs
}

func (h *Hub) lookRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/looks", func(w http.ResponseWriter, r *http.Request) {
		list, err := h.listedLooks(r.Context())
		answer(w, object{"looks": list}, plainRefusal(err))
	})
	// {name, to}: how the lights are now, as a new one
	mux.HandleFunc("POST /api/looks", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
			To   item   `json:"to"`
		}
		id, err := "", body(r, &ask)
		if err == nil {
			id, err = h.addLook(r.Context(), ask.Name, ask.To)
		}
		answer(w, object{"id": id}, plainRefusal(folderProblem(err)))
	})
	mux.HandleFunc("POST /api/looks/{id}/use", func(w http.ResponseWriter, r *http.Request) {
		err := h.app(r.Context(), cameras, "POST", lookPath(r.PathValue("id"))+"/use", object{}, nil)
		answer(w, struct{}{}, plainRefusal(err))
	})
	// {name}, or {again: true}: it is how the lights are now. That answers with undo, and {back: that} is how it was before
	mux.HandleFunc("POST /api/looks/{id}", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name  string `json:"name"`
			Again bool   `json:"again"`
			Back  string `json:"back"`
		}
		var undo setupUndo
		err := body(r, &ask)
		at := lookPath(r.PathValue("id"))
		switch {
		case err != nil:
		case ask.Back != "":
			err = h.app(r.Context(), cameras, "POST", "/api/removed/"+url.PathEscape(ask.Back)+"/restore", object{}, nil)
		case ask.Again:
			// An older Multicam would save over it with nothing to go back to
			if err = h.app(r.Context(), cameras, "GET", "/api/removed", nil, nil); err == nil {
				err = h.app(r.Context(), cameras, "PATCH", at, object{"again": true}, &undo)
			}
		default:
			err = h.app(r.Context(), cameras, "PATCH", at, object{"name": ask.Name}, nil)
		}
		answer(w, undo, plainRefusal(err))
	})
}

func lookPath(id string) string { return "/api/looks/" + url.PathEscape(id) }

// lookGoes is the name that Multicam is given for where a look goes: a project's, or none.
func (h *Hub) lookGoes(to item) (string, error) {
	if to.Kind != "project" || to.ID == "" {
		return "", nil
	}
	v, err := h.running().Look(nil)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(v.Projects, func(p projects.Shown) bool { return p.ID == to.ID })
	if i < 0 {
		return "", projects.ErrGone
	}
	return lookProject(v.Projects[i].Name), nil
}

func (h *Hub) addLook(ctx context.Context, name string, to item) (string, error) {
	project, err := h.lookGoes(to)
	if err != nil {
		return "", err
	}
	all, err := h.looks(ctx)
	if err != nil {
		return "", err
	}
	free := name
	for n := 2; slices.ContainsFunc(all, func(l KnownLook) bool {
		return strings.EqualFold(l.Name, free) && strings.EqualFold(l.Project, project)
	}); n++ {
		free = fmt.Sprint(name, " ", n)
	}
	var made struct {
		ID string `json:"id"`
	}
	if err := h.app(ctx, cameras, "POST", "/api/looks", object{"name": free, "project": project}, &made); err != nil {
		return "", err
	}
	first := ""
	if list, err := h.listedLooks(ctx); err == nil {
		if i := slices.IndexFunc(list, func(l listedLook) bool { return l.in() == to.ID && l.ID != made.ID }); i >= 0 {
			first = list[i].ID
		}
	}
	return made.ID, h.listLooks(ctx, []string{made.ID}, to.ID, first)
}

func (h *Hub) listLooks(ctx context.Context, ids []string, to, before string) error {
	all, err := h.listedLooks(ctx)
	if err != nil {
		return err
	}
	now := []string{}
	for _, l := range all {
		if l.in() == to || slices.Contains(ids, l.ID) {
			now = append(now, l.ID)
		}
	}
	return h.running().List(lookKind, ids, to, before, now, false)
}

func (h *Hub) moveLooks(ctx context.Context, m moving) error {
	project, err := h.lookGoes(m.To)
	if err != nil {
		return err
	}
	all, err := h.looks(ctx)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, x := range m.Items {
		i := slices.IndexFunc(all, func(l KnownLook) bool { return l.ID == x.ID })
		if i < 0 {
			return projects.ErrGone
		}
		if all[i].Project != project {
			if err := h.app(ctx, cameras, "PATCH", lookPath(x.ID), object{"project": project}, nil); err != nil {
				return err
			}
		}
		ids = append(ids, x.ID)
	}
	return h.listLooks(ctx, ids, m.To.ID, m.Before)
}

func (h *Hub) copyLooks(ctx context.Context, m moving) (made []item, err error) {
	project, err := h.lookGoes(m.To)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, x := range m.Items {
		var got struct {
			ID string `json:"id"`
		}
		if err = h.app(ctx, cameras, "POST", lookPath(x.ID)+"/copy", object{"project": project}, &got); err != nil {
			break
		}
		ids, made = append(ids, got.ID), append(made, item{Kind: lookKind, ID: got.ID, From: m.To.ID})
	}
	if len(ids) == 0 {
		return made, err
	}
	return made, cmp.Or(err, h.listLooks(ctx, ids, m.To.ID, m.Before))
}
