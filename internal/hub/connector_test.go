package hub

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// connectAI lets an AI in from the machine itself and gives its key.
func connectAI(t *testing.T, h *Hub, can string) string {
	t.Helper()
	code, body := ask(h, here, "POST", "/api/connector/ais", `{"name":"Claude","can":"`+can+`"}`)
	var got struct{ Key string }
	if json.Unmarshal([]byte(body), &got); code != 200 || len(got.Key) < 26 {
		t.Fatal(code, body)
	}
	return got.Key
}

// use calls a tool and gives back what the AI would read.
func use(t *testing.T, h *Hub, key, tool, args string) (string, bool) {
	t.Helper()
	code, body := ask(h, here, "POST", "/mcp", fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, args), "Authorization", "Bearer "+key)
	var got struct {
		Error  *struct{ Message string }
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != 200 {
		t.Fatal(tool, code, body)
	}
	if got.Error != nil {
		return got.Error.Message, false
	}
	return got.Result.Content[0].Text, !got.Result.IsError
}

// pretendApp answers as one of the apps, and writes down what it was asked to do.
func pretendApp(t *testing.T, h *Hub, id string, answers map[string]string) *[]string {
	t.Helper()
	asked := &[]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if told := r.URL.Path == "/projects/studio" || r.URL.Path == "/assist/asks"; (r.Method == "POST" || r.Method == "PUT") && !told { // that comes in its own time
			*asked = append(*asked, r.URL.Path+" "+string(data))
		}
		if r.URL.Path == "/api/ping" && answers["/api/ping"] == "" {
			fmt.Fprintf(w, `{"id":%q,"version":"1.0","busy":[]}`, id)
			return
		}
		said, ok := answers[r.URL.Path]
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
	write(t, filepath.Join(h.Dir, "apps", id+".json"), fmt.Sprintf(`{"id":%q,"name":%q,"kind":"app","launch":[],"serves":{"port":%s,"page":"/"}}`, id, id, port))
	h.forgetApps()
	return asked
}

func contains(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s: no %q in %s", what, w, got)
		}
	}
}

const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func TestConnectorIsOffUntilSomeoneConnects(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	if code, body := ask(h, here, "POST", "/mcp", list); code != 403 {
		t.Error(code, body)
	}
	key := connectAI(t, h, connect.Do)
	if code, body := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 200 {
		t.Error(code, body)
	}
	data, _ := os.ReadFile(filepath.Join(h.Dir, "connector.json"))
	if strings.Contains(string(data), key) {
		t.Error("the key itself was kept")
	}
	if info, err := os.Stat(filepath.Join(h.Dir, "connector.json")); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0o600) {
		t.Error("others can read the file", info.Mode())
	}
	if _, body := ask(h, here, "GET", "/api/connector", ""); strings.Contains(body, key) || strings.Contains(body, "sha256") {
		t.Error("a page is told about the key", body)
	}
	for _, bad := range []string{"", "Bearer", "Bearer nope", "Bearer ggs_", "Basic " + key, key} {
		code, body := ask(h, here, "POST", "/mcp", list, "Authorization", bad)
		if code == 401 && !strings.Contains(body, suite.MachineName()+" answered at ") {
			t.Errorf("the refusal doesn't say which machine it came from: %s", body)
		}
		if code != 401 {
			t.Errorf("%q got in: %d", bad, code)
		}
	}
	ask(h, here, "POST", "/api/connector/switch", `{"on":false}`)
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 403 {
		t.Error("switched off, but it answered", code)
	}
	ask(h, here, "POST", "/api/connector/switch", `{"on":true}`)
	now, _ := h.connections().Settings()
	ask(h, here, "POST", "/api/connector/ais/"+now.AIs[0].ID+"/remove", `{}`)
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 401 {
		t.Error("removed, but it answered", code)
	}
	write(t, filepath.Join(h.Dir, "connector.json"), `{"on":true,`)
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 503 {
		t.Error("a damaged file let it in", code)
	}
}

