package hub

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Every device that Home shows, for an AI. A phone or tablet with the Studio app may only look at this machine, and is then on
// PiPrompter's own list of screens. Or it runs a Studio of its own, with a prompter, scripts and cameras of its own: this machine's
// PiPrompter knows nothing of that one, so it is asked itself.

// far is another machine that runs Studio, and what an AI calls it.
type far struct {
	id, name    string
	own         string // the name the network knows it by
	kind, form  string
	base, token string
}

// fars are the linked machine and those beside it. A phone's name is only its model, so those of one name get numbers.
func (h *Hub) fars() []far {
	s := h.snapshot()
	var list []far
	if s.Link != "" {
		list = append(list, far{id: "other", name: h.linkedName(), own: s.LinkName, kind: s.LinkKind, base: s.Link, token: s.LinkToken})
	}
	for _, b := range s.Beside {
		if b.Form == "" && strings.Contains(strings.ToLower(b.Name), "ipad") { // an older app says so only by its name
			b.Form = "tablet"
		}
		list = append(list, far{id: b.ID, name: cmp.Or(b.Called, b.Name), own: b.Name, kind: b.Kind, form: b.Form, base: b.Address, token: b.Token})
	}
	alike := func(name string) (n int) {
		for _, b := range s.Beside {
			if sameMachine(cmp.Or(b.Called, b.Name), name) {
				n++
			}
		}
		if h.isMe(name) || s.Link != "" && sameMachine(name, list[0].name) {
			n++
		}
		return n
	}
	count := map[string]int{}
	for i, f := range list {
		if f.id != "other" && alike(f.name) > 1 {
			key := strings.ToLower(f.name)
			count[key]++
			list[i].name = f.name + " " + strconv.Itoa(count[key])
		}
	}
	return list
}

// farCalled finds the one an AI means: by its name, or by what it is where only one is that.
func (h *Hub) farCalled(on string) (far, bool) {
	var alike []far
	list := h.fars()
	for _, f := range list {
		if sameMachine(on, f.name) {
			return f, true
		}
		if sameMachine(on, f.own) || sameMachine(on, f.kind) || sameMachine(on, sortOf(f.kind, f.form)) {
			alike = append(alike, f)
		}
	}
	if len(alike) == 1 {
		return alike[0], true
	}
	return far{}, false
}

// farNames is them all, to say which there are.
func (h *Hub) farNames() string {
	var names []string
	for _, f := range h.fars() {
		as := "with a Studio of its own"
		if f.id == "other" {
			as = "the linked one"
		}
		names = append(names, "“"+f.name+"” ("+sortOf(f.kind, f.form)+", "+as+")")
	}
	return strings.Join(names, ", ")
}

// sortOf is what kind of machine it is, as a person says it.
func sortOf(kind, form string) string {
	switch {
	case kind == "iphone" && form == "tablet":
		return "iPad"
	case kind == "iphone":
		return "iPhone"
	case kind == "android" && form == "tablet":
		return "Android tablet"
	case kind == "android":
		return "Android phone"
	}
	return cmp.Or(map[string]string{suite.Pi: "Raspberry Pi", suite.Windows: "Windows computer", suite.Mac: "Mac", "tablet": "tablet", "phone": "phone", "handheld": "handheld"}[kind], "computer")
}

const farWaits = 4 * time.Second // a tablet that was put away says nothing at all

type farAsks struct{} // in a context: asked by another machine, which asks the rest itself

// otherPrompters is what the prompters on the other machines show. Nothing is opened there to find out.
func (h *Hub) otherPrompters(ctx context.Context) []object {
	if ctx.Value(farAsks{}) != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, farWaits)
	defer cancel()
	list := h.fars()
	return ofEach(list, func(f far) object { return h.prompterOn(ctx, f) })
}

