package hub

import (
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

//go:embed web
var webFiles embed.FS

var themes = map[string]bool{"midnight": true, "purple": true, "dark": true, "blue": true, "light": true}

func (h *Hub) routes() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFiles, "web")
	files := http.FileServerFS(web)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { answer(w, h.pong(r), nil) })
	mux.HandleFunc("GET /api/using", func(w http.ResponseWriter, r *http.Request) { answer(w, map[string]any{"using": h.users.list()}, nil) })
	mux.HandleFunc("GET /api/suite", func(w http.ResponseWriter, r *http.Request) { answer(w, h.Manifest(), nil) })
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		if m := r.URL.Query().Get("machine"); m != "" {
			v, err := h.stateOn(r.Context(), m)
			if !h.mayLetIn(r) {
				v.Asks, v.Joined = []Asker{}, []Joined{} // this machine is in there, and whoever is looking may not be
			}
			answer(w, v, err)
			return
		}
		answer(w, h.state(r), nil)
	})
	mux.HandleFunc("POST /api/apps/{id}/open", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.openApp(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/apps/{id}/section", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.section(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/window", h.windowIs)
	mux.HandleFunc("POST /api/link", h.link)
	// The hub was started a second time: its window comes back, as asked.
	mux.HandleFunc("POST /api/window/show", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Full *bool `json:"fullscreen"`
		}
		err := body(r, &ask)
		if err == nil && (!isLocal(r) || !h.hasScreen() || h.Show(ask.Full) != nil) {
			err = problem(http.StatusConflict, "The window only opens on the machine the hub is on.")
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST /api/shoots/{key}/open", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.openShoot(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST /api/shoots/{key}/again", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.tryAgain(r)) })
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		answer(w, struct{}{}, h.change(r))
	})
	mux.HandleFunc("POST /api/cloud/signin", func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			answer(w, nil, problem(http.StatusForbidden, "Sign in on the machine itself."))
			return
		}
		d, err := h.cloudSignIn(r.Context())
		answer(w, d, err)
	})
	mux.HandleFunc("POST /api/update/look", func(w http.ResponseWriter, r *http.Request) {
		u, err := h.lookNow(r)
		answer(w, u, err)
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.update(r)) })
	h.projectRoutes(mux)
	h.syncRoutes(mux)
	h.fetchRoutes(mux)
	h.projectFolderRoutes(mux)
	h.folderOnDiskRoutes(mux)
	h.interviewRoutes(mux)
	h.podcastRoutes(mux)
	h.editorRoutes(mux)
	h.soundRoutes(mux)
	h.rescueRoutes(mux)
	h.pluginRoutes(mux)
	h.pinRoutes(mux)
	h.addDeviceRoutes(mux)
	h.letInRoutes(mux)
	h.joinedRoutes(mux)
	h.besideRoutes(mux)
	h.lendRoutes(mux)
	h.nameRoutes(mux)
	h.deviceRoutes(mux)
	h.finderRoutes(mux)
	h.setupRoutes(mux)
	h.copyRoutes(mux)
	h.roomRoutes(mux)
	h.aiRoutes(mux)
	h.connectorRoutes(mux)
	h.machineRoutes(mux)
	return h.guard(mux)
}

func (h *Hub) pong(r *http.Request) suite.Pong {
	p := suite.Pong{App: "gorillagear-studio", ID: "hub", Suite: 1, Version: Version, API: 1, Machine: h.Machine, Called: h.snapshot().Called, MachineID: h.machineID(), Kind: h.Kind, Form: h.form(),
		TS: time.Now().UnixMilli(), PID: os.Getpid(), Busy: []string{}, Open: h.openToNetwork(h.snapshot())}
	if required, _ := suite.PINRequired(h.Dir); (required || !h.nearby(r)) && !isLocal(r) {
		p.PID = 0
	}
	return p
}

type Machine struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Form   string `json:"form,omitempty"`   // "phone" or "tablet", if it is one
	Called string `json:"called,omitempty"` // the name a person gave it: names.go
	ID     string `json:"id,omitempty"`
}

