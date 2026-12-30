package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// pretendKit is a Multicam that writes down everything it was told to change, a DELETE and a PATCH too, and answers by
// path, or by path and query where there is one for it.
func pretendKit(t *testing.T, h *Hub, answers map[string]string) *[]string {
	t.Helper()
	asked := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		path := r.URL.Path
		if r.URL.RawQuery != "" {
			path += "?" + r.URL.RawQuery
		}
		if r.Method != "GET" {
			*asked = append(*asked, strings.TrimSpace(r.Method+" "+path+" "+string(data)))
		}
		if r.URL.Path == "/api/ping" {
			fmt.Fprintf(w, `{"id":"multicam","version":"1.0","busy":%s}`, cmpOr(answers["busy"], "[]"))
			return
		}
		said, ok := answers[r.Method+" "+path]
		if !ok {
			said, ok = answers[path]
		}
		if !ok {
			w.WriteHeader(404)
			return
		}
		if rest, bad := strings.CutPrefix(said, "409 "); bad {
			w.WriteHeader(409)
			said = rest
		}
		io.WriteString(w, said)
	}))
	t.Cleanup(s.Close)
	_, port, _ := net.SplitHostPort(s.Listener.Addr().String())
	write(t, filepath.Join(h.Dir, "apps", "multicam.json"), fmt.Sprintf(`{"id":"multicam","name":"Multicam","kind":"app","launch":[],"serves":{"port":%s,"page":"/"}}`, port))
	h.forgetApps()
	return asked
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// around is a studio with something of every sort to find. The values an AI must never be given are the ones with "secret" in them.
func around() map[string]string {
	return map[string]string{
		"/api/lights/find": `{"found":[{"key":"secret-key-1","name":"Tube","signal":-48,"free":true,"uid":"F5E8E5","kind":"colour"},
			{"key":"secret-key-2","name":"Panel","signal":-80,"free":true},{"key":"secret-key-3","name":"Theirs","signal":-50,"free":false}]}`,
		"/api/lights/home": `{"found":[{"entity":"light.secret_lamp","name":"Desk lamp","area":"Office","kind":"colour","plug":false,"air":false,"away":false,"unsure":false,"added":false},
			{"entity":"light.secret_here","name":"Ceiling","area":"Office","kind":"white","added":true},
			{"entity":"switch.secret_plug","name":"Computer plug","area":"","kind":"dim","plug":true,"added":false},
			{"entity":"cover.secret_cover","name":"Window","area":"Office","kind":"blind","air":true,"unsure":true,"added":false}]}`,
		"/api/lights/strips":            `{"url":"http://secret-wled.local","mac":"secretmac","name":"Shelf","strips":[{"seg":0,"name":"Top shelf","leds":60,"added":false},{"seg":1,"name":"Low shelf","leds":30,"added":true}]}`,
		"/api/state":                    `{"cameras":[{"id":"c1","name":"Wide","driver":"webcam","enabled":true,"options":{"device":"secret-device-1"},"state":{"connected":true}},{"id":"c2","name":"Relay cam","driver":"relay","enabled":false,"options":{"host":"secret-box.local"},"state":{}}]}`,
		"/api/discover":                 `{"ok":true,"found":[{"location":"http://secret-sony/dd.xml","endpoint":"http://secret-sony:8080/sony","name":"ILCE-7M3"}]}`,
		"/api/discover?driver=dji_osmo": `{"ok":true,"found":[{"name":"Action 5","address":"SE:CR:ET:00:00:01","model":"Osmo Action 5 Pro","note":"asleep"}]}`,
		"/api/discover?driver=webcam":   `{"ok":true,"found":[{"device":"secret-device-1","name":"Laptop camera","used":""},{"device":"secret-device-2","name":"USB camera","used":""}]}`,
		"/api/wifi":                     `{"ok":true,"networks":[],"remembered":["Studio"]}`,
		"POST /api/lights":              `{"id":"l5"}`,
		"/api/lights/home/add":          `{"id":"h7"}`,
		"/api/lights/strips/add":        `{"id":"s3"}`,
		"POST /api/cameras":             `{"ok":true,"camera":{"id":"c9","name":"x","options":{"endpoint":"http://secret-sony:8080/sony"}}}`,
		"PATCH /api/lights/h7":          `{}`,
		"GET /api/lights":               `{"lights":[{"id":"l1","name":"Key","status":"","problem":""},{"id":"l2","name":"Fill","status":"away","problem":"It didn't answer"}],"air":[{"id":"b1","name":"Blind","kind":"blind"}],"progress":null}`,
		"PATCH /api/lights/l1":          `{}`,
		"PATCH /api/air/b1":             `{}`,
		"PATCH /api/cameras/c1":         `{"ok":true}`,
		"/api/lights/check":             `{}`,
		"/api/cameras/c1/enabled":       `{"ok":true}`,
		"/api/cameras/c2/enabled":       `{"ok":true}`,
		"DELETE /api/lights/l1":         `{}`,
		"DELETE /api/lights/l2":         `409 {"error":"The light didn't answer"}`,
		"DELETE /api/lights/l2?force=1": `{}`,
		"DELETE /api/air/b1":            `{}`,
		"DELETE /api/cameras/c2":        `{"ok":true}`,
	}
}

