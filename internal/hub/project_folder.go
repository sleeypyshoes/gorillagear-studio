package hub

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// One folder for each project, somewhere easy to find. It holds the project's finished file at the top, a folder for each
// part with its recordings, its scripts and its edit. It is known by the id in its project.json and never by its name or
// its place, so ask for it each time and keep no path of it: the person can have it moved.

// studioFolder is what the folder of all the projects is called in Videos or Movies.
const studioFolder = "GORILLAGEAR Studio"

// synced are the names of folders that a program keeps copying to the cloud. Recording into one is asking for trouble: the
// files are large, and they are locked while they are sent.
var synced = []string{"onedrive", "dropbox", "google drive", "googledrive", "icloud", "mobile documents", "cloudstorage"}

// easyPlace is where projects go on this kind of machine when nobody has chosen: Videos (Movies on a Mac), in a folder
// of Studio's own. "" on a Pi or a phone, which keep them on the drive they record to, and where that folder is synced.
func easyPlace(kind, home string) string {
	var videos string
	switch kind {
	case suite.Windows:
		videos = "Videos"
	case suite.Mac:
		videos = "Movies"
	default:
		return ""
	}
	if home == "" {
		return ""
	}
	place := filepath.Join(home, videos, studioFolder)
	if real, err := filepath.EvalSymlinks(filepath.Join(home, videos)); err == nil {
		place = filepath.Join(real, studioFolder)
	}
	low := strings.ToLower(place)
	if slices.ContainsFunc(synced, func(s string) bool { return strings.Contains(low, s) }) {
		return ""
	}
	return place
}

// ProjectsSomewhereEasy chooses the easy place for new projects, once, on a computer where nobody has chosen one and
// the prompter is new enough to look there. Projects that are there already stay where they are.
func (h *Hub) ProjectsSomewhereEasy() {
	if suite.ProjectsPlace(h.Dir) != "" || !h.hasScreen() || !suite.KnowsProjectsPlace(h.Dir) {
		return
	}
	home, _ := os.UserHomeDir()
	place := easyPlace(h.Kind, home)
	if place == "" {
		return
	}
	if err := os.MkdirAll(place, 0o755); err != nil {
		log.Printf("the folder for projects: %v", err)
		return
	}
	if err := suite.SetProjectsPlace(h.Dir, place); err != nil {
		log.Printf("the folder for projects: %v", err)
	}
}

// projectsPlace is the folder a new project's folder is made in: the one chosen, or else the prompter's own Projects.
func (h *Hub) projectsPlace() string {
	h.ProjectsSomewhereEasy() // the prompter may have started after Studio did
	if place := suite.ProjectsPlace(h.Dir); place != "" {
		return place
	}
	for _, f := range suite.ShootFolders(h.Dir) {
		if filepath.Base(f) == "Projects" {
			return f
		}
	}
	return ""
}

// projectFolderNow is the folder of a project on this machine, or "" if it has none yet.
func (h *Hub) projectFolderNow(id string) string {
	for _, f := range shoots.ProjectFolders(suite.ShootFolders(h.Dir)) {
		if f.ID == id {
			return f.Folder
		}
	}
	return ""
}

// projectFolder is the one folder of a project on this machine, made if it has none yet.
func (h *Hub) projectFolder(id string) (string, error) {
	h.folderMu.Lock()
	defer h.folderMu.Unlock()
	if folder := h.projectFolderNow(id); folder != "" {
		return folder, nil
	}
	v, err := h.running().Look(nil)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(v.Projects, func(p projects.Shown) bool { return p.ID == id })
	if i < 0 {
		return "", projects.ErrGone
	}
	place := h.projectsPlace()
	if place == "" {
		// Filmed before projects had folders: its edits have one of their own, beside the shoots
		if e := v.Projects[i].Edit; e != nil && suite.Exists(e.Folder) {
			return e.Folder, nil
		}
		return "", problem(http.StatusConflict, "There's nowhere to keep the project's folder yet. Choose a place in Settings, under Storage.")
	}
	// In a folder on the page, it is made in that folder on disk
	if in := v.Projects[i].In; in != "" {
		if d, _, err := h.lookOnDisk(); err == nil {
			if dir, ok := d.dirOf(place, in, true); ok {
				place = dir
			}
		}
	}
	name := fileName(v.Projects[i].Name, 80)
	taken, _ := os.ReadDir(place)
	folder := filepath.Join(place, name)
	for n := 2; slices.ContainsFunc(taken, func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), filepath.Base(folder)) }); n++ {
		folder = filepath.Join(place, name+" "+strconv.Itoa(n))
	}
	said, err := json.MarshalIndent(map[string]any{"format": "project", "version": 1, "id": id, "name": v.Projects[i].Name}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", problem(http.StatusInternalServerError, "The project's folder couldn't be made. Is the disk full, or read-only?")
	}
	if err := os.WriteFile(filepath.Join(folder, "project.json"), said, 0o644); err != nil {
		os.Remove(folder)
		return "", problem(http.StatusInternalServerError, "The project's folder couldn't be made. Is the disk full, or read-only?")
	}
	return folder, nil
}

