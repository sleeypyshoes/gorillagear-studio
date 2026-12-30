package suite

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pong is the answer to GET /api/ping.
type Pong struct {
	App       string   `json:"app"`
	ID        string   `json:"id"`
	Suite     int      `json:"suite"`
	Version   string   `json:"version"`
	API       int      `json:"api"`
	Machine   string   `json:"machine"`
	Called    string   `json:"machine_called,omitempty"` // the hub: the name a person gave it, to show
	MachineID string   `json:"machine_id,omitempty"`     // the hub: stays the same whatever it is called
	Kind      string   `json:"machine_kind,omitempty"`
	Form      string   `json:"machine_form,omitempty"` // the hub on a phone or a tablet: which of the two
	TS        int64    `json:"ts"`
	PID       int      `json:"pid,omitempty"`
	Busy      []string `json:"busy"`
	HereOnly  bool     `json:"here_only,omitempty"`      // it answers this machine only
	Through   bool     `json:"through_studio,omitempty"` // but Studio may let other devices through to it
	Open      bool     `json:"open"`                     // the hub: other devices may use it, so an app can point them to it
}

// Client talks to other apps. It never uses a proxy or follows a redirect.
var Client = &http.Client{
	Timeout:       10 * time.Second,
	Transport:     withKey{&http.Transport{Proxy: nil, MaxIdleConnsPerHost: 2, IdleConnTimeout: 20 * time.Second}},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Ping asks whatever is at base who it is.
func Ping(ctx context.Context, base string) (Pong, error) {
	var p Pong
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/ping", nil)
	if err != nil {
		return p, err
	}
	res, err := Client.Do(req)
	if err != nil {
		return p, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return p, errors.New("refused the ping")
	}
	return p, ReadJSON(res.Body, &p)
}

// known describes GORILLAGEAR's own apps, so the hub can offer one that isn't
// installed yet. runsOn lists released versions only.
type known struct {
	id, name, what, repo string
	runsOn               []string
	port                 int
	oldName              string // "app" in a ping from before the contract
	remote, screen       string // its pages for running it from another device, and for one that only shows it
}

var catalogue = []known{
	{"piprompter", "PiPrompter", "A teleprompter that follows your voice", "https://github.com/sleeypyshoes/PiPrompter", []string{Pi, Windows, Mac}, 8000, "", "/remote", "/prompter"},
	{"multicam", "Multicam", "See, record and switch all your cameras", "https://github.com/sleeypyshoes/multicam", []string{Pi, Windows, Mac}, 8080, "multicam-viewer", "", ""},
	{"anysync", "AnySync", "Lines up your footage and sound", "https://github.com/sleeypyshoes/anysync", []string{Pi, Windows, Mac}, 0, "", "", ""},
}

// App is one app as the hub sees it right now.
type App struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	What       string   `json:"what,omitempty"`
	Version    string   `json:"version,omitempty"`
	Repo       string   `json:"repo,omitempty"`
	Installed  bool     `json:"installed"`
	Running    bool     `json:"running"`
	Available  bool     `json:"available"` // released for this kind of machine
	HasPage    bool     `json:"has_page"`
	Fullscreen bool     `json:"fullscreen"`
	Remote     string   `json:"remote,omitempty"`    // the page that runs it from another device
	Framed     bool     `json:"framed"`              // its page can be shown inside the hub's
	HereOnly   bool     `json:"here_only,omitempty"` // but only on the machine itself
	Through    bool     `json:"-"`                   // though Studio may let other devices through to it
	Busy       []string `json:"busy"`

	Features []Feature `json:"-"`
	Provides Provides  `json:"-"`

	Launch []string `json:"-"`
	PID    int      `json:"-"` // while it runs, if it said
	Port   int      `json:"-"`
	Page   string   `json:"-"`
	Screen string   `json:"-"` // the page that only shows what it is showing
}

// Discover finds the apps on this machine and checks which ones are open.
func Discover(ctx context.Context, dir, kind string) []App {
	entries := map[string]Entry{}
	ids := []string{}
	for _, k := range catalogue {
		ids = append(ids, k.id)
	}
	for _, e := range Installed(dir) {
		if e.Kind != "app" {
			continue
		}
		entries[e.ID] = e
		if !slices.Contains(ids, e.ID) {
			ids = append(ids, e.ID)
		}
	}
	for _, k := range catalogue {
		old, noted := entries[k.id]
		held, came := heldPart(k.id)
		if noted && (!came || Newer(old.Version, held.Version)) {
			continue
		}
		if e, there := atItsPlace(k, places(k.id)); there {
			if came {
				e.Manifest = held
			}
			entries[k.id] = e
		} else if noted && came {
			old.Manifest = held
			entries[k.id] = old
		}
	}

	ctx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	apps := make([]App, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e, installed := entries[id]
			apps[i] = look(ctx, dir, kind, id, e, installed)
		}()
	}
	wg.Wait()
	return apps
}

func look(ctx context.Context, dir, kind, id string, e Entry, installed bool) App {
	a := App{ID: id, Name: e.Name, Version: e.Version, Repo: e.Repo, Installed: installed, Launch: e.Launch, Features: e.Features, Provides: e.Provides, Busy: []string{}}
	var k known
	for _, c := range catalogue {
		if c.id == id {
			k = c
			a.What, a.Repo, a.Remote, a.Screen = c.what, c.repo, c.remote, c.screen
			if a.Name == "" {
				a.Name = c.name
			}
		}
	}
	runsOn := k.runsOn
	if installed {
		runsOn = e.RunsOn
	}
	a.Available = slices.Contains(runsOn, kind)
	a.Fullscreen = e.Window == nil || e.Window.Fullscreen
	a.Framed = installed && e.Window != nil && e.Window.None
	a.Page = "/"
	if e.Serves != nil {
		a.Port = e.Serves.Port
		if strings.HasPrefix(e.Serves.Page, "/") {
			a.Page = e.Serves.Page
		}
	} else if !installed {
		a.Port = k.port
	}

	run, noted := readRunning(dir, id)
	if noted && run.Port > 0 {
		a.Port = run.Port
	}
	if a.Port > 0 {
		if p, err := Ping(ctx, LocalURL(a.Port)); err == nil && (p.ID == id || p.ID == "" && k.oldName != "" && p.App == k.oldName) {
			a.Running, a.Installed = true, true
			if p.Version != "" {
				a.Version = p.Version
			}
			a.HereOnly, a.Through = p.HereOnly, p.Through
			a.PID = p.PID
			for _, b := range p.Busy {
				if b == "recording" || b == "prompting" {
					a.Busy = append(a.Busy, b)
				}
			}
		} else if installed && noted && errors.Is(err, context.DeadlineExceeded) && run.PID > 0 && processAlive(run.PID) {
			// Too busy to answer in time, as Multicam is for some seconds while its window opens on Windows. It is still open.
			a.Running = true
		}
	} else if installed && noted {
		// No page to ask, so the process is all there is to go on.
		a.Running = run.PID > 0 && processAlive(run.PID)
	}
	a.HasPage = a.Port > 0 && a.Installed
	return a
}

// LocalURL is the address of a port on this machine.
func LocalURL(port int) string {
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port))}).String()
}
