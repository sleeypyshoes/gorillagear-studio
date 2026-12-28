package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/meet"
)

// The ordinary link: a guest from anywhere, with nothing to set up. It opens a page on GORILLAGEAR's website that knows
// nothing of this Studio. VDO.Ninja introduces it to the call screen here, and from then on the two browsers talk straight to
// each other: the page's questions to Studio come across to the call screen too, which hands them to /far (web/interview-far.js).
// The link's key is behind its #, which a browser tells no website.

const guestPage = "https://gorillagear.uk/studio/guest/"

func farPage() string {
	if page := os.Getenv("STUDIO_GUEST_PAGE"); page != "" { // for trying a new one
		return page
	}
	return guestPage
}

type farLine struct {
	mu      sync.Mutex
	key     string // the interview this is about
	checked string // as meetingLine's
	up      bool   // the call screen has found VDO.Ninja
	since   time.Time
	told    time.Time
}

// farLink is the link, why nobody can come by it now, and what came of trying it.
func (h *Hub) farLink(v *interview.View) (link, why, checked string) {
	f := &h.far
	f.mu.Lock()
	defer f.mu.Unlock()
	link = farPage() + "#" + v.Key
	if f.key != v.Key {
		f.key, f.checked, f.up, f.told = v.Key, "", false, time.Time{}
		if v.Phase == interview.Invited {
			go h.tryFar(v.Key)
		}
	}
	if !v.Here && time.Since(f.told) < 10*time.Second && !f.up && time.Since(f.since) > 12*time.Second {
		why = "VDO.Ninja isn’t answering, and it’s what introduces your guest to you. Is this machine on the internet? Studio keeps trying."
	}
	return link, why, f.checked
}

func (h *Hub) tryFar(key string) {
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	defer stop()
	said := opens(ctx, farPage())
	h.far.mu.Lock()
	defer h.far.mu.Unlock()
	if h.far.key == key {
		h.far.checked = said
	}
}

// lineIs is said every few seconds by the call screen: whether a guest can find it. It hears what they find it by.
func (h *Hub) lineIs(r *http.Request) (any, error) {
	var a struct {
		Up bool `json:"up"`
	}
	if err := body(r, &a); err != nil {
		return nil, err
	}
	f := &h.far
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.up != a.Up || time.Since(f.told) > 10*time.Second {
		f.since = time.Now()
	}
	f.up, f.told = a.Up, time.Now()
	key := ""
	if v := h.guests.room.Look(); v != nil && v.Way == interview.ByLink {
		if _, open := h.guests.room.Live(); open {
			key = v.Key
		}
	}
	return object{"key": key}, nil
}

// fromFar answers one question of the guest's page that came across to the call screen. It has the guest's side only.
func (h *Hub) fromFar(r *http.Request) (any, error) {
	var a struct {
		Method string `json:"method"`
		Path   string `json:"path"`
		Token  string `json:"token"`
		Body   string `json:"body"`
	}
	if err := body(r, &a); err != nil {
		return nil, err
	}
	v := h.guests.room.Look()
	if v == nil || v.Way != interview.ByLink || a.Method != http.MethodGet && a.Method != http.MethodPost || !strings.HasPrefix(a.Path, "/") {
		return nil, problem(http.StatusConflict, "There’s no interview now.")
	}
	door := &interview.Door{Room: h.guests.room}
	status, _, out, err := meet.Ask(r.Context(), door.Away(interview.ByLink), a.Method, "https://studio.invalid/i/"+v.Key+a.Path, map[string]string{"X-Guest": a.Token, "Content-Type": "application/json"}, a.Body)
	if err != nil || !json.Valid(out) {
		return nil, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	return object{"status": status, "data": json.RawMessage(out)}, nil
}

// ---- The host's cameras in the call

type callCameras struct {
	Cameras []livePicture `json:"cameras"`
	Live    string        `json:"live"`
	Auto    bool          `json:"auto"`
}

// callRoutes are what the call screen asks for, wherever it is open.
func (h *Hub) callRoutes() map[string]func(*http.Request) (any, error) {
	return map[string]func(*http.Request) (any, error){
		"GET /cameras": func(r *http.Request) (any, error) { return h.callCameras(r.Context()), nil },
		"POST /live": func(r *http.Request) (any, error) {
			var a struct {
				Camera string `json:"camera"`
				Auto   *bool  `json:"auto"`
			}
			if err := body(r, &a); err != nil {
				return nil, err
			}
			return struct{}{}, h.callCamera(r.Context(), a.Camera, a.Auto, "interview")
		},
		"POST /far":  h.fromFar,
		"POST /line": h.lineIs,
	}
}

// callCameras are the cameras in Multicam and which of them is live: the one the guest sees.
func (h *Hub) callCameras(ctx context.Context) callCameras {
	out := callCameras{Cameras: h.pictures(ctx)}
	var got struct {
		Switcher struct {
			Auto   bool   `json:"auto"`
			Camera string `json:"camera_id"`
		} `json:"switcher"`
	}
	if len(out.Cameras) > 0 && h.app(ctx, "multicam", "GET", "/api/switcher", nil, &got) == nil {
		out.Live, out.Auto = got.Switcher.Camera, got.Switcher.Auto
	}
	return out
}

// callCamera makes a camera live at once, or has Multicam choose (auto), or leaves that to the person.
func (h *Hub) callCamera(ctx context.Context, camera string, auto *bool, source string) error {
	turn := object{"on": true}
	if auto != nil {
		turn["auto"] = *auto
	}
	err := h.askPart(ctx, "multicam", "POST", "/api/switcher", turn, nil)
	if err == nil && camera != "" {
		err = h.askPart(ctx, "multicam", "POST", "/api/switch", object{"camera_id": camera, "countdown": false, "source": source}, nil)
	}
	if err != nil {
		return problem(http.StatusConflict, "%s", err.Error())
	}
	return nil
}

// inCall says whether a guest sees the live camera now.
func (h *Hub) inCall() bool {
	v := h.guests.room.Look()
	return v != nil && v.Screen && (v.Phase == interview.Talking || v.Phase == interview.Recording)
}
