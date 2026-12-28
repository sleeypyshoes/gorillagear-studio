package hub

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Interviews with a guest who joins by a link, on the home network or from anywhere (meeting.go).
// internal/interview runs them; here is what ties them to the hub: its pages,
// the guest's door, the cameras in Multicam, and AnySync afterwards.

// GuestPort is the first tried for the guest's door. That door is only open while there is an interview.
const GuestPort = 8443

type guests struct {
	room *interview.Room

	mu       sync.Mutex // of what is below
	server   *http.Server
	port     int
	addr     string // this machine's, as the certificate has it
	problem  string // why the door isn't open
	asked    bool   // AnySync was asked, and how that went is in syncSaid
	syncSaid string
	readying time.Time // when a call screen that isn't ready yet last said it's open
	first    int
}

// callSettings are remembered from one interview to the next.
type callSettings struct {
	Host    string `json:"host"`
	Mirror  bool   `json:"mirror"`  // the call screen is behind a prompter's glass
	Cameras *bool  `json:"cameras"` // Record starts Multicam's cameras too; nil is yes
}

func (h *Hub) interviewDir() string { return filepath.Join(h.Dir, "interviews") }

func newGuests(h *Hub) guests {
	r := &interview.Room{Dir: h.interviewDir(), Roots: func() []string { return suite.ShootFolders(h.Dir) },
		Free: func(dir string) (uint64, bool) { free, _, err := suite.Space(dir); return free, err == nil }}
	r.Open()
	return guests{room: r, first: GuestPort}
}

func (h *Hub) callSettings() callSettings {
	var s callSettings
	if f, err := os.Open(filepath.Join(h.interviewDir(), "settings.json")); err == nil {
		defer f.Close()
		if suite.ReadJSON(f, &s) != nil {
			return callSettings{}
		}
	}
	return s
}

func (h *Hub) setCall(change func(*callSettings)) error {
	s := h.callSettings()
	change(&s)
	if err := os.MkdirAll(h.interviewDir(), 0o700); err != nil {
		return err
	}
	return suite.WriteJSON(filepath.Join(h.interviewDir(), "settings.json"), s)
}

func (s callSettings) cameras() bool { return s.Cameras == nil || *s.Cameras }

// inWords is for the page: what the interview said, in its own words.
func inWords(err error) error {
	var p interview.Problem
	if errors.As(err, &p) {
		return problem(http.StatusConflict, "%s", string(p))
	}
	return saved(err)
}

type interviewState struct {
	Interview *interview.View `json:"interview"` // null when there is none
	Link      string          `json:"link,omitempty"`
	QR        string          `json:"qr,omitempty"`
	QRSize    int             `json:"qr_size,omitempty"`
	Problem   string          `json:"problem,omitempty"` // why the link won't work
	Host      string          `json:"host"`
	Mirror    bool            `json:"mirror"`
	Cameras   bool            `json:"cameras"` // start them too
	Multicam  bool            `json:"multicam"`
	Ready     bool            `json:"ready"`                    // it's known where shoots go
	Screen    bool            `json:"can_open_screen"`          // there is a screen to put the call on: this machine's, or on a phone the page itself
	Prompter  bool            `json:"on_prompter"`              // and that screen is the prompter's, on a machine with no desktop
	This      string          `json:"on_this_device,omitempty"` // the call screen for the device that asks, with its own camera and microphone
	Lined     bool            `json:"lined_up"`
	Sync      string          `json:"sync_problem,omitempty"`
	Folder    string          `json:"folder,omitempty"`
	Meeting   meetingState    `json:"meeting"`
	Checked   string          `json:"checked,omitempty"` // "ok" once the link opened from the internet, or why it didn't
	Readying  bool            `json:"getting_ready"`     // the call screen is open, and Ready hasn't been pressed on it
	Own       []interview.Own `json:"own"`               // each recording there should be, and whether it has come
}

