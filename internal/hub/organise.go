package hub

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// Folders, and moving and copying between them, for the pages and for an AI. Everything here changes only where something is
// listed. The kinds are "folder", "project", "part", "recording", "script" (scripts.go) and "look" (looks.go).

// item is something to move or copy. From is the part or project a recording is moved out of, as it can be in more than one.
type item struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	From string `json:"from,omitempty"`
}

type moving struct {
	Items  []item `json:"items"`
	To     item   `json:"to"`     // a folder, a project or a part. With no id, out of all of them
	Before string `json:"before"` // put it before this one that is there. "" for the end
}

func (h *Hub) organiseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/folders", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
			In   string `json:"in"`
			For  string `json:"for"`
		}
		id, err := "", body(r, &ask)
		if err == nil {
			id, err = h.running().AddFolder(ask.Name, ask.In, ask.For)
		}
		answer(w, map[string]string{"id": id}, folderProblem(err))
	})
	mux.HandleFunc("POST /api/folders/{id}", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name string `json:"name"`
		}
		err := body(r, &ask)
		if err == nil {
			err = h.running().RenameFolder(r.PathValue("id"), ask.Name)
			h.followSoon()
		}
		answer(w, struct{}{}, folderProblem(err))
	})
	// What goes with a folder, asked before it does
	mux.HandleFunc("GET /api/folders/{id}/about", func(w http.ResponseWriter, r *http.Request) {
		v, _, err := h.folderGoes(r.Context(), r.PathValue("id"))
		answer(w, v, plainRefusal(folderProblem(err)))
	})
	// {do: "archive", "delete" or "restore", projects: with restore, the ones to bring back with it}
	mux.HandleFunc("POST /api/folders/{id}/bin", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Do       string   `json:"do"`
			Projects []string `json:"projects"`
		}
		err := body(r, &ask)
		done := []string{}
		if err == nil {
			done, err = h.putFolder(r.Context(), ask.Do, r.PathValue("id"), ask.Projects)
		}
		answer(w, object{"projects": done}, plainRefusal(folderProblem(err)))
	})
	mux.HandleFunc("POST /api/move", func(w http.ResponseWriter, r *http.Request) {
		var ask moving
		err := body(r, &ask)
		if err == nil {
			err = h.move(r.Context(), ask)
		}
		answer(w, struct{}{}, folderProblem(err))
	})
	mux.HandleFunc("POST /api/copy", func(w http.ResponseWriter, r *http.Request) {
		var ask moving
		err := body(r, &ask)
		made := []item{}
		if err == nil {
			made, err = h.copy(r.Context(), ask)
		}
		answer(w, object{"made": made}, folderProblem(err))
	})
	// The prompter reads a recording out, on this machine's speakers
	mux.HandleFunc("POST /api/recordings/{id}/play", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			At float64 `json:"at"` // seconds in
		}
		err := body(r, &ask)
		if err == nil {
			err = plainRefusal(h.playRecording(r.Context(), r.PathValue("id"), ask.At))
		}
		answer(w, struct{}{}, err)
	})
	// The clips of a recording that a page can play, by camera, and each of them: the camera's small copy where there is one
	mux.HandleFunc("GET /api/recordings/{id}/films", func(w http.ResponseWriter, r *http.Request) {
		films := []shoots.Films{}
		if s, ok := h.shootOf(r.PathValue("id")); ok {
			films = shoots.FilmsOf(s.Dir)
		}
		answer(w, object{"films": films}, nil)
	})
	mux.HandleFunc("GET /api/recordings/{id}/films/{camera}/{clip}", func(w http.ResponseWriter, r *http.Request) {
		s, ok := h.shootOf(r.PathValue("id"))
		camera, err1 := strconv.Atoi(r.PathValue("camera"))
		clip, err2 := strconv.Atoi(r.PathValue("clip"))
		if !ok || err1 != nil || err2 != nil {
			http.NotFound(w, r)
			return
		}
		film, info, err := shoots.OpenFilm(s.Dir, camera, clip)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer film.Close()
		w.Header().Set("Content-Type", "video/mp4")
		w.Header().Set("Cache-Control", "no-store")
		http.ServeContent(w, r, "", info.ModTime(), film)
	})
	// What the prompter is playing and how far it has got, with how loud it is all the way along if ?shape=1 is given
	mux.HandleFunc("GET /api/play", func(w http.ResponseWriter, r *http.Request) {
		var now struct {
			Playing bool    `json:"playing"`
			At      float64 `json:"at"`
			Of      float64 `json:"of"`
			Shape   []int   `json:"shape,omitempty"`
		}
		ask := object{"do": "play", "what": "where"}
		if r.URL.Query().Get("shape") != "" {
			ask["shape"] = true
		}
		err := h.app(r.Context(), thePrompter, "POST", "/assist/do", ask, &now)
		answer(w, now, plainRefusal(err))
	})
	mux.HandleFunc("POST /api/play/stop", func(w http.ResponseWriter, r *http.Request) {
		err := h.app(r.Context(), thePrompter, "POST", "/assist/do", object{"do": "play", "what": "stop"}, nil)
		answer(w, struct{}{}, plainRefusal(err))
	})
}