func TestWhoMayConnectAnAI(t *testing.T) {
	h, _ := newHub(t, suite.Pi)
	add := `{"name":"Claude","can":"do"}`
	if code, _ := ask(h, phone, "POST", "/api/connector/ais", add); code != 403 {
		t.Error("anyone on the Wi-Fi could connect an AI", code)
	}
	key := connectAI(t, h, connect.Do)
	if code, _ := ask(h, phone, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 200 {
		t.Error("not from another computer at home", code)
	}
	if code, _ := ask(h, "8.8.8.8:1", "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 403 {
		t.Error("from the internet by the wrong door", code)
	}
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key, "X-Forwarded-For", "8.8.8.8"); code != 403 {
		t.Error("through a tunnel by the wrong door", code)
	}
	if code, _ := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key, "Origin", "https://example.com"); code != 403 {
		t.Error("from a website", code)
	}
	// The PIN keeps devices out, and an AI's key stands in for it, for /mcp only.
	suite.SetPIN(h.Dir, "2468")
	suite.RequirePIN(h.Dir, true)
	if code, _ := ask(h, phone, "POST", "/mcp", list, "Authorization", "Bearer "+key); code != 200 {
		t.Error("the PIN stopped a connected AI", code)
	}
	for _, path := range []string{"/api/state", "/api/connector"} {
		if code, _ := ask(h, phone, "GET", path, "", "Authorization", "Bearer "+key); code != 401 {
			t.Error("an AI's key opened", path, code)
		}
	}
	if code, _ := ask(h, phone, "POST", "/api/requests/x", `{"yes":true}`, "Authorization", "Bearer "+key); code != 401 {
		t.Error("an AI's key could say yes", code)
	}
	token, _ := suite.AddDevice(h.Dir, "Phone")
	if code, body := ask(h, phone, "POST", "/api/connector/ais", add, "Cookie", suite.CookieName+"="+token); code != 200 {
		t.Error("a device that is signed in couldn't connect one", code, body)
	}
}

