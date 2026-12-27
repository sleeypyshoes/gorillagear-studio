package hub

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// guesses limits wrong PINs, for each address and for everyone together, so a
// short PIN can't be found by trying them all.
type guesses struct {
	mu    sync.Mutex
	wrong map[string][]time.Time
	now   func() time.Time
}

const (
	eachWrong, eachWait = 5, 5 * time.Minute
	allWrong, allWait   = 30, time.Hour
)

// try counts a guess as wrong before it is checked, so many at once can't slip
// past. right takes it back.
func (g *guesses) try(from string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.wrong == nil {
		g.wrong = map[string][]time.Time{}
	}
	now, all, each := g.now(), 0, 0
	for who, times := range g.wrong {
		times = slices.DeleteFunc(times, func(t time.Time) bool { return now.Sub(t) > allWait })
		if len(times) == 0 {
			delete(g.wrong, who)
			continue
		}
		g.wrong[who] = times
		all += len(times)
		if who == from {
			for _, t := range times {
				if now.Sub(t) <= eachWait {
					each++
				}
			}
		}
	}
	if all >= allWrong || each >= eachWrong {
		return false
	}
	g.wrong[from] = append(g.wrong[from], now)
	return true
}

func (g *guesses) right(from string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if times := g.wrong[from]; len(times) > 0 {
		g.wrong[from] = times[:len(times)-1]
	}
}

// needsPIN is the answer to a device that hasn't signed in.
type needsPIN struct{}

func (needsPIN) Error() string { return "Enter the PIN." }

// mayEnter decides whether another device may use the hub.
func (h *Hub) mayEnter(r *http.Request) error {
	required, chosen := suite.PINRequired(h.Dir)
	if !chosen {
		for _, a := range h.Apps(r.Context()) {
			if a.Installed {
				return problem(http.StatusForbidden, "Nobody has chosen yet whether this machine uses a PIN. Choose in Settings, on the machine itself.")
			}
		}
	}
	if !required {
		// No PIN is for the people in the room. From further away there has to be one.
		if !h.nearby(r) {
			return problem(http.StatusForbidden, "With no PIN, this machine only answers devices on its own network. To use it from further away, turn on the PIN in Settings, on the machine itself.")
		}
		return nil
	}
	token := ""
	if c, err := r.Cookie(suite.CookieName); err == nil {
		token = c.Value
	}
	in, err := suite.LetIn(h.Dir, token)
	if err != nil {
		return problem(http.StatusForbidden, "This machine's PIN needs setting again. Do that in Settings, on the machine itself.")
	}
	if !in {
		return needsPIN{}
	}
	return nil
}

// beforePIN lists what a device may have before it signs in: the page that
// asks for the PIN, the ping and signing in.
func beforePIN(r *http.Request) bool {
	switch r.URL.Path {
	case "/api/ping", "/api/login", "/api/ask":
		return true
	}
	return r.Method == http.MethodGet && !strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/try/")
}

func (h *Hub) pinRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+enterPath, h.enter)
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var ask struct {
			PIN  string `json:"pin"`
			Name string `json:"name"`
			Kind string `json:"kind"`
		}
		err := body(r, &ask)
		if err == nil {
			name, kind := called(ask.Name, ask.Kind, r.UserAgent())
			err = h.login(w, r, ask.PIN, name, kind)
		}
		answer(w, struct{}{}, err)
	})
	here := func(do func(r *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			err := problem(http.StatusForbidden, "Change that on the machine itself.")
			if isLocal(r) {
				err = saved(do(r))
			}
			answer(w, struct{}{}, err)
		}
	}
	mux.HandleFunc("POST /api/pin", here(func(r *http.Request) error {
		var ask struct {
			PIN string `json:"pin"`
			On  *bool  `json:"on"`
		}
		if err := body(r, &ask); err != nil {
			return err
		}
		if ask.PIN != "" {
			if err := suite.SetPIN(h.Dir, ask.PIN); err != nil {
				return err
			}
		}
		if ask.On != nil {
			if _, err := suite.PIN(h.Dir); *ask.On && err != nil {
				return problem(http.StatusBadRequest, "Set a PIN first.")
			}
			return suite.RequirePIN(h.Dir, *ask.On)
		}
		return nil
	}))
	mux.HandleFunc("POST /api/devices/{id}/remove", here(func(r *http.Request) error {
		return suite.RemoveDevice(h.Dir, r.PathValue("id"))
	}))
}