func (h *Hub) interviewState(r *http.Request) interviewState {
	h.settleInterview()
	s, v := h.callSettings(), h.guests.room.Look()
	st := interviewState{Interview: v, Host: s.Host, Mirror: s.Mirror, Cameras: s.cameras(), Prompter: h.hasKiosk(), Meeting: h.meetingState(), Own: []interview.Own{}}
	st.Screen = h.hasScreen() || st.Prompter || h.onPhone() && isLocal(r)
	for _, f := range suite.ShootFolders(h.Dir) {
		st.Ready = st.Ready || suite.Exists(f)
	}
	if a, ok := find(h.Apps(r.Context()), "multicam"); ok {
		st.Multicam = a.Running
	}
	if v == nil {
		return st
	}
	h.guests.mu.Lock()
	addr, open := h.guests.addr, h.guests.server != nil
	st.Sync = h.guests.syncSaid
	h.guests.mu.Unlock()
	st.Link, st.Problem, st.Checked = h.guestLink(v)
	st.Readying = h.readying()
	if a := h.guests.room.About(); a != nil {
		st.Own = a.Recordings
	}
	if st.Link != "" {
		st.QR, st.QRSize, _ = interview.QR(st.Link)
	}
	switch {
	case h.onPhone():
	case isLocal(r) && !h.hasScreen():
		st.This = "/interview.html"
	case !isLocal(r) && open && h.nearby(r):
		// A browser lets a page use the camera only over https, so it goes by the guest's door. What is after the # is never sent.
		st.This = "https://" + net.JoinHostPort(addr, strconv.Itoa(v.Port)) + "/studio/interview.html#" + v.HostKey
	}
	if v.Folder != "" {
		st.Folder, st.Lined = filepath.Base(v.Folder), shoots.Timelined(v.Folder)
	}
	return st
}

// guestLink is what the guest is sent, why it won't work, and for one that opens anywhere what came of trying it.
func (h *Hub) guestLink(v *interview.View) (link, why, checked string) {
	switch v.Way {
	case interview.ByPoint:
		link, why = h.awayLink(v.Key)
		return link, why, h.linkChecked()
	case interview.ByLink:
		return h.farLink(v)
	}
	h.guests.mu.Lock()
	defer h.guests.mu.Unlock()
	if h.guests.server != nil {
		link = "https://" + net.JoinHostPort(h.guests.addr, strconv.Itoa(v.Port)) + "/i/" + v.Key
	}
	return link, h.guests.problem, ""
}

