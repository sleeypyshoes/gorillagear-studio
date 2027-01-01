package hub

import (
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// The programs a finished edit is opened in. A sound editor gets a session of its own beside the usual file, as it can't open
// that one: Audition shows nothing of a timeline that has other timelines inside it.

type editorApp struct {
	id, name string
	session  string   // the ending of its own file, or "" if it brings in the usual one
	windows  []string // where it is installed, under Program Files. The last that is there is the newest
	mac      []string // in Applications
	linux    string
	steps    string // how to bring the edit in by hand
}

var editorApps = []editorApp{
	{"audition", "Adobe Audition", ".sesx", []string{`Adobe\Adobe Audition*\Adobe Audition.exe`}, []string{"Adobe Audition*/Adobe Audition*.app", "Adobe Audition*.app"}, "",
		"In Audition, choose File, Open, and pick this file. It opens as a multitrack session, with a marker for each part."},
	{"reaper", "REAPER", ".rpp", []string{`REAPER*\reaper.exe`}, []string{"REAPER*.app"}, "reaper",
		"In REAPER, choose File, Open project, and pick this file. Each part has a marker."},
	{"premiere", "Premiere Pro", "", []string{`Adobe\Adobe Premiere Pro*\Adobe Premiere Pro.exe`}, []string{"Adobe Premiere Pro*/Adobe Premiere Pro*.app"}, "",
		"In Premiere, open your project, choose File, Import, and pick this file."},
	{"resolve", "DaVinci Resolve", "", []string{`Blackmagic Design\DaVinci Resolve\Resolve.exe`}, []string{"DaVinci Resolve/DaVinci Resolve.app", "DaVinci Resolve.app"}, "/opt/resolve/bin/resolve",
		"In Resolve, open your project, choose File, Import, Timeline, and pick this file."},
}

func editorNamed(id string) (editorApp, bool) {
	i := slices.IndexFunc(editorApps, func(e editorApp) bool { return e.id == id })
	if i < 0 {
		return editorApp{}, false
	}
	return editorApps[i], true
}

// whereIs finds an editing program on this machine, or gives "".
func whereIs(id string) string {
	e, ok := editorNamed(id)
	if !ok {
		return ""
	}
	var found []string
	look := func(root string, under []string) {
		for _, u := range under {
			if root != "" {
				hits, _ := filepath.Glob(filepath.Join(root, u))
				found = append(found, hits...)
			}
		}
	}
	switch runtime.GOOS {
	case "windows":
		look(os.Getenv("ProgramFiles"), e.windows)
	case "darwin":
		look("/Applications", e.mac)
	default:
		if e.linux != "" {
			if at, err := exec.LookPath(e.linux); err == nil {
				return at
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	return slices.Max(found) // the year is in the name
}

// editorsHere remembers which are installed for a while, as the page asks every two seconds.
type editorsHere struct {
	mu    sync.Mutex
	at    time.Time
	where map[string]string
}

func (h *Hub) editorAt(id string) string {
	h.editors.mu.Lock()
	defer h.editors.mu.Unlock()
	if h.editors.where == nil || time.Since(h.editors.at) > time.Minute {
		h.editors.at, h.editors.where = time.Now(), map[string]string{}
		for _, e := range editorApps {
			h.editors.where[e.id] = h.whereIs(e.id)
		}
	}
	return h.editors.where[id]
}

// Editors is what the page shows of them.
type Editors struct {
	Sound  string   `json:"sound"`  // the one sound-only edits are made for
	Chosen string   `json:"chosen"` // the same if the person picked it, or "" for whichever is here
	Here   []string `json:"here"`   // those on this machine
	All    []Editor `json:"all"`
	Sync   bool     `json:"sync"` // AnySync is here too, and can show a whole project
}

type Editor struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Session string `json:"session,omitempty"` // the ending of the file made for it, if it can't use the usual one
	Steps   string `json:"steps"`             // how to bring the edit in by hand
}

func (h *Hub) editorsNow() Editors {
	out := Editors{Chosen: h.snapshot().SoundEditor, Here: []string{}, All: []Editor{}}
	for _, e := range editorApps {
		out.All = append(out.All, Editor{e.id, e.name, e.session, e.steps})
		if h.editorAt(e.id) != "" {
			out.Here = append(out.Here, e.id)
		}
	}
	out.Sound = out.Chosen
	if out.Sound == "" {
		out.Sound = "premiere"
		if len(out.Here) > 0 {
			out.Sound = out.Here[0] // a sound editor comes before Premiere
		}
	}
	return out
}

// writeSession saves a sound-only edit for the sound editor, beside the usual file, and gives its name. "" if that editor
// brings in the usual one.
func (h *Hub) writeSession(f timeline.Flat, folder, file string) (string, error) {
	e, _ := editorNamed(h.editorsNow().Sound)
	name := strings.TrimSuffix(file, filepath.Ext(file))
	switch e.session {
	case ".sesx":
		return writeNew(folder, name, ".sesx", f.Audition(name+".sesx", folder))
	case ".rpp":
		return writeNew(folder, name, ".rpp", f.Reaper())
	}
	return "", nil
}

// fileFor is the file of an edit that an editor opens, or "" if there is none for it.
func fileFor(e editorApp, m projects.Made) string {
	if e.session == "" {
		return m.File
	}
	if strings.EqualFold(filepath.Ext(m.Session), e.session) {
		return m.Session
	}
	return ""
}

// InEditor is what was done to open an edit, and what is left for the person to do.
type InEditor struct {
	Editor string `json:"editor"`
	File   string `json:"file"`
	Opened bool   `json:"opened"`          // it is on its way to the screen by itself
	Steps  string `json:"steps,omitempty"` // to do by hand
}

// openInEditor opens a project's edit in an editing program. Premiere and Resolve can't be given the file from outside, so they
// are started, and the folder is shown with what to do.
func (h *Hub) openInEditor(id, editor string) (InEditor, error) {
	p, _, err := h.projectNow(id)
	if err != nil {
		return InEditor{}, projectProblem(err)
	}
	if p.Edit == nil || !suite.Exists(p.Edit.Folder) {
		return InEditor{}, problem(http.StatusNotFound, "That edit has moved or gone.")
	}
	if editor == "" {
		editor = "premiere"
		if p.Edit.SoundOnly {
			editor = h.editorsNow().Sound
		}
	}
	e, ok := editorNamed(editor)
	if !ok {
		return InEditor{}, problem(http.StatusBadRequest, "Studio doesn't know that editing program.")
	}
	file := fileFor(e, *p.Edit)
	if file == "" && !p.Edit.SoundOnly {
		return InEditor{}, problem(http.StatusConflict, "%s is for edits with sound only. This one has pictures.", e.name)
	}
	if file == "" {
		return InEditor{}, problem(http.StatusConflict, "This edit was made for another program. Pick %s in Settings, Sync and edit, then make a new edit of the whole video.", e.name)
	}
	path, project := filepath.Join(p.Edit.Folder, file), false
	if e.id == "premiere" && p.Edit.Premiere != "" && isThere(filepath.Join(p.Edit.Folder, p.Edit.Premiere)) {
		path, project = filepath.Join(p.Edit.Folder, p.Edit.Premiere), true
	}
	if !isThere(path) {
		return InEditor{}, problem(http.StatusNotFound, "That edit has moved or gone.")
	}
	shown := p.Edit.Folder
	if in := h.forEditor(e.id, path); in != "" {
		path, shown = in, filepath.Dir(in)
	}
	at := h.editorAt(e.id)
	if at == "" {
		return InEditor{}, problem(http.StatusConflict, "%s isn't on this machine. The file is %s.", e.name, path)
	}
	out := InEditor{Editor: e.name, File: path, Opened: e.session != "" || project}
	args := []string{}
	if out.Opened {
		args = append(args, path)
	} else {
		out.Steps = e.steps
	}
	if strings.HasSuffix(at, ".app") {
		at, args = "open", append([]string{"-a", at}, args...)
	}
	bare := project && h.premiere.On() && asWritten(p, path) // looked at first: Premiere may save it
	if h.start(at, args...) != nil {
		return InEditor{}, problem(http.StatusBadGateway, "%s couldn't be started.", e.name)
	}
	if bare {
		if _, err := h.bring(bringAsk{shoot: path, whole: true}, nil); err != nil {
			log.Print("No subtitles were added to a project's edit: ", err)
		}
	}
	if !out.Opened {
		h.showFolder(shown) // the steps say what to pick, folder or no folder
	}
	return out, nil
}

// forEditor puts the timeline a person brings into an editor by hand in that editor's own folder, at the top of the
// project's folder, and gives the copy: the timeline holds the whole path of each clip, so a copy works as well. It
// gives "" for an edit that isn't in a project's folder, or for an editor with no folder of its own, and the file
// stays where it was made.
func (h *Hub) forEditor(editor, file string) string {
	top := filepath.Dir(filepath.Dir(file))
	if _, ok := editorFolders[editor]; !ok || editor == edits.Premiere || filepath.Base(filepath.Dir(file)) != shoots.EditFolder || !isThere(filepath.Join(top, "project.json")) {
		return ""
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	in, err := editorFolder(top, editor)
	if err != nil {
		return ""
	}
	to := filepath.Join(in, filepath.Base(file))
	if err := os.WriteFile(to, data, 0o644); err != nil {
		return ""
	}
	return to
}

func isThere(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