// foundAs gives the id that something found has, by its name.
func foundAs(t *testing.T, said, name string) string {
	t.Helper()
	var got struct {
		Found []struct {
			ID   string `json:"found"`
			Name string `json:"name"`
		} `json:"found"`
	}
	if err := json.Unmarshal([]byte(said), &got); err != nil {
		t.Fatal(err, said)
	}
	for _, f := range got.Found {
		if f.Name == name {
			return f.ID
		}
	}
	t.Fatal("no", name, "in", said)
	return ""
}

func TestAnAIFindsKitAndAddsIt(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Look)
	asked := pretendKit(t, h, around())
	if said, ok := use(t, h, looker, "find_kit", `{"look_for":"everything"}`); ok {
		t.Error("one that may only look went looking:", said)
	}
	said, ok := use(t, h, key, "find_kit", `{"look_for":"everything","led_controller":"wled-shelf.local"}`)
	if !ok {
		t.Fatal(said)
	}
	if strings.Contains(strings.ToLower(said), "secret") || strings.Contains(said, "SE:CR") {
		t.Fatal("an address, a key or a Home Assistant name went to the AI:", said)
	}
	contains(t, "found", said, "Tube", "BT UID F5E8E5", "strong signal", "Panel", "weak signal", "kind: ask the person", "belongs to another app", "Desk lamp", "in Office",
		"Computer plug", "Only add one the person names", "Window", "is_a_blind", `"home_assistant_here_already":1`, "Top shelf", "60 LEDs", "ILCE-7M3", "Action 5", "asleep", `"Studio"`, "USB camera", "It is here already, as “Wide”")
	if strings.Contains(said, "Ceiling") {
		t.Error("it offers what is here already:", said)
	}
	add := func(name, more, want string) {
		t.Helper()
		*asked = nil
		args := `{"found":"` + foundAs(t, said, name) + `"` + more + `}`
		if got, ok := use(t, h, key, "add_kit", args); !ok || !strings.Contains(strings.Join(*asked, "\n"), want) {
			t.Error(name, got, *asked)
		}
	}
	refused := func(name, more, why string) {
		t.Helper()
		*asked = nil
		got, ok := use(t, h, key, "add_kit", `{"found":"`+foundAs(t, said, name)+`"`+more+`}`)
		if ok || !strings.Contains(got, why) || strings.Contains(strings.Join(*asked, "\n"), "POST") {
			t.Error(name, got, *asked)
		}
	}
	refused("Panel", ``, "white only, or white and colour")
	refused("Theirs", ``, "belongs to another app")
	refused("Window", ``, "a blind or a curtain")
	refused("Window", `,"is_a_blind":false`, "a blind or a curtain")
	refused("Action 5", ``, "Studio")
	refused("Action 5", `,"wifi":"Neighbour"`, "mustn't go through you")
	refused("Laptop camera", ``, "here already")
	refused("Low shelf", ``, "here already")
	add("Tube", `,"name":"Key light"`, `POST /api/lights {"key":"secret-key-1","kind":"colour","name":"Key light"}`)
	add("Panel", `,"kind":"white"`, `POST /api/lights {"key":"secret-key-2","kind":"white","name":"Panel"}`)
	add("Window", `,"is_a_blind":true`, `POST /api/lights/home/add {"entity":"cover.secret_cover","sure":true}`)
	add("Desk lamp", `,"name":"Lamp"`, `POST /api/lights/home/add {"entity":"light.secret_lamp"}`+"\n"+`PATCH /api/lights/h7 {"name":"Lamp"}`)
	add("Top shelf", ``, `POST /api/lights/strips/add {"seg":0,"url":"http://secret-wled.local"}`)
	add("ILCE-7M3", `,"name":"A cam"`, `POST /api/cameras {"driver":"sony_remote_api","name":"A cam","options":{"endpoint":"http://secret-sony:8080/sony"}}`)
	add("Action 5", `,"wifi":"studio"`, `POST /api/cameras {"driver":"dji_osmo","name":"Action 5","options":{"address":"SE:CR:ET:00:00:01","network":"Studio"}}`)
	add("USB camera", ``, `POST /api/cameras {"driver":"webcam","name":"USB camera","options":{"device":"secret-device-2"}}`)
	*asked = nil
	if got, ok := use(t, h, key, "add_kit", `{"found":"`+foundAs(t, said, "Tube")+`"}`); ok || len(*asked) > 0 {
		t.Error("it added the same one twice:", got)
	}
	if got, ok := use(t, h, key, "add_kit", `{"found":"f999"}`); ok || !strings.Contains(got, "find_kit again") {
		t.Error(got)
	}
	if got, ok := use(t, h, key, "find_kit", `{"look_for":"led_strips"}`); ok || !strings.Contains(got, "led_controller") {
		t.Error(got)
	}
}

