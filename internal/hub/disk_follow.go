package hub

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	disk "github.com/sleeypyshoes/gorillagear-studio/internal/moving"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The folders on the Projects page are folders on disk. The page changes at once and never waits for the disk: after
// each change the files follow here, in the background. This looks at where each folder and project is on the page and
// where it is on disk, and moves what differs with moveOnDisk, so putting something back on the page puts it back on
// disk the same way. While Premiere is open, or the prompter or AnySync is at work, nothing is touched and it tries
// again a little later.
//
// A folder of the page gets a folder on disk only once a project with files goes in it, with a small folder.json that
// says which it is, so that it is still known after it is renamed. A folder somebody made by hand has none, and neither
// it nor the projects in it are ever moved from here.

const folderNote = "folder.json"

// followAgain is how long it waits before trying again when something had the files open.
var followAgain = 30 * time.Second

type follower struct {
	mu      sync.Mutex
	going   bool
	again   bool
	timer   *time.Timer
	waiting string   // what has the files open, when they couldn't follow
	failed  []string // what couldn't be moved the last time, in words
}

// followSoon has the files follow the page. It answers at once.
func (h *Hub) followSoon() {
	f := &h.follow
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.timer != nil {
		f.timer.Stop()
		f.timer = nil
	}
	if f.going {
		f.again = true
		return
	}
	f.going = true
	go func() {
		for {
			held, failed := h.followNow(context.Background())
			f.mu.Lock()
			f.waiting, f.failed = held, failed
			if f.again {
				f.again = false
				f.mu.Unlock()
				continue
			}
			f.going = false
			if held != "" {
				f.timer = time.AfterFunc(followAgain, h.followSoon)
			}
			f.mu.Unlock()
			return
		}
	}()
}

// Following is what the page says of files that haven't followed yet.
type Following struct {
	Waiting string   `json:"waiting"` // what has them open: "Premiere", or the app's name. "" when nothing waits
	Going   bool     `json:"going"`   // files are on their way now: paths read meanwhile may still be the old ones
	Failed  []string `json:"failed"`  // each project or folder that couldn't be moved and is still where it was, and why
}

func (h *Hub) followingNow() Following {
	h.follow.mu.Lock()
	defer h.follow.mu.Unlock()
	return Following{Waiting: h.follow.waiting, Going: h.follow.going, Failed: append([]string{}, h.follow.failed...)}
}

// onDisk is where the page's folders and the projects are on disk now.
type onDisk struct {
	roots   []string
	folders map[string]projects.ShownFolder
	plain   map[string]string // listed folder and a page folder's id, to the folder on disk that is it
	made    map[string]bool   // each folder on disk that has a folder.json
}

func key(root, id string) string { return root + "\x00" + id }

func (h *Hub) lookOnDisk() (onDisk, projects.View, error) {
	d := onDisk{roots: suite.ShootFolders(h.Dir), folders: map[string]projects.ShownFolder{}, plain: map[string]string{}, made: map[string]bool{}}
	v, err := h.running().Look(nil)
	if err != nil {
		return d, v, err
	}
	for _, f := range v.Folders {
		if f.For == "" {
			d.folders[f.ID] = f
		}
	}
	var walk func(root, dir string, deep int)
	walk = func(root, dir string, deep int) {
		list, _ := os.ReadDir(dir)
		for _, e := range list {
			path := filepath.Join(dir, e.Name())
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || isThere(filepath.Join(path, "project.json")) || isThere(filepath.Join(path, "shoot.json")) {
				continue
			}
			var said struct {
				Format string `json:"format"`
				ID     string `json:"id"`
			}
			if raw, err := os.ReadFile(filepath.Join(path, folderNote)); err == nil && json.Unmarshal(raw, &said) == nil && said.Format == "folder" && said.ID != "" {
				d.made[path] = true
				if _, twice := d.plain[key(root, said.ID)]; !twice {
					d.plain[key(root, said.ID)] = path
				}
			}
			if deep < shoots.Deepest {
				walk(root, path, deep+1)
			}
		}
	}
	for _, root := range d.roots {
		walk(root, root, 1)
	}
	return d, v, nil
}

func safeName(name string) string {
	if safe := fileName(name, 80); safe != "" {
		return safe
	}
	return "Folder"
}

// namedSo is whether a folder on disk is called what the page calls it, or that with a number, as a second of one name is.
func namedSo(base, safe string) bool {
	rest, numbered := strings.CutPrefix(base, safe+" ")
	return base == safe || numbered && rest != "" && strings.Trim(rest, "0123456789") == ""
}

// chain is a page folder and the folders it is in, the outermost first. False if one of them is gone from the page.
func (d onDisk) chain(id string) ([]projects.ShownFolder, bool) {
	var list []projects.ShownFolder
	for ; id != ""; id = d.folders[id].In {
		f, ok := d.folders[id]
		if !ok || len(list) >= shoots.Deepest-1 {
			return nil, false
		}
		list = append([]projects.ShownFolder{f}, list...)
	}
	return list, true
}

