package hub

import (
	"crypto/rand"
	"log"
	"maps"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// A linked machine opens this one's pages in windows of its own, and each of those is a browser of its own that would
// ask for the PIN again. That machine's Studio was signed in with the PIN already, so it gets a code for each window
// it opens. The window swaps the code for a sign-in here, and goes on to the page. A code works once, for a short
// while, and only ever leads to the page it was made for.

const (
	enterPath   = "/enter"
	enterFor    = 2 * time.Minute // a slow computer still has to start a browser
	mostEntries = 20
)

type entry struct {
	device, window, page string
	until                time.Time
}

type entries struct {
	mu    sync.Mutex
	codes map[string]entry
}

func (e *entries) add(to entry) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	maps.DeleteFunc(e.codes, func(_ string, c entry) bool { return now.After(c.until) })
	if len(e.codes) >= mostEntries {
		return ""
	}
	if e.codes == nil {
		e.codes = map[string]entry{}
	}
	code := rand.Text()
	to.until = now.Add(enterFor)
	e.codes[code] = to
	return code
}

func (e *entries) take(code string) (entry, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	to, ok := e.codes[code]
	delete(e.codes, code)
	return to, ok && !time.Now().After(to.until)
}

// entryFor is a code for one window of the machine asking, or nothing if it needs none or wasn't signed in itself.
func (h *Hub) entryFor(r *http.Request, window, page string) string {
	c, err := r.Cookie(suite.CookieName)
	if required, _ := suite.PINRequired(h.Dir); !required || err != nil {
		return ""
	}
	device, ok := suite.DeviceOf(h.Dir, c.Value)
	if !ok {
		return ""
	}
	return h.entries.add(entry{device: device, window: window, page: page})
}

func (h *Hub) enter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	to, ok := h.entries.take(r.URL.Query().Get("code"))
	if !ok {
		http.Redirect(w, r, "/", http.StatusSeeOther) // which asks for the PIN if this browser isn't in
		return
	}
	in := false
	if c, err := r.Cookie(suite.CookieName); err == nil {
		in, _ = suite.LetIn(h.Dir, c.Value)
	}
	if !in {
		// If that can't be done, the page itself asks for the PIN.
		if token, err := suite.AddWindow(h.Dir, to.device, to.window); err == nil {
			http.SetCookie(w, deviceCookie(token))
		} else {
			log.Printf("signing in a window of a linked machine: %v", err)
		}
	}
	http.Redirect(w, r, to.page, http.StatusSeeOther)
}

// enterAt is where a window goes first, on the machine at link, to be signed in with a code.
func enterAt(link, code string) string { return link + enterPath + "?code=" + url.QueryEscape(code) }