func TestWhatCouldNotBeLookedForIsSaid(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	answers := around()
	answers["/api/lights/home"] = `409 {"error":"Home Assistant isn't connected here"}`
	answers["/api/discover?driver=dji_osmo"] = `409 {"error":"Search failed: Bluetooth is off"}`
	pretendKit(t, h, answers)
	said, ok := use(t, h, key, "find_kit", `{"look_for":"everything"}`)
	if !ok {
		t.Fatal(said)
	}
	contains(t, "missed", said, "not_looked_for", "Home Assistant isn't connected here", "Bluetooth is off", "Tube", "ILCE-7M3")
}

func TestAddingAndRemovingKitWaitForAYes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendKit(t, h, around())
	said, ok := use(t, h, key, "find_kit", `{"look_for":"lights"}`)
	if !ok {
		t.Fatal(said)
	}
	if len(*asked) != 1 || !strings.HasPrefix((*asked)[0], "POST /api/lights/find") {
		t.Fatal("looking for lights asked for more than that:", *asked)
	}
	*asked = nil
	said, ok = use(t, h, key, "add_kit", `{"found":"`+foundAs(t, said, "Tube")+`","name":"Key light"}`)
	var waits struct{ Request, State, What string }
	if json.Unmarshal([]byte(said), &waits); !ok || !strings.HasPrefix(waits.State, "waiting") || waits.Request == "" || len(*asked) > 0 {
		t.Fatal("it didn't wait for a yes:", said, *asked)
	}
	contains(t, "what the person is asked", waits.What, "add the light “Key light”")
	if code, body := ask(h, here, "POST", "/api/requests/"+waits.Request, `{"yes":true}`); code != 200 {
		t.Fatal(code, body)
	}
	if got := strings.Join(*asked, "\n"); !strings.Contains(got, `POST /api/lights {"key":"secret-key-1","kind":"colour","name":"Key light"}`) {
		t.Error("after the yes:", got)
	}
	*asked = nil
	said, ok = use(t, h, key, "remove_kit", `{"is":"camera","id":"Relay cam"}`)
	if json.Unmarshal([]byte(said), &waits); !ok || !strings.HasPrefix(waits.State, "waiting") || len(*asked) > 0 {
		t.Fatal("it removed a camera without a yes:", said, *asked)
	}
	contains(t, "what the person is asked", waits.What, "remove the camera “Relay cam”")
	if code, body := ask(h, here, "POST", "/api/requests/"+waits.Request, `{"yes":false}`); code != 200 || len(*asked) > 0 {
		t.Error("a no removed it:", code, body, *asked)
	}
}

