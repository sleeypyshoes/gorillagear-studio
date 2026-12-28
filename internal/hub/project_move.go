package hub

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/moving"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Taking the projects that are already there to the place where projects are kept. A project's folder is copied, every
// timeline and editing project in the copy is changed to point at the copy, and each of those is checked. Only then does
// the copy take the old folder's place, and the old folder is kept, as it was, in a folder beside where it used to be:
// nothing is ever deleted here. Putting it back is the same two renames the other way.

const (
	movesFile  = "moves.json"
	oldCopies  = ".old copies" // beside the project's old place; a name with a dot is passed over by every app
	movingName = ".moving-"    // the copy while it is made, in the new place
)

// Move is a project whose folder was taken to the new place.
type Move struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	From    string `json:"from"` // where it was
	To      string `json:"to"`   // where it is
	Old     string `json:"old"`  // where the folder it was copied from is kept
	At      int64  `json:"at"`
	Files   int    `json:"files"`
	Bytes   int64  `json:"bytes"`
	Links   int    `json:"links"`   // that were changed and checked
	Already int    `json:"already"` // that pointed at a file that wasn't there before either
}

// Movable is a project whose folder isn't in the place where projects are kept.
type Movable struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Folder string `json:"folder"`
}

// MoveNow is how a move that is running, or the last one, is getting on.
type MoveNow struct {
	Running bool     `json:"running"`
	Name    string   `json:"name,omitempty"` // the project being copied
	Done    int64    `json:"done"`
	Bytes   int64    `json:"bytes"`
	Left    int      `json:"left"`             // projects still to go after this one
	Moved   []string `json:"moved"`            // names, in this run
	Failed  []Failed `json:"failed"`           // and those that stayed where they were
	Closed  []string `json:"closed,omitempty"` // apps that were closed for it
}

// Failed is a project that stayed where it was, and why.
type Failed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// Moves is what the page shows.
type Moves struct {
	Place   string    `json:"place"`
	Waiting []Movable `json:"waiting"`
	Moved   []Move    `json:"moved"`
	Now     MoveNow   `json:"now"`
}

type mover struct {
	mu  sync.Mutex
	now MoveNow
}

// premiereOpen is whether Premiere is running on this machine. It keeps footage open and saves to the path it opened.
var premiereOpen = func() bool {
	switch runtime.GOOS {
	case "windows":
		ask := exec.Command("tasklist", "/FI", "IMAGENAME eq Adobe Premiere Pro.exe", "/NH")
		suite.Quiet(ask) // no black window
		out, _ := ask.Output()
		return strings.Contains(strings.ToLower(string(out)), "adobe premiere pro.exe")
	case "darwin":
		return exec.Command("pgrep", "-f", "Adobe Premiere Pro").Run() == nil
	}
	return false
}

func sameFolder(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func (h *Hub) movesKept() []Move {
	var f struct {
		Moved []Move `json:"moved"`
	}
	if data, err := os.ReadFile(filepath.Join(h.Dir, movesFile)); err == nil {
		json.Unmarshal(data, &f)
	}
	if f.Moved == nil {
		f.Moved = []Move{}
	}
	return f.Moved
}

func (h *Hub) keepMoves(list []Move) error {
	data, err := json.MarshalIndent(map[string]any{"version": 1, "moved": list}, "", " ")
	if err != nil {
		return err
	}
	return suite.WriteFile(filepath.Join(h.Dir, movesFile), data)
}

// moves is what could be moved, what was, and what is going on now.
func (h *Hub) moves() Moves {
	h.mover.mu.Lock()
	now := h.mover.now
	now.Moved, now.Failed = append([]string{}, now.Moved...), append([]Failed{}, now.Failed...)
	h.mover.mu.Unlock()
	v := Moves{Place: suite.ProjectsPlace(h.Dir), Waiting: []Movable{}, Moved: []Move{}, Now: now}
	for _, m := range h.movesKept() {
		if suite.Exists(m.Old) && suite.Exists(m.To) {
			v.Moved = append(v.Moved, m)
		}
	}
	if v.Place == "" {
		return v
	}
	for _, f := range shoots.ProjectFolders(suite.ShootFolders(h.Dir)) {
		if !sameFolder(filepath.Dir(f.Folder), v.Place) {
			v.Waiting = append(v.Waiting, Movable{f.ID, f.Name, f.Folder})
		}
	}
	return v
}

// movesFor is moves for the machine itself, and nothing for another device.
func (h *Hub) movesFor(r *http.Request) *Moves {
	if !isLocal(r) || h.onPhone() {
		return nil
	}
	v := h.moves()
	return &v
}

func folderSize(folder string) (bytes int64) {
	filepath.WalkDir(folder, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				bytes += info.Size()
			}
		}
		return nil
	})
	return bytes
}

