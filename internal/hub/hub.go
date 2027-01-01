// Package hub is GORILLAGEAR Studio's light service: a web page and the small
// API behind it. It does nothing until a page asks.
package hub

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/desktop"
	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/kit"
	"github.com/sleeypyshoes/gorillagear-studio/internal/library"
	"github.com/sleeypyshoes/gorillagear-studio/internal/plugins"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/rescue"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

const DefaultPort = 8070

var (
	// Kept alone on its line: the release reads it. packaging/try_pi.sh builds others, to update between.
	Version = "0.45.0"
)

// Settings are the hub's own, kept in hub.json in the shared folder.
type Settings struct {
	Open *bool  `json:"open_to_network,omitempty"` // nil: a Pi is open, a computer isn't
	Link string `json:"link,omitempty"`            // the other machine's hub
	// What that machine is called, so that it is known again at another address.
	LinkName   string `json:"link_name,omitempty"`
	LinkKind   string `json:"link_kind,omitempty"`
	LinkCalled string `json:"link_called,omitempty"` // by a person: names.go
	Called     string `json:"called,omitempty"`      // this machine, by a person
	ID         string `json:"id,omitempty"`          // this machine's, for good
	// What signs this hub in to the other one, if that has a PIN.
	LinkToken   string   `json:"link_token,omitempty"`
	Beside      []Beside `json:"beside,omitempty"`       // more machines with Studio on them: beside.go
	SoundEditor string   `json:"sound_editor,omitempty"` // what sound-only edits are made for. "": whichever is here
	NoHire      bool     `json:"no_hire,omitempty"`      // no links to GORILLAGEAR's hire on the page
	Cloud       bool     `json:"cloud,omitempty"`        // the projects are kept in the person's cloud too
	// What this machine's file is called there.
	CloudDevice string `json:"cloud_device,omitempty"`
}