func TestTheDoorForTheInternet(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	h.awayPort = l.Addr().(*net.TCPAddr).Port
	key := connectAI(t, h, connect.Look)
	if code, body := ask(h, here, "POST", "/api/connector/switch", `{"away":true}`); code != 409 {
		t.Error("the port was taken", code, body)
	}
	if now, _ := h.connections().Settings(); now.Away {
		t.Error("it says it is open")
	}
	l.Close()
	if code, body := ask(h, here, "POST", "/api/connector/switch", `{"away":true}`); code != 200 {
		t.Fatal(code, body)
	}
	defer h.Close()
	base := "http://127.0.0.1:" + strconv.Itoa(h.awayPort)
	try := func(method, path, key string, head ...string) int {
		req, _ := http.NewRequest(method, base+path, strings.NewReader(list))
		req.Host = "my-pi.example.ts.net"
		req.Header.Set("X-Forwarded-For", "8.8.8.8")
		req.Header.Set("Authorization", "Bearer "+key)
		for i := 0; i+1 < len(head); i += 2 {
			req.Header.Set(head[i], head[i+1])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		res.Body.Close()
		return res.StatusCode
	}
	for _, c := range []struct {
		name string
		got  int
		want int
	}{
		{"with the key", try("POST", "/studio", key), 200}, {"where a tunnel added a slash", try("POST", "/studio/", key), 200},
		{"without it", try("POST", "/studio", "nope"), 401}, {"the hub itself", try("GET", "/api/state", key), 404},
		{"the page", try("GET", "/", key), 404}, {"the other door's address", try("POST", "/mcp", key), 404},
		{"a yes", try("POST", "/api/requests/x", key), 404}, {"a website", try("POST", "/studio", key, "Origin", "https://example.com"), 403},
	} {
		if c.got != c.want {
			t.Errorf("%s: %d, not %d", c.name, c.got, c.want)
		}
	}
	ask(h, here, "POST", "/api/connector/switch", `{"on":false}`)
	if got := try("POST", "/studio", key); got != 0 {
		t.Error("switched off, but the door is open", got)
	}
}

func TestOneThatOnlyLooks(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	_, body := ask(h, here, "POST", "/mcp", list, "Authorization", "Bearer "+key)
	contains(t, "its list", body, "studio_status", "read_script", "read_subtitles")
	for _, tool := range []string{"open_app", "add_script", "show_script", "add_project", "control_prompter", "sync_shoot", "work_on_session", "record_cameras", "correct_subtitles"} {
		if strings.Contains(body, `"`+tool+`"`) {
			t.Error("it is offered", tool)
		}
		if said, ok := use(t, h, key, tool, `{}`); ok {
			t.Error("it could use", tool, said)
		}
	}
	if len(d.started) > 0 {
		t.Error(d.started)
	}
}

const session1 = `{"recordings":[{"stamp":"2026-12-25_10-00-00","name":"Bike\nreview","takes":3,"lines":9,"updated":1798137889.5}]}`

func TestAnUploadWaitsForAYes(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": session1, "/jobs": `{"jobs":[]}`,
		"/delivery": `{"auto":false,"destination":"drive","emails":["a@example.com","b@example.com"]}`})
	work := func(what string) string {
		said, ok := use(t, h, key, "work_on_session", `{"session":"2026-12-25_10-00-00","what":"`+what+`"}`)
		if !ok {
			t.Fatal(said)
		}
		return said
	}
	id := func(said string) string {
		var got struct{ Request string }
		json.Unmarshal([]byte(said), &got)
		return got.Request
	}

	// A sync that nothing follows is done straight away.
	contains(t, "sync", work("sync"), `"started":true`)
	if len(*asked) != 1 || !strings.Contains((*asked)[0], `"stage":"sync"`) {
		t.Fatal(*asked)
	}

	first := id(work("upload"))
	if first == "" || len(*asked) != 1 {
		t.Fatal("it didn't wait", first, *asked)
	}
	if again := id(work("upload")); again != first {
		t.Error("the same question twice", again)
	}
	_, state := ask(h, here, "GET", "/api/state", "")
	contains(t, "the page", state, "finish and upload “Bike review”", "shared with 2 people", `"by":"Claude"`)
	if strings.Contains(state, "example.com") {
		t.Error("the page is told the addresses")
	}
	if code, body := ask(h, here, "POST", "/api/requests/"+first, `{}`); code != 400 {
		t.Error("neither yes nor no", code, body)
	}
	if code, body := ask(h, here, "POST", "/api/requests/"+first, `{"yes":true}`); code != 200 {
		t.Fatal(code, body)
	}
	if len(*asked) != 2 || !strings.Contains((*asked)[1], `"stage":"deliver"`) {
		t.Fatal(*asked)
	}
	if code, _ := ask(h, here, "POST", "/api/requests/"+first, `{"yes":true}`); code != 409 || len(*asked) != 2 {
		t.Error("one yes did it twice", code, *asked)
	}
	said, _ := use(t, h, key, "check_request", `{"request":"`+first+`"}`)
	contains(t, "after a yes", said, `"state":"done"`)

	second := id(work("upload"))
	ask(h, here, "POST", "/api/requests/"+second, `{"yes":false}`)
	said, _ = use(t, h, key, "check_request", `{"request":"`+second+`"}`)
	contains(t, "after a no", said, refused)

	other := connectAI(t, h, connect.Do)
	if said, ok := use(t, h, other, "check_request", `{"request":"`+first+`"}`); ok {
		t.Error("another AI could see it", said)
	}
	if len(*asked) != 2 {
		t.Error(*asked)
	}
}

func TestASyncThatEndsInAnUploadWaitsToo(t *testing.T) {
	for name, delivery := range map[string]string{
		"it uploads by itself": `{"auto":true,"destination":"drive","emails":[]}`,
		"nobody can tell":      `{}`,
		"it won't say":         `409 {"error":"no"}`,
	} {
		h, _ := newHub(t, suite.Windows)
		key := connectAI(t, h, connect.Do)
		asked := pretendApp(t, h, "piprompter", map[string]string{"/recordings": session1, "/jobs": `{"jobs":[]}`, "/delivery": delivery})
		said, _ := use(t, h, key, "work_on_session", `{"session":"2026-12-25_10-00-00","what":"edit"}`)
		contains(t, name, said, waiting)
		if len(*asked) > 0 {
			t.Error(name, *asked)
		}
	}
}