func (h *Hub) interviewRoutes(mux *http.ServeMux) {
	const at = "/api/interview"
	room := h.guests.room
	mux.HandleFunc("GET "+at, func(w http.ResponseWriter, r *http.Request) { answer(w, h.interviewState(r), nil) })
	mux.HandleFunc("POST "+at+"/invite", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Name      string   `json:"name"`
			Host      string   `json:"host"`
			Questions []string `json:"questions"`
			LetGo     bool     `json:"let_go"`
			Guest     string   `json:"guest"`
			Way       string   `json:"way"` // how the guest gets here: "" is by an ordinary link that opens anywhere
		}
		err := body(r, &ask)
		if err == nil {
			err = h.invite(ask.Name, ask.Host, ask.Guest, ask.Questions, ask.LetGo, interview.Way(ask.Way))
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("GET "+at+"/find", func(w http.ResponseWriter, r *http.Request) {
		v, err := h.findEachOther(r)
		answer(w, v, err)
	})
	mux.HandleFunc("POST "+at+"/meeting", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.setUpMeeting(r)) })
	mux.HandleFunc("POST "+at+"/meeting/forget", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.forgetMeeting()) })
	mux.HandleFunc("POST "+at+"/do", func(w http.ResponseWriter, r *http.Request) {
		var ask interview.Do
		err := body(r, &ask)
		if err == nil {
			err = h.interviewDo(ask)
		}
		answer(w, struct{}{}, err)
	})
	mux.HandleFunc("POST "+at+"/settings", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.changeCall(r)) })
	mux.HandleFunc("POST "+at+"/screen", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			Full bool `json:"fullscreen"`
		}
		var v Opened
		err := body(r, &ask)
		if err == nil {
			v, err = h.callScreen(ask.Full, isLocal(r))
		}
		answer(w, v, err)
	})
	mux.HandleFunc("POST "+at+"/getting-ready", func(w http.ResponseWriter, r *http.Request) { h.getReady(); answer(w, struct{}{}, nil) })
	mux.HandleFunc("POST "+at+"/folder", func(w http.ResponseWriter, r *http.Request) {
		v := room.Look()
		var at Opened
		var err error
		if !h.showsFolders(r) {
			err = problem(http.StatusConflict, "The folder only opens on the machine it's on.")
		} else if v == nil || v.Folder == "" {
			err = problem(http.StatusConflict, "That folder couldn't be opened. Is its drive plugged in?")
		} else {
			at, err = h.showFolder(v.Folder)
		}
		answer(w, at, err)
	})
	mux.HandleFunc("POST "+addedPath, func(w http.ResponseWriter, r *http.Request) {
		take, _ := strconv.Atoi(r.URL.Query().Get("take"))
		answer(w, struct{}{}, h.addGuestFile(r.Context(), take, r.URL.Query().Get("name"), r.Body))
	})
	mux.HandleFunc("POST "+at+"/sync", func(w http.ResponseWriter, r *http.Request) { answer(w, struct{}{}, h.syncInterview(r.Context())) })
	for path, do := range h.callRoutes() {
		method, rest, _ := strings.Cut(path, " ")
		mux.HandleFunc(method+" "+at+rest, func(w http.ResponseWriter, r *http.Request) {
			v, err := do(r)
			answer(w, v, err)
		})
	}
	mux.HandleFunc("GET "+at+"/camera/{id}", h.picture)
	mux.HandleFunc("GET "+at+"/still/{id}", h.still)
	// The call on the prompter's screen asks for the prompter's microphone every few seconds: it opens for one program only.
	mux.HandleFunc("POST "+at+"/microphone", func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			answer(w, nil, problem(http.StatusForbidden, "Only this machine's own screen needs that."))
			return
		}
		var got struct {
			Free bool `json:"free"`
		}
		err := h.app(r.Context(), thePrompter, "POST", "/api/lend-microphone", object{"seconds": 20}, &got)
		if err != nil {
			log.Printf("The prompter's microphone for the call: %v", err) // it may not have it, or be from before it could lend it
		}
		answer(w, got, nil)
	})
	for path, do := range room.PageRoutes(interview.HostSide) {
		method, rest, _ := strings.Cut(path, " ")
		mux.HandleFunc(method+" "+at+rest, func(w http.ResponseWriter, r *http.Request) {
			h.seen.page() // the call screen counts as Studio being open
			v, err := do(r)
			answer(w, v, inWords(err))
		})
	}
}

// getReady is said every two seconds by a call screen that is open but on which Ready hasn't been pressed.
func (h *Hub) getReady() {
	h.guests.mu.Lock()
	defer h.guests.mu.Unlock()
	h.guests.readying = time.Now()
}

func (h *Hub) readying() bool {
	h.guests.mu.Lock()
	defer h.guests.mu.Unlock()
	return time.Since(h.guests.readying) < 6*time.Second && !h.guests.room.ScreenOpen()
}

func (h *Hub) invite(name, host, guest string, questions []string, letGo bool, way interview.Way) error {
	switch way {
	case "":
		way = interview.ByLink
	case interview.ByPoint:
		if _, ok := h.point(); !ok {
			return problem(http.StatusConflict, "Set up the meeting point first.")
		}
	case interview.ByLink, interview.ByWiFi:
	default:
		return problem(http.StatusBadRequest, "That wasn't understood.")
	}
	room := h.guests.room
	if err := room.Invite(name, host, guest, questions, 0, letGo, way); err != nil {
		return inWords(err)
	}
	h.setCall(func(s *callSettings) { s.Host = room.Look().Host })
	h.guests.mu.Lock()
	h.guests.asked, h.guests.syncSaid = false, ""
	h.guests.mu.Unlock()
	h.settleInterview()
	return nil
}

func (h *Hub) changeCall(r *http.Request) error {
	var ask struct {
		Mirror  *bool `json:"mirror"`
		Cameras *bool `json:"cameras"`
	}
	if err := body(r, &ask); err != nil {
		return err
	}
	return saved(h.setCall(func(s *callSettings) {
		if ask.Mirror != nil {
			s.Mirror = *ask.Mirror
		}
		if ask.Cameras != nil {
			s.Cameras = ask.Cameras
		}
	}))
}

