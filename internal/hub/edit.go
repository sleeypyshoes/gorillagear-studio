package hub

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
	"github.com/sleeypyshoes/gorillagear-studio/internal/timeline"
)

// editsFolder is beside the shoots. It has no shoot.json, so it isn't taken for one.
const editsFolder = "Projects"

const nothingNew = "Nothing has been recorded since you started the edit."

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

// LeftOut is a part, or some of it, that isn't in an edit.
type LeftOut struct {
	Part string `json:"part"`
	Why  string `json:"why"`
}

// Edited is what the person should know about an edit that was made, or is being made.
type Edited struct {
	timeline.Report
	Left   []LeftOut `json:"left"`            // what isn't in it, and why
	Making []string  `json:"making"`          // parts whose own edits are being made first. The project's follows by itself
	Whole  bool      `json:"whole,omitempty"` // those are all edited, and it is the project's own that is being made
	Notes  []string  `json:"notes,omitempty"` // what AnySync says about it
}

// chosen is what goes into the next edit of a project: all of it, or what was filmed since the last one.
type chosen struct {
	projects.ShownPart
	number int
}

func choose(p projects.Shown, whole bool) []chosen {
	var out []chosen
	for i, part := range p.Parts {
		if !whole {
			part.Recordings = slices.DeleteFunc(slices.Clone(part.Recordings), func(r projects.Recording) bool { return !r.New })
		}
		if whole || len(part.Recordings) > 0 {
			out = append(out, chosen{part, i + 1})
		}
	}
	return out
}

// makeEdit makes a project's edit. Recordings that have no edit of their own yet get one first, which can take a while: it
// waits for that no longer than most, and the rest happens by itself.
func (h *Hub) makeEdit(r *http.Request, most time.Duration) (Edited, error) {
	var ask struct {
		Fresh bool `json:"fresh"`
	}
	if err := body(r, &ask); err != nil {
		return Edited{}, err
	}
	id := r.PathValue("id")
	w, err := h.beginEdit(id, ask.Fresh)
	if err != nil {
		return Edited{}, err
	}
	if w == nil {
		return h.joinEdit(r.Context(), id, ask.Fresh, nil)
	}
	return h.waitForEdit(r.Context(), w, most)
}

// joinEdit writes a project's timelines, in order, into one new file. After the
// first, it only holds what was filmed since, unless a fresh one is asked for.
// It never writes over a file. why says what went wrong with a recording that has no timeline, by its id.
func (h *Hub) joinEdit(ctx context.Context, id string, fresh bool, why map[string]string) (Edited, error) {
	none := Edited{}
	h.editMu.Lock()
	defer h.editMu.Unlock()
	p, dirs, err := h.projectNow(id)
	if err != nil {
		return none, err
	}
	whole := fresh || p.Edit == nil
	picked := choose(p, whole)
	if len(picked) == 0 && whole {
		return none, problem(http.StatusConflict, "This project has no parts yet, so there is nothing to edit.")
	}
	if len(picked) == 0 {
		return none, problem(http.StatusConflict, nothingNew)
	}
	parts, added := []timeline.Part{}, []string{}
	ids := map[string]string{}
	for _, part := range picked {
		t := timeline.Part{Number: part.number, Name: part.Name}
		for _, rec := range part.Recordings {
			dir := dirs[rec.ID] // "" if its drive isn't plugged in
			t.Folders = append(t.Folders, dir)
			ids[dir] = rec.ID
		}
		parts, added = append(parts, t), append(added, part.Name)
	}
	name := p.Name
	if !whole {
		name += " - " + strings.Join(added, ", ")
	}
	data, joined, err := timeline.Join(name, parts, whole)
	rep := Edited{Report: joined, Left: leftOut(picked, dirs, joined.Used, why), Making: []string{}}
	if errors.Is(err, timeline.ErrNone) {
		said := []string{}
		for _, l := range rep.Left {
			said = append(said, l.Part+": "+l.Why)
		}
		return none, problem(http.StatusConflict, "There is nothing to put in the edit yet. %s", strings.Join(said, " "))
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
	made := projects.Made{Folder: folder, Added: !whole}
	flat, flatErr := timeline.Flatten(name, parts)
	if flatErr == nil && flat.Pictures() {
		if files, err := h.makeWhole(ctx, name, picked, dirs, rep.Used, flat, folder, whole); err != nil {
			logWhole(err)
		} else {
			made.File, made.Premiere, rep.Notes = files.plain, files.premiere, files.notes
		}
	}
	if made.File == "" {
		if made.File, err = writeNew(folder, fileName(name, 100), ".xml", data); err != nil {
			return none, problem(http.StatusInternalServerError, "The edit couldn't be saved. Is the disk full, or read-only?")
		}
	}
	if flatErr == nil && !flat.Pictures() {
		made.SoundOnly = true
		if made.Session, err = h.writeSession(flat, folder, made.File); err != nil {
			return none, problem(http.StatusInternalServerError, "The edit couldn't be saved. Is the disk full, or read-only?")
		}
	}
	for _, dir := range rep.Used {
		made.Recordings = append(made.Recordings, ids[dir])
	}
	return rep, h.running().Started(p.ID, made, whole)
}

// leftOut says what isn't in an edit, and why: not filmed is not the same as filmed and not edited.
func leftOut(parts []chosen, dirs map[string]string, used []string, why map[string]string) []LeftOut {
	out := []LeftOut{}
	for _, part := range parts {
		if len(part.Recordings) == 0 {
			not := "Not recorded yet."
			if part.Kind == projects.Voiceover {
				not = "Not recorded yet."
			}
			out = append(out, LeftOut{part.Name, not})
		}
		for _, rec := range part.Recordings {
			dir := dirs[rec.ID]
			if dir != "" && slices.Contains(used, dir) {
				continue
			}
			l := LeftOut{part.Name, "Recorded but not edited yet."}
			if dir == "" {
				l.Why = "Recorded, but it isn’t on this machine right now."
			} else if why[rec.ID] != "" {
				l.Why += " " + why[rec.ID]
			}
			if !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	return out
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
func writeNew(folder, name, ending string, data []byte) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	for n := 1; n < 1000; n++ {
		file := name + ending
		if n > 1 {
			file = fmt.Sprintf("%s %d%s", name, n, ending)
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