func TestAQuestionDoesNotStandForEver(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	now := time.Now()
	h.asked.now = func() time.Time { return now }
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "multicam", map[string]string{"/api/record_all": `{"ok":true,"errors":{"a":null}}`})
	start := func() string {
		said, _ := use(t, h, key, "record_cameras", `{"recording":true}`)
		var got struct{ Request string }
		json.Unmarshal([]byte(said), &got)
		return got.Request
	}
	old := start()
	now = now.Add(askFor + time.Second)
	if code, _ := ask(h, here, "POST", "/api/requests/"+old, `{"yes":true}`); code != 409 {
		t.Error("an old question still worked", code)
	}
	left := start()
	conns, _ := h.connections().Settings()
	ask(h, here, "POST", "/api/connector/ais/"+conns.AIs[0].ID+"/can", `{"can":"look"}`)
	if code, _ := ask(h, here, "POST", "/api/requests/"+left, `{"yes":true}`); code != 409 {
		t.Error("it may only look now, but its question still worked", code)
	}
	if len(*asked) > 0 {
		t.Error(*asked)
	}
	ask(h, here, "POST", "/api/connector/ais/"+conns.AIs[0].ID+"/can", `{"can":"do"}`)
	if code, body := ask(h, here, "POST", "/api/requests/"+start(), `{"yes":true}`); code != 200 || len(*asked) != 1 {
		t.Error(code, body, *asked)
	}
}

func TestWhatAnAIIsToldAboutCameras(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	pretendApp(t, h, "multicam", map[string]string{"/api/state": `{"switcher":{"on":true,"camera_name":"Wide"},"cameras":[{"id":"a","name":"Wide","enabled":true,
		"options":{"url":"rtsp://me:hunter2@10.0.0.9/live","username":"me"},"state":{"connected":false,"battery":80,"error":"can't open rtsp://me:hunter2@10.0.0.9/live"}}]}`})
	said, ok := use(t, h, key, "camera_status", `{}`)
	contains(t, "cameras", said, `"name":"Wide"`, `"battery":80`, "(an address)", `"live_camera":"Wide"`)
	if !ok || strings.Contains(said, "hunter2") || strings.Contains(said, "10.0.0.9") {
		t.Error("too much", said)
	}
}

func TestHowACameraFilmsColour(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Look)
	extra := `"extra":[{"key":"kelvin","label":"Kelvin","type":"range","value":"5600","min":2500,"max":9900,"step":100},
		{"key":"picture_profile","label":"Picture profile","type":"choice","value":"PP8","options":["Off","PP8"]},
		{"key":"pp_gamma","label":"Gamma","type":"choice","value":"S-Log3","options":["S-Log3"],"readonly":true,"hint":"Build the helper again"},
		{"key":"focus_mode","label":"Focus mode","type":"choice","value":"AF-C","options":["Manual","AF-C"]}]`
	pretendApp(t, h, "multicam", map[string]string{"/api/state": `{"cameras":[
		{"id":"a","name":"A7 IV","state":{"connected":true,"colour":{"log":true,"lut":"S-Log3 (built in)","text":"In log: S-Log3"},` + extra + `}},
		{"id":"b","name":"Quiet","state":{"connected":true,"colour":null}},
		{"id":"c","name":"Before","state":{"connected":true}},
		{"id":"d","name":"Away","state":{"connected":false,"colour":null}}]}`})
	said, ok := use(t, h, key, "camera_status", `{}`)
	contains(t, "all of them", said, `"in_log":true,"says":"In log: S-Log3"`, `"from":2500`, `"value":"5600"`, `"choices":["Off","PP8"]`, `"locked":true`, `Build the helper again`,
		`"focus_mode":"AF-C"`, `"not_offered_now":["colour mode","Creative Look"]`)
	if !ok || strings.Count(said, "doesn't say over this connection") != 1 || strings.Count(said, "too old to say") != 1 || strings.Contains(said, "Manual") {
		t.Error(said)
	}
	said, _ = use(t, h, key, "camera_status", `{"camera":"a"}`)
	contains(t, "every setting of one", said, `"choices":["Manual","AF-C"]`)
	if strings.Contains(said, "Quiet") {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "camera_status", `{"camera":"nope"}`); ok {
		t.Error(said)
	}
}

