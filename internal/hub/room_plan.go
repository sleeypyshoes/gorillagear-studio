package hub

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// What an AI is told of the 3D room that a room on the Room page is: the furniture in it, and its plan, which is every light, camera and
// person that was put in it in the builder. Which real one each is, is kept by Multicam (match). web/room/shoot.js says the same to the page,
// and calls the pieces of the plan by the same keys.

const mostPlanned = 80 // as many as the page takes

// roomPiece is what is read of a piece of sandbox.js. Its turn 0 faces the front, which in Multicam is a yaw of 180.
type roomPiece struct {
	Kind    string  `json:"kind"`
	Name    string  `json:"name"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Z       float64 `json:"z"`
	W       float64 `json:"w"`
	D       float64 `json:"d"`
	H       float64 `json:"h"` // a camera's or a light's: how high its lens or lamp is above z
	Turn    float64 `json:"turn"`
	Tilt    float64 `json:"tilt"`
	Lens    float64 `json:"lens"`
	Mount   string  `json:"mount"`
	Base    string  `json:"base"`
	Slider  string  `json:"slider"`
	Gimbal  string  `json:"gimbal"`
	Hire    string  `json:"hire"`
	Type    string  `json:"type"`
	Stand   string  `json:"stand"`
	Spread  float64 `json:"spread"`
	Power   float64 `json:"power"`
	Colour  string  `json:"colour"`
	On      *bool   `json:"on"`
	Pose    string  `json:"pose"`
	planned string  // its key in the plan. Empty for furniture
}

func (p roomPiece) yaw() float64 { return math.Mod(math.Mod(math.Round(p.Turn)+180, 360)+360, 360) }

func (p roomPiece) standsOn() string {
	switch {
	case p.Base == "none":
		return "nothing of its own: it is set down on something"
	case p.Kind == "light":
		return p.Stand
	case p.Slider != "" && p.Gimbal != "":
		return "a gimbal on a slider"
	}
	return p.Mount
}

// roomModel is the 3D room a model in Multicam means, or nil when there is none by that name any more.
func (h *Hub) roomModel(id string) (name string, pieces []roomPiece, err error) {
	var kept json.RawMessage
	if id == "studio" {
		name = "The example studio"
		kept, _ = webFiles.ReadFile("web/room/studio/studio.json")
	} else {
		file := "now"
		if id != "now" {
			if !setupID.MatchString(id) {
				return "", nil, nil
			}
			file = setupFile(id)
		}
		h.rooms.mu.Lock()
		k, err := h.readRoom(file)
		h.rooms.mu.Unlock()
		if err != nil || k == nil {
			return "", nil, err
		}
		name, kept = k.Name, k.Room
		if id == "now" {
			name = "The room open in the 3D room builder"
		}
	}
	var room struct {
		Pieces []json.RawMessage `json:"pieces"`
	}
	if err := json.Unmarshal(kept, &room); err != nil {
		return "", nil, err
	}
	keys := map[string]bool{}
	for _, raw := range room.Pieces[:min(len(room.Pieces), mostPlanned)] {
		var p roomPiece
		if json.Unmarshal(raw, &p) != nil || p.Kind == "" {
			continue
		}
		if p.Kind == "camera" || p.Kind == "light" || p.Kind == "person" {
			p.planned = p.Kind + ":" + p.Name
			for n := 2; keys[p.planned]; n++ {
				p.planned = fmt.Sprintf("%s:%s %d", p.Kind, p.Name, n)
			}
			keys[p.planned] = true
		}
		pieces = append(pieces, p)
	}
	return name, pieces, nil
}

// roomShown is the room the Room page shows, of what Multicam said.
func roomShown(rooms []object, now string) object {
	for _, r := range rooms {
		if r["id"] == now {
			return r
		}
	}
	return object{}
}

func metres(v float64) float64 { return math.Round(v*100) / 100 }

// roomTold is the 3D room of the room shown now, in Multicam's terms.
func (h *Hub) roomTold(room object, things []object) any {
	id, _ := room["model"].(string)
	if id == "" {
		return nil
	}
	name, pieces, err := h.roomModel(id)
	if err != nil {
		return object{"problem": "The 3D room can't be read."}
	}
	if name == "" && pieces == nil {
		return object{"problem": "The 3D room was deleted in the builder. The person can pick another on the Room page."}
	}
	match, _ := room["match"].(map[string]any)
	furniture, plan := []object{}, []object{}
	for _, p := range pieces {
		if p.planned == "" {
			furniture = append(furniture, object{"kind": p.Kind, "name": p.Name, "x": metres(p.X), "y": metres(p.Y), "z": metres(p.Z), "width": metres(p.W), "depth": metres(p.D), "height": metres(p.H), "faces": p.yaw()})
			continue
		}
		one := object{"planned": p.planned, "x": metres(p.X), "y": metres(p.Y), "yaw": p.yaw()}
		switch p.Kind {
		case "camera":
			one["z"], one["tilt"], one["lens_mm"], one["stands_on"] = metres(p.Z+p.H), math.Round(p.Tilt), p.Lens, p.standsOn()
		case "light":
			one["z"], one["tilt"], one["type"], one["stands_on"], one["spread"] = metres(p.Z+p.H), math.Round(p.Tilt), p.Type, p.standsOn(), p.Spread
			one["on"], one["brightness"], one["colour"] = p.On == nil || *p.On, p.Power, p.Colour
		default:
			one["sits"] = p.Pose == "sit"
		}
		switch real, said := match[p.planned].(string); {
		case !said:
			one["real"] = "not said yet"
		case real == "":
			one["real"] = "not here today"
		default:
			one["real"] = real
			for _, t := range things {
				x, okX := t["x"].(float64)
				y, okY := t["y"].(float64)
				if t["id"] == real && t["placed"] != false && t["room"] == room["id"] && okX && okY {
					one["off_by"] = metres(math.Hypot(x-p.X, y-p.Y))
				}
			}
		}
		plan = append(plan, one)
	}
	return object{"name": name, "furniture": furniture, "plan": plan}
}

// matched joins what is said now of which real thing is which with what was said before.
func (a asker) matched(ctx context.Context, some []object) (object, error) {
	var got struct {
		Rooms []object `json:"rooms"`
		Now   string   `json:"now"`
	}
	if err := a.app(ctx, cameras, "GET", "/api/room", nil, &got); err != nil {
		return nil, err
	}
	room := roomShown(got.Rooms, got.Now)
	id, _ := room["model"].(string)
	_, pieces, err := a.roomModel(id)
	if err != nil {
		return nil, err
	}
	match := object{}
	was, _ := room["match"].(map[string]any)
	for k, v := range was {
		match[k] = v
	}
	for _, m := range some {
		planned, _ := m["planned"].(string)
		thing, ok := m["thing"].(string)
		if !ok || !slices.ContainsFunc(pieces, func(p roomPiece) bool { return p.planned != "" && p.planned == planned }) {
			return nil, mcp.Refusal("Give each match its planned, as studio_room has it in the plan of the 3D room, and the id of the real thing. An empty thing means it isn't here today.")
		}
		for k, v := range match { // one real thing is one thing in the plan
			if thing != "" && v == thing {
				delete(match, k)
			}
		}
		match[planned] = thing
	}
	return object{"id": got.Now, "match": match}, nil
}

// ---- What a planned camera would see. Only the page can draw it, and does when somebody lines a camera up. It is kept until Studio closes
// or the room changes.

const mostShots = 20

type roomShot struct {
	model, key string
	jpeg       []byte
}

func (h *Hub) keepShot(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Model   string `json:"model"`
		Key     string `json:"key"`
		Picture string `json:"picture"`
	}
	err := roomBody(r, &ask)
	if err == nil {
		b64, ok := strings.CutPrefix(ask.Picture, "data:image/jpeg;base64,")
		jpeg, bad := base64.StdEncoding.DecodeString(b64)
		if !ok || bad != nil || !strings.HasPrefix(string(jpeg), "\xff\xd8") || len(jpeg) > mostPicture || !strings.HasPrefix(ask.Key, "camera:") || len(ask.Key) > 100 || len(ask.Model) > 40 {
			err = errRoom
		} else {
			h.rooms.mu.Lock()
			defer h.rooms.mu.Unlock()
			h.rooms.forget(func(s roomShot) bool { return s.model == ask.Model && s.key == ask.Key })
			h.rooms.shots = append(h.rooms.shots, roomShot{ask.Model, ask.Key, jpeg})
			h.rooms.shots = h.rooms.shots[max(0, len(h.rooms.shots)-mostShots):]
		}
	}
	answer(w, struct{}{}, err)
}

// forget lets go of shots. The caller holds mu.
func (r *rooms) forget(which func(roomShot) bool) { r.shots = slices.DeleteFunc(r.shots, which) }

func (h *Hub) plannedShot(ctx context.Context, args struct {
	Planned string `json:"planned"`
}) (any, error) {
	var got struct {
		Rooms []object `json:"rooms"`
		Now   string   `json:"now"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/room", nil, &got); err != nil {
		return nil, err
	}
	room := roomShown(got.Rooms, got.Now)
	model, _ := room["model"].(string)
	if model == "" {
		return nil, mcp.Refusal("The room shown now has no 3D room, so nothing was planned in it. The person can pick one on the Room page.")
	}
	_, pieces, err := h.roomModel(model)
	if err != nil {
		return nil, err
	}
	var cams []string
	for _, p := range pieces {
		if p.Kind == "camera" {
			cams = append(cams, p.planned)
		}
	}
	if !slices.Contains(cams, args.Planned) {
		if len(cams) == 0 {
			return nil, mcp.Refusal("No camera was planned in this 3D room.")
		}
		return nil, mcp.Refusal("There is no such planned camera. These are there: " + strings.Join(cams, ", ") + ".")
	}
	h.rooms.mu.Lock()
	defer h.rooms.mu.Unlock()
	for _, s := range h.rooms.shots {
		if s.model == model && s.key == args.Planned {
			match, _ := room["match"].(map[string]any)
			real, _ := match[args.Planned].(string)
			return mcp.Pictures{Text: object{"planned": args.Planned, "real": real, "next": "This is a drawing from the 3D room. look_at_cameras shows what the real camera sees now. Compare what is in the frame and where, not the colours or the detail."},
				Images: []mcp.Image{{Name: args.Planned + ", as planned", Type: "image/jpeg", Data: s.jpeg}}}, nil
		}
	}
	return nil, mcp.Refusal("Its shot hasn't been drawn yet. Ask the person to press Line it up beside that camera, in Set up from your plan on the Room page, then try again.")
}
