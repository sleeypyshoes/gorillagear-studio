package hub

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// The Scripts page. PiPrompter keeps the scripts and says which project each is in. Studio adds the folders and the order
// (internal/projects/listed.go), so a script moves in the same lists as everything else, and its file stays where it is.

const scriptKind = "script"

// listedScript is a script as the page shows it. Project is Studio's id, and Theirs the name of one that only the prompter has.
type listedScript struct {
	Title    string `json:"title"`
	Filename string `json:"filename"`
	Source   string `json:"source"`
	Project  string `json:"project"`
	Theirs   string `json:"theirs,omitempty"`
	Folder   string `json:"folder"`
	At       int    `json:"at"`
	Edited   int64  `json:"edited"`
	Read     int64  `json:"read"`
	Words    *int   `json:"words"` // null from a prompter that doesn't count them
}

// id is what a script is moved by.
func (s listedScript) id() string { return s.Source + "/" + s.Filename }

func (s listedScript) in() string { return cmp.Or(s.Project, s.Folder) }

func scriptRef(id string) (filename, source string) {
	source, filename, ok := strings.Cut(id, "/")
	if !ok || !slices.Contains([]string{"saved", "extras", "samples"}, source) {
		return id, "saved" // an AI gives only the filename
	}
	return filename, source
}

func (h *Hub) scripts(ctx context.Context) ([]listedScript, error) {
	var got struct {
		Projects []theirProject `json:"projects"`
		Scripts  []listedScript `json:"scripts"`
	}
	list := []listedScript{}
	if err := h.app(ctx, thePrompter, "GET", "/scripts", nil, &got); err != nil {
		return list, err
	}
	at, err := h.running().Listed(scriptKind)
	if err != nil {
		return list, err
	}
	for _, s := range got.Scripts {
		i := slices.IndexFunc(got.Projects, func(p theirProject) bool { return p.ID == s.Project })
		s.Project = ""
		if i >= 0 && got.Projects[i].Studio != "" {
			s.Project = got.Projects[i].Studio
		} else if i >= 0 {
			s.Theirs = got.Projects[i].Name
		}
		if s.Project == "" {
			s.Folder = at.In[s.id()]
		}
		s.Edited, s.Read = s.Edited*1000, s.Read*1000
		list = append(list, s)
	}
	inOrder(list, at, listedScript.id, listedScript.in, func(s listedScript) string { return s.Title }, func(s *listedScript, n int) { s.At = n })
	return list, nil
}

// inOrder puts a list in the order it was put in by hand, folder by folder. What has come since is first, by name.
func inOrder[T any](list []T, at projects.Listed, id, in, name func(T) string, set func(*T, int)) {
	slices.SortStableFunc(list, func(x, y T) int {
		if in(x) != in(y) {
			return cmp.Compare(in(x), in(y))
		}
		order := at.Order[in(x)]
		return cmp.Or(cmp.Compare(slices.Index(order, id(x)), slices.Index(order, id(y))), cmp.Compare(strings.ToLower(name(x)), strings.ToLower(name(y))))
	})
	for i := range list {
		set(&list[i], i)
	}
}

// person is somebody at Studio's own page, who may do what an AI is let do and isn't noted as one.
func (h *Hub) person() asker { return asker{h, connect.AI{}} }

// longBody is body for something as long as a script.
func longBody(r *http.Request, v any) error {
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 4*longestScript)).Decode(v) != nil {
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	return nil
}