// hostRoutes are what the call screen asks for besides the call itself, when it comes by the guest's door.
func (h *Hub) hostRoutes() map[string]func(*http.Request) (any, error) {
	said := func(err error) error { // the door knows an interview's words only
		var p Problem
		if errors.As(err, &p) {
			return interview.Problem(p.Error())
		}
		return err
	}
	list := map[string]func(*http.Request) (any, error){
		"GET /state": func(*http.Request) (any, error) {
			v, out := h.guests.room.Look(), object{"mirror": h.callSettings().Mirror}
			if out["interview"] = v; v != nil {
				link, _, _ := h.guestLink(v)
				out["link"] = link
				out["qr"], out["qr_size"], _ = interview.QR(link)
			}
			return out, nil
		},
		"POST /getting-ready": func(*http.Request) (any, error) { h.getReady(); return struct{}{}, nil },
		"GET /find":           h.findEachOther,
		"POST /settings":      func(r *http.Request) (any, error) { return struct{}{}, said(h.changeCall(r)) },
		"POST /do": func(r *http.Request) (any, error) {
			var ask interview.Do
			if err := interview.Body(r, &ask); err != nil {
				return nil, err
			}
			return struct{}{}, said(h.interviewDo(ask))
		},
	}
	for path, do := range h.callRoutes() {
		list[path] = func(r *http.Request) (any, error) { v, err := do(r); return v, said(err) }
	}
	return list
}

// isPiece is what pages send that isn't JSON: recordings, the podcast's music and the person's sounds. As a kind of its own, another website can't send it unasked either.
func isPiece(r *http.Request, kind string) bool {
	return kind == "application/octet-stream" && (strings.HasPrefix(r.URL.Path, "/api/interview/pieces/") || strings.HasPrefix(r.URL.Path, "/api/interview/passed/") || r.URL.Path == addedPath || r.URL.Path == musicPath || r.URL.Path == soundsAt+"/add")
}

func (h *Hub) interviewDo(ask interview.Do) error {
	was := h.guests.room.Look()
	if err := h.guests.room.Do(ask); err != nil {
		return inWords(err)
	}
	now := h.guests.room.Look()
	if was != nil && (was.Phase == interview.Recording) != (now != nil && now.Phase == interview.Recording) {
		go h.camerasToo(was.Phase != interview.Recording)
	}
	h.settleInterview()
	if now == nil || now.Phase == interview.Over {
		go h.callForPrompter(nil)
	}
	return nil
}

// callForPrompter tells PiPrompter which folder and name the cameras' recording belongs to, as it follows Multicam and would
// otherwise begin a shoot of its own each time Record is pressed. With nothing the call is over. An older one can't be told.
func (h *Hub) callForPrompter(v *interview.View) {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	say := object{"folder": "", "name": ""}
	if v != nil {
		say = object{"folder": v.Folder, "name": v.Name}
	}
	if err := h.app(ctx, thePrompter, "POST", "/api/interview", say, nil); err != nil && v != nil {
		log.Printf("PiPrompter and the interview: %v", err)
	}
}

// camerasToo starts and stops Multicam's cameras with the interview. The interview doesn't depend on them.
func (h *Hub) camerasToo(on bool) {
	if on && !h.callSettings().cameras() {
		return
	}
	if v := h.guests.room.Look(); !on && (v == nil || !v.Cameras) {
		return
	}
	if on {
		h.callForPrompter(h.guests.room.Look()) // before the cameras, which it follows
	}
	var got struct {
		Errors map[string]*string `json:"errors"`
	}
	if err := h.app(context.Background(), "multicam", "POST", "/api/record_all", object{"on": on, "source": "interview"}, &got); err != nil {
		if !on {
			log.Printf("Multicam's cameras after the interview: %v", err)
		}
		return
	}
	filmed := []string{}
	for _, c := range h.pictures(context.Background()) {
		if e, told := got.Errors[c.ID]; told && e == nil {
			filmed = append(filmed, c.Name)
		}
	}
	for _, e := range got.Errors {
		if on && e == nil {
			h.guests.room.Note(func(t *interview.Talk) { t.Cameras, t.Filmed = true, filmed })
			return
		}
	}
}

