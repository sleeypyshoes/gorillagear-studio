package hub

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	disk "github.com/sleeypyshoes/gorillagear-studio/internal/moving"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The one way a folder on disk gets another name or place: a project's folder, a part's, a recording's, or a folder
// of the person's own with projects in it. Timelines and Premiere projects hold the whole path of each clip, so a
// folder that is only renamed loses its footage in the editor. On the same disk nothing is copied: the folder is
// renamed and every mention of its old place is changed, in its own files and in any other project that uses something
// in it, with each changed file kept as it was. To another disk it is copied, changed, checked, and only then takes the
// old folder's place, which is kept beside where it was. Nothing is ever deleted here, and all of it can be put back.

// oldCopies is the folder, beside where a folder was, that keeps it after it was copied to another disk. The apps
// pass by names that begin with a dot.
const oldCopies = ".old copies"

// OnDisk is what moveOnDisk did. Keep it to put the folder back.
type OnDisk struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Copied bool   `json:"copied,omitempty"` // it went to another disk: the folder it was is in Old
	Old    string `json:"old,omitempty"`
	Keep   string `json:"keep"`   // the files that were changed, as they were
	Places int    `json:"places"` // how many mentions of the old place were changed
	Files  int    `json:"files"`  // in how many files
}

// Held is the answer when the folder can't be touched just now because something has it open. Nothing was changed:
// ask again once By is closed.
type Held struct{ By string }

func (e Held) Error() string {
	return e.By + " has it open. Its folder follows once " + e.By + " is closed."
}

// premiereOpen is whether Premiere is running on this machine. It keeps footage open and saves to the path it opened.
var premiereOpen = func() bool {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq Adobe Premiere Pro.exe", "/NH")
		suite.Quiet(cmd)
		out, _ := cmd.Output()
		return strings.Contains(strings.ToLower(string(out)), "adobe premiere pro.exe")
	case "darwin":
		return exec.Command("pgrep", "-f", "Adobe Premiere Pro").Run() == nil
	}
	return false
}

// holding is what has folders open now: Premiere, or the prompter or AnySync in the middle of something.
func (h *Hub) holding(ctx context.Context) error {
	if premiereOpen() {
		return Held{"Premiere"}
	}
	h.forgetApps()
	for _, a := range h.Apps(ctx) {
		if a.Running && len(a.Busy) > 0 && (a.ID == "piprompter" || a.ID == "anysync") {
			return Held{a.Name}
		}
	}
	return nil
}

// listedIn gives the listed folder a path is inside, or "" if it is in none, or is one of them.
func listedIn(roots []string, path string) string {
	for _, root := range roots {
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." && filepath.IsLocal(rel) {
			return root
		}
	}
	return ""
}

func hidden(root, path string) bool {
	rel, _ := filepath.Rel(root, path)
	return slices.ContainsFunc(strings.Split(filepath.ToSlash(rel), "/"), func(name string) bool { return strings.HasPrefix(name, ".") })
}

func freeIn(place, name string) string {
	taken, _ := os.ReadDir(place)
	free := name
	for n := 2; slices.ContainsFunc(taken, func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), free) }); n++ {
		free = name + " " + strconv.Itoa(n)
	}
	return filepath.Join(place, free)
}

func folderBytes(folder string) (bytes int64) {
	filepath.WalkDir(folder, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				bytes += info.Size()
			}
		}
		return nil
	})
	return bytes
}