func (h *Hub) playRecording(ctx context.Context, id string, at float64) error {
	got, err := h.clips(ctx, object{"recordings": []string{id}})
	if err != nil {
		return err
	}
	for _, c := range got.Recordings {
		ask := object{"do": "play", "what": "read", "recording": c.Stamp}
		if at > 0 {
			ask["at"] = at
		}
		return h.app(ctx, thePrompter, "POST", "/assist/do", ask, nil)
	}
	return problem(http.StatusNotFound, "The prompter on this machine doesn’t have that recording’s sound.")
}

func folderProblem(err error) error {
	switch {
	case errors.Is(err, projects.ErrInside):
		return problem(http.StatusConflict, "A folder can't go inside itself, and there can be six folders inside each other at most.")
	case errors.Is(err, projects.ErrGone):
		return problem(http.StatusNotFound, "That isn't there any more.")
	}
	return projectProblem(err)
}

var errWrongPlace = problem(http.StatusBadRequest, "That can't go there.")

// placeOf is a recording's name and time, from its folder here. Null if its drive isn't plugged in.
func (h *Hub) placeOf(id string) *projects.Place {
	if s, ok := h.shootOf(id); ok {
		return &projects.Place{Name: s.Name, Started: s.Started}
	}
	return nil
}

// partOf is the project that a part is in.
func (h *Hub) partOf(part string) (string, error) {
	v, err := h.running().Look(nil)
	if err != nil {
		return "", err
	}
	for _, p := range v.Projects {
		if slices.ContainsFunc(p.Parts, func(x projects.ShownPart) bool { return x.ID == part }) {
			return p.ID, nil
		}
	}
	return "", projects.ErrGone
}

// target is where a recording goes: a project and a part, a project alone, or neither.
func (h *Hub) target(to item) (project, part string, err error) {
	switch {
	case to.ID == "":
		return "", "", nil
	case to.Kind == "part":
		project, err = h.partOf(to.ID)
		return project, to.ID, err
	case to.Kind == "project":
		return to.ID, "", nil
	}
	return "", "", errWrongPlace
}

// oneKind says what the things to move are. Folders and projects can go together, and nothing else can.
func (m moving) oneKind() (string, error) {
	if len(m.Items) == 0 || len(m.Items) > 200 {
		return "", errWrongPlace
	}
	kind := ""
	for _, x := range m.Items {
		k := x.Kind
		if k == "folder" {
			k = "project"
		}
		if kind != "" && kind != k {
			return "", errWrongPlace
		}
		kind = k
	}
	into := map[string][]string{"project": {"folder", ""}, "part": {"project"}, "recording": {"part", "project", ""}, scriptKind: {"folder", "project", ""}, lookKind: {"folder", "project", ""}}[kind]
	if to := m.To.Kind; !slices.Contains(into, to) && !(m.To.ID == "" && slices.Contains(into, "")) {
		return "", errWrongPlace
	}
	return kind, nil
}

