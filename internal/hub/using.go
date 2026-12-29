package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Who is using a machine, and why one doesn't answer. Switched off, Studio closed there and busy with somebody else's work look the
// same from here at first, and only the first two are for the person to do something about.

// InUse is an AI that does things on a machine now, by its own name: "Claude", or "Claude on studio-pc" if it came by that one.
type InUse struct {
	Name  string `json:"name"`
	Since int64  `json:"since"`
	Last  int64  `json:"last"`
}

type users struct {
	mu   sync.Mutex
	all  map[string]*InUse
	busy map[string]int // what each is in the middle of
	now  func() time.Time
}

const usedFor = 3 * time.Minute // after the last thing it did: an AI thinks in between

func (u *users) time() time.Time {
	if u.now != nil {
		return u.now()
	}
	return time.Now()
}

// tidy forgets those that have been quiet for long enough. The lock is held.
func (u *users) tidy() {
	for id, x := range u.all {
		if u.busy[id] == 0 && u.time().Sub(time.UnixMilli(x.Last)) > usedFor {
			delete(u.all, id)
		}
	}
}

// starts notes that one begins with something, and what it gives back is for when it is done.
func (u *users) starts(who connect.AI) (done func()) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.all == nil {
		u.all, u.busy = map[string]*InUse{}, map[string]int{}
	}
	u.tidy()
	at := u.time().UnixMilli()
	if u.all[who.ID] == nil {
		u.all[who.ID] = &InUse{Since: at}
	}
	u.all[who.ID].Name, u.all[who.ID].Last = who.Name, at
	u.busy[who.ID]++
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.busy[who.ID]--; u.busy[who.ID] <= 0 {
			delete(u.busy, who.ID)
		}
		if x := u.all[who.ID]; x != nil {
			x.Last = u.time().UnixMilli()
		}
	}
}

func (u *users) list() []InUse {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.tidy()
	list := []InUse{}
	for _, x := range u.all {
		list = append(list, *x)
	}
	slices.SortFunc(list, func(a, b InUse) int { return int(a.Since - b.Since) })
	return list
}

// counted has the tools of this machine note who runs them.
func (h *Hub) counted(who connect.AI, list []mcp.Tool) []mcp.Tool {
	for i, t := range list {
		list[i].Do = func(ctx context.Context, raw json.RawMessage) (any, error) {
			defer h.users.starts(who)()
			return t.Do(ctx, raw)
		}
	}
	return list
}

// unanswered is what comes of another machine that didn't answer.
type unanswered struct {
	Why   string  // one of those below, once that was looked into
	Using []InUse // who is using it, or was when it was last heard
	Last  *Last   // how it was then, if it was heard since Studio started here
	cause error
}

const (
	isOff    = "off"    // off, or on another network
	isClosed = "closed" // it is on, and Studio isn't running there
	isBusy   = "busy"   // Studio is running there, and has no time
)

func (s unanswered) Error() string {
	switch s.Why {
	case isClosed:
		return "The other machine is on, but Studio isn't open on it. It may be updating or starting again."
	case isBusy:
		return "The other machine is on, but too busy to answer just now."
	}
	return otherSilent
}

func (s unanswered) Unwrap() []error {
	return []error{Problem{http.StatusBadGateway, s.Error()}, s.cause}
}

// nothingListens: the machine is there, and nothing is listening. Windows has a number of its own for it.
func nothingListens(err error) bool {
	var n syscall.Errno
	return errors.As(err, &n) && (n == syscall.ECONNREFUSED || n == 10061)
}

const lookIn = time.Second

// whySilent looks at one that didn't say how it is doing in time. A ping is answered without asking any app, so it comes also from one
// that is hard at work.
func (h *Hub) whySilent(ctx context.Context, id, base, token string, s unanswered) unanswered {
	s.Using, _ = h.lastUsed(id)
	s.Last = h.lastHeard(id)
	s.Why = isOff
	if nothingListens(s.cause) {
		s.Why = isClosed
		return s
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookIn)
	defer cancel()
	p, err := suite.Ping(ctx, base)
	if nothingListens(err) {
		s.Why = isClosed
	}
	if err != nil || p.ID != "hub" {
		return s
	}
	s.Why = isBusy
	var got struct {
		Using []InUse `json:"using"`
	}
	if askStudio(ctx, base, token, "GET", "/api/using", nil, &got) == nil { // an older one doesn't know
		s.Using = got.Using
		h.usedThere.Store(id, got.Using)
	}
	return s
}

func (h *Hub) lastUsed(id string) ([]InUse, bool) {
	v, ok := h.usedThere.Load(id)
	list, _ := v.([]InUse)
	return list, ok
}

// inUse says it in words for an AI, which can't ask a page.
func inUse(list []InUse) string {
	names := []string{}
	for _, x := range list {
		names = append(names, x.Name+" since "+time.UnixMilli(x.Since).Format("15:04"))
	}
	return strings.Join(names, ", ")
}