type State struct {
	Machine  Machine        `json:"machine"`
	Here     bool           `json:"here"`             // the page is open on this machine
	Windows  bool           `json:"windows"`          // and Studio can open more windows on it
	Screen   string         `json:"screen,omitempty"` // it has one of its own: "prompter" while the script's page is on it, else "yes"
	Folders  bool           `json:"folders"`          // and show a folder
	Apps     []suite.App    `json:"apps"`
	Shoots   []shoots.Shoot `json:"shoots"`
	Looking  bool           `json:"looking"` // it knows where shoots are kept
	Theme    string         `json:"theme"`
	Premiere int            `json:"premiere"` // a year, or 0 for not sure
	Editors  Editors        `json:"editors"`
	Version  string         `json:"version"`
	Linked   bool           `json:"linked"`
	Beside   []besideShown  `json:"beside"`             // more machines with Studio on them
	Setup    *Setup         `json:"setup,omitempty"`    // which machine uses the cameras and lights, once there are two
	Settings *ownSettings   `json:"settings,omitempty"` // only for a page on this machine
	Open     bool           `json:"open_to_network"`
	Hire     bool           `json:"hire"`         // links to GORILLAGEAR's hire are shown
	Requests []request      `json:"requests"`     // what a connected AI wants a yes for
	Go       *Go            `json:"go,omitempty"` // the page an AI just turned to, for a page on this machine
	Asks     []Asker        `json:"asks"`         // devices that wait to be let in, for those who may let them
	Copies   []copyAsk      `json:"copies"`       // devices that want a copy of what is set up here, for those who may allow it
	Copy     *copyState     `json:"copy,omitempty"`
	Joined   []Joined       `json:"joined"`    // the phones, tablets and computers that use it
	SignedIn bool           `json:"signed_in"` // and they had to sign in, so they can be signed out
	Status   Status         `json:"status"`
	Using    []InUse        `json:"using"`            // the AIs that do things here now
	Update   *Update        `json:"update,omitempty"` // only for a page on this machine, where Studio updates itself
}

type ownSettings struct {
	Link     string   `json:"link"`
	Folders  []folder `json:"folders"`
	PIN      PINState `json:"pin"`
	Projects string   `json:"projects"` // where new projects' folders are made, or "" for the prompter's own
}

type folder struct {
	Path  string `json:"path"`
	There bool   `json:"there"`
}

func (h *Hub) theme() string {
	if t := suite.Theme(h.Dir); themes[t] {
		return t
	}
	return "midnight"
}

func (h *Hub) state(r *http.Request) State {
	h.seen.page()
	s, folders := h.snapshot(), suite.ShootFolders(h.Dir)
	st := State{Machine: h.thisMachine(), Here: isLocal(r), Windows: isLocal(r) && h.hasScreen(), Folders: h.showsFolders(r), Apps: h.Apps(r.Context()), Shoots: h.listed(),
		Looking: len(folders) > 0, Theme: h.theme(), Premiere: suite.Premiere(h.Dir), Editors: h.editorsNow(), Version: Version, Linked: s.Link != "", Open: h.openToNetwork(s), Hire: !s.NoHire, Requests: h.asked.waiting(), Status: h.status(r.Context(), folders), Setup: h.setupState()}
	st.Editors.Sync = isLocal(r) && h.showsInSync(st.Apps) == nil
	st.Asks, st.Joined, st.Using = []Asker{}, []Joined{}, h.users.list()
	st.Beside = h.besides(h.mayLetIn(r))
	st.SignedIn, _ = suite.PINRequired(h.Dir)
	st.Copies = []copyAsk{}
	if h.mayLetIn(r) {
		st.Asks, st.Joined = h.askers.waiting(), h.joined(r)
		st.Copies = h.copying.waiting()
		c := h.copyState(r)
		st.Copy = &c
	}
	if st.Here {
		a, _ := find(st.Apps, thePrompter)
		h.looked(r, slices.Contains(a.Busy, "prompting"))
		st.Go = h.going()
	}
	if h.hasScreen() {
		if st.Screen = "yes"; h.windows.since(screens["prompter"].key(), time.Now().Add(-heardFrom)) {
			st.Screen = "prompter"
		}
	}
	if !st.Here {
		st.Go = h.deviceLooked(r)
	}
	if h.mayUpdate(r) {
		st.Update = h.updateNow()
	}
	if st.Here {
		st.Settings = &ownSettings{s.Link, []folder{}, h.pinState(), h.projectsPlace()}
		for _, f := range folders {
			st.Settings.Folders = append(st.Settings.Folders, folder{f, suite.Exists(f)})
		}
	}
	return st
}