func (h *Hub) login(w http.ResponseWriter, r *http.Request, given, name, kind string) error {
	pin, err := suite.PIN(h.Dir)
	if required, _ := suite.PINRequired(h.Dir); !required || err != nil {
		return problem(http.StatusConflict, "This machine isn't asking for a PIN.")
	}
	from, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !h.guesses.try(from) {
		return problem(http.StatusTooManyRequests, "Too many wrong tries. Wait a few minutes, then try again.")
	}
	if subtle.ConstantTimeCompare([]byte(pin), []byte(strings.TrimSpace(given))) != 1 {
		return problem(http.StatusUnauthorized, "That's not the PIN.")
	}
	h.guesses.right(from)
	token, err := suite.AddDevice(h.Dir, name)
	if err != nil {
		return saved(err)
	}
	suite.NameDevice(h.Dir, token, name, kind) // only for showing
	http.SetCookie(w, deviceCookie(token))
	return nil
}

func deviceCookie(token string) *http.Cookie {
	return &http.Cookie{Name: suite.CookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: 400 * 24 * 3600}
}

// deviceName is a name people will recognise in the list.
func deviceName(agent string) string {
	for _, k := range [][2]string{{"gorillagear", "Another hub"}, {"iphone", "iPhone"}, {"ipad", "iPad"}, {"android", "Android device"},
		{"windows", "Windows computer"}, {"macintosh", "Mac"}, {"linux", "Linux computer"}} {
		if strings.Contains(strings.ToLower(agent), k[0]) {
			return k[1]
		}
	}
	return "Another device"
}

// PINState is only for a page on this machine.
type PINState struct {
	On      bool       `json:"on"`
	Chosen  bool       `json:"chosen"`
	Broken  bool       `json:"broken"` // on, but its files need putting right
	PIN     string     `json:"pin,omitempty"`
	Devices []signedIn `json:"devices"`
}

type signedIn struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Seen int64  `json:"seen"`
}

func (h *Hub) pinState() PINState {
	var st PINState
	st.On, st.Chosen = suite.PINRequired(h.Dir)
	pin, pinErr := suite.PIN(h.Dir)
	list, listErr := suite.Devices(h.Dir)
	st.PIN, st.Broken, st.Devices = pin, st.On && (pinErr != nil || listErr != nil), []signedIn{}
	for _, d := range list {
		if i := slices.IndexFunc(st.Devices, func(s signedIn) bool { return s.ID == d.ID }); i >= 0 {
			st.Devices[i].Seen = max(st.Devices[i].Seen, d.Seen)
		} else {
			st.Devices = append(st.Devices, signedIn{d.ID, d.Name, d.Seen})
		}
	}
	return st
}

// signInTo enters the other machine's PIN and keeps the token it gives.
func signInTo(r *http.Request, base, pin string) (string, error) {
	data, _ := json.Marshal(map[string]string{"pin": pin})
	req, err := http.NewRequestWithContext(r.Context(), "POST", base+"/api/login", strings.NewReader(string(data)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GORILLAGEAR Studio")
	res, err := suite.Client.Do(req)
	if err != nil {
		return "", problem(http.StatusBadGateway, "The other machine isn't answering.")
	}
	defer res.Body.Close()
	for _, c := range res.Cookies() {
		if res.StatusCode == http.StatusOK && c.Name == suite.CookieName {
			return c.Value, nil
		}
	}
	return "", otherProblem(res)
}