func (h *Hub) scriptRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/scripts", func(w http.ResponseWriter, r *http.Request) {
		list, err := h.scripts(r.Context())
		answer(w, object{"scripts": list}, plainRefusal(err))
	})
	mux.HandleFunc("GET /api/scripts/find", func(w http.ResponseWriter, r *http.Request) {
		var got struct {
			Found []struct {
				Filename string `json:"filename"`
				Source   string `json:"source"`
				Line     string `json:"line"`
			} `json:"found"`
		}
		err := h.app(r.Context(), thePrompter, "GET", "/scripts/find?"+url.Values{"q": {r.URL.Query().Get("q")}}.Encode(), nil, &got)
		answer(w, got, plainRefusal(err))
	})
	mux.HandleFunc("GET /api/scripts/words", func(w http.ResponseWriter, r *http.Request) {
		words, err := h.wordsOf(r.Context(), r.URL.Query().Get("filename"), r.URL.Query().Get("source"))
		answer(w, object{"text": words}, plainRefusal(err))
	})
	// {name, text, project or folder}: a new one
	mux.HandleFunc("POST /api/scripts", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Name, Text, Project, Folder string }
		var made projects.Script
		err := longBody(r, &ask)
		if err == nil {
			made, err = h.addScript(r.Context(), ask.Name, ask.Text, ask.Project, ask.Folder)
		}
		answer(w, made, plainRefusal(folderProblem(err)))
	})
	// {filename, name} or {filename, text, was: the words it was opened with}
	mux.HandleFunc("POST /api/scripts/change", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Filename, Name, Text, Was string }
		var got scriptChanged
		err := longBody(r, &ask)
		if err == nil {
			got, err = h.changeScript(r.Context(), ask.Filename, ask.Name, ask.Text, ask.Was)
		}
		answer(w, got, plainRefusal(err))
	})
	// {filename, before}: the words it had
	mux.HandleFunc("POST /api/scripts/back", func(w http.ResponseWriter, r *http.Request) {
		var ask struct{ Filename, Before string }
		err := body(r, &ask)
		if err == nil {
			err = h.person().assistDo(r.Context(), "restore_script", object{"filename": ask.Filename, "before": ask.Before}, nil)
		}
		answer(w, struct{}{}, plainRefusal(err))
	})
	mux.HandleFunc("POST /api/scripts/read", func(w http.ResponseWriter, r *http.Request) {
		var ask scriptArgs
		err := body(r, &ask)
		if err == nil {
			err = h.openScript(r.Context(), ask)
		}
		answer(w, struct{}{}, plainRefusal(err))
	})
	// {filename, replace}: to the linked machine
	mux.HandleFunc("POST /api/scripts/send", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Filename string
			Replace  bool
		}
		var said object
		err := body(r, &ask)
		if err == nil {
			said, err = h.sendFromPage(r.Context(), ask.Filename, ask.Replace)
		}
		answer(w, said, plainRefusal(err))
	})
}

func (h *Hub) wordsOf(ctx context.Context, filename, source string) (string, error) {
	if filename == "" {
		return "", projects.ErrGone // with no name, PiPrompter gives the one on screen
	}
	var words string
	get := func(filename string) error {
		return h.app(ctx, thePrompter, "GET", "/scripts/download?"+url.Values{"filename": {filename}, "source": {source}}.Encode(), nil, &words)
	}
	err := get(filename)
	if err != nil && h.notHere(ctx, filename, source) { // on the linked machine, most likely: a shared project names it
		now, err := h.fetchScript(ctx, filename)
		if err != nil {
			return "", err
		}
		return words, get(now)
	}
	return words, err
}

func (h *Hub) addScript(ctx context.Context, name, text, project, folder string) (made projects.Script, err error) {
	theirs := ""
	if project != "" {
		if theirs, err = h.knownThere(ctx, project); err != nil {
			return made, err
		}
	}
	if err = h.app(ctx, thePrompter, "POST", "/scripts", object{"name": name, "text": text, "project": theirs}, &made); err != nil || folder == "" {
		return made, err
	}
	return made, h.list(ctx, []string{listedScript{Filename: made.Filename, Source: made.Source}.id()}, folder, "")
}

// knownThere is the prompter's own id for a project of Studio's. One that was only just made is told to it first.
func (h *Hub) knownThere(ctx context.Context, project string) (string, error) {
	id := h.person().known(ctx, project)
	if id == "" {
		h.tellPrompter(ctx)
		id = h.person().known(ctx, project)
	}
	if id == "" {
		return "", mcp.Refusal("The prompter doesn't have that project yet. Try again in a moment.")
	}
	return id, nil
}

