package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// program is one that exists, or the hub takes the app for one that has been removed.
func program() string {
	exe, _ := os.Executable()
	quoted, _ := json.Marshal(exe)
	return string(quoted)
}

// prompter is an open PiPrompter that gives these answers and nothing else.
func prompter(t *testing.T, h *Hub, answers map[string]string) int {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/ping" {
			fmt.Fprintf(w, `{"app":"piprompter","id":"piprompter","suite":1,"version":"1","api":1,"machine":"x","ts":%d,"pid":%d,"busy":[]}`, time.Now().UnixMilli(), os.Getpid())
		} else if a, ok := answers[r.URL.Path]; ok {
			fmt.Fprint(w, a)
		} else {
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	port := s.Listener.Addr().String()
	port = port[strings.LastIndex(port, ":")+1:]
	write(t, filepath.Join(h.Dir, "apps", "piprompter.json"), `{"suite":1,"id":"piprompter","name":"PiPrompter","kind":"app","version":"1","launch":[`+program()+`],"window":{"desktop":true,"fullscreen":true},"serves":{"port":`+port+`,"page":"/"}}`)
	var n int
	fmt.Sscan(port, &n)
	return n
}

func TestStatus(t *testing.T) {
	for _, c := range []struct {
		name, battery, ups, net string
		want                    string // the batteries, then the Wi-Fi
	}{
		{"both batteries", `{"available":true,"percent":82,"level":"","minutes_left":390}`, `{"available":true,"battery":55,"plugged":true}`,
			`{"available":true,"connected":true,"band":"5","signal":88,"bars":4,"level":""}`,
			`[{"name":"V-lock","percent":82,"charging":false,"minutes_left":390},{"name":"Pi","percent":55,"charging":true}] {"connected":true,"hotspot":false,"band":"5","signal":88,"bars":4}`},
		{"running out", `{"available":true,"percent":12,"level":"critical"}`, `{"available":true,"battery":9,"plugged":false,"low":true}`, `{"available":false}`,
			`[{"name":"V-lock","percent":12,"charging":false,"level":"critical"},{"name":"Pi","percent":9,"charging":false,"level":"critical"}] null`},
		{"a battery that went quiet", `{"available":true,"percent":70,"level":"missing"}`, `{"available":false}`, `{"available":false}`,
			`[{"name":"V-lock","percent":null,"charging":false}] null`},
		{"a good signal and no internet", `{"available":false}`, `{"available":false}`, `{"available":true,"connected":true,"band":"5","signal":92,"bars":4,"level":"low","note":"No internet"}`,
			`[] {"connected":true,"hotspot":false,"band":"5","signal":92,"bars":4,"level":"low","note":"No internet"}`},
		{"no batteries, as on a computer", `{"available":false}`, `not json`, ``, `[] null`},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _ := newHub(t, suite.Pi)
			prompter(t, h, map[string]string{"/battery": c.battery, "/ups": c.ups, "/net": c.net})
			var st State
			_, text := ask(h, here, "GET", "/api/state", "")
			if err := json.Unmarshal([]byte(text), &st); err != nil {
				t.Fatal(err)
			}
			b, _ := json.Marshal(st.Status.Batteries)
			w, _ := json.Marshal(st.Status.Wifi)
			if got := string(b) + " " + string(w); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
			if st.Status.Space == nil || st.Status.Space.Total < st.Status.Space.Free {
				t.Errorf("space: %+v", st.Status.Space)
			}
		})
	}
}

func TestPrompterOrRemote(t *testing.T) {
	h, d := newHub(t, suite.Pi)
	write(t, filepath.Join(h.Dir, "security.json"), `{"version":1,"pin_required":false}`)
	port := prompter(t, h, nil)
	open := func(from, view string) (int, string) {
		*d = did{}
		return ask(h, from, "POST", "/api/apps/piprompter/open", `{"mode":"window","view":"`+view+`"}`)
	}
	if code, text := open(here, "prompter"); code != 200 || len(d.started) != 1 {
		t.Errorf("the prompter on its own machine: %d %s %v", code, text, d)
	}
	if code, text := open(here, "remote"); code != 200 || len(d.started) != 0 || len(d.pages) != 1 || d.pages[0] != fmt.Sprintf("http://127.0.0.1:%d/remote false", port) {
		t.Errorf("the remote on its own machine: %d %s %v", code, text, d)
	}
	// From another device nothing may start or move on the Pi's own screen.
	for view, path := range map[string]string{"remote": "/remote", "prompter": "/prompter", "": "/"} {
		if code, text := open(phone, view); code != 200 || !strings.Contains(text, fmt.Sprintf(`"http://192.168.1.5:%d%s"`, port, path)) || len(d.started)+len(d.pages) != 0 {
			t.Errorf("%q from a phone: %d %s %v", view, code, text, d)
		}
	}
	if code, _ := open(here, "../settings"); code != 400 {
		t.Errorf("a made-up view: %d", code)
	}
	write(t, filepath.Join(h.Dir, "apps", "multicam.json"), `{"suite":1,"id":"multicam","name":"Multicam","kind":"app","version":"1","launch":[`+program()+`]}`)
	h.forgetApps()
	if code, _ := ask(h, here, "POST", "/api/apps/multicam/open", `{"mode":"window","view":"remote"}`); code != 409 {
		t.Errorf("an app with no remote: %d", code)
	}
}
