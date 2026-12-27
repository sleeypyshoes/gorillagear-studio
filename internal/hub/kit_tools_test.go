package hub

import (
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIAndTheLights(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "multicam", map[string]string{
		"/api/lights":            `{"lights":[{"id":"k","name":"Key","state":{"on":true},"kit":{"options":{"address":"10.0.0.9"}}}],"looks":[{"id":"l1","name":"Warm"}]}`,
		"/api/scenes":            `{"scenes":[{"id":"s1","name":"Desk"},{"id":"s2","name":"Slide in","places":{"g":{"pan":3}}}]}`,
		"/api/kit":               `{"devices":[{"id":"g","name":"Gimbal","device":"gimbal","options":{"address":"10.0.0.8"}}],"moves":[{"id":"m1","name":"Push"}]}`,
		"/api/lights/k/state":    `{}`,
		"/api/lights/all":        `{}`,
		"/api/looks/l1/use":      `{}`,
		"/api/scenes/s1/go":      `{}`,
		"/api/kit/stop":          `{}`,
		"/api/switch":            `{}`,
		"/api/mark":              `{}`,
		"/api/cameras/a/setting": `{"note":"Nearest supported: 4500K"}`,
	})
	said, ok := use(t, h, key, "studio_kit", `{}`)
	if !ok || !strings.Contains(said, "Warm") || !strings.Contains(said, "Desk") || !strings.Contains(said, "Gimbal") || strings.Contains(said, "10.0.0") {
		t.Fatal("what there is, with no addresses:", said)
	}
	for name, args := range map[string]string{"go_to_scene": `{"scene":"s1"}`, "stop_moving": `{}`, "switch_camera": `{"camera":"a"}`, "mark_moment": `{}`} {
		if said, ok := use(t, h, key, name, args); !ok {
			t.Error(name, said)
		}
	}
	for name, args := range map[string]string{"go_to_scene": `{"scene":"s2"}`, "play_move": `{"move":"m1"}`} {
		if said, ok := use(t, h, key, name, args); !ok || !strings.Contains(said, "waiting") || !strings.Contains(said, "request") {
			t.Error("real kit moves only after a yes:", name, said)
		}
	}
	if all := strings.Join(*asked, " "); strings.Contains(all, "/s2/go") || strings.Contains(all, "/play") {
		t.Error(all)
	}
	for _, args := range []string{`{"light":"k","kelvin":4500}`, `{"on":false}`, `{"look":"l1"}`} {
		if said, ok := use(t, h, key, "set_lights", args); !ok {
			t.Error(args, said)
		}
	}
	for _, args := range []string{`{}`, `{"brightness":20}`, `{"light":"k"}`, `{"look":"l1","on":true}`} {
		if said, ok := use(t, h, key, "set_lights", args); ok {
			t.Error("not clear enough to do:", args, said)
		}
	}
	if said, _ := use(t, h, key, "set_camera", `{"camera":"a","setting":"wb","value":"4600"}`); !strings.Contains(said, "4500K") {
		t.Error("what the camera really took:", said)
	}
	if said, ok := use(t, h, key, "save_setup", `{"name":"Evening","as":"film"}`); ok {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "switch_camera", `{}`); ok {
		t.Error(said)
	}
}
