package hub

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Turning Studio's own window to a screen, for the person to see. A window says itself what is on it each time it asks how
// things are, so an AI is only told that something is showing once it is.

// screens are the names an AI has for them, and where in Studio's page each is. The prompter has two in one place.
var screens = map[string]Go{
	"home": {Page: "home"}, "projects": {Page: "projects"}, "scripts": {Page: "scripts"}, "prompter": {Page: "prompter", Way: "prompter"}, "remote": {Page: "prompter", Way: "remote"},
	"cameras": {Page: "cameras"}, "lights": {Page: "lights"}, "looks": {Page: "looks"}, "podcast": {Page: "podcast"}, "sync": {Page: "sync"}, "editor": {Page: "editor"},
	"clips": {Page: "clips"}, "rescue": {Page: "rescue"}, "settings": {Page: "settings"},
}

var screenNames = []string{"home", "projects", "scripts", "prompter", "remote", "cameras", "lights", "looks", "podcast", "sync", "editor", "clips", "rescue", "settings"}

// appScreens are where each app is in Studio's own window.
var appScreens = map[string]string{thePrompter: "prompter", "multicam": "cameras", "anysync": "sync"}

// entries of Settings, by what the page calls them (web/settings.js).
var settingsEntries = []string{"machine", "devices", "storage", "after", "accounts", "plugins", "prompter", "sound", "cameras", "sync"}

// Go is a screen that Studio's windows are to turn to. Each goes there once.
type Go struct {
	Page string `json:"page"`
	Way  string `json:"way,omitempty"`  // the prompter's own screen, or the remote that runs it
	Set  string `json:"set,omitempty"`  // an entry of Settings
	Find string `json:"find,omitempty"` // and a setting in it
	In   string `json:"in,omitempty"`   // what to show there, such as a project
	At   int64  `json:"at"`

	waits time.Duration // if longer than usual
}

// key is how a window says what is on it.
func (g Go) key() string { return strings.TrimRight(g.Page+"."+g.Way+g.Set, ".") }

const (
	goFor   = 15 * time.Second // how long a window may take to hear of it
	turnsIn = 9 * time.Second  // and how long an AI's answer waits for one to have turned

	browserWaits = 2 * time.Minute // for the person to find the browser it is open in
)

// onScreen is what the windows on this machine last said was on them, and since when a read has been going on.
type onScreen struct {
	mu      sync.Mutex
	seen    map[string]time.Time
	reading bool
	open    map[string]window // by the name each gives itself
}

// window is one that has Studio open on this machine. One that can be seen asks how things are every two seconds. One that
// can't asks nothing, so it says so once, and once more as it closes.
type window struct {
	own    bool // Studio's own window, and not a page in a browser
	hidden bool
	at     time.Time
}

const (
	heardFrom = 6 * time.Second // a window that can be seen has asked something since then
	keptFor   = 12 * time.Hour  // a browser that was ended says nothing, so a hidden window isn't believed for ever
)

// is notes how a window on this machine is: seen, hidden or closed.
func (o *onScreen) is(id, how string, own bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if how == "closed" || id == "" {
		delete(o.open, id)
		return
	}
	if o.open == nil || len(o.open) > 50 {
		o.open = map[string]window{}
	}
	o.open[id] = window{own, how == "hidden", time.Now()}
}

// there says whether a window can be seen, and whether Studio's own or a browser's is open out of sight.
func (o *onScreen) there() (seen, own, browser bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, w := range o.open {
		switch age := time.Since(w.at); {
		case !w.hidden:
			seen = seen || age < heardFrom
		case age > keptFor:
		case w.own:
			own = true
		default:
			browser = true
		}
	}
	return
}

const (
	pageTitle   = "GORILLAGEAR Studio" // web/index.html
	comesBackIn = 3 * time.Second      // a window that was brought to the front asks how things are by then
)