func body(r *http.Request, v any) error {
	if json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(v) != nil {
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	return nil
}

// Opened tells the page what is left for it to do. With a url, the page opens
// it itself, because the person is at another device or this one has no screen.
type Opened struct {
	URL   string `json:"url,omitempty"`
	Enter string `json:"enter,omitempty"` // for a linked machine: a code that signs its window in
}

func (h *Hub) openApp(r *http.Request) (Opened, error) {
	var ask struct {
		Mode    string `json:"mode"`
		Machine string `json:"machine"`
		Screen  int    `json:"screen"` // for full screen on this machine: which of its screens, from 1
		View    string `json:"view"`   // "remote", "prompter", or nothing for the app as it opens itself
		Enter   bool   `json:"enter"`  // a linked machine asks, and wants its window signed in
	}
	if err := body(r, &ask); err != nil {
		return Opened{}, err
	}
	if ask.Mode != "window" && ask.Mode != "fullscreen" {
		return Opened{}, problem(http.StatusBadRequest, "Choose a window or full screen.")
	}
	if ask.View != "" && ask.View != "prompter" && ask.View != "remote" {
		return Opened{}, problem(http.StatusBadRequest, "Choose the prompter or the remote.")
	}
	full, onScreen := ask.Mode == "fullscreen", isLocal(r) && h.hasScreen()
	if ask.Machine != "" && ask.Machine != "this" {
		to, err := h.openOnOther(r.Context(), ask.Machine, r.PathValue("id"), ask.View, isLocal(r))
		if err != nil {
			return Opened{}, err
		}
		if onScreen && h.openPage(to.URL, to.Enter, &full) == nil {
			return Opened{}, nil
		}
		return Opened{URL: cmp.Or(to.Enter, to.URL)}, nil
	}

	h.forgetApps()
	a, ok := find(h.Apps(r.Context()), r.PathValue("id"))
	if !ok || !a.Installed {
		return Opened{}, problem(http.StatusNotFound, "That app isn't on this machine.")
	}
	if ask.View == "remote" && a.Remote == "" {
		return Opened{}, problem(http.StatusConflict, "%s has no remote.", a.Name)
	}
	if onScreen && len(a.Launch) > 0 && (ask.View != "remote" || !a.HasPage) {
		// An open app brings its own window forward when started again.
		defer h.forgetApps()
		args := append(slices.Clone(a.Launch[1:]), "--"+ask.Mode)
		if a.ID == "piprompter" && ask.Screen > 0 && ask.Screen < 10 {
			args = append(args, "--display", strconv.Itoa(ask.Screen))
		}
		if err := h.start(a.Launch[0], args...); err != nil {
			return Opened{}, problem(http.StatusBadGateway, "%s couldn't be started.", a.Name)
		}
		return Opened{}, nil
	}
	if a.ID == throughSync && a.Framed && !onScreen && !a.HasPage { // it only has a page once it is started for one
		var err error
		h.starting.Lock()
		a, err = h.startQuietly(r.Context(), a)
		h.starting.Unlock()
		if err != nil {
			return Opened{}, err
		}
	}
	if !a.HasPage {
		return Opened{}, problem(http.StatusConflict, "%s has no page yet, so it only opens on the machine it's on.", a.Name)
	}
	if !a.Running {
		if len(a.Launch) == 0 {
			return Opened{}, problem(http.StatusBadGateway, "%s isn't answering. Restarting the machine usually fixes that.", a.Name)
		}
		if err := h.start(a.Launch[0], append(slices.Clone(a.Launch[1:]), "--window")...); err != nil {
			return Opened{}, problem(http.StatusBadGateway, "%s couldn't be started.", a.Name)
		}
		if a, ok = h.waitFor(r.Context(), a.ID, 20); !ok {
			return Opened{}, problem(http.StatusGatewayTimeout, "%s is taking a while to start. Try again in a moment.", a.Name)
		}
	}
	if !isLocal(r) {
		if err := h.letOthers(r.Context(), a.ID, true); err != nil {
			return Opened{}, problem(http.StatusBadGateway, "%s doesn't let other devices in yet. Turn on Use from other devices on the machine itself.", a.Name)
		}
	}
	host := hostOnly(r)
	if onScreen {
		host = "127.0.0.1"
	}
	page, err := h.pageFor(r, a, ask.View, host)
	if err != nil {
		return Opened{}, err
	}
	if onScreen && h.openPage(page, "", &full) == nil {
		return Opened{}, nil
	}
	to := Opened{URL: page}
	if ask.Enter {
		to.Enter = h.entryFor(r, a.ID+" "+ask.View, page)
	}
	return to, nil
}

// pageOf is the address of one of an app's pages.
func pageOf(a suite.App, view, host string, local bool) string {
	path := a.Page
	switch {
	case view == "remote":
		path = a.Remote
	case view == "prompter" && a.Screen != "" && !local:
		// Its own front page is for the machine's own screen. Anywhere else gets the
		// one that only follows, so looking at it can't disturb a read.
		path = a.Screen
	}
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(a.Port)), Path: path}).String()
}