// changeScript gives a script a new name or new words, but not over words that were changed somewhere else since it was opened.
func (h *Hub) changeScript(ctx context.Context, filename, name, text, was string) (got scriptChanged, err error) {
	if text != "" {
		now, err := h.wordsOf(ctx, filename, "saved")
		if err != nil {
			return got, err
		}
		if oneEnding(now) != oneEnding(was) {
			return got, problem(http.StatusConflict, "This script was changed somewhere else since you opened it. Copy your words, go back, and open it again.")
		}
	}
	if err = h.person().assistDo(ctx, "edit_script", object{"filename": filename, "text": text, "name": name}, &got); err != nil {
		return got, err
	}
	h.person().scriptMoved(filename, projects.Script{Title: got.Title, Filename: got.Filename, Source: got.Source})
	return got, nil
}

func (h *Hub) sendFromPage(ctx context.Context, filename string, replace bool) (object, error) {
	p, err := h.reach(ctx)
	if err != nil {
		return nil, err
	}
	theirs, err := h.person().scriptProjects(ctx)
	if err != nil {
		return nil, err
	}
	h.catchUp() // so that its project is there before it
	said, err := h.person().sendOne(ctx, p, filename, theirs[filename], replace)
	if err == nil {
		said["to"] = p.Machine
	}
	return said, err
}

// list puts scripts in a folder or a project's order here. Which project they are in is for the prompter.
func (h *Hub) list(ctx context.Context, ids []string, to, before string) error {
	all, err := h.scripts(ctx)
	if err != nil {
		return err
	}
	now := []string{}
	for _, s := range all {
		if s.in() == to || slices.Contains(ids, s.id()) {
			now = append(now, s.id())
		}
	}
	return h.running().List(scriptKind, ids, to, before, now, true)
}

// moveScripts puts them in a project or a folder, or in neither, and in order there.
func (h *Hub) moveScripts(ctx context.Context, m moving) error {
	all, err := h.scripts(ctx)
	if err != nil {
		return err
	}
	project := ""
	if m.To.Kind == "project" {
		if project, err = h.knownThere(ctx, m.To.ID); err != nil {
			return err
		}
	}
	ids := []string{}
	for _, x := range m.Items {
		filename, source := scriptRef(x.ID)
		i := slices.IndexFunc(all, func(s listedScript) bool { return s.Filename == filename && s.Source == source })
		if i < 0 {
			return projects.ErrGone
		}
		is := all[i]
		if m.To.Kind == "project" && is.Project != m.To.ID || m.To.Kind != "project" && (is.Project != "" || is.Theirs != "") {
			if err := h.person().assistDo(ctx, "put_script", object{"filename": filename, "source": source, "project": project}, nil); err != nil {
				return err
			}
		}
		ids = append(ids, is.id())
	}
	return h.list(ctx, ids, m.To.ID, scriptBefore(m.Before))
}

func scriptBefore(id string) string {
	if id == "" {
		return ""
	}
	filename, source := scriptRef(id)
	return source + "/" + filename
}

func (h *Hub) copyScripts(ctx context.Context, m moving) (made []item, err error) {
	project := ""
	if m.To.Kind == "project" {
		if project, err = h.knownThere(ctx, m.To.ID); err != nil {
			return nil, err
		}
	}
	ids := []string{}
	for _, x := range m.Items {
		filename, source := scriptRef(x.ID)
		var got projects.Script
		if err = h.person().assistDo(ctx, "copy_script", object{"filename": filename, "source": source, "project": project}, &got); err != nil {
			break
		}
		id := listedScript{Filename: got.Filename, Source: got.Source}.id()
		ids, made = append(ids, id), append(made, item{Kind: scriptKind, ID: id, From: m.To.ID})
	}
	if len(ids) == 0 {
		return made, err
	}
	return made, cmp.Or(err, h.list(ctx, ids, m.To.ID, scriptBefore(m.Before)))
}
