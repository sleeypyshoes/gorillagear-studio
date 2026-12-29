package hub

import (
	"errors"
	"net/http"
	"slices"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func (h *Hub) running() projects.Store { return projects.Store{Dir: h.Dir} }

// projectProblem puts an error in words for the page.
func projectProblem(err error) error {
	switch {
	case errors.Is(err, projects.ErrGone):
		return problem(http.StatusNotFound, "That isn't in the running order any more.")
	case errors.Is(err, projects.ErrName):
		return problem(http.StatusBadRequest, "Give it a name first.")
	case errors.Is(err, projects.ErrKind), errors.Is(err, projects.ErrDay), errors.Is(err, projects.ErrShared):
		return problem(http.StatusBadRequest, "That wasn't understood.")
	case errors.Is(err, projects.ErrFull):
		return problem(http.StatusConflict, "That's as many as it can hold.")
	}
	return saved(err)
}

func (h *Hub) projectRoutes(mux *http.ServeMux) {
	made := func(w http.ResponseWriter, id string, err error) {
		h.orderChanged(err)
		answer(w, map[string]string{"id": id}, projectProblem(err))
	}
	done := func(w http.ResponseWriter, err error) {
		h.orderChanged(err)
		answer(w, struct{}{}, projectProblem(err))
	}

	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.running().Look(h.recordings())
		if err == nil {
			h.hear(r.Context(), &v)
		}
		if !isLocal(r) { // where things are kept is for the machine itself
			for i := range v.Projects {
				if e := v.Projects[i].Edit; e != nil {
					e.Folder = ""
				}
			}
		}
		// A project's own folder that is here (on a drive, or fetched) while the project isn't in the list: offered, to add
		found, _ := h.foundProjects()
		for i := range found {
			if !isLocal(r) {
				found[i].Folder = ""
			}
		}
		answer(w, struct {
			projects.View
			Shared *Sharing            `json:"shared"` // null when no other machine is linked
			Found  []shoots.Found      `json:"found"`
			Cloud  *Cloud              `json:"cloud"` // null when the projects aren't kept in the cloud
			Edits  map[string]editWork `json:"edits"` // the ones that wait for their parts' own edits, by project
			Kept   map[string]string   `json:"kept"`  // each project's own folder on this machine, for the machine itself
			// The files that haven't followed the folders on the page yet, and why
			Following Following `json:"following"`
		}{v, h.meet(), found, h.cloud(), h.editsNow(), h.projectFoldersFor(r), h.followingNow()}, projectProblem(err))
	})
	mux.HandleFunc("POST /api/projects/found", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := suite.ReadJSON(r.Body, &in); err != nil {
			answer(w, nil, problem(http.StatusBadRequest, "That wasn't understood."))
			return
		}
		found, err := h.foundProjects()
		i := slices.IndexFunc(found, func(f shoots.Found) bool { return f.ID == in.ID })
		if err == nil && i < 0 {
			err = projects.ErrGone
		}
		if err == nil {
			err = h.running().Adopt(found[i])
		}
		made(w, in.ID, err)
	})
	mux.HandleFunc("POST /api/projects/shared", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.takeShared(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/edit", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.makeEdit(r, pageWaits)
		answer(w, v, projectProblem(err))
	})
	mux.HandleFunc("POST /api/projects/{id}/edit/open", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Editor string `json:"editor"`
		}
		err := body(r, &in)
		if err == nil && !h.showsFolders(r) {
			err = problem(http.StatusConflict, "That only opens on the machine the edit is on.")
		}
		if err != nil {
			answer(w, nil, err)
			return
		}
		v, err := h.openInEditor(r.PathValue("id"), in.Editor)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/edit/show", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.showEdit(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
			In   string `json:"in"` // the folder it goes in, if any
		}
		id, err := "", body(r, &ask)
		if err == nil {
			id, err = h.running().AddIn(ask.Name, ask.In)
		}
		made(w, id, err)
	})
	mux.HandleFunc("POST /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		// A new name, or {"archived": true or false} to put it away or bring it back
		var ask struct {
			Name     string `json:"name"`
			Archived *bool  `json:"archived"`
		}
		err := body(r, &ask)
		if err == nil && ask.Archived != nil {
			err = h.running().Archive(r.PathValue("id"), *ask.Archived)
		}
		if err == nil && (ask.Archived == nil || ask.Name != "") {
			err = h.running().Rename(r.PathValue("id"), ask.Name)
		}
		done(w, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		_, err := h.put(r.Context(), "delete", thing{Kind: "project", ID: r.PathValue("id")})
		answer(w, struct{}{}, plainRefusal(projectProblem(err)))
	})
	mux.HandleFunc("POST /api/projects/{id}/parts", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		}
		id, err := "", body(r, &ask)
		if err == nil {
			id, err = h.running().AddPart(r.PathValue("id"), ask.Name, ask.Kind)
		}
		made(w, id, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/parts/{part}", func(w http.ResponseWriter, r *http.Request) {
		var ask projects.Edit
		err := body(r, &ask)
		if err == nil {
			err = h.running().EditPart(r.PathValue("id"), r.PathValue("part"), ask)
		}
		done(w, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/parts/{part}/remove", func(w http.ResponseWriter, r *http.Request) {
		_, err := h.put(r.Context(), "delete", thing{Kind: "part", ID: r.PathValue("part")})
		answer(w, struct{}{}, plainRefusal(projectProblem(err)))
	})

	h.binRoutes(mux)
	h.organiseRoutes(mux)
	h.scriptRoutes(mux)
	h.lookRoutes(mux)
	h.sceneRoutes(mux)
	h.prompterRoutes(mux)

	mux.HandleFunc("POST /api/filming", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.film(r)
		answer(w, v, projectProblem(err))
	})
	mux.HandleFunc("POST /api/recordings/{id}/place", func(w http.ResponseWriter, r *http.Request) {
		done(w, h.place(r))
	})
	mux.HandleFunc("POST /api/recordings/{id}/timeline", func(w http.ResponseWriter, r *http.Request) {
		answer(w, struct{}{}, h.makeTimeline(r))
	})
}