// callScreen puts the call on this machine's own screen. One that is there is left alone: it is what records the host.
// In the app on a phone the page that asked becomes it.
func (h *Hub) callScreen(full, local bool) (Opened, error) {
	if h.onPhone() && !local {
		return Opened{}, problem(http.StatusConflict, "Open the call screen in the Studio app itself.")
	}
	kiosk := h.hasKiosk()
	if !h.hasScreen() && !kiosk && !h.onPhone() {
		return Opened{}, problem(http.StatusConflict, "This machine has no screen Studio can use.")
	}
	if h.guests.room.ScreenOpen() {
		return Opened{}, problem(http.StatusConflict, "The call screen is open already.")
	}
	if h.readying() {
		return Opened{}, problem(http.StatusConflict, "The call screen is open already. Press Ready on it.")
	}
	if h.onPhone() {
		return Opened{URL: "/interview.html?in=app"}, nil
	}
	page := suite.LocalURL(h.Port()) + "/interview.html"
	if kiosk { // over the prompter, with nobody there to press anything: it starts by itself and goes by itself
		h.forgetApps() // a read may have begun this second
		if a, ok := find(h.Apps(context.Background()), thePrompter); ok && (slices.Contains(a.Busy, "prompting") || slices.Contains(a.Busy, "recording")) {
			return Opened{}, problem(http.StatusConflict, "The prompter is in use. Stop it there first.")
		}
		page, full = page+"?in=prompter", true
	}
	if h.openPage(page, "", &full) != nil {
		return Opened{}, problem(http.StatusConflict, "The call screen couldn't be opened. Is Chrome, Edge or Chromium on this machine?")
	}
	return Opened{}, nil
}

type livePicture struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// pictures are the cameras in Multicam that the guest could see the host by.
func (h *Hub) pictures(ctx context.Context) []livePicture {
	out := []livePicture{}
	var got struct {
		Cameras []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
			State   struct {
				Connected bool `json:"connected"`
			} `json:"state"`
		} `json:"cameras"`
	}
	if h.app(ctx, "multicam", "GET", "/api/state", nil, &got) == nil {
		for _, c := range got.Cameras {
			if c.Enabled && c.State.Connected {
				out = append(out, livePicture{c.ID, c.Name})
			}
		}
	}
	return out
}

// picture passes a camera's live picture on from Multicam, so that it comes from the page's own address: a browser won't
// send on one that doesn't.
func (h *Hub) picture(w http.ResponseWriter, r *http.Request) {
	a, ok := find(h.Apps(r.Context()), "multicam")
	if !ok || !a.Running || a.Port == 0 {
		answer(w, nil, problem(http.StatusConflict, "Multicam isn't open."))
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", suite.LocalURL(a.Port)+"/stream/"+url.PathEscape(r.PathValue("id"))+"?fps=30", nil)
	if err != nil {
		answer(w, nil, err)
		return
	}
	res, err := (&http.Client{Transport: suite.Client.Transport}).Do(req)
	if err != nil {
		answer(w, nil, problem(http.StatusConflict, "Multicam didn't answer."))
		return
	}
	defer res.Body.Close()
	kind := res.Header.Get("Content-Type")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(kind, "multipart/x-mixed-replace") {
		answer(w, nil, problem(http.StatusConflict, "That camera has no live picture."))
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	flush, _ := w.(http.Flusher)
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			if flush != nil {
				flush.Flush()
			}
		}
		if err != nil {
			if err != io.EOF && r.Context().Err() == nil {
				log.Printf("a camera's picture for the interview: %v", err)
			}
			return
		}
	}
}

// ---- The guest's door

// homeAddress is this machine's on the network it uses. Nothing is sent to find out. Some studios' networks don't have the
// usual home addresses; nearby still only lets in who is on the same one.
func (h *Hub) homeAddress() string {
	var found []net.IP
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil {
		found = append(found, c.LocalAddr().(*net.UDPAddr).IP)
		c.Close()
	}
	for _, a := range h.networks() {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() && !shared.Contains(n.IP) {
			found = append(found, n.IP)
		}
	}
	for _, ip := range found {
		if ip.IsPrivate() {
			return ip.String()
		}
	}
	if len(found) > 0 {
		return found[0].String()
	}
	return ""
}