// section gets an app ready to be shown inside the hub's own page, starting it without a window if it isn't open.
func (h *Hub) section(r *http.Request) (Opened, error) {
	var ask struct {
		View string `json:"view"`
	}
	if err := body(r, &ask); err != nil {
		return Opened{}, err
	}
	if h.updating.busy() {
		return Opened{}, problem(http.StatusConflict, "Studio is being updated. It comes back by itself.")
	}
	h.starting.Lock() // two pages asking at once must not start it twice
	defer h.starting.Unlock()
	h.forgetApps()
	a, ok := find(h.Apps(r.Context()), r.PathValue("id"))
	if !ok || !a.Installed {
		return Opened{}, problem(http.StatusNotFound, "That part isn't on this machine.")
	}
	if ask.View != "" && ask.View != "prompter" && (ask.View != "remote" || a.Remote == "") {
		return Opened{}, problem(http.StatusBadRequest, "That part has no such page.")
	}
	if !a.Framed {
		return Opened{}, problem(http.StatusConflict, "This version of %s only opens in its own window.", a.Name)
	}
	a, err := h.startQuietly(r.Context(), a)
	if err != nil {
		return Opened{}, err
	}
	if a.ID == thePrompter {
		h.tellPrompter(r.Context())
	}
	page, err := h.pageFor(r, a, ask.View, hostOnly(r))
	if err != nil {
		return Opened{}, err
	}
	return Opened{URL: page + "?in=studio"}, nil
}

// startQuietly starts an app without a window, if it isn't open. The caller holds h.starting.
func (h *Hub) startQuietly(ctx context.Context, a suite.App) (suite.App, error) {
	if a.Running && a.HasPage {
		return a, nil
	}
	name := a.Name
	if len(a.Launch) == 0 && h.onPhone() {
		// They all start with the phone's own app, and this one takes longer than Studio does
		a, ok := h.waitFor(ctx, a.ID, h.opensIn)
		if !ok {
			return a, problem(http.StatusBadGateway, "%s isn't answering. Closing Studio and opening it again usually fixes that.", name)
		}
		return a, nil
	}
	if len(a.Launch) == 0 {
		return a, problem(http.StatusBadGateway, "%s isn't answering. Restarting the machine usually fixes that.", a.Name)
	}
	if err := h.start(a.Launch[0], append(slices.Clone(a.Launch[1:]), "--no-window")...); err != nil {
		return a, problem(http.StatusBadGateway, "%s couldn't be started.", a.Name)
	}
	if h.Kind != suite.Pi {
		h.seen.started(a.ID)
	}
	a, ok := h.waitFor(ctx, a.ID, h.opensIn)
	if !ok {
		return a, problem(http.StatusGatewayTimeout, "%s is taking a while to start.", name)
	}
	return a, nil
}

