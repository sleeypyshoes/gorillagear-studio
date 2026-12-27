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
	"home": {Page: "home"}, "projects": {Page: "projects"}, "prompter": {Page: "prompter", Way: "prompter"}, "remote": {Page: "prompter", Way: "remote"},
	"cameras": {Page: "cameras"}, "lights": {Page: "lights"}, "podcast": {Page: "podcast"}, "sync": {Page: "sync"}, "editor": {Page: "editor"},
	"clips": {Page: "clips"}, "settings": {Page: "settings"},
}

var screenNames = []string{"home", "projects", "prompter", "remote", "cameras", "lights", "podcast", "sync", "editor", "clips", "settings"}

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
}

// key is how a window says what is on it.
func (g Go) key() string { return strings.TrimRight(g.Page+"."+g.Way+g.Set, ".") }

const (
	goFor   = 15 * time.Second // how long a window may take to hear of it
	turnsIn = 9 * time.Second  // and how long an AI's answer waits for one to have turned
)

// onScreen is what the windows on this machine last said was on them, and since when a read has been going on.
type onScreen struct {
	mu      sync.Mutex
	seen    map[string]time.Time
	reading bool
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

func (h *Hub) show(screen string) { h.turn(screens[screen]) }

// going is the screen to turn to, if that was asked for just now.
func (h *Hub) going() *Go {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.goTo == nil || time.Since(time.UnixMilli(h.goTo.At)) > goFor {
		return nil
	}
	return h.goTo
}

// looked is called each time a window on this machine asks how things are. It says what is on it, and if a read has just begun
// and the script is on no screen, Studio turns to it by itself.
func (h *Hub) looked(r *http.Request, reading bool) {
	if on := r.URL.Query().Get("on"); on != "" && len(on) < 60 {
		h.windows.says(on)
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
	asked := time.Now()
	a.turn(to)
	out := object{"page": args.Page, "showing": false}
	if !a.hasScreen() {
		out["why"] = a.Machine + " has no screen that Studio can open its window on. A browser that has Studio open there turns to it."
	} else if err := a.Show(nil); err != nil { // to the front, or open if it wasn't
		out["why"] = "Studio's window couldn't be brought to the front."
	}
	for time.Since(asked) < a.turnsIn {
		if a.windows.since(to.key(), asked) {
			if args.Page != "prompter" {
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
		out["why"] = "Studio is open on " + a.Machine + ", but that page isn't showing yet. It may still be starting. Don't tell the person that it is there: look again with open_page."
	} else if out["why"] == nil {
		out["why"] = "No window of Studio on " + a.Machine + " has said that it is showing. It may still be opening, or be behind another window. Don't tell the person that it is there: ask what they see, or look again with open_page."
	}
	return a.did("Show "+args.Page, out, nil)
}
