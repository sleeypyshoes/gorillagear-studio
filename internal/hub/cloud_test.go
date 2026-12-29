package hub

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// cloudOf asks for the projects until the look at the cloud that this starts has ended.
func cloudOf(t *testing.T, h *Hub) (string, map[string]any) {
	t.Helper()
	var text string
	for range 200 {
		var code int
		if code, text = ask(h, here, "GET", "/api/projects", ""); code != 200 {
			t.Fatalf("projects: %d %s", code, text)
		}
		var v struct {
			Cloud map[string]any `json:"cloud"`
		}
		json.Unmarshal([]byte(text), &v)
		if v.Cloud == nil {
			return text, nil
		}
		if at, _ := v.Cloud["at"].(float64); at > 0 || v.Cloud["error"] != nil {
			return text, v.Cloud
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the cloud was never looked at: %s", text)
	return "", nil
}

func TestProjectsInTheCloud(t *testing.T) {
	pc, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(pc.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	if code, text := ask(pc, here, "POST", "/api/projects", `{"name":"Potato history"}`); code != 200 {
		t.Fatalf("a project here: %d %s", code, text)
	}

	// Off until it is turned on, and only on the machine itself
	if text, c := cloudOf(t, pc); c != nil || !strings.Contains(text, `"cloud":null`) {
		t.Errorf("off at first: %s", text)
	}
	if code, text := ask(pc, phone, "POST", "/api/settings", `{"cloud":true}`); code != 403 {
		t.Errorf("turned on from another device: %d %s", code, text)
	}
	if code, text := ask(pc, here, "POST", "/api/settings", `{"cloud":true}`); code != 200 {
		t.Fatalf("turned on: %d %s", code, text)
	}

	// With no prompter open it says what to do, and the projects here are as they were
	if text, c := cloudOf(t, pc); c == nil || !strings.Contains(c["error"].(string), "prompter") || !strings.Contains(text, "Potato history") {
		t.Errorf("no prompter: %v %s", c, text)
	}

	// What a tablet put in the cloud: a project made there
	tablet, _ := newHub(t, suite.Windows)
	write(t, filepath.Join(tablet.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	if code, text := ask(tablet, here, "POST", "/api/projects", `{"name":"Bike review"}`); code != 200 {
		t.Fatalf("a project there: %d %s", code, text)
	}
	theirs, err := tablet.running().Share()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(theirs)
	asked := pretendApp(t, pc, "piprompter", map[string]string{
		"/cloud/orders": `{"others":[{"device":"d-tablet","name":"My iPad","shared":` + string(raw) + `},{"device":"d-odd","name":"Odd one","shared":{"version":99}}],"signedIn":true,"at":5,"problem":"","shoots":{"sending":"","waiting":0,"up":1,"problem":""}}`})
	pc.cloudMu.Lock()
	pc.cloudNext, pc.cloudState = time.Time{}, Cloud{}
	pc.cloudMu.Unlock()
	text, c := cloudOf(t, pc)
	if c == nil || c["error"] != nil || !strings.Contains(text, "Bike review") || !strings.Contains(text, "Potato history") {
		t.Fatalf("the tablet's project didn't arrive: %v %s", c, text)
	}
	// What was filmed here is said to be in the cloud, as the prompter said it
	if shoots, _ := c["shoots"].(map[string]any); shoots == nil || shoots["up"] != float64(1) || shoots["sending"] != "" {
		t.Errorf("shoots: %v", c["shoots"])
	}
	// The one whose file couldn't be joined isn't named, and didn't stop the other
	if names, _ := c["devices"].([]any); len(names) != 1 || names[0] != "My iPad" {
		t.Errorf("devices: %v", c["devices"])
	}
	if len(*asked) == 0 || !strings.HasPrefix((*asked)[0], `/cloud/orders {"device":"d-`) || !strings.Contains((*asked)[0], "Potato history") || !strings.Contains((*asked)[0], `"name":"`+pc.Machine+`"`) {
		t.Errorf("the prompter was asked %v", *asked)
	}
	device := pc.snapshot().CloudDevice
	if len(device) != 18 || !strings.Contains((*asked)[0], device) {
		t.Errorf("this machine's name in the cloud: %q", device)
	}

	// A change here goes up soon, under the same name
	if code, text := ask(pc, here, "POST", "/api/projects", `{"name":"Third one"}`); code != 200 {
		t.Fatalf("another project: %d %s", code, text)
	}
	pc.cloudMu.Lock()
	pc.cloudLast = time.Now().Add(-time.Minute)
	pc.cloudMu.Unlock()
	n := len(*asked)
	for range 200 {
		ask(pc, here, "GET", "/api/projects", "")
		if len(*asked) > n {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(*asked) == n || !strings.Contains((*asked)[len(*asked)-1], "Third one") || !strings.Contains((*asked)[len(*asked)-1], device) {
		t.Errorf("the change wasn't sent: %v", (*asked)[n:])
	}

	// Not signed in: the prompter's words reach the page
	pretendApp(t, pc, "piprompter", map[string]string{"/cloud/orders": `409 {"error":"Not signed in to Google Drive on this device."}`})
	pc.cloudMu.Lock()
	for range 200 { // the look before this one may still be on its way
		if !pc.clouding {
			break
		}
		pc.cloudMu.Unlock()
		time.Sleep(10 * time.Millisecond)
		pc.cloudMu.Lock()
	}
	pc.cloudNext, pc.cloudState.At = time.Time{}, 0
	pc.cloudMu.Unlock()
	if _, c := cloudOf(t, pc); c == nil || c["error"] != "Not signed in to Google Drive on this device." {
		t.Errorf("not signed in: %v", c)
	}

	// The page is told how far the sign-in has got, so it can offer the next step: nothing is set up yet
	relook := func() {
		pc.cloudMu.Lock()
		for range 200 {
			if !pc.clouding {
				break
			}
			pc.cloudMu.Unlock()
			time.Sleep(10 * time.Millisecond)
			pc.cloudMu.Lock()
		}
		pc.cloudNext = time.Time{}
		pc.cloudMu.Unlock()
	}
	driveOf := func(want func(map[string]any) bool) map[string]any {
		for range 200 {
			if _, c := cloudOf(t, pc); c != nil {
				if d, _ := c["drive"].(map[string]any); d != nil && want(d) {
					return d
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		return nil
	}
	refused := `409 {"error":"Not signed in to Google Drive on this device."}`
	pretendApp(t, pc, "piprompter", map[string]string{"/cloud/orders": refused, "/delivery": `{"clientSaved":false,"signedIn":false,"signin":null}`})
	relook()
	if d := driveOf(func(d map[string]any) bool { return d["client"] == false }); d == nil || d["code"] != nil {
		t.Errorf("no client saved: %v", d)
	}
	// Signing in from the page: the prompter asks Google, and the code and Google's page come back
	asked = pretendApp(t, pc, "piprompter", map[string]string{"/cloud/orders": refused, "/delivery/signin": `{}`,
		"/delivery": `{"clientSaved":true,"signedIn":false,"signin":{"url":"https://www.google.com/device","code":"ABCD-EFGH","device":"never shown"}}`})
	if code, text := ask(pc, "192.168.1.9:5000", "POST", "/api/cloud/signin", `{}`); code != 403 {
		t.Errorf("signing in from another device: %d %s", code, text)
	}
	code, text := ask(pc, here, "POST", "/api/cloud/signin", `{}`)
	if code != 200 || !strings.Contains(text, "ABCD-EFGH") || strings.Contains(text, "never shown") {
		t.Fatalf("signing in: %d %s", code, text)
	}
	if len(*asked) == 0 || !strings.HasPrefix((*asked)[len(*asked)-1], "/delivery/signin") {
		t.Errorf("the prompter wasn't asked to sign in: %v", *asked)
	}
	if d := driveOf(func(d map[string]any) bool { return d["code"] == "ABCD-EFGH" }); d == nil || d["url"] != "https://www.google.com/device" || d["client"] != true {
		t.Errorf("the code on the page: %v", d)
	}
	// A page that isn't Google's is never offered as a link
	pretendApp(t, pc, "piprompter", map[string]string{"/cloud/orders": refused,
		"/delivery": `{"clientSaved":true,"signedIn":false,"signin":{"url":"https://example.com/device","code":"ABCD-EFGH"}}`})
	relook()
	if d := driveOf(func(d map[string]any) bool { return d["code"] == nil }); d == nil || d["url"] != nil {
		t.Errorf("a link that isn't Google's: %v", d)
	}

	// Off again: nothing more is asked, and the projects stay
	if code, text := ask(pc, here, "POST", "/api/settings", `{"cloud":false}`); code != 200 {
		t.Fatalf("turned off: %d %s", code, text)
	}
	if text, c := cloudOf(t, pc); c != nil || !strings.Contains(text, "Bike review") {
		t.Errorf("off: %v %s", c, text)
	}
}