// freeName is a name for a folder in a place that nothing there has, capitals apart.
func freeName(place, name string) string {
	taken, _ := os.ReadDir(place)
	now := name
	for n := 2; slices.ContainsFunc(taken, func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), now) }); n++ {
		now = name + " " + strconv.Itoa(n)
	}
	return filepath.Join(place, now)
}

func size(bytes int64) string {
	if bytes >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30))
	}
	return fmt.Sprintf("%d MB", max(1, bytes>>20))
}

// moveOne takes one project's folder to the place where projects are kept. Whatever goes wrong, the folder it had is
// left where it was, as it was.
func (h *Hub) moveOne(ctx context.Context, w Movable, place string, progress func(done int64)) (Move, error) {
	m := Move{ID: w.ID, Name: w.Name, From: w.Folder}
	bytes := folderSize(w.Folder)
	if free, _, err := suite.Space(place); err == nil && free < uint64(bytes)+uint64(bytes)/20+200<<20 {
		return m, fmt.Errorf("There isn't room for a second copy of it in %s: it is %s, and %s is free.", place, size(bytes), size(int64(free)))
	}
	temp := filepath.Join(place, movingName+w.ID)
	if err := os.RemoveAll(temp); err != nil { // a copy that an earlier try began and never finished
		return m, err
	}
	m.To = freeName(place, filepath.Base(w.Folder))
	r, err := moving.Copy(ctx, w.Folder, temp, m.To, progress)
	if err == nil && !r.Good() {
		switch {
		case len(r.Packed) > 0:
			err = fmt.Errorf("The Premiere project %s keeps the old folder's name where it can't be changed safely.", filepath.Base(r.Packed[0]))
		case len(r.Broken) > 0:
			err = fmt.Errorf("%s didn't arrive in the copy.", filepath.Base(r.Broken[0].At))
		default:
			err = fmt.Errorf("%s would still point at the old folder.", filepath.Base(r.Left[0]))
		}
	}
	if err != nil {
		os.RemoveAll(temp)
		return m, err
	}
	m.Files, m.Bytes, m.Links, m.Already = r.Files, r.Bytes, r.Links, len(r.Already)
	// The old folder goes out of the apps' sight first, so that the project is never in two places at once
	kept := filepath.Join(filepath.Dir(w.Folder), oldCopies)
	if err := os.MkdirAll(kept, 0o755); err != nil {
		os.RemoveAll(temp)
		return m, err
	}
	m.Old = freeName(kept, filepath.Base(w.Folder))
	if err := os.Rename(w.Folder, m.Old); err != nil {
		os.RemoveAll(temp)
		return m, errors.New("A program has one of its files open. Close anything that is playing or editing it, and try again.")
	}
	if err := os.Rename(temp, m.To); err != nil {
		os.Rename(m.Old, w.Folder)
		os.RemoveAll(temp)
		return m, err
	}
	m.At = time.Now().UnixMilli()
	h.edits.Moved(m.From, m.To)
	h.running().Moved(m.From, m.To)
	if err := h.keepMoves(append(slices.DeleteFunc(h.movesKept(), func(x Move) bool { return x.ID == m.ID }), m)); err != nil {
		return m, err
	}
	return m, nil
}

// closeForMove closes the apps that keep a project's folder in mind, and says which it closed. It closes none if one
// of them is in the middle of something.
func (h *Hub) closeForMove(ctx context.Context) ([]suite.App, error) {
	h.forgetApps()
	var open []suite.App
	for _, a := range h.Apps(ctx) {
		if a.Running && (a.ID == "piprompter" || a.ID == "anysync") {
			if len(a.Busy) > 0 {
				return nil, problem(http.StatusConflict, "%s is %s. Wait until that's over.", a.Name, a.Busy[0])
			}
			open = append(open, a)
		}
	}
	for _, a := range open {
		if busy, _ := suite.Quit(ctx, a, false, false); busy != "" {
			return nil, problem(http.StatusConflict, "%s is %s. Wait until that's over.", a.Name, busy)
		}
	}
	for range 60 { // they take a moment to let go of their files
		h.forgetApps()
		still := slices.IndexFunc(h.Apps(ctx), func(a suite.App) bool {
			return a.Running && slices.ContainsFunc(open, func(o suite.App) bool { return o.ID == a.ID })
		})
		if still < 0 {
			return open, nil
		}
		time.Sleep(closeWait)
	}
	return open, problem(http.StatusConflict, "%s didn’t close. Close it and try again.", open[0].Name)
}