func TestAnAIRenamesKitTriesItAgainAndRemovesIt(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key, looker := connectAI(t, h, connect.All), connectAI(t, h, connect.Look)
	asked := pretendKit(t, h, around())
	for tool, args := range map[string]string{"change_kit": `{"is":"light","id":"l1","name":"x"}`, "remove_kit": `{"is":"light","id":"l1"}`, "add_kit": `{"found":"f1"}`} {
		if said, ok := use(t, h, looker, tool, args); ok {
			t.Error("one that may only look used", tool, said)
		}
	}
	for args, want := range map[string]string{
		`{"is":"light","id":"l1","name":"Key light"}`:     `PATCH /api/lights/l1 {"name":"Key light"}`,
		`{"is":"light","id":" key ","name":"Key light"}`:  `PATCH /api/lights/l1 {"name":"Key light"}`,
		`{"is":"blind_or_air","id":"b1","name":"Window"}`: `PATCH /api/air/b1 {"name":"Window"}`,
		`{"is":"camera","id":"c1","name":"Wide shot"}`:    `PATCH /api/cameras/c1 {"name":"Wide shot"}`,
		`{"is":"camera","id":"c2","on":true}`:             `POST /api/cameras/c2/enabled {"on":true}`,
		`{"is":"camera","id":"c1","on":false}`:            `POST /api/cameras/c1/enabled {"on":false}`,
		`{"is":"camera","id":"c1","try_again":true}`:      `POST /api/cameras/c1/enabled {"on":false}` + "\n" + `POST /api/cameras/c1/enabled {"on":true}`,
		`{"is":"camera","id":"c2","try_again":true}`:      `POST /api/cameras/c2/enabled {"on":true}`,
		`{"is":"light","id":"l2","try_again":true}`:       `POST /api/lights/check {}`,
	} {
		*asked = nil
		if said, ok := use(t, h, key, "change_kit", args); !ok || strings.Join(*asked, "\n") != want {
			t.Error(args, said, *asked)
		}
	}
	if said, _ := use(t, h, key, "change_kit", `{"is":"light","id":"l2","try_again":true}`); !strings.Contains(said, `"answers":false`) || !strings.Contains(said, "gone_for_good") {
		t.Error("a light that is away:", said)
	}
	if said, _ := use(t, h, key, "change_kit", `{"is":"camera","id":"c2","on":true}`); !strings.Contains(said, "nothing here can wake it") {
		t.Error("it doesn't say what it can't do:", said)
	}
	for args, why := range map[string]string{
		`{"is":"light","id":"l1"}`:                              "Say what to change",
		`{"is":"light","id":"l1","on":true}`:                    "set_lights",
		`{"is":"blind_or_air","id":"b1","try_again":true}`:      "Home Assistant looks after",
		`{"is":"camera","id":"c1","on":false,"try_again":true}`: "not both",
		`{"is":"camera","id":"nope","name":"x"}`:                "Wide (c1), Relay cam (c2)",
		`{"is":"gimbal","id":"g1","name":"x"}`:                  "a light, a blind_or_air or a camera",
	} {
		*asked = nil
		if said, ok := use(t, h, key, "change_kit", args); ok || !strings.Contains(said, why) || len(*asked) > 0 {
			t.Error(args, said, *asked)
		}
	}
	for args, want := range map[string]string{
		`{"is":"light","id":"l1"}`:                      `DELETE /api/lights/l1`,
		`{"is":"light","id":"l2","gone_for_good":true}`: `DELETE /api/lights/l2?force=1`,
		`{"is":"blind_or_air","id":"Blind"}`:            `DELETE /api/air/b1`,
		`{"is":"camera","id":"c2"}`:                     `DELETE /api/cameras/c2`,
	} {
		*asked = nil
		if said, ok := use(t, h, key, "remove_kit", args); !ok || strings.Join(*asked, "\n") != want {
			t.Error(args, said, *asked)
		}
	}
	if said, ok := use(t, h, key, "remove_kit", `{"is":"light","id":"l2"}`); ok || !strings.Contains(said, "didn't answer") || !strings.Contains(said, "gone_for_good") {
		t.Error("a light that can't be reached:", said)
	}
}