// windowBack brings a window that has Studio open to the front, as the person left it, and says whether one is there. With
// browsers, a browser's will do. Only the window itself knows: it is there once it asks how things are.
func (h *Hub) windowBack(browsers bool) bool {
	asked := time.Now()
	if !h.bringPage(h.ownPage(), pageTitle, browsers) {
		return false
	}
	for time.Since(asked) < min(comesBackIn, h.turnsIn) {
		if h.windows.heard(asked) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// heard says whether a window that can be seen has asked anything since then.
func (o *onScreen) heard(t time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, w := range o.open {
		if !w.hidden && w.at.After(t) {
			return true
		}
	}
	return false
}

// anyScreen is for whether a window has said anything at all.
const anyScreen = ""

func (o *onScreen) says(key string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.seen == nil || len(o.seen) > 50 {
		o.seen = map[string]time.Time{}
	}
	o.seen[key] = time.Now()
}

func (o *onScreen) since(key string, t time.Time) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	for k, at := range o.seen { // any place in Settings is Settings
		if (key == anyScreen || k == key || strings.HasPrefix(k, key+".")) && at.After(t) {
			return true
		}
	}
	return false
}

// began is true once for each read, when it is first seen to be going on.
func (o *onScreen) began(reading bool) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	was := o.reading
	o.reading = reading
	return reading && !was
}

func (h *Hub) turn(to Go) {
	h.mu.Lock()
	defer h.mu.Unlock()
	to.At = time.Now().UnixMilli()
	h.goTo = &to
}

// turnFor has the screen that was just asked for wait longer for a window.
func (h *Hub) turnFor(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.goTo != nil {
		h.goTo.waits = d
	}
}

func (h *Hub) show(screen string) { h.turn(screens[screen]) }

// going is the screen to turn to, if that was asked for just now.
func (h *Hub) going() *Go {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.goTo == nil || time.Since(time.UnixMilli(h.goTo.At)) > max(goFor, h.goTo.waits) {
		return nil
	}
	return h.goTo
}

// looked is called each time a window on this machine asks how things are. It says what is on it, and if a read has just begun
// and the script is on no screen, Studio turns to it by itself.
func (h *Hub) looked(r *http.Request, reading bool) {
	q := r.URL.Query()
	if on := q.Get("on"); on != "" && len(on) < 60 {
		h.windows.says(on)
	}
	if id := q.Get("window"); id != "" && len(id) < 60 {
		h.windows.is(id, "seen", q.Get("own") != "")
	}
	if h.windows.began(reading) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
		go func() {
			defer cancel()
			if now, err := h.now(ctx); err == nil && now["doing"] != "stopped" && !scriptInView(now) {
				h.show("prompter")
			}
		}()
	}
}

// windowIs is how a window on this machine says that it went out of sight or is closing.
func (h *Hub) windowIs(w http.ResponseWriter, r *http.Request) {
	var ask struct {
		Window string `json:"window"`
		Is     string `json:"is"`
		Own    bool   `json:"own"`
	}
	if err := body(r, &ask); err != nil {
		answer(w, nil, err)
		return
	}
	if isLocal(r) && len(ask.Window) < 60 && (ask.Is == "hidden" || ask.Is == "closed") {
		h.windows.is(ask.Window, ask.Is, ask.Own)
	}
	answer(w, object{}, nil)
}

// scriptInView says whether the script can be seen on a screen: this machine's, a tablet's, or a second one's.
func scriptInView(now object) bool {
	list, _ := now["screens"].([]any)
	return slices.ContainsFunc(list, func(v any) bool {
		s, _ := v.(object)
		return s["reading_view"] == true && s["in_view"] == true
	})
}

