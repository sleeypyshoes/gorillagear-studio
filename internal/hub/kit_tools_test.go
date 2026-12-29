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

func TestAnAIAndTheEffectsOfTheLights(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "multicam", map[string]string{
		"/api/lights":            `{"lights":[{"id":"k","name":"Shelf","strip":{"first":1,"last":81,"url":"http://10.0.0.9"}},{"id":"t","name":"Tube","effects":true}],"looks":[],"animation":{"motion":"glow"},"animations":[{"id":"a1","name":"Shelf glow","motion":"glow","frames":[]}],"pictures":29.5,"places":{"k":[0,0,1,0]},"back":2}`,
		"/api/scenes":            `{"scenes":[]}`,
		"/api/kit":               `{}`,
		"/api/lights/k/effects":  `{"effects":[{"name":"Candle"}]}`,
		"/api/lights/k/state":    `{}`,
		"/api/lights/k/strip":    `{}`,
		"/api/lights/animate":    `{}`,
		"/api/lights/still":      `{}`,
		"/api/lights/back":       `{}`,
		"/api/lights/places":     `{}`,
		"/api/animations":        `{"id":"a2"}`,
		"/api/animations/a1/use": `{}`,
		"/api/looks/l1/use":      `{}`,
		"/api/lights/cue":        `{}`,
	})
	said, ok := use(t, h, key, "studio_kit", `{}`)
	if !ok || !strings.Contains(said, "Shelf glow") || !strings.Contains(said, "81") || !strings.Contains(said, "can_put_back") || !strings.Contains(said, "29.5") || !strings.Contains(said, `effects`) {
		t.Fatal(said)
	}
	for _, x := range []struct{ tool, args, want string }{ // what only looks isn't in asked
		{"light_effects", `{"light":"k"}`, ``},
		{"set_lights", `{"light":"k","effect":"Candle","speed":20,"colours":["#ff8800"],"reverse":false,"more":{"c1":40}}`, `/api/lights/k/state {"effect":{"c1":40,"colours":["#ff8800"],"name":"Candle","reverse":false,"speed":20}}`},
		{"animate_lights", `{"motion":"glow","seconds":30}`, `/api/lights/animate {"motion":"glow","seconds":30}`},
		{"animate_lights", `{"motion":"glow","both":true,"colours":["#8800ff","#ff3399"]}`, `/api/lights/animate {"both":true,"colours":["#8800ff","#ff3399"],"motion":"glow"}`},
		{"set_lights", `{"look":"l1"}`, `/api/looks/l1/use `},
		{"set_lights", `{"look":"l1","seconds":4}`, `/api/looks/l1/use {"seconds":4}`},
		{"set_lights", `{"flash":true}`, `/api/lights/cue {"flash":true}`},
		{"animate_lights", `{"change":true,"colours":[]}`, `/api/lights/animate {"change":true,"colours":[]}`},
		{"animate_lights", `{"motion":"frames","frames":[{"seconds":4,"lights":{"*":["#ff8800"]}}]}`, `"frames":[{"lights":{"*":["#ff8800"]},"seconds":4}]`},
		{"animate_lights", `{"saved":"a1"}`, `/api/animations/a1/use `},
		{"animate_lights", `{"stop":true}`, `/api/lights/still `},
		{"save_animation", `{"name":"Evening"}`, `/api/animations {"name":"Evening","replace":false}`},
		{"arrange_lights", `{"light":"k","place":[0,0.2,0.6,0.2]}`, `/api/lights/places {"k":[0,0.2,0.6,0.2]}`},
		{"arrange_lights", `{"light":"k","first_led":1,"last_led":80}`, `/api/lights/k/strip {"first":1,"last":80}`},
		{"lights_back", `{}`, `/api/lights/back `},
	} {
		*asked = nil
		if said, ok := use(t, h, key, x.tool, x.args); !ok || !strings.Contains(strings.Join(*asked, "\n"), x.want) {
			t.Error(x.tool, x.args, said, *asked)
		}
	}
	for tool, all := range map[string][]string{
		"set_lights":     {`{"effect":"Candle"}`, `{"light":"k","more":{"on":true}}`, `{"flash":true,"light":"k"}`, `{"seconds":3}`, `{"light":"k","on":true,"seconds":3}`},
		"animate_lights": {`{}`, `{"seconds":3}`, `{"stop":true,"motion":"glow"}`, `{"saved":"a1","seconds":3}`},
		"arrange_lights": {`{"light":"k"}`, `{"light":"k","first_led":4}`},
	} {
		for _, args := range all {
			if said, ok := use(t, h, key, tool, args); ok {
				t.Error("not clear enough to do:", tool, args, said)
			}
		}
	}
}