// moveOnDisk gives the folder from the name and place to. Both must be inside the folders that shoots and projects are
// kept in, and to mustn't be there yet; the folders above to are made if they aren't there. It answers Held, having
// changed nothing, while Premiere is open, the prompter or AnySync is at work, or a program has one of its files open.
func (h *Hub) moveOnDisk(ctx context.Context, from, to string) (OnDisk, error) {
	from, to = filepath.Clean(from), filepath.Clean(to)
	m := OnDisk{From: from, To: to}
	roots := suite.ShootFolders(h.Dir)
	in, into := listedIn(roots, from), listedIn(roots, to)
	switch {
	case !filepath.IsAbs(from) || !filepath.IsAbs(to) || in == "" || into == "":
		return m, problem(http.StatusBadRequest, "Only a folder inside the places Studio keeps projects and recordings in can be moved.")
	case hidden(in, from) || hidden(into, to):
		return m, problem(http.StatusBadRequest, "That folder is one Studio keeps for itself.")
	case from == to:
		return m, nil
	}
	if info, err := os.Stat(from); err != nil || !info.IsDir() {
		return m, problem(http.StatusNotFound, "That folder isn't there any more.")
	}
	if now, err := os.Stat(to); err == nil {
		if was, _ := os.Stat(from); !os.SameFile(was, now) {
			return m, problem(http.StatusConflict, "There's already a folder called %s there.", filepath.Base(to))
		}
	}
	h.folderMu.Lock()
	defer h.folderMu.Unlock()
	if err := h.holding(ctx); err != nil {
		return m, err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return m, err
	}
	m.Keep = filepath.Join(h.Dir, "moved", strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.MkdirAll(filepath.Dir(m.Keep), 0o755); err != nil {
		return m, err
	}
	r, err := disk.Rename(from, to, m.Keep, roots)
	if errors.Is(err, disk.ErrOtherDisk) {
		r, err = h.copyAcross(ctx, &m, roots)
	}
	switch {
	case err != nil && disk.InUse(err):
		return m, Held{"A program"}
	case err != nil:
		return m, err
	}
	m.Places, m.Files = r.Places, len(r.Files)
	return m, h.toldOfMove(from, to)
}

// toldOfMove has what Studio itself remembers by its whole path follow the folder.
func (h *Hub) toldOfMove(from, to string) error {
	return errors.Join(h.edits.Moved(from, to), h.running().Moved(from, to))
}

// copyAcross takes a folder to another disk: copied beside its new place, checked, and only then changed round.
func (h *Hub) copyAcross(ctx context.Context, m *OnDisk, roots []string) (disk.Renamed, error) {
	var none disk.Renamed
	bytes := folderBytes(m.From)
	if free, _, err := suite.Space(filepath.Dir(m.To)); err == nil && free < uint64(bytes)+uint64(bytes)/20+200<<20 {
		return none, problem(http.StatusConflict, "There isn't room for it on that disk.")
	}
	temp := filepath.Join(filepath.Dir(m.To), ".moving "+filepath.Base(m.To))
	if err := os.RemoveAll(temp); err != nil { // a copy that an earlier try began and never finished
		return none, err
	}
	c, err := disk.Copy(ctx, m.From, temp, m.To, nil)
	if err == nil && !c.Good() {
		switch {
		case len(c.Packed) > 0:
			err = fmt.Errorf("The Premiere project %s keeps the old folder's name where it can't be changed safely.", filepath.Base(c.Packed[0]))
		case len(c.Broken) > 0:
			err = fmt.Errorf("%s didn't arrive in the copy.", filepath.Base(c.Broken[0].At))
		default:
			err = fmt.Errorf("%s would still point at the old folder.", filepath.Base(c.Left[0]))
		}
	}
	if err != nil {
		os.RemoveAll(temp)
		return none, err
	}
	// The old folder goes out of the apps' sight first, so that nothing is ever in two places at once
	kept := filepath.Join(filepath.Dir(m.From), oldCopies)
	if err := os.MkdirAll(kept, 0o755); err != nil {
		os.RemoveAll(temp)
		return none, err
	}
	old := freeIn(kept, filepath.Base(m.From))
	if err := os.Rename(m.From, old); err != nil {
		os.RemoveAll(temp)
		return none, err
	}
	if err := os.Rename(temp, m.To); err != nil {
		os.Rename(old, m.From)
		os.RemoveAll(temp)
		return none, err
	}
	m.Copied, m.Old = true, old
	r, err := disk.Repoint(m.From, m.To, m.Keep, roots)
	r.Places += c.Places
	return r, err
}

// putBackOnDisk undoes a moveOnDisk: the folder has its old name and place, and every changed file is as it was. After
// a copy to another disk, the copy is kept beside where it was put, with whatever was done in it since.
func (h *Hub) putBackOnDisk(ctx context.Context, m OnDisk) error {
	if m.From == m.To {
		return nil
	}
	h.folderMu.Lock()
	defer h.folderMu.Unlock()
	if err := h.holding(ctx); err != nil {
		return err
	}
	if m.Copied {
		if _, err := os.Stat(m.Old); err != nil {
			return problem(http.StatusConflict, "The folder as it was isn't in %s any more.", filepath.Dir(m.Old))
		}
		if _, err := os.Lstat(m.From); err == nil {
			return problem(http.StatusConflict, "There's already a folder called %s there.", filepath.Base(m.From))
		}
		if _, err := os.Stat(m.To); err == nil {
			kept := filepath.Join(filepath.Dir(m.To), oldCopies)
			if err := os.MkdirAll(kept, 0o755); err != nil {
				return err
			}
			if err := os.Rename(m.To, freeIn(kept, filepath.Base(m.To))); err != nil {
				if disk.InUse(err) {
					return Held{"A program"}
				}
				return err
			}
		}
		if err := os.Rename(m.Old, m.From); err != nil {
			return err
		}
	}
	if _, err := os.Stat(m.Keep); err == nil || !m.Copied {
		if err := disk.PutBack(m.Keep); err != nil {
			if disk.InUse(err) {
				return Held{"A program"}
			}
			return err
		}
	}
	return h.toldOfMove(m.To, m.From)
}