func (h *Hub) move(ctx context.Context, m moving) error {
	kind, err := m.oneKind()
	if err != nil {
		return err
	}
	if kind == scriptKind {
		return h.moveScripts(ctx, m)
	}
	if kind == lookKind {
		return h.moveLooks(ctx, m)
	}
	defer func() { h.orderChanged(err) }()
	switch kind {
	case "project":
		ids := []string{}
		for _, x := range m.Items {
			ids = append(ids, x.ID)
		}
		err = h.running().Arrange(ids, m.To.ID, m.Before)
		h.followSoon()
	case "part":
		for _, x := range m.Items {
			if err = h.running().MovePart(x.ID, m.To.ID, m.Before); err != nil {
				return err
			}
		}
	case "recording":
		var project, part string
		if project, part, err = h.target(m.To); err != nil {
			return err
		}
		for _, x := range m.Items {
			if err = h.running().PutFrom(x.ID, x.From, project, part, h.placeOf(x.ID)); err != nil {
				return err
			}
		}
	}
	return err
}

func (h *Hub) copy(ctx context.Context, m moving) (made []item, err error) {
	made = []item{}
	kind, err := m.oneKind()
	if err != nil {
		return made, err
	}
	if kind == scriptKind {
		made, err = h.copyScripts(ctx, m)
		return append([]item{}, made...), err
	}
	if kind == lookKind {
		made, err = h.copyLooks(ctx, m)
		return append([]item{}, made...), err
	}
	defer func() { h.orderChanged(err) }()
	project, part := "", ""
	if kind == "recording" {
		if project, part, err = h.target(m.To); err != nil {
			return made, err
		}
	}
	for _, x := range m.Items {
		id := x.ID
		switch kind {
		case "project":
			id, err = h.running().Copy(x.ID, m.To.ID, m.Before)
		case "part":
			id, err = h.running().CopyPart(x.ID, m.To.ID, m.Before)
		case "recording":
			err = h.running().CopyRecording(x.ID, project, part, h.placeOf(x.ID))
		}
		if err != nil {
			return made, err
		}
		made = append(made, item{Kind: x.Kind, ID: id, From: cmp.Or(part, project)})
	}
	return made, nil
}

// folderGoes is what goes with a folder: its projects, and what goes with each of them.
func (h *Hub) folderGoes(ctx context.Context, id string) (Goes, []string, error) {
	all := Goes{Scripts: []string{}}
	f, its, err := h.running().Under(id)
	if err != nil {
		return all, nil, err
	}
	all.Name, all.Projects = f.Name, len(its)
	for _, p := range its {
		g, err := h.goes(ctx, thing{Kind: "project", ID: p})
		if err != nil {
			return all, nil, err
		}
		all.Recordings += g.Recordings
		all.Here += g.Here
		all.Only += g.Only
		all.Bytes += g.Bytes
		all.Seconds += g.Seconds
		all.Scripts = append(all.Scripts, g.Scripts...)
		all.Doing = append(all.Doing, g.Doing...)
		all.Busy = cmp.Or(all.Busy, g.Busy)
	}
	return all, its, nil
}