func TestAnAIAndTheBlinds(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.Do), connectAI(t, h, connect.Look)
	asked := pretendApp(t, h, "multicam", map[string]string{
		"/api/lights":       `{"lights":[],"air":[{"id":"b1","name":"Window blind","kind":"blind","state":{"open":40},"can":{"position":true},"entity":"cover.secret"},{"id":"f1","name":"Fan","kind":"fan","state":{"on":false}}]}`,
		"/api/air/b1/state": `{}`,
		"/api/air/f1/state": `{}`,
		"/api/looks":        `{"id":"l9"}`,
	})
	if said, ok := use(t, h, looker, "studio_kit", `{}`); !ok || !strings.Contains(said, "Window blind") || strings.Contains(said, "cover.secret") {
		t.Fatal(said)
	}
	if said, ok := use(t, h, looker, "set_blinds_and_air", `{"device":"b1","open":0}`); ok {
		t.Error("one that may only look moved a blind:", said)
	}
	for args, want := range map[string]string{
		`{"device":"b1","open":25}`:               `/api/air/b1/state {"open":25}`,
		`{"device":" window BLIND ","stop":true}`: `/api/air/b1/state {"stop":true}`,
		`{"device":"Fan","on":true,"speed":50}`:   `/api/air/f1/state {"on":true,"speed":50}`,
		`{"device":"f1","on":false}`:              `/api/air/f1/state {"on":false}`,
	} {
		*asked = nil
		if said, ok := use(t, h, key, "set_blinds_and_air", args); !ok || !strings.Contains(strings.Join(*asked, "\n"), want) {
			t.Error(args, said, *asked)
		}
	}
	for args, why := range map[string]string{`{"device":"Garage door","open":100}`: "Window blind, Fan", `{"device":"b1"}`: "Say what to set", `{"device":"b1","stop":true,"open":5}`: "Say what to set"} {
		*asked = nil
		if said, ok := use(t, h, key, "set_blinds_and_air", args); ok || !strings.Contains(said, why) || strings.Contains(strings.Join(*asked, "\n"), "/state") {
			t.Error(args, said, *asked)
		}
	}
	*asked = nil
	if said, ok := use(t, h, key, "save_setup", `{"name":"Evening","as":"look","with":["b1"]}`); !ok || !strings.Contains(strings.Join(*asked, "\n"), `/api/looks {"air":["b1"],"name":"Evening"}`) {
		t.Error(said, *asked)
	}
}