type Hub struct {
	Dir     string // the shared Studio folder
	Kind    string // what sort of machine this is
	Machine string

	mu       sync.Mutex
	settings Settings
	listener net.Listener
	port     int
	server   *http.Server

	lister   shoots.Lister
	appsMu   sync.Mutex
	toolsMu  sync.Mutex
	toldHow  map[string]string // how each AI was last told to behave (behave.go)
	apps     []suite.App
	appsAt   time.Time
	starting sync.Mutex // held while an app is started for a section
	ordering sync.Mutex // held while Multicam is told a running order, so that the newest is the last it hears

	telling     sync.Mutex // the same, for PiPrompter and the projects
	asking      sync.Mutex // the same, for PiPrompter and what an AI wants a yes for
	goTo        *Go        // the screen Studio's windows were turned to last (screens.go)
	windows     onScreen
	devicePages devicePages // shown.go
	far         farLine     // to a guest who comes by an ordinary link (far.go)
	heard       heardNote
	copying     copying  // copysetup.go
	rooms       rooms    // rooms.go
	finds       kitFinds // what an AI found to add (addkit_tools.go)
	turnsIn     time.Duration
	opensIn     int                  // how many times an app that was started is looked for
	tried       map[string]time.Time // when an app was last started for an AI, under starting

	premiere *premiere.Program // the way to Premiere Pro, on a computer that has it
	copiesMu sync.Mutex
	copies   []workCopy // the timelines AIs may edit, until Studio closes
	editing  sync.Mutex // held while one of them is changed
	hearing  *shoots.Hearing
	edits    *edits.Store // what the Editor page shows
	edit     editing
	drafts   sending
	eachLook time.Duration // at a video that is being made
	eachOpen time.Duration // between looks at a Premiere that is starting

	subtitlesMu sync.Mutex // one correction at a time

	stood statusNote // how the machine was doing, a moment ago

	updating updating
	seen     lastSeen
	closed   chan struct{}
	closing  sync.Once
	Replaced chan struct{} // closed once an update has put another hub in this one's place

	guesses    guesses
	askers     askers       // devices that wait to be let in
	borrowing  http.Handler // to the cameras of other machines (lend.go)
	lentAt     atomic.Int64 // when another machine last used this one's
	lentNow    atomic.Int32 // and how much of it is going on now
	visits     visits
	told       sync.Map // how those devices say they are, by id: toldNote
	finder     finder
	joining    joining
	users      users      // the AIs that do things here now (using.go)
	usedThere  sync.Map   // and those that did on each other machine when it was last heard: []InUse
	lastStates sync.Map   // and how each of them was doing then: lastState
	compared   sync.Map   // when each machine beside this one was last held against the linked one
	saidHello  sync.Map   // the sign-ins this machine told other ones its name with
	lookingFor sync.Mutex // held while one of the machines beside this one is looked for
	lookedFor  map[string]time.Time
	toldOthers sync.Map // which parts of a phone were told to let other devices in, or not
	entries    entries  // for the windows of a linked machine
	guests     guests
	throughs   throughs    // the ports by which other devices reach AnySync
	calling    meetingLine // to where a guest from anywhere is met
	podcast    *podcasts
	linkedMu   sync.Mutex
	folderMu   sync.Mutex    // one project's folder is made once
	follow     follower      // the files following the folders on the page
	linked     linkedMachine // what the linked machine said it is called
	asked      requests      // what the connected AIs want a yes for
	toClear    sync.Map      // footage an AI has been told to check about in the chat: AI and recording -> toClear
	away       *http.Server  // the door for the internet, while it is open
	awayPort   int
	signIns    signIns // of AIs that come in by it
	meetMu     sync.Mutex
	meeting    bool
	meetNext   time.Time
	shared     Sharing

	cloudMu    sync.Mutex // the same, for the cloud
	clouding   bool
	cloudNext  time.Time
	cloudLast  time.Time
	cloudMark  string // what of this machine's is up there
	cloudState Cloud
	setup      setup      // carrying the cameras and lights over to the linked machine
	carrying   sync.Mutex // held while the lists of settings are read and changed
	syncMu     sync.Mutex
	synced     map[string]time.Time // when AnySync was last asked to do a shoot
	syncJobs   footageJobs          // the folders AnySync is working through for an AI
	draftMu    sync.Mutex
	draft      *plugins.Draft // the one being tried
	draftID    string
	session    *kit.Session // its program, if it controls kit
	runner     []string     // what starts that, if not this program: set in tests
	making     sync.Mutex   // held while an AI writes a plug-in
	editMu     sync.Mutex   // held while a project's edit is written
	worksMu    sync.Mutex
	works      map[string]*editWork // the edits that wait, or waited, for their parts' own: by project

	// Replaced in tests.
	start     func(name string, args ...string) error
	last      func(name string, args ...string) (string, error)
	lines     func(each func(string), name string, args ...string) error
	networks  func() []net.Addr                               // the networks this machine is on
	openPage  func(url, first string, fullscreen *bool) error // first: where it goes before that, if anywhere. nil: as last time
	bringPage func(url, title string, browsers bool) bool     // brings its window that is open to the front
	dressPage func(url string)                                // gives its window that is open Studio's icon
	openLink  func(url string) error                          // in the person's own browser
	openFile  func(path string) error
	whereIs   func(editor string) string // an editing program
	editors   editorsHere
	sounds    *library.Library // stock sounds and music, and the person's own
	rescue    rescues          // lost clips and broken videos
	hasScreen func() bool
	hasKiosk  func() bool // a prompter's screen, on a machine with no desktop
	installer installer
}