func TestNoKitIsAddedOrRemovedWhileSomethingRecords(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.All)
	answers := around()
	asked := pretendKit(t, h, answers)
	said, ok := use(t, h, key, "find_kit", `{"look_for":"lights"}`)
	if !ok {
		t.Fatal(said)
	}
	answers["busy"] = `["recording"]`
	h.forgetApps()
	*asked = nil
	for tool, args := range map[string]string{
		"add_kit":    `{"found":"` + foundAs(t, said, "Tube") + `"}`,
		"remove_kit": `{"is":"light","id":"l1"}`,
		"change_kit": `{"is":"camera","id":"c1","try_again":true}`,
	} {
		if got, ok := use(t, h, key, tool, args); ok || !strings.Contains(got, "recording") || len(*asked) > 0 {
			t.Error(tool, got, *asked)
		}
	}
	if got, ok := use(t, h, key, "change_kit", `{"is":"camera","id":"c1","name":"Wide shot"}`); !ok {
		t.Error("a name can change while it records:", got)
	}
}

func TestALightThatJoinsSlowlyIsWaitedFor(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	h.eachLook = time.Millisecond
	answers := around()
	pretendKit(t, h, answers)
	a := asker{Hub: h}
	before := kitHere{Lights: []lightHere{{ID: "l1", Name: "Key"}, {ID: "l2", Name: "Fill"}}}
	late := mcp.Refusal("Multicam didn't answer.")
	answers["GET /api/lights"] = `{"lights":[{"id":"l1","name":"Key"},{"id":"l2","name":"Fill"},{"id":"l8","name":"Tube"}],"progress":null}`
	if id, err := a.joined(context.Background(), before, "Tube", late); err != nil || id != "l8" {
		t.Error(id, err)
	}
	answers["GET /api/lights"] = `{"lights":[{"id":"l1","name":"Key"},{"id":"l2","name":"Fill"}],"progress":null}`
	if _, err := a.joined(context.Background(), before, "Tube", late); err == nil || !strings.Contains(err.Error(), "didn't join") {
		t.Error("it ended without the light:", err)
	}
	answers["GET /api/lights"] = `{"lights":[],"progress":{"words":"Connecting"}}`
	// Forty looks a millisecond apart take at least 40 ms, so 5 ms always ends first.
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer stop()
	if _, err := a.joined(ctx, before, "Tube", late); err == nil || !strings.Contains(err.Error(), "longer than usual") {
		t.Error("still joining when the time was up:", err)
	}
	if _, err := a.joined(context.Background(), before, "Tube", late); err == nil || !strings.Contains(err.Error(), "longer than usual") {
		t.Error("still joining after every look:", err)
	}
	if _, err := a.joined(context.Background(), before, "Tube", mcp.Refusal("Multicam said: That light isn't there any more")); err == nil || !strings.Contains(err.Error(), "isn't there") {
		t.Error("its own refusal is the answer:", err)
	}
}
