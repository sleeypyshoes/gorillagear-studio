package hub

import (
	"context"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// The devices that join in: Home shows them by name.

// Joined is a phone, tablet or computer that uses this Studio in a browser or the app. Each browser and window on it has cookies of its
// own and so a sign-in of its own, but to a person it is one device.
type Joined struct {
	IDs     []string `json:"ids"` // of every sign-in it has
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Seen    int64    `json:"seen"`
	Address string   `json:"address,omitempty"`
	Studio  bool     `json:"studio"`       // a Studio of its own, linked to this one
	You     bool     `json:"you"`          // the page is open on it
	On      string   `json:"on,omitempty"` // what it has on its screen: shown.go
	Awake   bool     `json:"awake,omitempty"`
	Slept   int64    `json:"slept,omitempty"` // when it was last heard, if it was awake since Studio started
	// how it is, if it says so and is here now
	Power *suite.Power `json:"power,omitempty"`
	Heat  *suite.Heat  `json:"heat,omitempty"`
}

// The names a device has before anyone gave it one. They tell a sort of device, not which.
var sorts = []string{"iphone", "ipad", "android device", "android phone", "android tablet", "windows computer", "mac", "linux computer",
	"steam deck", "chromebook", "computer", "raspberry pi", "phone", "tablet", "another hub", "another device", "a device", ""}

func ownName(name string) bool { return !slices.Contains(sorts, strings.ToLower(name)) }

// sameDevice: two sign-ins from one address are one device, if they are of one kind and nobody gave them different names. So are two
// with the same name of their own, as an address can change. Where that isn't known they stay apart.
func sameDevice(a, b Joined) bool {
	if slices.ContainsFunc(a.IDs, func(id string) bool { return slices.Contains(b.IDs, id) }) {
		return true
	}
	if a.Kind != b.Kind && a.Kind != "" && b.Kind != "" {
		return false
	}
	if ownName(a.Name) && ownName(b.Name) {
		return strings.EqualFold(a.Name, b.Name)
	}
	return a.Address != "" && a.Address == b.Address
}

// asDevices joins the sign-ins of each device, the one last here first.
func asDevices(rows []Joined) []Joined {
	slices.SortStableFunc(rows, func(a, b Joined) int { return int((b.Seen - a.Seen) / 1000) })
	list := []Joined{}
	for _, d := range rows {
		i := slices.IndexFunc(list, func(j Joined) bool { return sameDevice(j, d) })
		if i < 0 {
			list = append(list, d)
			continue
		}
		j := &list[i]
		for _, id := range d.IDs {
			if !slices.Contains(j.IDs, id) {
				j.IDs = append(j.IDs, id)
			}
		}
		if !ownName(j.Name) && ownName(d.Name) {
			j.Name = d.Name
		}
		if j.Kind == "" {
			j.Kind = d.Kind
		}
		if j.Address == "" {
			j.Address = d.Address
		}
		j.Seen, j.Studio, j.You = max(j.Seen, d.Seen), j.Studio || d.Studio, j.You || d.You
	}
	return list
}

const (
	visitsFile = "visits.json"
	mostVisits = 20
	visitsFor  = 30 * 24 * time.Hour
)

// With no PIN nobody signs in, so what those devices call themselves is kept here. It is only for showing.
type visits struct {
	mu sync.Mutex
}

type visitor struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Seen    int64  `json:"seen"`
	Address string `json:"address,omitempty"`
	Named   bool   `json:"named,omitempty"` // by a person, here
}

func (h *Hub) visited() []visitor {
	var list []visitor
	suite.ReadShared(filepath.Join(h.Dir, visitsFile), &struct {
		Devices *[]visitor `json:"devices"`
	}{&list})
	return slices.DeleteFunc(list, func(d visitor) bool { return time.Since(time.UnixMilli(d.Seen)) > visitsFor })
}

func (h *Hub) keepVisits(list []visitor) error {
	return suite.WriteJSON(filepath.Join(h.Dir, visitsFile), map[string]any{"version": 1, "devices": list[:min(len(list), mostVisits)]})
}