// dirOf is the folder on disk, in one listed folder, that a page folder is or would be. With make, it is made, with
// the folders above it. A folder already on disk is taken as it is: follow puts those right first.
func (d onDisk) dirOf(root, id string, make bool) (string, bool) {
	list, ok := d.chain(id)
	if !ok {
		return "", false
	}
	dir := root
	for _, f := range list {
		at, there := d.plain[key(root, f.ID)]
		if !there {
			at = freeIn(dir, safeName(f.Name))
			if make {
				note, _ := json.MarshalIndent(map[string]any{"format": "folder", "version": 1, "id": f.ID, "name": f.Name}, "", "  ")
				if err := os.MkdirAll(at, 0o755); err != nil {
					return "", false
				}
				if err := os.WriteFile(filepath.Join(at, folderNote), note, 0o644); err != nil {
					return "", false
				}
				d.plain[key(root, f.ID)], d.made[at] = at, true
			}
		}
		dir = at
	}
	return dir, true
}

// moved has what is known of the disk follow a folder that was just moved.
func (d onDisk) moved(from, to string) {
	for k, path := range d.plain {
		if now, in := disk.Under(path, from, to); in {
			d.plain[k] = now
		}
	}
	for path := range d.made {
		if now, in := disk.Under(path, from, to); in && now != path {
			delete(d.made, path)
			d.made[now] = true
		}
	}
}

// followNow moves what isn't where the page has it. It gives what had the files open, if they couldn't all follow, and
// what else couldn't be moved.
func (h *Hub) followNow(ctx context.Context) (held string, failed []string) {
	d, v, err := h.lookOnDisk()
	if err != nil {
		return "", []string{err.Error()}
	}
	move := func(from, to string) bool {
		if _, err := h.moveOnDisk(ctx, from, to); err != nil {
			var by Held
			if errors.As(err, &by) {
				held = by.By
			} else {
				log.Printf("folders: %s stays where it is: %v", from, err)
				failed = append(failed, filepath.Base(from)+": "+err.Error())
			}
			return false
		}
		d.moved(from, to)
		return true
	}

	// The page's folders that are on disk: the outermost first, so that what is in one goes with it
	type known struct {
		root string
		f    projects.ShownFolder
		deep int
	}
	var list []known
	for k := range d.plain {
		root, id, _ := strings.Cut(k, "\x00")
		if chain, ok := d.chain(id); ok {
			list = append(list, known{root, d.folders[id], len(chain)})
		}
	}
	slices.SortFunc(list, func(a, b known) int {
		if a.deep != b.deep {
			return a.deep - b.deep
		}
		return strings.Compare(a.root+a.f.ID, b.root+b.f.ID)
	})
	for _, k := range list {
		at := d.plain[key(k.root, k.f.ID)]
		parent, ok := d.dirOf(k.root, k.f.In, true)
		if !ok && k.f.In != "" {
			continue
		}
		if k.f.In == "" {
			parent = k.root
		}
		safe := safeName(k.f.Name)
		if filepath.Dir(at) == parent && namedSo(filepath.Base(at), safe) {
			continue
		}
		to := freeIn(parent, safe)
		if filepath.Dir(at) == parent && strings.EqualFold(filepath.Base(at), safe) {
			to = filepath.Join(parent, safe) // only its capitals changed
		}
		if !move(at, to) && held != "" {
			return held, failed
		}
	}

	// Then each project, into the folder the page has it in
	for _, p := range shoots.ProjectFolders(d.roots) {
		i := slices.IndexFunc(v.Projects, func(s projects.Shown) bool { return s.ID == p.ID })
		root := listedIn(d.roots, p.Folder)
		if i < 0 || root == "" {
			continue
		}
		parent := root
		if in := v.Projects[i].In; in != "" {
			var ok bool
			if parent, ok = d.dirOf(root, in, true); !ok {
				continue
			}
		} else if !d.made[filepath.Dir(p.Folder)] {
			continue // at the top already, or in a folder somebody made by hand: left alone
		}
		if filepath.Dir(p.Folder) == parent {
			continue
		}
		if !move(p.Folder, freeIn(parent, filepath.Base(p.Folder))) && held != "" {
			return held, failed
		}
	}
	return held, failed
}

// folderOnDisk is a page folder's own folder on this machine, made if it has none yet.
func (h *Hub) folderOnDisk(id string) (string, error) {
	place := h.projectsPlace()
	if place == "" {
		return "", problem(http.StatusConflict, "There's nowhere to keep the folder yet. Choose a place in Settings, under Storage.")
	}
	h.folderMu.Lock()
	defer h.folderMu.Unlock()
	d, _, err := h.lookOnDisk()
	if err != nil {
		return "", err
	}
	if _, ok := d.folders[id]; !ok {
		return "", problem(http.StatusNotFound, "That folder isn't there any more.")
	}
	dir, ok := d.dirOf(place, id, true)
	if !ok {
		return "", problem(http.StatusConflict, "The folder couldn't be made in %s.", place)
	}
	return dir, nil
}

func (h *Hub) folderOnDiskRoutes(mux *http.ServeMux) {
	// Try now: have the files follow at once, for whoever has just closed Premiere
	mux.HandleFunc("POST /api/folders/follow", func(w http.ResponseWriter, r *http.Request) {
		h.followSoon()
		answer(w, struct{}{}, nil)
	})
	// Show a folder's folder, on the machine it is on
	mux.HandleFunc("POST /api/folders/{id}/folder", func(w http.ResponseWriter, r *http.Request) {
		if !h.showsFolders(r) {
			answer(w, nil, problem(http.StatusConflict, "That only opens on the machine the folder is on."))
			return
		}
		folder, err := h.folderOnDisk(r.PathValue("id"))
		if err != nil {
			answer(w, nil, err)
			return
		}
		v, err := h.showFolder(folder)
		h.followSoon()
		answer(w, v, err)
	})
}