func (a asker) openPageFor(ctx context.Context, args struct {
	Page    string `json:"page"`
	Entry   string `json:"settings"`
	Setting string `json:"setting"`
	New     bool   `json:"new_window"`
	Screen  string `json:"screen"`
}) (any, error) {
	to, ok := screens[args.Page]
	if !ok {
		return nil, mcp.Refusal("Pick one of: " + strings.Join(screenNames, ", ") + ".")
	}
	if args.Entry != "" || args.Setting != "" {
		if args.Page != "settings" || !slices.Contains(settingsEntries, args.Entry) {
			return nil, mcp.Refusal("For a place in Settings, give the page settings, and settings as one of: " + strings.Join(settingsEntries, ", ") + ".")
		}
		to.Set, to.Find = args.Entry, short(args.Setting, 80)
	}
	if args.Screen != "" && !a.isMe(args.Screen) {
		if to.Set != "" {
			return nil, mcp.Refusal("Settings opens at a place only on this machine's own screen. Leave settings out for another.")
		}
		return a.showOn(ctx, args.Screen, args.Page)
	}
	return a.turnToPage(ctx, to, args.Page, args.New)
}

// turnToPage turns the window that is open to a screen, or opens one if there is none, and says what the person then has.
func (a asker) turnToPage(ctx context.Context, to Go, page string, fresh bool) (any, error) {
	seen, own, browser := a.windows.there()
	asked := time.Now()
	a.turn(to)
	out := object{"page": page, "showing": false}
	open := func() {
		out["window"] = "new"
		if own {
			out["window"] = "Studio's own, closed and opened again"
		}
		if err := a.openOwn(nil); err != nil {
			delete(out, "window")
			out["why"] = "Studio's window couldn't be brought to the front."
		}
	}
	switch {
	case !a.hasScreen():
		seen = false
		out["why"] = a.name() + " has no screen that Studio can open its window on. A browser that has Studio open there turns to it."
	case fresh:
		seen = false
		open()
	case seen:
		out["window"] = "the one that was open already"
	case a.windowBack(browser && !own): // also one from before this hub was started, which has said nothing to it
		seen = true
		out["window"] = "the one that was open already, brought to the front"
	case browser && !own:
		out["window"] = "the one that was open already, in a browser"
		out["why"] = "Studio is open in a browser on " + a.name() + ", behind something or in another tab, and only the person can bring that to the front. It turns to the page when they do: ask them to go to it. If they can't find it, use open_page again with new_window."
		a.turnFor(browserWaits)
		return a.did("Show "+page, out, nil)
	default:
		open()
	}
	for time.Since(asked) < a.turnsIn {
		if seen && time.Since(asked) > a.turnsIn/2 && !a.windows.since(anyScreen, asked) { // it was closed just before
			seen = false
			open()
		}
		if a.windows.since(to.key(), asked) {
			if page != "prompter" {
				out["showing"] = true
				break
			}
			if now, err := a.now(ctx); err == nil { // the page is there: is the script in it?
				in := scriptInView(now)
				if out["script_in_view"] = in; in {
					out["showing"] = true
					break
				}
				if now["doing"] == "stopped" && time.Since(asked) > a.turnsIn/3 { // with nobody reading, its front page may be what is there
					out["showing"], out["note"] = true, "The prompter's own page is showing, but no script is on it yet. show_script puts one there."
					if s, _ := now["script"].(object); s != nil {
						out["note"] = "The prompter's own page is showing. It has a script, which isn't up to be read yet. It comes up when the read starts, and show_script brings it up before."
						if later, can := a.bringUp(ctx); later != nil && can.see {
							out["script_in_view"], out["note"] = true, "The script is up on it. Nothing is recording."
						}
					}
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return out, nil
		case <-time.After(250 * time.Millisecond):
		}
	}
	if out["showing"] == true {
		delete(out, "why")
	} else if a.windows.since(anyScreen, asked) {
		out["why"] = "Studio is open on " + a.name() + ", but that page isn't showing yet. It may still be starting. Don't tell the person that it is there: look again with open_page."
	} else if out["why"] == nil {
		out["why"] = "No window of Studio on " + a.name() + " has said that it is showing. It may still be opening, or be behind another window. Don't tell the person that it is there: ask what they see, or look again with open_page."
	}
	return a.did("Show "+page, out, nil)
}