func New(dir, kind, machine string) *Hub {
	h := &Hub{Dir: dir, Kind: kind, Machine: machine,
		guesses: guesses{now: time.Now}, askers: askers{now: time.Now},
		start: desktop.Start, last: desktop.Last, lines: desktop.Lines, openFile: desktop.File, openLink: desktop.Link, whereIs: whereIs, hasScreen: desktop.HasScreen, hasKiosk: desktop.HasKiosk,
		networks: func() []net.Addr { a, _ := net.InterfaceAddrs(); return a }}
	h.awayPort = AwayPort
	h.Replaced, h.closed = make(chan struct{}), make(chan struct{})
	h.installer = thisInstaller(kind)
	h.premiere = &premiere.Program{Dir: dir, Tools: h.measures}
	h.hearing = &shoots.Hearing{Dir: dir}
	h.sounds = &library.Library{Dir: dir}
	h.rescue.drives = rescue.Drives
	h.edits, h.eachLook, h.eachOpen = edits.Open(dir), eachLook, time.Second
	h.signIns.now = time.Now
	h.asked.now, h.asked.still = time.Now, func(ai string) bool { return strings.HasPrefix(ai, linkedAI) || h.connections().Still(ai) }
	h.turnsIn, h.opensIn = turnsIn, 75
	pages := &desktop.Pages{Dir: filepath.Join(dir, "windows")}
	if exe, err := os.Executable(); err == nil {
		pages.Look = desktop.Look{ID: "GORILLAGEAR.Studio", Name: "GORILLAGEAR Studio", Program: exe, Args: "--installed"} // the ID is in packaging/studio.iss too
	}
	h.openPage, h.bringPage, h.dressPage = pages.Open, pages.Front, pages.Dress
	if f, err := os.Open(h.settingsPath()); err == nil {
		var s Settings
		if err := suite.ReadJSON(f, &s); err != nil {
			log.Printf("hub.json %v, so the usual settings are used", err)
		} else {
			h.settings = s
		}
		f.Close()
	}
	h.guests = newGuests(h)
	h.podcast = newPodcasts(h.interviewDir())
	h.setup.key, _ = ecdh.X25519().GenerateKey(rand.Reader) // never fails: see crypto/rand
	h.afterUpdate()
	h.server = &http.Server{Handler: h.routes(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	return h
}

func (h *Hub) settingsPath() string { return filepath.Join(h.Dir, "hub.json") }

func (h *Hub) snapshot() Settings {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.settings
}

// Show brings the hub's own window to the front, or opens it. Asked for full screen or not, it opens afresh as asked.
func (h *Hub) Show(full *bool) error {
	if full == nil && h.windowBack(false) {
		return nil
	}
	return h.openOwn(full)
}

func (h *Hub) ownPage() string { return suite.LocalURL(h.Port()) + "/?own=1" }

// openOwn opens the hub's own window afresh, in place of the one there is.
func (h *Hub) openOwn(full *bool) error { return h.openPage(h.ownPage(), "", full) }

// openToNetwork says whether other devices may use this hub.
func (h *Hub) openToNetwork(s Settings) bool {
	if s.Open != nil {
		return *s.Open
	}
	return h.Kind == suite.Pi
}

// Manifest describes the hub itself.
func (h *Hub) Manifest() suite.Manifest {
	return suite.Manifest{Suite: 1, ID: "hub", Name: "GORILLAGEAR Studio", Kind: "hub", By: "GORILLAGEAR", Version: Version, API: 1,
		Repo:   "https://github.com/sleeypyshoes/gorillagear-studio",
		RunsOn: []string{suite.Pi, suite.Windows, suite.Mac},
		Holds:  suite.Held(),
		Window: &suite.Window{Desktop: true, Fullscreen: true},
		Serves: &suite.Serves{Port: h.Port(), Page: "/"}}
}

func (h *Hub) Port() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.port
}

// Listen takes the first free port, starting at the one given.
func (h *Hub) Listen(port int) error {
	h.machineID() // before anybody can ask for it
	host := h.host(h.snapshot())
	var err error
	for p := port; p < port+10; p++ {
		var l net.Listener
		if l, err = net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p))); err == nil {
			h.mu.Lock()
			h.listener, h.port = l, l.Addr().(*net.TCPAddr).Port
			h.mu.Unlock()
			go h.serve(l)
			go h.tend(h.closed)
			go h.keepSetup(h.closed)
			go h.keepSettings(h.closed)
			go h.keepCloud(h.closed)
			go h.keepSame(h.closed)
			if err := h.settleAway(); err != nil {
				log.Print(err)
			}
			h.settleInterview()
			h.dressPage(h.ownPage())
			go h.tellPrompter(context.Background()) // what changed while Studio was closed
			return nil
		}
		if port == 0 {
			break
		}
	}
	return err
}

func (h *Hub) host(s Settings) string {
	if h.openToNetwork(s) {
		return ""
	}
	return "127.0.0.1"
}