// waitFor looks every 0.4 seconds, as many times as said, until an app answers.
func (h *Hub) waitFor(ctx context.Context, id string, times int) (suite.App, bool) {
	var a suite.App
	for range times {
		select {
		case <-ctx.Done():
			return a, false
		case <-time.After(400 * time.Millisecond):
		}
		h.forgetApps()
		if a, _ = find(h.Apps(ctx), id); a.Running && a.HasPage {
			return a, true
		}
	}
	return a, false
}

func find(apps []suite.App, id string) (suite.App, bool) {
	i := slices.IndexFunc(apps, func(a suite.App) bool { return a.ID == id })
	if i < 0 {
		return suite.App{}, false
	}
	return apps[i], true
}

// onPhone: Studio is an app on a phone or tablet, with the one window it has.
func (h *Hub) onPhone() bool { return h.Kind == "iphone" || h.Kind == "android" }

// ShootsOnPhone puts the app's own folder for shoots on the list, where a phone has none yet: nobody there can choose one, and
// without it an interview has nowhere to go.
func (h *Hub) ShootsOnPhone() {
	home, err := os.UserHomeDir()
	if !h.onPhone() || err != nil || slices.ContainsFunc(suite.ShootFolders(h.Dir), suite.Exists) {
		return
	}
	folder := filepath.Join(home, "Videos", "Shoots") // made by Runtime.kt and OnThisPhone.swift
	if !suite.Exists(folder) {
		return
	}
	if err := suite.ChangeShootFolders(h.Dir, folder, ""); err != nil {
		log.Printf("the phone's folder for shoots: %v", err)
	}
}

// link opens a web page for Studio's own window. That is a browser's window too, and by itself it would open the page there,
// whichever browser the person uses.
func (h *Hub) link(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		URL string `json:"url"`
	}
	err := body(r, &ask)
	if err == nil {
		u, bad := url.Parse(ask.URL)
		switch {
		case bad != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || len(ask.URL) > 4000:
			err = problem(http.StatusBadRequest, "That isn't the address of a web page.")
		case !isLocal(r) || !h.hasScreen() || h.openLink(u.String()) != nil:
			err = problem(http.StatusConflict, "The page can't be opened from here.")
		}
	}
	answer(w, object{}, err)
}

// showsFolders says whether a folder of this machine can be shown to whoever asks. An iPhone or iPad does it in its Files app.
// Android has no way to show another app a folder that is Studio's own.
func (h *Hub) showsFolders(r *http.Request) bool {
	return isLocal(r) && (h.hasScreen() || h.Kind == "iphone")
}

// showFolder shows it, or gives the address by which the page does.
func (h *Hub) showFolder(path string) (Opened, error) {
	if h.Kind != "iphone" {
		if h.openFile(path) != nil {
			return Opened{}, problem(http.StatusBadGateway, "Nothing on this machine could open that.")
		}
		return Opened{}, nil
	}
	home, _ := os.UserHomeDir()
	files, err := filepath.EvalSymlinks(filepath.Join(home, "Videos")) // the app's folder in Files (OnThisPhone.swift)
	real, err2 := filepath.EvalSymlinks(path)
	if err != nil || err2 != nil {
		return Opened{}, problem(http.StatusNotFound, "That folder has moved or gone.")
	}
	if in, err := filepath.Rel(files, real); err != nil || !filepath.IsLocal(in) {
		return Opened{}, problem(http.StatusConflict, "That one is kept where the Files app can't show it.")
	}
	return Opened{URL: (&url.URL{Scheme: "shareddocuments", Path: real}).String()}, nil
}