// settleInterview opens or shuts the guest's door as the interview needs, and has AnySync line it up once it's all here.
func (h *Hub) settleInterview() {
	g := &h.guests
	g.mu.Lock()
	port, open := g.room.Live()
	h.settleMeeting(open)
	addr := g.addr
	if open {
		addr = h.homeAddress()
	}
	if g.server != nil && (!open || addr != g.addr) {
		g.server.Close()
		g.server = nil
	}
	if g.problem = ""; open && g.server == nil {
		if addr == "" {
			g.problem = "This machine isn’t on a home network, so nobody can open the link."
		} else if err := h.openDoor(addr, port); err != nil {
			log.Print(err)
			g.problem = "The link couldn’t be opened on this machine. Restart Studio and try again."
		}
	}
	v := g.room.Look()
	ask := !g.asked && v != nil && v.Phase == interview.Over && len(v.Takes) > 0 && v.Waiting == 0 && !v.Cameras && !v.Synced
	g.asked = g.asked || ask
	g.mu.Unlock()
	if ask {
		if err := h.syncInterview(context.Background()); err != nil {
			g.mu.Lock()
			g.syncSaid = err.Error()
			g.mu.Unlock()
		}
	}
}

func (h *Hub) openDoor(addr string, port int) error {
	g := &h.guests
	cert, err := interview.Certificate(h.interviewDir(), []string{addr, "127.0.0.1"}, time.Now())
	if err != nil {
		return err
	}
	ports := []int{port} // a link that was sent has its port in it
	if port == 0 {
		ports = nil
		for i := range 10 {
			ports = append(ports, g.first+i)
		}
	}
	var l net.Listener
	for _, p := range ports {
		if l, err = net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(p))); err == nil {
			break
		}
	}
	if err != nil {
		return err
	}
	if port == 0 {
		if err := g.room.SetPort(l.Addr().(*net.TCPAddr).Port); err != nil {
			l.Close()
			return err
		}
	}
	files, _ := fs.Sub(webFiles, "web")
	g.addr = addr
	g.server = &http.Server{Handler: &interview.Door{Room: g.room, Files: files, Nearby: h.nearby, Host: h.hostRoutes(), Camera: h.picture, Still: h.still, Find: h.findEachOther}, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Minute, IdleTimeout: time.Minute, ErrorLog: log.New(io.Discard, "", 0), // each browser says no to the certificate first
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}}
	go g.server.ServeTLS(l, "", "")
	return nil
}

func (h *Hub) closeDoor() {
	h.settleMeeting(false)
	h.guests.mu.Lock()
	defer h.guests.mu.Unlock()
	if h.guests.server != nil {
		h.guests.server.Close()
		h.guests.server = nil
	}
}

// ---- Afterwards

func (h *Hub) syncInterview(ctx context.Context) error {
	v := h.guests.room.Look()
	if v == nil || v.Folder == "" || v.Phase != interview.Over {
		return problem(http.StatusConflict, "There's nothing to line up yet.")
	}
	if v.Waiting > 0 {
		return problem(http.StatusConflict, "A recording is still being sent. Wait for it, or finish without the rest.")
	}
	if err := h.startSync(ctx, shoots.Shoot{Dir: v.Folder}); err != nil {
		return problem(http.StatusConflict, "%s", err.Error())
	}
	h.guests.mu.Lock()
	h.guests.syncSaid = ""
	h.guests.mu.Unlock()
	return inWords(h.guests.room.Note(func(t *interview.Talk) { t.Synced = true }))
}

const addedPath = "/api/interview/added"

// addGuestFile takes a recording the guest kept on their device and sent some other way, and lines it all up again with it.
func (h *Hub) addGuestFile(ctx context.Context, take int, name string, from io.Reader) error {
	if err := h.guests.room.AddFile(take, name, from); err != nil {
		return inWords(err)
	}
	v := h.guests.room.Look()
	h.syncMu.Lock()
	delete(h.synced, v.Folder) // what it was asked before didn't have this
	h.syncMu.Unlock()
	if v.Waiting > 0 || v.Cameras {
		return nil
	}
	if err := h.syncInterview(ctx); err != nil {
		h.guests.mu.Lock()
		h.guests.syncSaid = err.Error()
		h.guests.mu.Unlock()
	}
	return nil
}