// putFolder archives, deletes or restores a folder. Its projects are then in the Archive or the recycle bin each by itself.
func (h *Hub) putFolder(ctx context.Context, do, id string, back []string) ([]string, error) {
	to, ok := map[string]string{"archive": projects.Archived, "delete": projects.Deleted, "restore": ""}[do]
	if !ok {
		return nil, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	if to != "" {
		_, its, err := h.running().Under(id)
		if err != nil {
			return nil, err
		}
		for _, p := range its {
			if err := h.inUse(ctx, do, thing{Kind: "project", ID: p}); err != nil {
				return nil, err
			}
		}
	}
	done, err := h.running().MarkFolder(id, to, back)
	h.followSoon()
	h.orderChanged(err)
	return append([]string{}, done...), err
}

// ---- For an AI

func (a asker) organiseTools() []mcp.Tool {
	kinds := []string{"folder", "project", "part", "recording", scriptKind, lookKind}
	things := object{"type": "array", "description": "What to move, all of one kind. Folders and projects can go together",
		"items": object{"type": "object", "required": []string{"kind", "id"}, "properties": object{"kind": pick("What it is", kinds...), "id": text("Its id, from list_projects. For a script, its filename from list_scripts. For a look, from studio_kit"),
			"from": text("For a recording that is in more than one part: the id of the part it is moved out of")}}}
	to := object{"to": text("The id of where it goes: a folder for a folder or a project, a project for a part, a part or a project for a recording, a project or a folder for a script or a look. Leave it out for out of all of them"),
		"before": text("Put it before this one that is there, by its id. Leave it out for the end")}
	with := func(more object) object {
		o := object{}
		for _, m := range []object{to, more} {
			for k, v := range m {
				o[k] = v
			}
		}
		return o
	}
	return []mcp.Tool{
		{Name: "add_folder", Title: "Make a folder", Required: []string{"name"},
			Description: "Make a folder for projects, such as a show with a project for each episode. A folder can be in a folder. Put projects in it with move.",
			Input:       object{"name": text("What it is called"), "in": text("The folder it goes in, by its id from list_projects. Leave it out for none")}, Do: withArgs(a.addFolder)},
		{Name: "rename_folder", Title: "Rename a folder", Required: []string{"folder", "name"},
			Description: "Give a folder another name.",
			Input:       object{"folder": text("Its id, from list_projects"), "name": text("Its new name")}, Do: withArgs(a.renameFolder)},
		{Name: "move", Title: "Move things", Required: []string{"items"},
			Description: "Move projects and folders into a folder, a part into another project, a recording into another part or project, or a script or a look into a project or a folder, or change the order of any of them. A part takes its recordings with it. It changes where they are listed, and can be moved back. A project moved into a folder has its files follow on disk shortly after, and its recordings keep their keys.",
			Input:       with(object{"items": things}), Do: withArgs(a.moveThings)},
		{Name: "copy", Title: "Copy things", Required: []string{"items"},
			Description: "Make another of a project, a folder with everything in it, a part, a script or a look, or list a recording in a second part. The footage is kept once, and both use the same recordings.",
			Input:       with(object{"items": things}), Do: withArgs(a.copyThings)},
		{Name: "archive_folder", Title: "Archive a folder", Required: []string{"folder"},
			Description: "Put a folder and the projects in it in the Archive. Each project can be restored by itself, and brings the folder back.",
			Input:       object{"folder": text("Its id, from list_projects")}, Do: withArgs(a.archiveFolder)},
		{Name: "delete_folder", Title: "Delete a folder", Required: []string{"folder"}, Risky: true,
			Description: "Delete a folder: the projects in it go in the recycle bin with their recordings and scripts, and restore brings each back, in the folder. No recording is removed from the disk. Only when the person asks for it. If there is anything in it: " + binRule,
			Input:       object{"folder": text("Its id, from list_projects"), "code": text("From the first call, once the person has said yes in the chat")}, Do: withArgs(a.deleteFolder)},
	}
}

func (a asker) folderName(id string) string {
	f, _, err := a.running().Under(id)
	if err != nil {
		return "a folder"
	}
	return "“" + short(f.Name, 60) + "”"
}

func folderRefusal(err error) error {
	if err == nil {
		return nil
	}
	return mcp.Refusal(plainRefusal(folderProblem(err)).Error())
}

func (a asker) addFolder(_ context.Context, args struct {
	Name string `json:"name"`
	In   string `json:"in"`
}) (any, error) {
	id, err := a.running().AddFolder(args.Name, args.In, "")
	return a.did("Make the folder “"+short(args.Name, 60)+"”", object{"folder": id}, folderRefusal(err))
}

func (a asker) renameFolder(_ context.Context, args struct {
	Folder string `json:"folder"`
	Name   string `json:"name"`
}) (any, error) {
	was := a.folderName(args.Folder)
	err := a.running().RenameFolder(args.Folder, args.Name)
	a.followSoon()
	return a.did("Rename the folder "+was+" to “"+short(args.Name, 60)+"”", object{"renamed": err == nil}, folderRefusal(err))
}

type toMove struct {
	Items  []item `json:"items"`
	To     string `json:"to"`
	Before string `json:"before"`
}

// asMoving works out what kind of thing an id to move into is, and takes the prompter's own ids for projects.
func (a asker) asMoving(ctx context.Context, args toMove) (moving, error) {
	m := moving{Items: slices.Clone(args.Items), Before: args.Before}
	for i, x := range m.Items {
		switch x.Kind {
		case "project":
			m.Items[i].ID = a.studioID(ctx, x.ID)
		case "recording":
			t, err := a.theirRecording(ctx, x.ID)
			if err != nil {
				return m, err
			}
			m.Items[i].ID = t.ID
		}
	}
	if args.To == "" {
		return m, nil
	}
	m.To.ID = args.To
	if _, _, err := a.running().Under(args.To); err == nil {
		m.To.Kind = "folder"
	} else if _, err := a.partOf(args.To); err == nil {
		m.To.Kind = "part"
	} else {
		m.To.Kind, m.To.ID = "project", a.studioID(ctx, args.To)
	}
	return m, nil
}

func (m moving) said() string {
	if len(m.Items) == 1 {
		return "a " + m.Items[0].Kind
	}
	return plural(len(m.Items), "thing")
}

func (a asker) moveThings(ctx context.Context, args toMove) (any, error) {
	m, err := a.asMoving(ctx, args)
	if err == nil {
		err = a.move(ctx, m)
	}
	return a.did("Move "+m.said(), object{"moved": err == nil, "note": "A project's files follow it into the folder by themselves, one project after another. Until list_projects stops saying files_following, a path may still be the old one. A recording keeps its key."}, folderRefusal(err))
}

func (a asker) copyThings(ctx context.Context, args toMove) (any, error) {
	m, err := a.asMoving(ctx, args)
	made := []item{}
	if err == nil {
		made, err = a.copy(ctx, m)
	}
	return a.did("Copy "+m.said(), object{"made": made}, folderRefusal(err))
}

func (a asker) archiveFolder(ctx context.Context, args struct {
	Folder string `json:"folder"`
}) (any, error) {
	name := a.folderName(args.Folder)
	done, err := a.putFolder(ctx, "archive", args.Folder, nil)
	return a.did("Put the folder "+name+" in the Archive", object{"archived": err == nil, "projects": done}, folderRefusal(err))
}

func (a asker) deleteFolder(ctx context.Context, args struct {
	Folder string `json:"folder"`
	Code   string `json:"code"`
}) (any, error) {
	g, its, err := a.folderGoes(ctx, args.Folder)
	if err != nil {
		return nil, folderRefusal(err)
	}
	what, note := "the folder “"+short(g.Name, 60)+"”", ""
	if len(its) > 0 {
		note = "With " + strings.Join(slices.DeleteFunc([]string{plural(len(its), "project"), g.inside()}, func(s string) bool { return s == "" }), ", ") + "." + g.copies()
		if a.who.Can == connect.All {
			if ask, ok := a.yes("delete folder/"+args.Folder, args.Code, g.Bytes+int64(len(its)+g.Recordings+len(g.Scripts)), "Delete "+what+". "+note+canRestore); !ok {
				return ask, nil
			}
		}
	}
	return a.wait("delete folder/"+args.Folder, "delete "+what, strings.TrimSpace(note+canRestore), func(ctx context.Context) (any, error) {
		done, err := a.putFolder(ctx, "delete", args.Folder, nil)
		if err != nil {
			return nil, folderRefusal(err)
		}
		back := []string{}
		for _, p := range done {
			back = append(back, thing{Kind: "project", ID: p}.item())
		}
		return object{"deleted": true, "restore_with": back}, nil
	})
}
