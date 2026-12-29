package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// What the devices that look at this Studio have on their screens, and turning one of them to another page. A page that can be seen asks
// how things are every two seconds and says what is on it. One that is asleep asks nothing, and nothing here can wake it.

type devicePage struct {
	on   string // in the words of Go.key; "" while a part is still opening
	at   time.Time
	next *Go
}

type devicePages struct {
	mu   sync.Mutex
	list map[string]devicePage // by the id of its sign-in
}

const awakeFor = 8 * time.Second // since it last asked, over a slow Wi-Fi

// deviceLooked is called each time a device's page asks how things are. It answers with the page to turn to, if one was just asked for.
func (h *Hub) deviceLooked(r *http.Request) *Go {
	q := r.URL.Query()
	if !q.Has("on") || !h.nearby(r) { // another machine's Studio, which has its own screen
		return nil
	}
	id := q.Get("device")
	if on, _ := suite.PINRequired(h.Dir); on {
		id, _ = suite.DeviceOf(h.Dir, tokenOf(r))
	} else if !keyShape.MatchString(id) {
		return nil
	}
	on := q.Get("on")
	if id == "" || len(on) > 60 {
		return nil
	}
	d := &h.devicePages
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.list == nil {
		d.list = map[string]devicePage{}
	}
	if len(d.list) > 200 {
		for k, p := range d.list {
			if time.Since(p.at) > time.Hour {
				delete(d.list, k)
			}
		}
	}
	p := d.list[id]
	if p.next != nil && time.Since(time.UnixMilli(p.next.At)) > goFor {
		p.next = nil
	}
	p.on, p.at = on, time.Now()
	d.list[id] = p
	return p.next
}

// pageOf is the newest that any of a device's sign-ins said.
func (h *Hub) pageOf(ids []string) (p devicePage, id string) {
	h.devicePages.mu.Lock()
	defer h.devicePages.mu.Unlock()
	for _, k := range ids {
		if v, ok := h.devicePages.list[k]; ok && v.at.After(p.at) {
			p, id = v, k
		}
	}
	return p, id
}

func (h *Hub) withPages(list []Joined) []Joined {
	for i := range list {
		p, _ := h.pageOf(list[i].IDs)
		if p.at.IsZero() {
			continue
		}
		if list[i].Awake = time.Since(p.at) < awakeFor; list[i].Awake {
			list[i].On = p.on
		} else {
			list[i].Slept = p.at.UnixMilli()
		}
		list[i].Seen = max(list[i].Seen, p.at.UnixMilli())
	}
	return list
}

// screenSaid is a page as open_page calls it.
func screenSaid(on string) string {
	for name, g := range screens {
		if on == g.key() || name == "settings" && strings.HasPrefix(on, "settings.") {
			return name
		}
	}
	return "a page that is still opening"
}

const cantWake = " is asleep, or doesn't have Studio open. Studio can't wake it: tap its screen and open Studio there."