func TestScriptsForAnAI(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	if said, ok := use(t, h, key, "list_scripts", `{}`); ok || !strings.Contains(said, "isn't on this machine") {
		t.Error(said)
	}
	old := pretendApp(t, h, "piprompter", nil)
	if said, ok := use(t, h, key, "list_scripts", `{}`); ok || !strings.Contains(said, "too old") {
		t.Error(said, *old)
	}
	asked := pretendApp(t, h, "piprompter", map[string]string{"/scripts": `{"filename":"Intro.md","source":"saved","title":"Intro"}`,
		"/scripts/open": `409 {"error":"Somebody is reading. Stop first"}`, "/scripts/download": "# Intro\n\nHello <there>"})
	said, ok := use(t, h, key, "add_script", `{"name":"Intro","text":"Hello"}`)
	if !ok || len(*asked) != 1 {
		t.Error(said, *asked)
	}
	if said, ok := use(t, h, key, "show_script", `{"filename":"Intro.md","source":"saved"}`); ok || !strings.Contains(said, "Somebody is reading") {
		t.Error(said)
	}
	said, _ = use(t, h, key, "read_script", `{"filename":"Intro.md","source":"saved"}`)
	contains(t, "read", said, "Hello <there>")
	_, body := ask(h, here, "GET", "/api/connector", "")
	contains(t, "what it did", body, "Add the script “Intro”", "It didn’t work")
}

func TestNothingOpensWhileSomethingRecords(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	pretendApp(t, h, "multicam", map[string]string{"/api/ping": `{"id":"multicam","busy":["recording"]}`})
	if said, ok := use(t, h, key, "open_app", `{"app":"multicam"}`); ok || len(d.pages)+len(d.started) > 0 {
		t.Error(said, d)
	}
}

func TestSyncingAShoot(t *testing.T) {
	h, d := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	exe, _ := os.Executable()
	launch, _ := json.Marshal([]string{exe})
	write(t, filepath.Join(h.Dir, "apps", "anysync.json"), `{"id":"anysync","name":"AnySync","kind":"app","launch":`+string(launch)+`}`)
	folder := t.TempDir()
	suite.ChangeShootFolders(h.Dir, folder, "")
	dir := filepath.Join(folder, "Bike")
	write(t, filepath.Join(dir, "shoot.json"), `{"format":"shoot","version":1,"id":"x","name":"Bike"}`)
	write(t, filepath.Join(dir, "XML", "Bike synced.xml"), "x")
	write(t, filepath.Join(dir, "XML", "notes.txt"), "x")
	shoot := h.lister.List([]string{folder})[0].Key

	said, _ := use(t, h, key, "get_shoot", `{"shoot":"`+shoot+`"}`)
	contains(t, "the shoot", said, "Bike synced.xml")
	if strings.Contains(said, "notes.txt") {
		t.Error(said)
	}
	if said, ok := use(t, h, key, "sync_shoot", `{"shoot":"`+shoot+`"}`); !ok || len(d.started) != 1 || d.started[0] != "--sync "+dir {
		t.Error(said, d.started)
	}
	if said, ok := use(t, h, key, "sync_shoot", `{"shoot":"`+shoot+`"}`); ok || len(d.started) != 1 {
		t.Error("twice at once", said)
	}
	if said, ok := use(t, h, key, "sync_shoot", `{"shoot":"/etc"}`); ok || len(d.started) != 1 {
		t.Error("one of the system's folders", said)
	}
}

func TestTheExtensionForClaude(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	_, body := ask(h, here, "GET", "/api/connector/GORILLAGEAR-Studio.mcpb", "")
	z, err := zip.NewReader(bytes.NewReader([]byte(body)), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, f := range z.File {
		r, _ := f.Open()
		data, _ := io.ReadAll(r)
		names = append(names, f.Name)
		if strings.Contains(string(data), key) {
			t.Error("the key is in", f.Name)
		}
		if f.Name == "manifest.json" {
			contains(t, "manifest", string(data), "http://192.168.1.5:8070/mcp", `"sensitive": true`, "record_cameras")
		}
	}
	if strings.Join(names, " ") != "manifest.json server.js icon.png" {
		t.Error(names)
	}
	if code, _ := ask(h, phone, "GET", "/api/connector/GORILLAGEAR-Studio.mcpb", ""); code != 403 {
		t.Error(code)
	}
}

func TestRunningThePrompter(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Do)
	asked := pretendApp(t, h, "piprompter", map[string]string{"/control": `{"told":"Done"}`})
	for i, do := range []string{"pause", "resume", "again"} {
		if said, ok := use(t, h, key, "control_prompter", `{"do":"`+do+`"}`); !ok || len(*asked) != i+1 {
			t.Error(do, said, *asked)
		}
	}
	if said, ok := use(t, h, key, "add_project", `{"name":" Winter  boots "}`); !ok || len(*asked) != 4 || (*asked)[3] != `/control {"do":"new_project","name":"Winter boots"}` {
		t.Error(said, *asked)
	}
	for _, do := range []string{"start", "stop", "top"} {
		said, _ := use(t, h, key, "control_prompter", `{"do":"`+do+`"}`)
		contains(t, do, said, waiting)
	}
	for tool, args := range map[string]string{"control_prompter": `{"do":"delete"}`, "add_project": `{"name":" "}`} {
		if said, ok := use(t, h, key, tool, args); ok {
			t.Error(tool, said)
		}
	}
	if len(*asked) != 4 {
		t.Error("it did something without a yes", *asked)
	}
}