func TestAnAIAndTheMapOfTheRoom(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.Do), connectAI(t, h, connect.Look)
	asked := pretendApp(t, h, "multicam", map[string]string{
		"/api/lights/all":       `{}`,
		"/api/lights/k/state":   `{}`,
		"/api/looks/l1/use":     `{}`,
		"/api/room":             `{"rooms":[{"id":"r","name":"Studio","w":5,"d":4,"h":2.4}],"now":"r","groups":[],"things":[{"id":"k","name":"Key","kind":"light","x":1,"y":3,"says":"Lights the presenter from the front"}],"back":1,"made":["n1"],"areas":[{"id":"a1","name":"Table"},{"id":"a2","name":"Bench","scene":"s1"},{"id":"a3","name":"Desk","scene":"s2"}],"at":"a1"}`,
		"/api/scenes":           `{"scenes":[{"id":"s1","places":{"g":{}}},{"id":"s2"}]}`,
		"/api/room/areas/a1/go": `{"ok":true,"name":"Table","on":["Key"]}`,
		"/api/room/areas/a3/go": `{"ok":true,"name":"Desk"}`,
		"/api/room/back":        `{}`,
	})
	if said, ok := use(t, h, looker, "studio_room", `{}`); !ok || !strings.Contains(said, "from the front") || !strings.Contains(said, `"shown_now":"r"`) {
		t.Fatal(said)
	}
	if said, ok := use(t, h, looker, "arrange_room", `{"back":true}`); ok {
		t.Error("one that may only look changed the map:", said)
	}
	for args, want := range map[string]string{
		`{"things":[{"thing":"k","x":1.5,"y":3,"point_at":"me"},{"thing":"c","worn_by":"me","on_the_map":false}]}`: `/api/room {"things":{"c":{"shown":false,"worn":"me"},"k":{"point_at":"me","x":1.5,"y":3}}}`,
		`{"things":[{"thing":"s","length":2,"drawn_as":"lamp"}]}`:                                                  `/api/room {"things":{"s":{"len":2,"pic":"lamp"}}}`,
		`{"things":[{"thing":"c","worn_by":""}]}`:                                                                  `/api/room {"things":{"c":{"worn":""}}}`,
		`{"add":{"room":"Garage"},"room":{"w":6,"d":5}}`:                                                           `/api/room {"add":{"room":"Garage"},"room":{"d":5,"w":6}}`,
		`{"show_room":"r","order":["k"],"remove":"p","group":{"id":"lights","name":"Lamps"}}`:                      `/api/room {"group":{"id":"lights","name":"Lamps"},"now":"r","order":["k"],"remove":"p"}`,
		`{"add":{"area":"Sofa"}}`:                                                                                  `/api/room {"add":{"area":"Sofa"}}`,
		`{"area":{"id":"a1","x":2,"look":"l1"}}`:                                                                   `/api/room {"area":{"id":"a1","look":"l1","x":2}}`,
		`{"back":true}`:                                                                                            `/api/room/back {}`,
	} {
		*asked = nil
		if said, ok := use(t, h, key, "arrange_room", args); !ok || !strings.Contains(strings.Join(*asked, "\n"), want) {
			t.Error(args, said, *asked)
		}
	}
	for area, want := range map[string]string{"a1": "/api/room/areas/a1/go", " table ": "/api/room/areas/a1/go", "Desk": "/api/room/areas/a3/go"} {
		*asked = nil
		if said, ok := use(t, h, key, "go_to_area", `{"area":"`+area+`"}`); !ok || !strings.Contains(strings.Join(*asked, "\n"), want) {
			t.Error(area, said, *asked)
		}
	}
	for area, why := range map[string]string{"Bench": "go_to_scene with s1", "Attic": "Table, Bench, Desk"} {
		*asked = nil
		if said, ok := use(t, h, key, "go_to_area", `{"area":"`+area+`"}`); ok || !strings.Contains(said, why) || len(*asked) != 0 {
			t.Error(area, said, *asked)
		}
	}
	for args, want := range map[string]string{
		`{"light":"k","others_off":true}`:                 "/api/lights/all {\"only\":[\"k\"]}\n/api/lights/k/state {\"on\":true}",
		`{"light":"k","others_off":true,"brightness":30}`: `/api/lights/k/state {"brightness":30,"on":true}`,
		`{"look":"l1","others_off":true}`:                 `/api/looks/l1/use {"only":true}`,
	} {
		*asked = nil
		if said, ok := use(t, h, key, "set_lights", args); !ok || !strings.Contains(strings.Join(*asked, "\n"), want) {
			t.Error(args, said, *asked)
		}
	}
	for _, args := range []string{`{"others_off":true}`, `{"others_off":true,"on":false,"light":"k"}`, `{"others_off":true,"flash":true}`} {
		if said, ok := use(t, h, key, "set_lights", args); ok {
			t.Error("not clear enough to do:", args, said)
		}
	}
	for _, args := range []string{`{}`, `{"back":true,"remove":"p"}`, `{"things":[{"x":1}]}`, `{"things":[{"thing":"k"}]}`, `{"things":[{"thing":"k","x":1},{"thing":"k","y":1}]}`} {
		*asked = nil
		if said, ok := use(t, h, key, "arrange_room", args); ok || len(*asked) != 0 {
			t.Error("not clear enough to do:", args, said)
		}
	}
}

func TestTheMapOfTheRoomNeedsANewerMulticam(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	pretendApp(t, h, "multicam", map[string]string{"/api/lights": `{}`})
	for tool, args := range map[string]string{"studio_room": `{}`, "set_lights": `{"look":"l1","others_off":true}`} {
		if said, ok := use(t, h, key, tool, args); ok || !strings.Contains(said, "0.44.0") {
			t.Error(tool, said)
		}
	}
}

func TestAnAIAndThePhotosOfTheRoom(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	pretendApp(t, h, "multicam", map[string]string{
		"/api/room":               `{"now":"r","rooms":[{"id":"r","name":"Studio","about":"The window is on the left","photos":["p1","p2"]},{"id":"g","name":"Garage","photos":[]}]}`,
		"/api/room/photos/p1.jpg": "\xff\xd8a picture",
	})
	_, body := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"room_photos","arguments":{}}}`, "Authorization", "Bearer "+key)
	contains(t, "the photo that is there", body, `"type":"image"`, `"data":"/9hhIHBpY3R1cmU="`, "Studio, photo 1", "The window is on the left", "couldnt_be_sent")
	for args, why := range map[string]string{`{"room":"g"}`: "no photos of Garage", `{"room":"x"}`: "no such room"} {
		if said, ok := use(t, h, key, "room_photos", args); ok || !strings.Contains(said, why) {
			t.Error(args, said)
		}
	}
}
