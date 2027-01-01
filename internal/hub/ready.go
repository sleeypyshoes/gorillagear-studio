package hub

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What an AI's tool sees to before it does what it was asked: that the app it needs is open, and before a read, that a screen
// really shows the script.

// asItIs are the tools that say how things are, so they open nothing.
var asItIs = map[string]bool{"studio_status": true, "list_projects": true, "sync_progress": true}

type mayOpenKey struct{}

// mayOpen lets what is done with this context open an app that is closed. Studio's own pages and what it does by itself don't.
func mayOpen(ctx context.Context) context.Context { return context.WithValue(ctx, mayOpenKey{}, true) }

func mayOpenIt(ctx context.Context) bool { return ctx.Value(mayOpenKey{}) != nil }

// notReady is why an app couldn't be used, for an AI to pass on.
type notReady struct{ mcp.Refusal }

func (n notReady) Unwrap() error { return n.Refusal }

// notOpenOr is why the app isn't open, if that was it, and otherwise what the tool says.
func notOpenOr(err error, or string) error {
	var closed notReady
	if errors.As(err, &closed) {
		return err
	}
	return mcp.Refusal(or)
}

const triedFor = 90 * time.Second // an app that was started this long ago may still be coming up, so it isn't started twice

// openFor opens a closed app without a window, if what it is for may, and waits for it.
func (h *Hub) openFor(ctx context.Context, a suite.App) (suite.App, error) {
	name := a.Name
	if !mayOpenIt(ctx) {
		return a, notReady{mcp.Refusal(name + " isn't open. It has to be, for this.")}
	}
	if h.updating.busy() {
		return a, notReady{mcp.Refusal("Studio on " + h.name() + " is being updated. Try again in a few minutes.")}
	}
	h.starting.Lock()
	h.forgetApps()
	if now, ok := find(h.Apps(ctx), a.ID); ok { // another tool may have opened it meanwhile
		a = now
	}
	if a.Running && a.Port != 0 {
		h.starting.Unlock()
		return a, nil
	}
	var err error
	if at := h.tried[a.ID]; time.Since(at) < triedFor {
		var up bool
		if a, up = h.waitFor(ctx, a.ID, h.opensIn); !up {
			err = problem(http.StatusGatewayTimeout, "%s is taking a while to start.", name)
		}
	} else {
		if h.tried == nil {
			h.tried = map[string]time.Time{}
		}
		h.tried[a.ID] = time.Now()
		a, err = h.startQuietly(ctx, a)
	}
	if err == nil {
		delete(h.tried, a.ID)
	}
	h.starting.Unlock()
	if err != nil {
		var p Problem
		if errors.As(err, &p) && p.Status == http.StatusGatewayTimeout {
			return a, notReady{mcp.Refusal(name + " was closed, so it is being opened now. It isn't ready yet, and nothing else was done. Tell the person that it is opening, then use this tool again in a few seconds.")}
		}
		return a, notReady{mcp.Refusal(strings.TrimSpace(err.Error()))}
	}
	if a.ID == thePrompter {
		h.tellPrompter(ctx)
	}
	return a, nil
}

// ---- Before a read

// sight is whether the reader can see the script, and why not.
type sight struct {
	known, see bool
	why        string
}

func (s sight) tell(out object) {
	if !s.known {
		return
	}
	if out["reader_can_see_it"] = s.see; !s.see {
		out["not_seen"] = s.why
		out["next"] = "Don't say that the script is ready to read. open_page with prompter brings it up on this machine, or the person wakes the screen they read from."
	}
}

// hasIt says whether a screen that is on, in front of somebody, has the right script: up to be read, or on the prompter's own
// page, where it comes up as the read starts.
func hasIt(now object, up bool) bool {
	list, _ := now["screens"].([]any)
	return slices.ContainsFunc(list, func(v any) bool {
		s, _ := v.(object)
		return s["awake"] == true && s["right_script"] == true && (s["reading_view"] == true || !up)
	})
}

// whyNot is what is wrong with the screens there are.
func whyNot(now object) string {
	list, _ := now["screens"].([]any)
	if len(list) == 0 {
		return "No screen has the prompter open."
	}
	if hasIt(now, false) {
		return "The prompter's own page is showing, and not the script."
	}
	for _, v := range list {
		if s, _ := v.(object); s["awake"] == true {
			return "The screen shows another script."
		}
	}
	return "The prompter is open, but its screen is asleep, or behind something else."
}

// bringUp turns Studio to the prompter and has the script that is loaded come up there, and says whether it can be seen. It
// opens no window. What a PiPrompter too old to be asked shows isn't known.
func (a asker) bringUp(ctx context.Context) (object, sight) {
	now, err := a.now(ctx)
	if err != nil {
		a.show("prompter")
		return nil, sight{}
	}
	a.show("prompter")
	for until := time.Now().Add(a.turnsIn / 2); ; {
		if hasIt(now, false) && !hasIt(now, true) && now["doing"] == "stopped" {
			a.app(ctx, thePrompter, "POST", "/assist/do", object{"do": "bring_up"}, nil) // one before 0.42.0 can't, and shows it as the read starts
		}
		if later, err := a.now(ctx); err == nil {
			now = later
		}
		if hasIt(now, true) {
			return now, sight{known: true, see: true}
		}
		if time.Now().After(until) || ctx.Err() != nil {
			return now, sight{known: true, why: whyNot(now)}
		}
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
		}
	}
}

// canBeRead sees that the script is on a screen before a read starts, opening Studio's window for it if it has to.
func (a asker) canBeRead(ctx context.Context) error {
	now, err := a.now(ctx)
	if err != nil {
		var closed notReady
		if errors.As(err, &closed) {
			return err
		}
		return nil // too old to say
	}
	if _, says := now["screens"]; !says || now["script"] == nil || now["doing"] != "stopped" || hasIt(now, false) {
		return nil // PiPrompter itself says what is wrong when it has no script
	}
	a.turnToPage(ctx, screens["prompter"], "prompter", false)
	for until := time.Now().Add(a.turnsIn / 2); ; {
		if now, err = a.now(ctx); err == nil && hasIt(now, false) {
			return nil
		}
		if time.Now().After(until) || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
		}
	}
	return mcp.Refusal("The read wasn't started, and nothing is recording: the person would have had nothing to read from. " + whyNot(now) +
		" Studio tried to bring the prompter up on " + a.name() + " and couldn't. Ask them to open the prompter in Studio, or wake the tablet they read from, then start again. If they don't need to see the script, use no_screen.")
}

// stillThere warns, once a read has begun, if the script can't be seen after all.
func (a asker) stillThere(ctx context.Context, got object) {
	now, err := a.now(ctx)
	if _, says := now["screens"]; err != nil || !says || now["doing"] == "stopped" || scriptInView(now) {
		return
	}
	got["reader_can_see_it"], got["not_seen"] = false, whyNot(now)
	got["next"] = "The recording is on, but no screen shows the script. Tell the person at once, stop with control_prompter, and bring the prompter up with open_page before starting again."
}