func (h *Hub) joined(r *http.Request) []Joined {
	rows := []Joined{}
	if on, _ := suite.PINRequired(h.Dir); !on {
		for _, d := range h.visited() {
			rows = append(rows, Joined{IDs: []string{d.ID}, Name: d.Name, Kind: d.Kind, Seen: d.Seen, Address: d.Address})
		}
		return h.withPages(h.withCondition(asDevices(rows)))
	}
	you := ""
	if r != nil { // an AI asks from no device
		you, _ = suite.DeviceOf(h.Dir, tokenOf(r))
	}
	list, _ := suite.Devices(h.Dir)
	for _, d := range list {
		rows = append(rows, Joined{IDs: []string{d.ID}, Name: d.Name, Kind: d.Kind, Seen: d.Seen, Address: d.Address, Studio: d.Studio, You: you != "" && d.ID == you})
	}
	return h.withPages(h.withCondition(asDevices(rows)))
}

// hello is a device's page saying what it is, once each time it opens. A linked Studio says it too.
func (h *Hub) hello(r *http.Request) error {
	var ask struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Studio bool   `json:"studio"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if isLocal(r) || !h.nearby(r) {
		return nil
	}
	name, kind := called(ask.Name, ask.Kind, r.UserAgent())
	address := from(r).String()
	if on, _ := suite.PINRequired(h.Dir); on {
		return saved(suite.NoteDevice(h.Dir, tokenOf(r), suite.Note{Name: name, Kind: kind, Address: address, Studio: ask.Studio}))
	}
	if ask.Studio {
		return nil
	}
	if !keyShape.MatchString(ask.ID) {
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	h.visits.mu.Lock()
	defer h.visits.mu.Unlock()
	now, list := visitor{ID: ask.ID, Name: name, Kind: kind, Seen: time.Now().UnixMilli(), Address: address}, h.visited()
	if i := slices.IndexFunc(list, func(d visitor) bool { return d.ID == ask.ID }); i >= 0 {
		if list[i].Named {
			now.Name, now.Named = list[i].Name, true
		}
		list = slices.Delete(list, i, i+1)
	}
	return saved(h.keepVisits(append([]visitor{now}, list...)))
}

// sayHello tells another Studio which machine this is, so that its list has this one by name. Once for each time they are linked.
func (h *Hub) sayHello(ctx context.Context, link, token string) {
	if token == "" {
		return
	}
	if _, said := h.saidHello.LoadOrStore(token, true); said {
		return
	}
	if err := askStudio(ctx, link, token, "POST", "/api/hello", map[string]any{"name": h.Machine, "kind": h.asDevice(), "studio": true}, &struct{}{}); err != nil {
		log.Printf("telling the linked machine who this is: %v", err)
		h.saidHello.Delete(token) // another time
	}
}

// asDevice is what this machine is to another one.
func (h *Hub) asDevice() string {
	if h.Kind == suite.Pi {
		return suite.Pi
	}
	return "computer"
}

// changeJoined signs devices out, or gives one another name. Whoever may let a device in may do that too, as in PiPrompter and Multicam.
func (h *Hub) changeJoined(r *http.Request, out bool) error {
	var ask struct {
		IDs  []string `json:"ids"`
		Name string   `json:"name"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !h.mayLetIn(r) {
		return problem(http.StatusForbidden, "Do that on the machine itself, or on a device that's already in.")
	}
	name := ""
	if !out && strings.TrimSpace(ask.Name) != "" {
		name, _ = called(ask.Name, "", "")
	}
	if len(ask.IDs) == 0 || !out && name == "" {
		return problem(http.StatusBadRequest, "Type a name first.")
	}
	if on, _ := suite.PINRequired(h.Dir); on {
		if out {
			return saved(suite.RemoveDevices(h.Dir, ask.IDs))
		}
		return saved(suite.RenameDevice(h.Dir, ask.IDs, name))
	}
	h.visits.mu.Lock()
	defer h.visits.mu.Unlock()
	list := h.visited()
	if out {
		list = slices.DeleteFunc(list, func(d visitor) bool { return slices.Contains(ask.IDs, d.ID) })
	}
	for i := range list {
		if !out && slices.Contains(ask.IDs, list[i].ID) {
			list[i].Name, list[i].Named = name, true
		}
	}
	return saved(h.keepVisits(list))
}

func (h *Hub) joinedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/hello", func(w http.ResponseWriter, r *http.Request) {
		err := h.hello(r)
		if err != nil {
			log.Print(err)
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /api/condition", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.tells(r)) })
	mux.HandleFunc("POST /api/devices/remove", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.changeJoined(r, true)) })
	mux.HandleFunc("POST /api/devices/name", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.changeJoined(r, false)) })
}
