package hub

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The 3D room builder's rooms, kept by Studio, so that every device that opens this Studio has the same ones: the room that is open in the
// builder now, and the saved set-ups, each of which holds a whole room. What a room is made of is the page's business (web/room/sandbox.js):
// Studio keeps it as it comes.

const (
	mostRoom   = 1 << 20 // bytes. The most pieces a room can have come to about 40 KB
	mostSetups = 300
	mostName   = 40
)

var (
	setupID = regexp.MustCompile(`^[a-z0-9]{1,40}$`)
	errRoom = problem(http.StatusBadRequest, "That room wasn't understood.")
)

type keptRoom struct {
	Version int             `json:"version"`
	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name,omitempty"`
	At      int64           `json:"at"`
	Page    string          `json:"page,omitempty"` // the visit that saved it
	Room    json.RawMessage `json:"room"`
}

type rooms struct {
	mu    sync.Mutex
	shots []roomShot // room_plan.go
	// What an AI asked the open Room page to draw, when that page last asked, when it last drew, and what the AI thinks stands elsewhere
	wanted, seen, drawn time.Time
	hints               []object
}

func (h *Hub) roomFile(name string) string { return filepath.Join(h.Dir, "rooms", name+".json") }

func setupFile(id string) string { return "setup-" + id }

func (h *Hub) readRoom(name string) (*keptRoom, error) {
	var k keptRoom
	err := suite.ReadShared(h.roomFile(name), &k)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && (k.Version != 1 || !isRoom(k.Room)) {
		err = errors.New("is not a room")
	}
	return &k, err
}

func isRoom(v json.RawMessage) bool {
	var r struct {
		Pieces []json.RawMessage `json:"pieces"`
	}
	return json.Unmarshal(v, &r) == nil && r.Pieces != nil
}

// listedRooms leaves out a set-up that can't be read, and says how many. The open room is never left out quietly: the page would take that
// for a Studio with no room yet, and save over it.
func (h *Hub) listedRooms() (now *keptRoom, setups []keptRoom, damaged int, err error) {
	if now, err = h.readRoom("now"); err != nil {
		return nil, nil, 0, problem(http.StatusInternalServerError, "The room that was open can't be read.")
	}
	kept := h.listedSetups()
	return now, kept.good, kept.damaged, nil
}

type setupsKept struct {
	good    []keptRoom
	damaged int
}

func (h *Hub) listedSetups() setupsKept {
	kept := setupsKept{good: []keptRoom{}}
	paths, _ := filepath.Glob(h.roomFile(setupFile("*")))
	for _, p := range paths {
		id := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), setupFile("")), ".json")
		k, err := h.readRoom(setupFile(id))
		if err != nil || k == nil || k.ID != id {
			kept.damaged++
			continue
		}
		kept.good = append(kept.good, *k)
	}
	slices.SortFunc(kept.good, func(a, b keptRoom) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return kept
}

func (h *Hub) keepRoomSetup(id, name string, room json.RawMessage) (int64, error) {
	name = strings.Join(strings.Fields(name), " ")
	if n := len([]rune(name)); !setupID.MatchString(id) || n == 0 || n > mostName || !isRoom(room) {
		return 0, errRoom
	}
	h.rooms.mu.Lock()
	defer h.rooms.mu.Unlock()
	is, _ := h.readRoom(setupFile(id)) // a damaged one may be replaced
	if paths, _ := filepath.Glob(h.roomFile(setupFile("*"))); is == nil && len(paths) >= mostSetups {
		return 0, problem(http.StatusConflict, "There are %d set-ups already. Delete one first.", mostSetups)
	}
	return h.keepRoom(setupFile(id), keptRoom{ID: id, Name: name, Room: room}, is)
}

// removeSetup takes it from every device at once, so its file is put aside, in rooms/deleted.
func (h *Hub) removeSetup(id string) error {
	if !setupID.MatchString(id) {
		return errRoom
	}
	h.rooms.mu.Lock()
	defer h.rooms.mu.Unlock()
	aside := h.roomFile(filepath.Join("deleted", setupFile(id)))
	err := os.MkdirAll(filepath.Dir(aside), 0o755)
	if err == nil {
		err = os.Rename(h.roomFile(setupFile(id)), aside)
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = nil // another device was first
	}
	return err
}

func (h *Hub) keepRoom(name string, k keptRoom, was *keptRoom) (int64, error) {
	k.Version, k.At = 1, time.Now().UnixMilli()
	if was != nil {
		k.At = max(k.At, was.At+1)
	}
	h.rooms.forget(func(s roomShot) bool { return s.model == cmp.Or(k.ID, name) }) // they are of the room as it was
	return k.At, suite.WriteJSON(h.roomFile(name), k)
}

func (h *Hub) roomRoutes(mux *http.ServeMux) {
	const at = "/api/rooms"
	mux.HandleFunc("GET "+at, func(w http.ResponseWriter, r *http.Request) {
		h.rooms.mu.Lock()
		defer h.rooms.mu.Unlock()
		now, setups, damaged, err := h.listedRooms()
		answer(w, object{"now": now, "setups": setups, "damaged": damaged}, err)
	})
	// {room, was, page}: the room that is open. was is when the page last knew it to be saved. If another visit has saved one since,
	// neither is lost: this is refused, and the page keeps its own as a set-up.
	mux.HandleFunc("POST "+at+"/now", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			keptRoom
			Was int64 `json:"was"`
		}
		saved, err := int64(0), roomBody(r, &ask)
		if err == nil && !isRoom(ask.Room) {
			err = errRoom
		}
		if err == nil {
			h.rooms.mu.Lock()
			defer h.rooms.mu.Unlock()
			var is *keptRoom
			if is, err = h.readRoom("now"); err == nil {
				if is != nil && is.At != ask.Was && (ask.Page == "" || is.Page != ask.Page) {
					err = problem(http.StatusConflict, "This room was changed on another device.")
				} else {
					saved, err = h.keepRoom("now", keptRoom{Page: ask.Page, Room: ask.Room}, is)
				}
			}
		}
		answer(w, object{"at": saved}, err)
	})
	mux.HandleFunc("POST "+at+"/shots", h.keepShot)
	mux.HandleFunc("GET "+at+"/wanted", h.roomWanted)
	mux.HandleFunc("POST "+at+"/wanted", h.roomDrawn)
	mux.HandleFunc("POST "+at+"/setups/{id}", func(w http.ResponseWriter, r *http.Request) {
		var ask keptRoom
		saved, err := int64(0), roomBody(r, &ask)
		if err == nil {
			saved, err = h.keepRoomSetup(r.PathValue("id"), ask.Name, ask.Room)
		}
		answer(w, object{"at": saved}, err)
	})
	mux.HandleFunc("POST "+at+"/setups/{id}/remove", func(w http.ResponseWriter, r *http.Request) {
		answer(w, struct{}{}, h.removeSetup(r.PathValue("id")))
	})
}

func roomBody(r *http.Request, v any) error {
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, mostRoom)).Decode(v) != nil {
		return errRoom
	}
	return nil
}