var closeWait = 250 * time.Millisecond

// startMove begins taking projects to the new place: those named, or every one that isn't there. It answers at once.
func (h *Hub) startMove(ctx context.Context, ids []string) (Moves, error) {
	v := h.moves()
	if v.Place == "" || !suite.Exists(v.Place) {
		return v, problem(http.StatusConflict, "Choose where projects are kept first, in Settings, under Storage.")
	}
	todo := slices.DeleteFunc(slices.Clone(v.Waiting), func(w Movable) bool { return len(ids) > 0 && !slices.Contains(ids, w.ID) })
	if len(todo) == 0 {
		return v, problem(http.StatusConflict, "Every project is already in %s.", v.Place)
	}
	if premiereOpen() {
		return v, problem(http.StatusConflict, "Close Premiere first. It would go on saving to the old folder.")
	}
	h.mover.mu.Lock()
	if h.mover.now.Running {
		h.mover.mu.Unlock()
		return v, problem(http.StatusConflict, "Projects are being moved already.")
	}
	h.mover.now = MoveNow{Running: true, Left: len(todo), Moved: []string{}, Failed: []Failed{}}
	h.mover.mu.Unlock()
	set := func(do func(*MoveNow)) {
		h.mover.mu.Lock()
		do(&h.mover.now)
		h.mover.mu.Unlock()
	}
	stop := func(err error) (Moves, error) {
		set(func(n *MoveNow) { n.Running, n.Left = false, 0 })
		return h.moves(), err
	}
	for _, w := range todo {
		if err := h.inUse(ctx, thing{Kind: "project", ID: w.ID}); err != nil {
			return stop(err)
		}
	}
	go func() {
		ctx := context.Background()
		closed, err := h.closeForMove(ctx)
		set(func(n *MoveNow) {
			for _, a := range closed {
				n.Closed = append(n.Closed, a.Name)
			}
		})
		for i, w := range todo {
			if err != nil { // an app that kept running could go on writing into a folder that has gone
				set(func(n *MoveNow) { n.Failed = append(n.Failed, Failed{w.ID, w.Name, err.Error()}) })
				continue
			}
			bytes := folderSize(w.Folder)
			set(func(n *MoveNow) { n.Name, n.Done, n.Bytes, n.Left = w.Name, 0, bytes, len(todo)-i-1 })
			m, failed := h.moveOne(ctx, w, v.Place, func(done int64) { set(func(n *MoveNow) { n.Done = done }) })
			set(func(n *MoveNow) {
				if failed != nil {
					n.Failed = append(n.Failed, Failed{w.ID, w.Name, failed.Error()})
				} else {
					n.Moved = append(n.Moved, m.Name)
				}
			})
		}
		for _, a := range closed {
			if a.ID == "piprompter" { // it was open, and things wait on it: the rest open when they are asked for
				h.startQuietly(ctx, a)
			}
		}
		h.forgetApps()
		set(func(n *MoveNow) { n.Running, n.Name = false, "" })
	}()
	return h.moves(), nil
}