func (h *Hub) prompterOn(ctx context.Context, f far) object {
	o := object{"name": f.name, "role": "server", "type": sortOf(f.kind, f.form), "answering": false}
	st, err := h.stateOn(ctx, f.id)
	if err != nil {
		o["problem"] = err.Error()
		if isPhone(f.kind) {
			o["next"] = "Studio has to be open and in view on it. The person wakes it and opens the Studio app there."
		}
		return o
	}
	o["answering"] = true
	a, ok := find(st.Apps, thePrompter)
	if !ok || !a.Running {
		o["prompter_open"] = false
		return o
	}
	var got relayedAnswer
	who := connect.AI{ID: "status", Name: "Studio", Can: connect.Look}
	err = h.sendAt(ctx, f.base, f.token, suite.Pong{Machine: f.name, Version: st.Version}, runPath, relayed{"recording_status", json.RawMessage(`{}`), h.asLinked(who)}, &got)
	if err == nil && got.Refused != "" {
		err = mcp.Refusal(got.Refused)
	}
	said, _ := got.Said.(object)
	if err != nil || said == nil {
		o["problem"] = "What its prompter shows isn't known."
		if err != nil {
			o["problem"] = err.Error()
		}
		return o
	}
	o["prompter_open"] = true
	for _, k := range []string{"doing", "script", "screens", "remotes", "problems"} {
		if said[k] != nil {
			o[k] = said[k]
		}
	}
	return o
}

// devicesNow is those that join in, for an AI: each phone, tablet and computer that Home lists, and how it is if it says so.
func (h *Hub) devicesNow() []object {
	out, list := []object{}, h.fars()
	for _, d := range h.joined(nil) {
		if d.Studio && isOne(list, d) {
			continue // told of as a machine
		}
		o := object{"name": d.Name, "role": "client", "kind": d.Kind, "last_opened_studio": time.UnixMilli(d.Seen).Format("2 January 15:04"), "runs": "nothing itself: it looks at the Studio on " + h.name()}
		if d.Awake {
			o["awake"], o["shows"] = true, screenSaid(d.On)
		} else if d.Slept > 0 {
			o["awake"], o["asleep_since"] = false, time.UnixMilli(d.Slept).Format("15:04")
		}
		if d.Studio {
			o["runs"] = "a Studio of its own, that " + h.name() + " isn't connected to. To see or run it from here, the person presses Add a device on Home."
		}
		if d.Power != nil || d.Heat != nil {
			c := condition(Status{Power: d.Power, Heat: d.Heat})
			o["here_now"], o["power"] = true, c["power"]
			if w := c["warnings"]; w != nil {
				o["warnings"] = w
			}
		}
		out = append(out, o)
	}
	return out
}

func isOne(list []far, d Joined) bool {
	for _, f := range list {
		u, err := url.Parse(f.base)
		if err == nil && d.Address != "" && u.Hostname() == d.Address || sameMachine(d.Name, f.name) || sameMachine(d.Name, f.own) {
			return true
		}
	}
	return false
}

// besideNow is how each machine beside this one is.
func (h *Hub) besideNow(ctx context.Context, view func(Machine, []suite.App, []shoots.Shoot, string, Status) object) []object {
	var list []far
	for _, f := range h.fars() {
		if f.id != "other" {
			list = append(list, f)
		}
	}
	return ofEach(list, func(f far) object {
		st, err := h.stateOn(ctx, f.id)
		if err != nil {
			return object{"machine": f.name, "type": sortOf(f.kind, f.form), "problem": err.Error() + " Studio has to be open and in view on a phone or tablet."}
		}
		o := view(st.Machine, st.Apps, st.Shoots, st.Version, st.Status)
		o["machine"], o["type"] = f.name, sortOf(f.kind, f.form)
		o["note"] = "It runs a Studio of its own: its scripts, prompter and cameras aren't those of " + h.name() + ". To see or do things on it, give its name as the machine."
		return o
	})
}

// ofEach asks them all at once, as one that is put away takes seconds to not answer.
func ofEach(list []far, ask func(far) object) []object {
	out := make([]object, len(list))
	var all sync.WaitGroup
	for i, f := range list {
		all.Add(1)
		go func() {
			defer all.Done()
			out[i] = ask(f)
		}()
	}
	all.Wait()
	return out
}