// projectFoldersFor says where each project's folder is, to the machine itself only.
func (h *Hub) projectFoldersFor(r *http.Request) map[string]string {
	kept := map[string]string{}
	if !isLocal(r) {
		return kept
	}
	for _, f := range shoots.ProjectFolders(suite.ShootFolders(h.Dir)) {
		kept[f.ID] = f.Folder
	}
	return kept
}

func (h *Hub) projectFolderRoutes(mux *http.ServeMux) {
	// Show a project's folder, on the machine it is on
	mux.HandleFunc("POST /api/projects/{id}/folder", func(w http.ResponseWriter, r *http.Request) {
		if !h.showsFolders(r) {
			answer(w, nil, problem(http.StatusConflict, "That only opens on the machine the project is on."))
			return
		}
		folder, err := h.projectFolder(r.PathValue("id"))
		if err != nil {
			answer(w, nil, projectProblem(err))
			return
		}
		v, err := h.showFolder(folder)
		answer(w, v, err)
	})
}

func (a asker) projectFolderTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "open_project_folder", Title: "Open a project's folder", Required: []string{"project"},
			Description: "Say where a project's own folder is on this machine, and open it there in the file manager if the machine has a screen. The folder holds the finished project file at the top, a folder for each part with its recordings, the scripts and the edit. Use it when the person asks where their files are.",
			Input:       object{"project": text("The project's id, from list_projects"), "show": yesNo("false: only say where it is, and open nothing")}, Do: withArgs(a.openProjectFolder)},
	}
}

func (a asker) openProjectFolder(_ context.Context, args struct {
	Project string `json:"project"`
	Show    *bool  `json:"show"`
}) (any, error) {
	folder, err := a.projectFolder(args.Project)
	if err != nil {
		return nil, plainRefusal(projectProblem(err))
	}
	out := object{"folder": folder, "on": a.Machine, "shown": false}
	if (args.Show == nil || *args.Show) && a.hasScreen() && !a.onPhone() {
		out["shown"] = a.openFile(folder) == nil
	}
	return out, nil
}

// Each editor has a folder of its own at the top of a project's folder (Suhail, 29 Dec 2026), made when that editor is
// first used for the project: the whole video and each part's cut are in it, and nothing else of Studio's.
var editorFolders = map[string]string{edits.Premiere: "Premiere", "resolve": "DaVinci Resolve", "finalcut": "Final Cut Pro"}

// ownFiles is the folder in a project's folder for what the apps need and the person never opens.
const ownFiles = "Studio's own files"

// editorFolder gives, and makes, an editor's folder in a project's folder.
func editorFolder(project, editor string) (string, error) {
	name, ok := editorFolders[editor]
	if !ok {
		return "", problem(http.StatusBadRequest, "That editor isn't one Studio knows.")
	}
	folder := filepath.Join(project, name)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", problem(http.StatusInternalServerError, "The %s folder couldn't be made. Is the disk full, or read-only?", name)
	}
	return folder, nil
}

// projectAbove gives the project's folder for a file kept in one of its editors' folders, and "" for any other file:
// a recording's own Premiere project, or a project of the person's own.
func projectAbove(file string) string {
	in := filepath.Dir(file)
	for _, name := range editorFolders {
		if filepath.Base(in) == name && isThere(filepath.Join(filepath.Dir(in), "project.json")) {
			return filepath.Dir(in)
		}
	}
	return ""
}