// putBack has a project's old folder take its place again, and keeps the copy that was made beside the new place.
// What was filmed or edited in the copy since stays in the copy.
func (h *Hub) putBack(ctx context.Context, id string) (Moves, error) {
	kept := h.movesKept()
	i := slices.IndexFunc(kept, func(m Move) bool { return m.ID == id })
	if i < 0 || !suite.Exists(kept[i].Old) {
		return h.moves(), problem(http.StatusNotFound, "Its old folder isn't there any more.")
	}
	m := kept[i]
	h.mover.mu.Lock()
	running := h.mover.now.Running
	h.mover.mu.Unlock()
	switch {
	case running:
		return h.moves(), problem(http.StatusConflict, "Projects are being moved. Wait until that's over.")
	case premiereOpen():
		return h.moves(), problem(http.StatusConflict, "Close Premiere first. It would go on saving to the folder it has open.")
	case suite.Exists(m.From):
		return h.moves(), problem(http.StatusConflict, "There's a folder at %s again, so the old one can't go back there.", m.From)
	}
	if err := h.inUse(ctx, thing{Kind: "project", ID: id}); err != nil {
		return h.moves(), err
	}
	closed, err := h.closeForMove(ctx)
	if err != nil {
		return h.moves(), err
	}
	defer func() {
		for _, a := range closed {
			if a.ID == "piprompter" {
				h.startQuietly(context.Background(), a)
			}
		}
		h.forgetApps()
	}()
	aside := freeName(filepath.Join(filepath.Dir(m.To), oldCopies), filepath.Base(m.To))
	if err := os.MkdirAll(filepath.Dir(aside), 0o755); err != nil {
		return h.moves(), err
	}
	if err := os.Rename(m.To, aside); err != nil {
		return h.moves(), problem(http.StatusConflict, "A program has one of its files open. Close anything that is playing or editing it, and try again.")
	}
	if err := os.Rename(m.Old, m.From); err != nil {
		os.Rename(aside, m.To)
		return h.moves(), err
	}
	h.edits.Moved(m.To, m.From)
	h.running().Moved(m.To, m.From)
	h.keepMoves(slices.Delete(kept, i, i+1))
	h.mover.mu.Lock() // it's no longer one of the projects that have moved
	h.mover.now.Moved = slices.DeleteFunc(h.mover.now.Moved, func(n string) bool { return n == m.Name })
	h.mover.mu.Unlock()
	return h.moves(), nil
}

func (h *Hub) moveRoutes(mux *http.ServeMux) {
	onlyHere := func(w http.ResponseWriter, r *http.Request) bool {
		if !isLocal(r) {
			answer(w, nil, problem(http.StatusForbidden, "Projects are moved on the machine they are on."))
			return false
		}
		return true
	}
	mux.HandleFunc("GET /api/projects/moves", func(w http.ResponseWriter, r *http.Request) {
		if onlyHere(w, r) {
			answer(w, h.moves(), nil)
		}
	})
	mux.HandleFunc("POST /api/projects/move", func(w http.ResponseWriter, r *http.Request) {
		if !onlyHere(w, r) {
			return
		}
		var ask struct {
			Projects []string `json:"projects"`
		}
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&ask)
		v, err := h.startMove(r.Context(), ask.Projects)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/projects/{id}/back", func(w http.ResponseWriter, r *http.Request) {
		if onlyHere(w, r) {
			v, err := h.putBack(r.Context(), r.PathValue("id"))
			answer(w, v, err)
		}
	})
}

func (a asker) moveTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "move_projects", Title: "Move projects to where projects are kept",
			Description: "Take the projects that are still in the prompter's own folder to the place where projects are kept (Videos, GORILLAGEAR Studio unless the person chose another), so their files are easy to find. Each is copied, every timeline and Premiere project in the copy is changed to point at the copy and checked, and only then does the copy take its place. The old folder is kept untouched in a folder called “.old copies” beside where it was, and nothing is deleted. It closes Prompter while it works and opens it again. Premiere must be closed. It answers at once: call it again with no projects, or list_projects, to see how it is getting on. With look true it only says what would move. Use put_project_back to undo one.",
			Input: object{"projects": object{"type": "array", "items": object{"type": "string"}, "description": "The ids of the projects to move, from list_projects. Left out: every one that isn't there yet"},
				"look": yesNo("true: only say which projects would move and where to, and how a move that is running is getting on")}, Do: withArgs(a.moveProjects)},
		{Name: "put_project_back", Title: "Put a moved project back", Required: []string{"project"},
			Description: "Undo move_projects for one project: its old folder, kept as it was, takes its place again, and the copy is kept beside the new place. Anything filmed or edited in the copy since the move stays in the copy, so say that before you do it.",
			Input:       object{"project": text("The project's id")}, Do: withArgs(a.putProjectBack)},
	}
}

func (a asker) moveProjects(ctx context.Context, args struct {
	Projects []string `json:"projects"`
	Look     bool     `json:"look"`
}) (any, error) {
	if a.onPhone() {
		return nil, mcp.Refusal("A phone or tablet keeps its projects where its app can reach them, so there is nothing to move.")
	}
	if now := a.Hub.moves(); args.Look || now.Now.Running {
		return now, nil
	}
	v, err := a.Hub.startMove(ctx, args.Projects)
	if err != nil {
		return nil, plainRefusal(err)
	}
	return v, nil
}

func (a asker) putProjectBack(ctx context.Context, args struct {
	Project string `json:"project"`
}) (any, error) {
	v, err := a.Hub.putBack(ctx, args.Project)
	if err != nil {
		return nil, plainRefusal(err)
	}
	return v, nil
}
