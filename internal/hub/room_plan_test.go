package hub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

func TestAnAIAndThe3DRoom(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.Do), connectAI(t, h, connect.Look)
	room := func(model string) string {
		return `{"rooms":[{"id":"r","name":"Studio","w":5,"d":4,"h":2.4,"model":"` + model + `","match":{"light:Key":"k","light:Key 2":""}}],"now":"r","things":[{"id":"k","kind":"light","room":"r","placed":true,"x":1,"y":3},{"id":"c","kind":"camera","room":"r"}]}`
	}
	answers := map[string]string{"/api/room": room("s1")}
	asked := pretendApp(t, h, "multicam", answers)
	pieces := `[{"kind":"sofa","name":"Sofa","x":2.5,"y":0.6,"w":1.9,"d":0.85,"h":0.8,"turn":0},
		{"kind":"light","name":"Key","x":1.3,"y":3.4,"h":1.8,"turn":200,"tilt":-15,"type":"softbox","stand":"floor","power":70,"colour":"#ffe2b0"},
		{"kind":"light","name":"Key","x":4,"y":3,"h":1.8,"turn":90,"on":false},
		{"kind":"camera","name":"Wide","x":2.5,"y":3.5,"z":0.75,"h":0.3,"base":"none","mount":"tripod","turn":180,"lens":35},
		{"kind":"support","name":"Spare tripod","x":0.2,"y":0.2},
		{"kind":"person","name":"Presenter","x":2.5,"y":0.8,"pose":"sit"}]`
	setup := func() {
		askRooms(t, h, here, "POST", "/setups/s1", `{"name":"Podcast","room":{"pieces":`+pieces+`}}`, 200)
	}
	setup()
	said, ok := use(t, h, looker, "studio_room", `{}`)
	for _, want := range []string{`"name":"Podcast"`, `"faces":180`, `"kind":"support"`, `"planned":"light:Key 2"`, `"real":"not here today"`, `"off_by":0.5`, `"yaw":20`, `"z":1.05`, `set down on something`, `"real":"not said yet"`, `"sits":true`} {
		if !ok || !strings.Contains(said, want) {
			t.Error("not told", want, said)
		}
	}

	// Which is which: what was said of the others stays, and one real thing is only one thing in the plan
	*asked = nil
	if said, ok := use(t, h, key, "arrange_room", `{"matches":[{"planned":"camera:Wide","thing":"c"},{"planned":"light:Key 2","thing":"k"}]}`); !ok || !strings.Contains(strings.Join(*asked, "\n"), `/api/room {"room":{"id":"r","match":{"camera:Wide":"c","light:Key 2":"k"}}}`) {
		t.Error(said, *asked)
	}
	for _, args := range []string{`{"matches":[{"planned":"camera:Tight","thing":"c"}]}`, `{"matches":[{"planned":"camera:Wide"}]}`, `{"matches":[{"planned":"camera:Wide","thing":"c"}],"show_room":"r"}`} {
		*asked = nil
		if said, ok := use(t, h, key, "arrange_room", args); ok || strings.Contains(strings.Join(*asked, "\n"), "match") {
			t.Error(args, said, *asked)
		}
	}

	// A planned shot, once the page has drawn it, until the room changes
	shot := func(want, planned string) {
		t.Helper()
		_, body := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"planned_shot","arguments":{"planned":"`+planned+`"}}}`, "Authorization", "Bearer "+looker)
		if !strings.Contains(body, want) {
			t.Error(planned, body)
		}
	}
	shot("press Line it up", "camera:Wide")
	shot("camera:Wide", "camera:Tight")
	jpeg := base64.StdEncoding.EncodeToString([]byte("\xff\xd8 a picture"))
	askRooms(t, h, here, "POST", "/shots", `{"model":"s1","key":"camera:Wide","picture":"data:image/jpeg;base64,`+jpeg+`"}`, 200)
	shot(jpeg, "camera:Wide")
	for _, bad := range []string{`{}`, `{"model":"s1","key":"camera:Wide","picture":"data:image/jpeg;base64,AAAA"}`, `{"model":"s1","key":"light:Key","picture":"data:image/jpeg;base64,` + jpeg + `"}`} {
		askRooms(t, h, here, "POST", "/shots", bad, 400)
	}
	setup()
	shot("press Line it up", "camera:Wide")

	// Checked against the cameras: the open 3D room draws what each real camera would see, and what the AI thinks is shown there, not done
	check := func() string {
		_, body := ask(h, here, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"check_room","arguments":{}}}`, "Authorization", "Bearer "+looker)
		return body
	}
	if said := check(); !strings.Contains(said, "isn't open") {
		t.Error("with no page open:", said)
	}
	stop := make(chan struct{})
	go func() { // the page: it asks every so often, draws what is wanted and says so
		for {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
			}
			_, body := ask(h, here, "GET", "/api/rooms/wanted", "")
			var got struct {
				Draw int64 `json:"draw"`
			}
			if json.Unmarshal([]byte(body), &got); got.Draw > 0 {
				ask(h, here, "POST", "/api/rooms/shots", `{"model":"s1","key":"real:c","picture":"data:image/jpeg;base64,`+jpeg+`"}`)
				ask(h, here, "POST", "/api/rooms/wanted", fmt.Sprintf(`{"drawn":%d}`, got.Draw))
			}
		}
	}()
	time.Sleep(120 * time.Millisecond)
	if said := check(); !strings.Contains(said, jpeg) || !strings.Contains(said, `\"thing\":\"c\"`) {
		t.Error("the room as drawn:", said)
	}
	*asked = nil
	if said, ok := use(t, h, looker, "suggest_moves", `{"moves":[{"thing":"k","x":2.2,"y":3,"why":"left of  the sofa in the wide shot"}]}`); !ok || !strings.Contains(said, "faint") || strings.Contains(strings.Join(*asked, "\n"), "POST") {
		t.Error(said, *asked)
	}
	if _, body := ask(h, here, "GET", "/api/rooms/wanted", ""); !strings.Contains(body, `"hints":[{"thing":"k","why":"left of the sofa in the wide shot","x":2.2,"y":3}]`) || !strings.Contains(body, `"draw":0`) {
		t.Error(body)
	}
	for _, bad := range []string{`{"moves":[{"thing":"nobody","x":1,"y":1}]}`, `{"moves":[{"thing":"k"}]}`} {
		if said, ok := use(t, h, looker, "suggest_moves", bad); ok {
			t.Error(bad, said)
		}
	}
	ask(h, here, "POST", "/api/rooms/wanted", `{"done":"k"}`)
	if _, body := ask(h, here, "GET", "/api/rooms/wanted", ""); !strings.Contains(body, `"hints":[]`) {
		t.Error("taken or left, it is gone:", body)
	}
	close(stop)

	// A 3D room that was deleted, the example, and none
	askRooms(t, h, here, "POST", "/setups/s1/remove", `{}`, 200)
	for model, want := range map[string]string{"s1": "was deleted", "studio": `"name":"Round table"`, "": `"room_3d":null`} {
		answers["/api/room"] = room(model)
		if said, ok := use(t, h, looker, "studio_room", `{}`); !ok || !strings.Contains(said, want) {
			t.Error(model, said)
		}
	}
	answers["/api/room"] = room("")
	shot("no 3D room", "camera:Wide")
}