// turnDevice turns a device to a page, and answers once the device itself says that it is there.
func (h *Hub) turnDevice(ctx context.Context, d Joined, page string) error {
	to, ok := screens[page]
	if !ok {
		return problem(http.StatusBadRequest, "Studio has no page called that.")
	}
	p, id := h.pageOf(d.IDs)
	if p.at.IsZero() || time.Since(p.at) > awakeFor {
		return problem(http.StatusConflict, "%s%s", d.Name, cantWake)
	}
	if p.on == screens["prompter"].key() && page != "prompter" {
		if now, err := h.now(ctx); err == nil && now["doing"] != "stopped" {
			return problem(http.StatusConflict, "The script is being read on %s. Stop the read first.", d.Name)
		}
	}
	asked := time.Now()
	to.At = asked.UnixMilli()
	h.devicePages.mu.Lock()
	p = h.devicePages.list[id]
	p.next = &to
	h.devicePages.list[id] = p
	h.devicePages.mu.Unlock()
	for time.Since(asked) < h.turnsIn {
		if p, _ := h.pageOf([]string{id}); p.at.After(asked) && (p.on == to.key() || strings.HasPrefix(p.on, to.key()+".")) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return problem(http.StatusGatewayTimeout, "%s was asked, but hasn't said that it is showing. Look at its screen.", d.Name)
}

// deviceCalled finds the device an AI means. here: it is this machine's own screen.
func (h *Hub) deviceCalled(name string) (d Joined, here bool, err error) {
	if h.isMe(name) {
		return d, true, nil
	}
	var found []Joined
	var names []string
	for _, j := range h.joined(nil) {
		if j.Studio {
			continue
		}
		names = append(names, "“"+j.Name+"”")
		if sameMachine(j.Name, name) {
			found = append(found, j)
		}
	}
	if len(found) > 1 { // the one that is awake, if only one is
		if awake := slices.DeleteFunc(slices.Clone(found), func(j Joined) bool { return !j.Awake }); len(awake) == 1 {
			found = awake
		}
	}
	switch len(found) {
	case 1:
		return found[0], false, nil
	case 0:
		if f, ok := h.farCalled(name); ok {
			return d, false, mcp.Refusal("“" + f.name + "” runs a Studio of its own. To show something on it, give its name as the machine. Nothing was done.")
		}
		return d, false, mcp.Refusal("No screen here is called “" + short(name, 60) + "”. There are “" + h.name() + "”, this machine's own, and " + listOf(names, "no others") + ". Nothing was done.")
	}
	return d, false, mcp.Refusal("More than one device is called “" + short(name, 60) + "”. The person gives one another name on Home first. Nothing was done.")
}

// showOn puts a page on one screen, for an AI.
func (a asker) showOn(ctx context.Context, name, page string) (object, error) {
	d, here, err := a.deviceCalled(name)
	if err != nil {
		return nil, err
	}
	if here {
		said, err := a.turnToPage(ctx, screens[page], page, false)
		o, _ := said.(object)
		return o, err
	}
	out := object{"screen": d.Name, "page": page, "showing": true}
	if err := a.turnDevice(ctx, d, page); err != nil {
		var p Problem
		if !errors.As(err, &p) {
			return nil, err
		}
		out["showing"], out["why"] = false, p.Text
	}
	return a.didShow(out, page+" on "+d.Name)
}

func (a asker) didShow(out object, what string) (object, error) {
	_, err := a.did("Show "+what, out, nil)
	return out, err
}

// showScriptOn is show_script for the screens that were named. This machine's own stays as it is, unless it is one of them.
func (a asker) showScriptOn(ctx context.Context, args scriptArgs, names []string) (any, error) {
	for _, n := range names { // all of them are known before anything changes
		if _, _, err := a.deviceCalled(n); err != nil {
			return nil, err
		}
	}
	if err := a.app(ctx, thePrompter, "POST", "/scripts/open", args, nil); err != nil {
		return a.did("Put a script on the prompter", nil, err)
	}
	var shown []object
	all := true
	for _, n := range names {
		o, err := a.showOn(ctx, n, "prompter")
		if err != nil {
			o = object{"screen": n, "showing": false, "why": err.Error()}
		} else if o["screen"] == nil {
			o["screen"] = a.name()
		}
		all = all && o["showing"] == true
		shown = append(shown, o)
	}
	out := object{"on_prompter": args.Filename, "shown_on": shown}
	now, _ := a.now(ctx)
	if now != nil && hasIt(now, false) && !hasIt(now, true) && now["doing"] == "stopped" {
		a.app(ctx, thePrompter, "POST", "/assist/do", object{"do": "bring_up"}, nil)
		now, _ = a.now(ctx)
	}
	if now != nil {
		out["screens"], out["problems"] = now["screens"], now["problems"]
	}
	if !all {
		out["next"] = "Not every screen shows it. Tell the person which, and why."
	}
	return a.did("Put “"+short(strings.TrimSuffix(path.Base(args.Filename), ".md"), 60)+"” on the prompter", out, nil)
}

// scriptToMachine copies a script to a machine with a Studio of its own, and puts it on the prompter there.
func (h *Hub) scriptToMachine(ctx context.Context, id string, args scriptArgs) error {
	var f far
	for _, x := range h.fars() {
		if x.id == id {
			f = x
		}
	}
	if f.id == "" {
		return problem(http.StatusNotFound, "That machine isn't connected any more.")
	}
	p, err := h.reachFar(ctx, f)
	if err != nil {
		return err
	}
	words, err := h.wordsOf(ctx, args.Filename, args.Source)
	if err != nil {
		return err
	}
	a := h.person()
	var got takenScript
	if err := h.sendAt(ctx, f.base, f.token, p, scriptPath, sentScript{Filename: path.Base(args.Filename), Text: words, By: h.asLinked(a.who)}, &got); err != nil {
		return err
	}
	if got.State == scriptDiffers {
		return problem(http.StatusConflict, "%s has another script of that name. Rename one of them first.", f.name)
	}
	ask, _ := json.Marshal(scriptArgs{Filename: got.Filename, Source: "saved"})
	var said relayedAnswer
	if err := h.sendAt(ctx, f.base, f.token, p, runPath, relayed{"show_script", ask, h.asLinked(a.who)}, &said); err != nil {
		return err
	}
	if said.Refused != "" {
		return problem(http.StatusConflict, "%s: %s", f.name, said.Refused)
	}
	if o, _ := said.Said.(object); o != nil && o["reader_can_see_it"] == false {
		return problem(http.StatusConflict, "%s has the script, but isn't showing it. Look at its screen.", f.name)
	}
	return nil
}

func (h *Hub) deviceRoutes(mux *http.ServeMux) {
	may := func(does func(*http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			err := error(problem(http.StatusForbidden, "Do that on the machine itself, or on a device that's already in."))
			if h.mayLetIn(r) {
				err = plainRefusal(does(r))
			}
			answer(w, struct{}{}, err)
		}
	}
	// {ids, page}: turn a device to a page. No ids: this machine's own screen
	mux.HandleFunc("POST /api/devices/show", may(func(r *http.Request) error {
		var ask struct {
			IDs  []string `json:"ids"`
			Page string   `json:"page"`
		}
		if err := body(r, &ask); err != nil {
			return err
		}
		if len(ask.IDs) == 0 {
			to, ok := screens[ask.Page]
			if !ok {
				return problem(http.StatusBadRequest, "Studio has no page called that.")
			}
			said, err := h.person().turnToPage(r.Context(), to, ask.Page, false)
			if o, _ := said.(object); err == nil && o["showing"] != true {
				return problem(http.StatusConflict, "%s isn't showing it yet. Look at its screen.", h.name())
			}
			return err
		}
		for _, d := range h.joined(r) {
			if slices.ContainsFunc(d.IDs, func(id string) bool { return slices.Contains(ask.IDs, id) }) {
				return h.turnDevice(r.Context(), d, ask.Page)
			}
		}
		return problem(http.StatusNotFound, "That device isn't on the list any more.")
	}))
	// {filename, source}
	mux.HandleFunc("POST /api/machines/{id}/script", may(func(r *http.Request) error {
		var ask scriptArgs
		if err := body(r, &ask); err != nil {
			return err
		}
		return h.scriptToMachine(r.Context(), r.PathValue("id"), ask)
	}))
}