func (h *Hub) openShoot(r *http.Request) (Opened, error) {
	var ask struct {
		What string `json:"what"`
	}
	if err := body(r, &ask); err != nil {
		return Opened{}, err
	}
	if !h.showsFolders(r) {
		return Opened{}, problem(http.StatusConflict, "That only opens on the machine the shoot is on.")
	}
	for _, s := range h.listed() {
		if !s.Is(r.PathValue("key")) {
			continue
		}
		if ask.What != "edit" {
			return h.showFolder(s.Dir)
		}
		if s.Edit == "" {
			return Opened{}, problem(http.StatusNotFound, "There's no edit in this shoot yet.")
		}
		bare := h.premiere.On() && justMade(s.Edit, s.Dir) // looked at first: Premiere may save it
		v, err := h.showFolder(s.Edit)
		if err == nil && bare {
			if _, err := h.bring(bringAsk{shoot: s.Edit}, nil); err != nil {
				log.Print("No subtitles were added to a shoot's edit: ", err)
			}
		}
		return v, err
	}
	return Opened{}, problem(http.StatusNotFound, "That shoot has moved or gone.")
}

// tryAgain has PiPrompter do the step that stopped once more, for a shoot in its queue. It does what follows as it was set to.
func (h *Hub) tryAgain(r *http.Request) error {
	list := h.listed()
	i := slices.IndexFunc(list, func(s shoots.Shoot) bool { return s.Is(r.PathValue("key")) })
	if i < 0 {
		return problem(http.StatusNotFound, "That shoot has moved or gone.")
	}
	n := slices.IndexFunc(list[i].Steps, func(s shoots.Step) bool { return s.State == "failed" })
	if n < 0 {
		return problem(http.StatusConflict, "Nothing has stopped in this shoot.")
	}
	var got struct {
		Jobs []struct {
			Stamp string `json:"stamp"`
			Facts struct {
				Shoot   string `json:"shoot"`
				Session string `json:"session"`
			} `json:"facts"`
		} `json:"jobs"`
	}
	if err := h.app(r.Context(), thePrompter, "GET", "/jobs", nil, &got); err != nil {
		return problem(http.StatusConflict, "%s", err.Error())
	}
	dir, err := os.Stat(list[i].Dir)
	if err != nil {
		return problem(http.StatusNotFound, "That shoot has moved or gone.")
	}
	for _, j := range got.Jobs {
		// The same folder can be written in two ways: an iPad's own has a link in its path.
		if at, err := os.Stat(cmp.Or(j.Facts.Shoot, j.Facts.Session)); err != nil || !os.SameFile(at, dir) {
			continue
		}
		if err := h.app(r.Context(), thePrompter, "POST", "/jobs", object{"stamp": j.Stamp, "stage": list[i].Steps[n].Step}, nil); err != nil {
			return problem(http.StatusConflict, "%s", err.Error())
		}
		return nil
	}
	return problem(http.StatusNotFound, "PiPrompter doesn’t have this shoot in its list.")
}

