package hub

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// editsFolder is beside the shoots. It has no shoot.json, so it isn't taken for one.
const editsFolder = "Projects"

const nothingNew = "Nothing has been filmed since you started the edit."

// recordings is every shoot, and every folder of clips that was copied in by hand.
func (h *Hub) recordings() []shoots.Shoot {
	folders := suite.ShootFolders(h.Dir)
	list := h.lister.All(folders)
	for _, s := range h.lister.Footage(folders) {
		if s.Status == shoots.Footage && h.syncing(s) {
			s.Status = shoots.Working
		}
		list = append(list, s)
	}
	slices.SortStableFunc(list, func(a, b shoots.Shoot) int { return cmp.Compare(b.Started, a.Started) })
	return list
}

// projectNow is a project as it is, and where each of its recordings is kept.
func (h *Hub) projectNow(id string) (projects.Shown, map[string]string, error) {
	list := h.recordings()
	v, err := h.running().Look(list)
	if err != nil {
		return projects.Shown{}, nil, err
	}
	i := slices.IndexFunc(v.Projects, func(p projects.Shown) bool { return p.ID == id })
	if i < 0 {
		return projects.Shown{}, nil, projects.ErrGone
	}
	dirs := map[string]string{}
	for _, s := range list {
		if _, had := dirs[projects.ID(s)]; !had {
			dirs[projects.ID(s)] = s.Dir
		}
	}
	return v.Projects[i], dirs, nil
}

// makeEdit writes a project's timelines, in order, into one new file. After the
// first, it only holds what was filmed since, unless a fresh one is asked for.
// It never writes over a file.
func (h *Hub) makeEdit(r *http.Request) (timeline.Report, error) {
	var none timeline.Report
	var ask struct {
		Fresh bool `json:"fresh"`
	}
	if err := body(r, &ask); err != nil {
		return none, err
	}
	h.editMu.Lock()
	defer h.editMu.Unlock()
	p, dirs, err := h.projectNow(r.PathValue("id"))
	if err != nil {
		return none, err
	}
	whole := ask.Fresh || p.Edit == nil
	parts, added := []timeline.Part{}, []string{}
	ids := map[string]string{}
	for i, part := range p.Parts {
		t := timeline.Part{Number: i + 1, Name: part.Name}
		for _, rec := range part.Recordings {
			if whole || rec.New {
				dir := dirs[rec.ID] // "" if its drive isn't plugged in, which counts as having no timeline
				t.Folders = append(t.Folders, dir)
				ids[dir] = rec.ID
			}
		}
		if whole || len(t.Folders) > 0 {
			parts, added = append(parts, t), append(added, part.Name)
		}
	}
	if len(parts) == 0 && whole {
		return none, problem(http.StatusConflict, "This project has no parts yet, so there is nothing to edit.")
	}
	if len(parts) == 0 {
		return none, problem(http.StatusConflict, nothingNew)
	}
	name := p.Name
	if !whole {
		name += " - " + strings.Join(added, ", ")
	}
	data, rep, err := timeline.Join(name, parts, whole)
	if errors.Is(err, timeline.ErrNone) {
		return none, problem(http.StatusConflict, "None of these recordings has a timeline on this machine yet. PiPrompter or AnySync makes one after filming.")
	}
	if err != nil {
		return none, err
	}
	// In the project's own folder, if any of this was filmed into it: else beside the shoots, as before
	folder := filepath.Join(filepath.Dir(rep.Used[0]), editsFolder, fileName(p.Name, 60))
	for _, dir := range rep.Used {
		if own, id := shoots.ProjectFolder(dir); id == p.ID {
			folder = filepath.Join(own, shoots.EditFolder)
			break
		}
	}
	file, err := writeNew(folder, fileName(name, 100), data)
	if err != nil {
		return none, problem(http.StatusInternalServerError, "The edit couldn't be saved. Is the disk full, or read-only?")
	}
	made := projects.Made{Folder: folder, File: file}
	for _, dir := range rep.Used {
		made.Recordings = append(made.Recordings, ids[dir])
	}
	return rep, h.running().Started(p.ID, made, whole)
}

// fileName is a name that every system can keep a file under.
func fileName(name string, most int) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return ' '
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > most {
		name = string(r[:most])
	}
	if name = strings.Trim(name, ". "); name == "" {
		return "Project"
	}
	return name
}

// writeNew saves under the first name that isn't taken.
func writeNew(folder, name string, data []byte) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	for n := 1; n < 1000; n++ {
		file := name + ".xml"
		if n > 1 {
			file = fmt.Sprintf("%s %d.xml", name, n)
		}
		f, err := os.OpenFile(filepath.Join(folder, file), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name()) // half a file is no use to anyone
		}
		return file, err
	}
	return "", fs.ErrExist
}

func (h *Hub) showEdit(r *http.Request) (Opened, error) {
	if !h.showsFolders(r) {
		return Opened{}, problem(http.StatusConflict, "That only opens on the machine the edit is on.")
	}
	p, _, err := h.projectNow(r.PathValue("id"))
	if err != nil {
		return Opened{}, projectProblem(err)
	}
	if p.Edit == nil || !suite.Exists(p.Edit.Folder) {
		return Opened{}, problem(http.StatusNotFound, "That edit has moved or gone.")
	}
	return h.showFolder(p.Edit.Folder)
}