func (h *Hub) serve(l net.Listener) {
	if err := h.server.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
		log.Print(err)
	}
}

// relisten moves to the network or back to this machine only, on the same
// port. Requests already being answered carry on.
func (h *Hub) relisten(s Settings) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.listener == nil {
		return nil
	}
	h.listener.Close()
	addr := func(host string) string { return net.JoinHostPort(host, strconv.Itoa(h.port)) }
	l, err := net.Listen("tcp", addr(h.host(s)))
	if err != nil {
		if back, berr := net.Listen("tcp", addr("127.0.0.1")); berr == nil {
			h.listener = back
			go h.serve(back)
		}
		return err
	}
	h.listener = l
	go h.serve(l)
	return nil
}

func (h *Hub) Close() {
	h.closing.Do(func() { close(h.closed) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	h.mu.Lock()
	if h.away != nil {
		h.away.Close()
		h.away = nil
	}
	h.mu.Unlock()
	h.closeDoor()
	h.closeThroughs()
	h.server.Shutdown(ctx)
	h.premiere.Close()
	h.hearing.Close()
	h.draftMu.Lock()
	h.stopTrying()
	h.draftMu.Unlock()
}

// Apps looks at most once a second, however many pages are open.
func (h *Hub) Apps(ctx context.Context) []suite.App {
	h.appsMu.Lock()
	defer h.appsMu.Unlock()
	if time.Since(h.appsAt) > time.Second {
		h.apps, h.appsAt = suite.Discover(context.WithoutCancel(ctx), h.Dir, h.Kind), time.Now()
	}
	return h.apps
}

func (h *Hub) forgetApps() {
	h.appsMu.Lock()
	h.appsAt = time.Time{}
	h.appsMu.Unlock()
}

// Problem is an error the person can read.
type Problem struct {
	Status int
	Text   string
}

func (p Problem) Error() string { return p.Text }

func problem(status int, format string, args ...any) error {
	return Problem{status, fmt.Sprintf(format, args...)}
}

func answer(w http.ResponseWriter, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if _, ok := err.(needsPIN); ok {
		w.WriteHeader(http.StatusUnauthorized)
		v = map[string]any{"error": err.Error(), "needs_pin": true}
	} else if err != nil {
		var p Problem
		if !errors.As(err, &p) {
			log.Print(err)
			p = Problem{http.StatusInternalServerError, "Something went wrong. Try again."}
		}
		w.WriteHeader(p.Status)
		said := map[string]any{"error": p.Text}
		var s unanswered
		if errors.As(err, &s) && s.Why != "" {
			said["away"], said["using"] = s.Why, append([]InUse{}, s.Using...)
			if s.Last != nil {
				said["last"] = s.Last
			}
		}
		v = said
	}
	json.NewEncoder(w).Encode(v)
}

// isLocal says whether the request is from this machine's own screen. One that
// another program on this machine passed on for someone else is not.
func isLocal(r *http.Request) bool {
	ip := from(r)
	return ip != nil && ip.IsLoopback() && !passedOn(r)
}

func from(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil
	}
	return net.ParseIP(host)
}

// passedOn spots a request that a proxy or a tunnel on this machine is handing
// over: who really sent it can't be known here.
func passedOn(r *http.Request) bool {
	for _, name := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip", "Tailscale-Funnel-Request"} {
		if r.Header.Get(name) != "" {
			return true
		}
	}
	return false
}

// shared is 100.64.0.0/10: the addresses a person's own devices have to each
// other on a private network such as Tailscale.
var shared = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// nearby says whether the request is from this machine's own network: a home
// or studio address, or one inside a network this machine is on itself.
func (h *Hub) nearby(r *http.Request) bool {
	ip := from(r)
	if ip == nil || passedOn(r) {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || shared.Contains(ip) {
		return true
	}
	for _, a := range h.networks() {
		if n, ok := a.(*net.IPNet); ok && n.Contains(ip) {
			return true
		}
	}
	return false
}

// hostOnly is the name the browser used to reach this hub, without the port.
func hostOnly(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.Host); err == nil {
		return host
	}
	return strings.Trim(r.Host, "[]")
}