func (h *Hub) change(r *http.Request) error {
	var ask struct {
		Theme    *string `json:"theme"`
		Premiere *int    `json:"premiere"`
		Open     *bool   `json:"open_to_network"`
		Hire     *bool   `json:"hire"`
		Sound    *string `json:"sound_editor"`
		Add      string  `json:"add_shoots"`
		Projects *string `json:"projects"` // where new projects' folders are made
		Remove   string  `json:"remove_shoots"`
		Link     *string `json:"link"`
		Cloud    *bool   `json:"cloud"`
		PIN      string  `json:"link_pin"` // the other machine's
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	if !isLocal(r) && (ask.Open != nil || ask.Add != "" || ask.Remove != "" || ask.Link != nil || ask.Cloud != nil || ask.Projects != nil) {
		return problem(http.StatusForbidden, "Change that on the machine itself.")
	}
	if ask.Cloud != nil {
		if err := h.setCloud(*ask.Cloud); err != nil {
			return err
		}
	}
	next := h.snapshot()
	if ask.Theme != nil {
		if !themes[*ask.Theme] {
			return problem(http.StatusBadRequest, "There's no colour theme with that name.")
		}
		if err := suite.SetTheme(h.Dir, *ask.Theme); err != nil {
			return saved(err)
		}
	}
	if ask.Premiere != nil {
		if *ask.Premiere != 0 && !suite.PremiereYear(*ask.Premiere) {
			return problem(http.StatusBadRequest, "That isn't a Premiere year.")
		}
		if err := suite.SetPremiere(h.Dir, *ask.Premiere); err != nil {
			return saved(err)
		}
	}
	if ask.Projects != nil {
		if !suite.KnowsProjectsPlace(h.Dir) {
			return problem(http.StatusConflict, "Prompter needs updating first, then open it once. Until then it would still put new projects where it always has.")
		}
		place, err := newFolder(*ask.Projects)
		if err != nil {
			return err
		}
		if err := suite.SetProjectsPlace(h.Dir, place); err != nil {
			return saved(err)
		}
	}
	if ask.Add != "" || ask.Remove != "" {
		add := ""
		if ask.Add != "" {
			var err error
			if add, err = cleanFolder(ask.Add); err != nil {
				return err
			}
		}
		if err := suite.ChangeShootFolders(h.Dir, add, ask.Remove); err != nil {
			return saved(err)
		}
	}
	if ask.Link != nil {
		link, p, err := h.checkLink(r.Context(), *ask.Link)
		if err != nil {
			return err
		}
		if link != next.Link {
			next.Link, next.LinkToken = link, ""
			next.LinkName, next.LinkKind, next.LinkCalled = p.Machine, p.Kind, chosenName(p.Called)
			next.Beside = without(next.Beside, link) // it is one or the other
		}
		if ask.PIN != "" && link != "" {
			if next.LinkToken, err = h.signInTo(r, link, ask.PIN); err != nil {
				return err
			}
		}
	}
	moved := ask.Open != nil && *ask.Open != h.openToNetwork(next)
	if ask.Open != nil {
		next.Open = ask.Open
	}
	if ask.Hire != nil {
		next.NoHire = !*ask.Hire
	}
	if ask.Sound != nil {
		if _, ok := editorNamed(*ask.Sound); !ok && *ask.Sound != "" {
			return problem(http.StatusBadRequest, "Studio doesn't know that editing program.")
		}
		next.SoundEditor = *ask.Sound
	}
	if ask.Open == nil && ask.Link == nil && ask.Hire == nil && ask.Sound == nil {
		return nil
	}
	if err := suite.WriteJSON(h.settingsPath(), next); err != nil {
		return problem(http.StatusInternalServerError, "The setting couldn't be saved. Is the disk full?")
	}
	h.mu.Lock()
	h.settings = next
	h.mu.Unlock()
	if moved {
		if err := h.relisten(next); err != nil {
			return err
		}
		h.partsToo(*ask.Open)
		if !*ask.Open {
			h.closeThroughs()
		}
	}
	return nil
}

// newFolder is a folder the person typed that Studio may make, when the folder it is in is there.
func newFolder(f string) (string, error) {
	if at, err := cleanFolder(f); err == nil {
		return at, nil
	}
	f = strings.Trim(strings.TrimSpace(f), `"`)
	in, err := cleanFolder(filepath.Dir(f))
	if err != nil || filepath.Base(f) == "." || filepath.Base(f) == string(filepath.Separator) {
		return "", problem(http.StatusBadRequest, "There's no folder at %s", f)
	}
	at := filepath.Join(in, filepath.Base(f))
	if err := os.Mkdir(at, 0o755); err != nil {
		return "", problem(http.StatusBadRequest, "That folder couldn't be made: %s", at)
	}
	return at, nil
}

func cleanFolder(f string) (string, error) {
	f = strings.Trim(strings.TrimSpace(f), `"`)
	if rest, ok := strings.CutPrefix(f, "~"); ok && (rest == "" || rest[0] == '/' || runtime.GOOS == "windows" && rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			f = filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(f) || !suite.Exists(f) {
		return "", problem(http.StatusBadRequest, "There's no folder at %s", f)
	}
	return filepath.Clean(f), nil
}