// plainRefusal is for the page: what an app said, in the words it used.
func plainRefusal(err error) error {
	var said mcp.Refusal
	if errors.As(err, &said) {
		return problem(http.StatusConflict, "%s", string(said))
	}
	return err
}

// Filmed tells the page how the script and the scene, or the look, got on, if the part has them.
type Filmed struct {
	Script string `json:"script,omitempty"` // "ready", or "not"
	Why    string `json:"why,omitempty"`
	Scene  string `json:"scene,omitempty"` // "ready", "not", or "asks": the live camera would have to move, so Multicam asks first
	Unset  string `json:"unset,omitempty"` // why the scene isn't
	Set    string `json:"set,omitempty"`   // what that was, such as the look “Dawn”
}

// film starts filming a part, or finishes if there isn't one. Its script goes on the prompter and its scene
// is gone to, or its look set, but filming doesn't depend on either.
func (h *Hub) film(r *http.Request) (Filmed, error) {
	var ask struct {
		Project string `json:"project"`
		Part    string `json:"part"`
		From    string `json:"from"` // Multicam, when the part was chosen there. It sees to the scene itself
	}
	if err := body(r, &ask); err != nil {
		return Filmed{}, err
	}
	if ask.Part == "" {
		err := h.running().Finish()
		h.orderChanged(err)
		return Filmed{}, err
	}
	part, err := h.running().Film(ask.Project, ask.Part)
	if err != nil {
		return Filmed{}, err
	}
	if part.Script != nil && mayOpenIt(r.Context()) {
		if a, ok := find(h.Apps(r.Context()), thePrompter); ok && a.Installed && !a.Running {
			h.openFor(r.Context(), a) // if it can't be, putting its script there says why
		}
	}
	h.tellPrompter(r.Context()) // before its script, which it then knows is for this part
	var v Filmed
	if part.Script != nil {
		err := h.quiet(r.Context())
		if err == nil {
			err = h.app(r.Context(), "piprompter", "POST", "/scripts/open", scriptArgs{part.Script.Filename, part.Script.Source}, nil)
		}
		if v.Script = "ready"; err != nil {
			v.Script, v.Why = "not", plainRefusal(err).Error()
		}
	}
	switch {
	case ask.From == "multicam":
	case part.Scene == nil && part.Look == nil:
		h.orderChanged(nil)
	default:
		if part.Look != nil {
			v.Set = "the look “" + part.Look.Name + "”"
		} else {
			v.Set = "the scene “" + part.Scene.Name + "”"
		}
		if v.Scene, err = h.setScene(r.Context(), ask.Project, part); err != nil {
			v.Scene, v.Unset = "not", plainRefusal(err).Error()
		}
	}
	return v, nil
}

// makeTimeline has AnySync make the timeline of a folder of clips that has none.
func (h *Hub) makeTimeline(r *http.Request) error {
	for _, s := range h.recordings() {
		if projects.ID(s) != r.PathValue("id") {
			continue
		}
		if s.Status != shoots.Footage {
			return problem(http.StatusConflict, "That one has a timeline already, or is being worked on.")
		}
		if err := h.startSync(r.Context(), s); err != nil {
			return problem(http.StatusConflict, "%s", err.Error())
		}
		return nil
	}
	return problem(http.StatusNotFound, "That folder isn't there any more.")
}

func (h *Hub) place(r *http.Request) error {
	var ask struct {
		Project string `json:"project"`
		Part    string `json:"part"`
		Aside   bool   `json:"aside"` // in the Archive, as it was called before there was one
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if ask.Aside {
		_, err := h.put(r.Context(), "archive", thing{Kind: "recording", ID: r.PathValue("id")})
		return err
	}
	if s, ok := h.shootOf(r.PathValue("id")); ok {
		return h.running().Put(s, ask.Project, ask.Part)
	}
	// Its drive may be unplugged. It can still be taken out, or put back.
	return h.running().Move(r.PathValue("id"), ask.Project, ask.Part)
}