func TestOneThatMayRecordWithoutAsking(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Record)
	prompter := pretendApp(t, h, "piprompter", map[string]string{"/control": `{"told":"Stopped"}`, "/recordings": session1, "/jobs": `{"jobs":[]}`,
		"/delivery": `{"auto":false,"destination":"drive","emails":[]}`})
	cameras := pretendApp(t, h, "multicam", map[string]string{"/api/record_all": `{"ok":true,"errors":{"a":null}}`})
	for i, do := range []string{"start", "stop", "top", "freestyle"} {
		if said, ok := use(t, h, key, "control_prompter", `{"do":"`+do+`"}`); !ok || len(*prompter) != i+1 || strings.Contains(said, waiting) {
			t.Error(do, said, *prompter)
		}
	}
	if said, ok := use(t, h, key, "record_cameras", `{"recording":true}`); !ok || len(*cameras) != 1 {
		t.Error(said, *cameras)
	}
	said, _ := use(t, h, key, "work_on_session", `{"session":"2026-12-25_10-00-00","what":"upload"}`)
	contains(t, "an upload", said, waiting)
	if len(*prompter) != 4 {
		t.Error("it uploaded without a yes", *prompter)
	}
	_, state := ask(h, here, "GET", "/api/connector", "")
	contains(t, "what it did", state, `"can":"record"`, "record a fresh take from the top")

	// It asks again once the person takes that away.
	var now struct{ AIs []struct{ ID string } }
	json.Unmarshal([]byte(state), &now)
	if code, body := ask(h, here, "POST", "/api/connector/ais/"+now.AIs[0].ID+"/can", `{"can":"do"}`); code != 200 {
		t.Fatal(code, body)
	}
	said, _ = use(t, h, key, "control_prompter", `{"do":"start"}`)
	contains(t, "after it was taken away", said, waiting)
	if code, _ := ask(h, here, "POST", "/api/connector/ais", `{"name":"Claude","can":"everything"}`); code != 400 {
		t.Error("it may be set to anything", code)
	}
}

func TestAFreestyleOfSoundOnly(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Record)
	prompter := pretendApp(t, h, "piprompter", map[string]string{"/control": `{"told":"Recording sound only, without a script","sound_only":true}`})
	said, ok := use(t, h, key, "control_prompter", `{"do":"freestyle","sound_only":true}`)
	if !ok || strings.Contains(said, "too old") || len(*prompter) != 1 || (*prompter)[0] != `/control {"do":"freestyle","sound_only":true}` {
		t.Error(said, *prompter)
	}
	if said, ok := use(t, h, key, "control_prompter", `{"do":"start","sound_only":true}`); ok || len(*prompter) != 1 {
		t.Error("a read was asked for as sound only", said, *prompter)
	}

	// An older PiPrompter takes no notice, and the cameras may be rolling
	h, _ = newHub(t, suite.Windows)
	key = connectAI(t, h, connect.Record)
	pretendApp(t, h, "piprompter", map[string]string{"/control": `{"told":"Recording without a script"}`})
	said, _ = use(t, h, key, "control_prompter", `{"do":"freestyle","sound_only":true}`)
	contains(t, "an old one", said, "too old to leave the cameras out")
}

func TestAPrompterThatIsTooOldToBeRun(t *testing.T) {
	h, _ := newHub(t, suite.Windows)
	key := connectAI(t, h, connect.Record)
	pretendApp(t, h, "piprompter", map[string]string{})
	said, ok := use(t, h, key, "control_prompter", `{"do":"start"}`)
	if ok {
		t.Error(said)
	}
	contains(t, "an old one", said, "1.0 on "+h.Machine+" is too old for that: it needs 0.20.0 or newer")
}
