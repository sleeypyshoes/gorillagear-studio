package hub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// An AI connected to one machine can work on the one linked to it too. Every tool takes a machine, and Studio here hands the
// call to Studio there, which runs its own tool of that name. So a tool only ever knows the machine it is on, and what an AI
// may do is decided where it is done. Nothing meant for the other machine is ever done on this one.

const (
	runPath     = "/api/assist/run"
	scriptPath  = "/api/assist/script"
	givePath    = "/api/assist/script/give"
	linkedAI    = "link:" // begins the id of an AI that is connected to the other machine
	mostRelayed = 1 << 20
	mostScripts = 50
)

// Longer than any tool takes, and shorter than Claude's extension waits (extension/server.js).
var relay = func() *http.Client { c := *suite.Client; c.Timeout = 125 * time.Second; return &c }()

// between are the tools that have to do with both machines, so they don't ask for one.
var between = map[string]bool{"studio_status": true, "fetch_project": true, "send_project": true, "send_script": true, "copy_script": true}

type relayed struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
	By   relayedAI       `json:"by"`
}

type relayedAI struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Can  string `json:"can"`
}

type relayedAnswer struct {
	Said     any         `json:"said,omitempty"`
	Pictures []mcp.Image `json:"pictures,omitempty"`
	Refused  string      `json:"refused,omitempty"`
}

// linkedName is what to call the linked machine: its own name once it has answered, and until then its address.
func (h *Hub) linkedName() string {
	link := h.snapshot().Link
	if s := h.snapshot(); s.LinkCalled != "" || s.LinkName != "" {
		name := cmp.Or(s.LinkCalled, s.LinkName)
		return name
	}
	h.linkedMu.Lock()
	defer h.linkedMu.Unlock()
	if h.linked.at == link && h.linked.name != "" {
		return h.linked.name
	}
	u, err := url.Parse(link)
	if err != nil {
		return "the linked machine"
	}
	return strings.TrimSuffix(u.Hostname(), ".local")
}

type linkedMachine struct{ at, name string }

// reach asks the linked machine who it is, before anything is sent to it.
func (h *Hub) reachLinked(ctx context.Context) (suite.Pong, error) {
	link := h.snapshot().Link
	if link == "" {
		return suite.Pong{}, mcp.Refusal("No other machine is linked to " + h.name() + ". Link one in Studio: Settings, Wi-Fi and devices. Nothing was done.")
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	p, err := suite.Ping(ctx, link)
	if err != nil || p.ID != "hub" {
		return p, mcp.Refusal(h.linkedName() + " can't be reached: it is off, not on this network, or Studio isn't running there. Nothing was done on it, and nothing was done on " + h.name() + " in its place.")
	}
	h.linkedMu.Lock()
	h.linked = linkedMachine{link, p.Machine}
	h.linkedMu.Unlock()
	return p, nil
}

// reach is the same, with the name that a person knows it by.
func (h *Hub) reach(ctx context.Context) (suite.Pong, error) {
	p, err := h.reachLinked(ctx)
	p.Machine = cmp.Or(chosenName(p.Called), p.Machine)
	return p, err
}

func sameMachine(said, name string) bool {
	tidy := func(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".local") }
	return tidy(said) == tidy(name)
}

// onEither gives each tool a machine to work on, once there is another.
func (h *Hub) onEither(who connect.AI, list []mcp.Tool) []mcp.Tool {
	if len(h.fars()) == 0 {
		return list
	}
	machine := text("“" + h.name() + "”, which is this one and what it is when left out, or " + h.farNames())
	for i, t := range list {
		both := between[t.Name]
		if !both {
			with := object{"machine": machine}
			maps.Copy(with, t.Input)
			list[i].Input = with
		}
		list[i].Do = func(ctx context.Context, raw json.RawMessage) (any, error) {
			on, args, err := takeMachine(raw)
			if err != nil {
				return nil, err
			}
			if t.Name == "undo_delete" {
				var undo struct{ Undo string }
				json.Unmarshal(args, &undo)
				if from, _ := undoFrom(undo.Undo); from != "" { // it can only be undone where it was done
					on = from
				}
			}
			if both || on == "" || h.isMe(on) {
				switch t.Name { // a project that was started on the other machine is known here too
				case "list_projects":
					h.meet()
				case "fetch_project":
					h.catchUp()
				}
				said, err := t.Do(ctx, args)
				return h.namedAnswer(h.name(), said, err)
			}
			f, ok := h.farCalled(on)
			if !ok {
				f, ok = h.linkedAs(ctx, on)
			}
			if !ok {
				return nil, mcp.Refusal("There's no machine called “" + short(on, 60) + "”. There are “" + h.name() + "”, this one, and " + h.farNames() + ". Nothing was done.")
			}
			said, err := h.onFar(ctx, who, t, f, args)
			if !t.Reads {
				how := "Done"
				if err != nil {
					how = "It didn’t work"
				}
				h.asked.noted(who.Name, t.Title+", on "+f.name, how)
			}
			return said, err
		}
	}
	return list
}

// takeMachine splits the machine off a tool's arguments.
func takeMachine(raw json.RawMessage) (string, json.RawMessage, error) {
	var args map[string]json.RawMessage
	if json.Unmarshal(raw, &args) != nil {
		return "", raw, nil // the tool says what is wrong with them
	}
	said, there := args["machine"]
	if !there {
		return "", raw, nil
	}
	var on string
	if json.Unmarshal(said, &on) != nil {
		return "", nil, mcp.Refusal("Give machine as a name. Nothing was done.")
	}
	delete(args, "machine")
	rest, err := json.Marshal(args)
	return on, rest, err
}

// namedAnswer puts the machine's name in an answer, or in front of why there is none.
func (h *Hub) namedAnswer(machine string, said any, err error) (any, error) {
	if err != nil {
		var known mcp.Refusal
		if errors.As(err, &known) && !strings.Contains(known.Error(), machine) {
			return nil, mcp.Refusal("On " + machine + ": " + known.Error())
		}
		return nil, err
	}
	if p, ok := said.(mcp.Pictures); ok {
		p.Text = withName(machine, p.Text)
		return p, nil
	}
	return withName(machine, said), nil
}

func withName(machine string, said any) any {
	data, err := json.Marshal(said)
	if err != nil {
		return said
	}
	var o object
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&o) != nil {
		return object{"machine": machine, "answer": said}
	}
	if o == nil {
		o = object{}
	}
	o["machine"] = machine
	tagUndo(machine, o, "undo")
	if inside, ok := o["result"].(object); ok { // of something that waited for a yes
		tagUndo(machine, inside, "undo")
	}
	return o
}

// tagUndo puts the machine in an undo, so that it goes back to where it came from even if the AI names no machine, or another.
func tagUndo(machine string, o object, key string) {
	if undo, _ := o[key].(string); undo != "" && !strings.HasPrefix(undo, undoOn) {
		o[key] = undoOn + machine + "|" + undo
	}
}

const undoOn = "on|"

// undoFrom takes the machine off an undo. One given before another machine was linked has none.
func undoFrom(undo string) (machine, rest string) {
	if said, ok := strings.CutPrefix(undo, undoOn); ok {
		if machine, rest, ok := strings.Cut(said, "|"); ok {
			return machine, rest
		}
	}
	return "", undo
}

// linkedAs is the linked machine, if it says itself that this is its name: it may never have answered yet.
func (h *Hub) linkedAs(ctx context.Context, on string) (far, bool) {
	p, err := h.reachLinked(ctx)
	if err != nil || !sameMachine(on, p.Machine) && !sameMachine(on, chosenName(p.Called)) && !sameMachine(on, p.Kind) {
		return far{}, false
	}
	s := h.snapshot()
	return far{id: "other", name: cmp.Or(chosenName(p.Called), p.Machine), own: p.Machine, kind: p.Kind, base: s.Link, token: s.LinkToken}, true
}

// reachFar asks a machine who it is, before anything is sent to it.
func (h *Hub) reachFar(ctx context.Context, f far) (suite.Pong, error) {
	if f.id == "other" {
		return h.reach(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, linkTimeout)
	defer cancel()
	p, err := suite.Ping(ctx, f.base)
	if err != nil || p.ID != "hub" {
		go h.findAgain(f.id)
		return p, mcp.Refusal(f.name + " can't be reached: it is off or asleep, not on this network, or Studio isn't open on it. Studio can't wake it from here, so the person does that. Nothing was done on it, and nothing was done on " + h.name() + " in its place.")
	}
	p.Machine = f.name // two iPads both call themselves "ipad"
	return p, nil
}

// onFar has another machine run a tool: the linked one, or one beside it.
func (h *Hub) onFar(ctx context.Context, who connect.AI, t mcp.Tool, f far, args json.RawMessage) (any, error) {
	p, err := h.reachFar(ctx, f)
	if err != nil {
		return nil, err
	}
	shares := f.id == "other" // the projects and parts, so both are to know the same ones
	if shares {
		h.catchUp()
	}
	var got relayedAnswer
	if err := h.sendAt(ctx, f.base, f.token, p, runPath, relayed{t.Name, args, h.asLinked(who)}, &got); err != nil {
		return nil, err
	}
	if !t.Reads && shares {
		h.catchUp()
	}
	if got.Refused != "" {
		return h.namedAnswer(p.Machine, nil, mcp.Refusal(got.Refused))
	}
	if o, ok := got.Said.(object); ok && o["request"] != nil && o["state"] == waiting {
		o["next"] = "Nothing has happened yet. Tell the person what is waiting and where, then call check_request with this id and machine “" + p.Machine + "”."
	}
	// Whether it may speak goes by this machine, which it is connected to
	if o, ok := got.Said.(object); ok {
		if next, _ := o["next"].(string); strings.HasPrefix(next, recordingOn) {
			o["next"] = h.quietWords(h.running().FilmingNow())
		}
	}
	if len(got.Pictures) > 0 {
		return h.namedAnswer(p.Machine, mcp.Pictures{Text: got.Said, Images: got.Pictures}, nil)
	}
	return h.namedAnswer(p.Machine, got.Said, nil)
}

func (h *Hub) asLinked(who connect.AI) relayedAI {
	return relayedAI{who.ID, who.Name + " on " + h.name(), who.Can}
}

// catchUp has both machines know the same running orders. If it can't be done, the tool says what it is missing.
func (h *Hub) catchUp() {
	if err := h.meetNow(); err != nil {
		log.Printf("the linked machine's projects: %v", err)
		return
	}
	go h.tellPrompter(context.Background())
}

// sendTo asks the linked machine, which has just answered, for something an AI wants.
func (h *Hub) sendTo(ctx context.Context, p suite.Pong, to string, send, get any) error {
	s := h.snapshot()
	return h.sendAt(ctx, s.Link, s.LinkToken, p, to, send, get)
}

// sendAt is the same for any machine that this one is signed in on.
func (h *Hub) sendAt(ctx context.Context, base, token string, p suite.Pong, to string, send, get any) error {
	data, err := json.Marshal(send)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", base+to, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: suite.CookieName, Value: token})
	res, err := relay.Do(req)
	if err != nil {
		return cutOff(p.Machine)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusMethodNotAllowed:
		return mcp.Refusal("Studio on " + p.Machine + " is " + p.Version + ", which is too old to be run from here. Update it there: it needs the same version as " + h.name() + ", " + Version + ". Nothing was done.")
	case http.StatusUnauthorized:
		return mcp.Refusal(p.Machine + " has to know " + h.name() + " first. The person turns on the PIN in Studio on " + p.Machine + ", then enters it in Studio on " + h.name() + ", both in Settings, Wi-Fi and devices. It can go off again afterwards. Nothing was done.")
	default:
		var problem Problem
		if errors.As(otherProblem(res), &problem) {
			return mcp.Refusal("On " + p.Machine + ": " + problem.Text)
		}
		return mcp.Refusal(p.Machine + " couldn't do that.")
	}
	d := json.NewDecoder(http.MaxBytesReader(nil, res.Body, appAnswer))
	d.UseNumber()
	if d.Decode(get) != nil {
		return cutOff(p.Machine)
	}
	return nil
}

func cutOff(machine string) error {
	return mcp.Refusal(machine + " stopped answering part way, so it isn't known whether it did it. Look there first, with recording_status, list_scripts or list_projects, before you ask for it again. Nothing was done on this machine in its place.")
}

// ---- The other end

func (h *Hub) machineRoutes(mux *http.ServeMux) {
	// Only for a machine that was signed in with the PIN, also while the PIN is off: on an open network anyone could ask. Nor for a
	// program on this machine, which has the connector's own door and its keys.
	from := func(do func(r *http.Request) (any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(suite.CookieName)
			if err != nil {
				answer(w, nil, needsPIN{})
				return
			}
			if in, err := suite.LetIn(h.Dir, c.Value); !in || err != nil {
				answer(w, nil, needsPIN{})
				return
			}
			v, err := do(r)
			answer(w, v, err)
		}
	}
	read := func(r *http.Request, v any) error {
		if json.NewDecoder(http.MaxBytesReader(nil, r.Body, mostRelayed)).Decode(v) != nil {
			return problem(http.StatusBadRequest, "That wasn't understood.")
		}
		return nil
	}
	mux.HandleFunc("POST "+runPath, from(func(r *http.Request) (any, error) {
		var ask relayed
		if err := read(r, &ask); err != nil {
			return nil, err
		}
		return h.runFor(r.Context(), ask)
	}))
	mux.HandleFunc("POST "+scriptPath, from(func(r *http.Request) (any, error) {
		var ask sentScript
		if err := read(r, &ask); err != nil {
			return nil, err
		}
		who, err := ask.By.ai()
		if err != nil || !who.Does() {
			return nil, problem(http.StatusForbidden, "That AI may only look.")
		}
		got, err := asker{h, who}.takeScript(r.Context(), ask)
		return got, plainRefusal(err)
	}))
	mux.HandleFunc("POST "+givePath, from(func(r *http.Request) (any, error) {
		var ask struct {
			Filename string    `json:"filename"`
			By       relayedAI `json:"by"`
		}
		if err := read(r, &ask); err != nil {
			return nil, err
		}
		who, err := ask.By.ai()
		if err != nil {
			return nil, err
		}
		got, err := asker{h, who}.giveScript(r.Context(), ask.Filename)
		return got, plainRefusal(err)
	}))
}

func (b relayedAI) ai() (connect.AI, error) {
	if !connect.Known(b.Can) {
		return connect.AI{}, problem(http.StatusBadRequest, "That wasn't understood.")
	}
	return connect.AI{ID: linkedAI + short(b.ID, 40), Name: short(b.Name, 100), Can: b.Can}, nil
}

// runFor runs one of this machine's tools for an AI that is connected to the linked one.
func (h *Hub) runFor(ctx context.Context, ask relayed) (relayedAnswer, error) {
	who, err := ask.By.ai()
	if err != nil {
		return relayedAnswer{}, err
	}
	tools := h.counted(who, h.tools(who))
	i := slices.IndexFunc(tools, func(t mcp.Tool) bool { return t.Name == ask.Tool })
	if i < 0 || between[ask.Tool] {
		return relayedAnswer{Refused: "Studio " + Version + " there has no " + short(ask.Tool, 40) + " to run."}, nil
	}
	said, err := tools[i].Do(context.WithValue(ctx, farAsks{}, true), ask.Args)
	if err != nil {
		var known mcp.Refusal
		if !errors.As(err, &known) {
			log.Printf("connector, from the linked machine: %v", err)
			known = "Something went wrong."
		}
		return relayedAnswer{Refused: known.Error()}, nil
	}
	if p, ok := said.(mcp.Pictures); ok {
		return relayedAnswer{Said: p.Text, Pictures: p.Images}, nil
	}
	return relayedAnswer{Said: said}, nil
}

// ---- Sending scripts and projects

func (a asker) sendTools() []mcp.Tool {
	replace := yesNo("true: put these words over a script of the same name there that says something else. Only when the person says so. Its old words are kept")
	return []mcp.Tool{
		{Name: "send_script", Title: "Send a script to the linked machine", Required: []string{"filename"},
			Description: "Put a copy of a script that is saved on this machine on the other, linked one, such as a script written on the PC on the Pi. A script of the same name there that says something else is left alone, and you are told, unless you give replace. It doesn't go on the prompter's screen: use show_script on that machine for that.",
			Input:       object{"filename": text("From list_scripts on this machine. Only one whose source is saved"), "replace": replace}, Do: withArgs(a.sendScript)},
		{Name: "copy_script", Title: "Copy a script from one machine to the other", Required: []string{"filename", "from"},
			Description: "Copy a saved script from either machine to the other as it is: its words, name, folder, project and the date it was last edited. Nothing is retyped, so use this to move a script, never read_script and add_script. A script of the same name on the other machine that says something else is left alone, and you are told, unless you give replace. It doesn't go on the prompter's screen.",
			Input: object{"filename": text("From list_scripts on the machine it is on. Only one whose source is saved"),
				"from": text("The machine the script is on: “" + a.name() + "”, which is this one, or “" + a.linkedName() + "”, the linked one. It is copied to the other"), "replace": replace}, Do: withArgs(a.copyScript)},
		{Name: "send_project", Title: "Send a project to the linked machine", Required: []string{"project"},
			Description: "Get a project ready to film on the other, linked machine: its parts in order, with their days, and all of its scripts. Recordings and edits aren't sent: fetch_project brings those to this machine from the other one. A script of the same name there that says something else is left alone, and you are told, unless you give replace.",
			Input:       object{"project": text("The project's id, from list_projects"), "replace": replace}, Do: withArgs(a.sendProject)},
	}
}

type sentScript struct {
	Filename string    `json:"filename"`
	Text     string    `json:"text"`
	Project  string    `json:"project"` // Studio's id, or none
	Replace  bool      `json:"replace"`
	By       relayedAI `json:"by"`
	Edited   int64     `json:"edited,omitempty"` // when its words were last changed, in seconds, so the copy keeps its date
}

// How a script that was sent got on.
const (
	scriptNew      = "sent"
	scriptSame     = "there already, with the same words"
	scriptReplaced = "replaced the one there"
	scriptDiffers  = "not sent: one of that name is there and says something else"
)

type takenScript struct {
	Filename string `json:"filename"`
	State    string `json:"state"`
	Undo     string `json:"undo,omitempty"`
}

func (h *Hub) scriptWords(ctx context.Context, filename string) (string, error) {
	var words string
	err := h.app(ctx, thePrompter, "GET", "/scripts/download?"+url.Values{"filename": {filename}, "source": {"saved"}}.Encode(), nil, &words)
	return words, err
}

// oneEnding is a script's words however its file ends its lines.
func oneEnding(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// takeScript saves a script the linked machine sent, under the same name, so that a part of a shared project finds it.
func (a asker) takeScript(ctx context.Context, sent sentScript) (takenScript, error) {
	out := takenScript{Filename: sent.Filename, State: scriptSame}
	name := strings.TrimSuffix(path.Base(sent.Filename), path.Ext(sent.Filename))
	if name == "" || name == "." || strings.TrimSpace(sent.Text) == "" {
		return out, mcp.Refusal("A script needs a name and some words.")
	}
	if len(sent.Text) > longestScript {
		return out, mcp.Refusal("That script is too long.")
	}
	there, err := a.script(ctx, scriptFor{Filename: sent.Filename}, "")
	var known mcp.Refusal
	if err != nil && (!errors.As(err, &known) || known != noSuchScript) {
		return out, err // PiPrompter isn't open, or didn't answer
	}
	if there != nil {
		words, err := a.scriptWords(ctx, sent.Filename)
		switch {
		case err != nil:
			return out, err
		case oneEnding(words) == oneEnding(sent.Text):
			return out, nil
		case !sent.Replace:
			out.State = scriptDiffers
			return out, nil
		}
		var got scriptChanged
		err = a.assistDo(ctx, "edit_script", dated(object{"filename": sent.Filename, "text": sent.Text}, sent.Edited), &got)
		if err == nil {
			out.State = scriptReplaced
			if got.Before != "" {
				out.Undo = scriptUndo(got.Before, got.Filename, "")
			}
		}
		_, err = a.did("Put new words in the script “"+short(name, 60)+"”", nil, err)
		return out, err
	}
	a.tellPrompter(ctx) // of a project it may not have heard of yet
	folder := path.Dir(sent.Filename)
	if folder == "." {
		folder = ""
	}
	save := dated(object{"name": name, "text": sent.Text, "project": a.known(ctx, sent.Project), "folder": folder}, sent.Edited)
	var made projects.Script
	err = a.app(ctx, thePrompter, "POST", "/scripts", save, &made)
	if err != nil && folder != "" { // no folder of that name there
		save["folder"] = ""
		err = a.app(ctx, thePrompter, "POST", "/scripts", save, &made)
	}
	out.Filename, out.State = made.Filename, scriptNew
	_, err = a.did("Add the script “"+short(name, 60)+"”", nil, err)
	return out, err
}

func (a asker) sendOne(ctx context.Context, p suite.Pong, filename, project string, replace bool) (object, error) {
	words, err := a.scriptWords(ctx, filename)
	if err != nil {
		return nil, mcp.Refusal("The script “" + short(filename, 80) + "” couldn't be read on " + a.name() + ". It has to be a saved one, and Prompter has to be open.")
	}
	var got takenScript
	if err := a.sendTo(ctx, p, scriptPath, sentScript{filename, words, project, replace, a.asLinked(a.who), a.scriptEdited(ctx, filename)}, &got); err != nil {
		return nil, err
	}
	out := object{"script": filename, "state": got.State}
	if got.Undo != "" {
		out["undo_there"] = got.Undo
		tagUndo(p.Machine, out, "undo_there")
	}
	if got.Filename != filename && got.State == scriptNew {
		out["called_there"] = got.Filename
	}
	return out, nil
}

func (a asker) sendScript(ctx context.Context, args struct {
	Filename string `json:"filename"`
	Replace  bool   `json:"replace"`
}) (any, error) {
	script, err := a.script(ctx, scriptFor{Filename: args.Filename}, "")
	if err != nil {
		return nil, err
	}
	if script == nil {
		return nil, mcp.Refusal("Say which script.")
	}
	p, err := a.reach(ctx)
	if err != nil {
		return nil, err
	}
	project := ""
	if p, err := a.scriptProjects(ctx); err == nil {
		project = p[args.Filename]
	}
	a.catchUp()
	out, err := a.sendOne(ctx, p, args.Filename, project, args.Replace)
	if err == nil {
		out["sent_to"] = p.Machine
		out["next"] = advice(p.Machine, out["state"] == scriptDiffers)
	}
	return a.did("Send the script “"+short(script.Title, 60)+"” to "+p.Machine, out, err)
}

// dated adds when a script's words were last changed to what PiPrompter is asked to save. One older than 0.37.0 takes no notice.
func dated(save object, edited int64) object {
	if edited > 0 {
		save["edited"] = edited
	}
	return save
}

// scriptEdited is when a saved script here was last changed, in seconds, or 0 if it can't be told.
func (a asker) scriptEdited(ctx context.Context, filename string) int64 {
	var got struct {
		Scripts []struct {
			Filename string  `json:"filename"`
			Source   string  `json:"source"`
			Edited   float64 `json:"edited"`
		} `json:"scripts"`
	}
	if a.app(ctx, thePrompter, "GET", "/scripts", nil, &got) != nil {
		return 0
	}
	for _, s := range got.Scripts {
		if s.Source == "saved" && s.Filename == filename {
			return int64(s.Edited)
		}
	}
	return 0
}

// giveScript is a saved script here as the linked machine takes it: its words, its project and its date.
func (a asker) giveScript(ctx context.Context, filename string) (sentScript, error) {
	script, err := a.script(ctx, scriptFor{Filename: filename}, "")
	if err != nil {
		return sentScript{}, err
	}
	if script == nil {
		return sentScript{}, mcp.Refusal("Say which script.")
	}
	words, err := a.scriptWords(ctx, filename)
	if err != nil {
		return sentScript{}, mcp.Refusal("The script “" + short(filename, 80) + "” couldn't be read on " + a.name() + ". It has to be a saved one, and Prompter has to be open.")
	}
	project := ""
	if p, err := a.scriptProjects(ctx); err == nil {
		project = p[filename]
	}
	return sentScript{Filename: filename, Text: words, Project: project, Edited: a.scriptEdited(ctx, filename)}, nil
}

// copyScript copies a script from the machine it is on to the other one, whichever of the two the AI is connected to.
func (a asker) copyScript(ctx context.Context, args struct {
	Filename string `json:"filename"`
	From     string `json:"from"`
	Replace  bool   `json:"replace"`
}) (any, error) {
	p, err := a.reach(ctx)
	if err != nil {
		return nil, err
	}
	switch {
	case args.From == "" || a.isMe(args.From):
		return a.sendScript(ctx, struct {
			Filename string `json:"filename"`
			Replace  bool   `json:"replace"`
		}{args.Filename, args.Replace})
	case !sameMachine(args.From, p.Machine) && !sameMachine(args.From, a.snapshot().LinkName) && !sameMachine(args.From, p.Kind):
		return nil, mcp.Refusal("There's no machine called “" + short(args.From, 60) + "”. There are " + a.name() + ", this one, and " + p.Machine + ", the linked one. Nothing was done.")
	case strings.TrimSpace(args.Filename) == "":
		return nil, mcp.Refusal("Say which script.")
	}
	a.catchUp() // so that its project is known here
	var given sentScript
	ask := object{"filename": args.Filename, "by": a.asLinked(a.who)}
	if err := a.sendTo(ctx, p, givePath, ask, &given); err != nil {
		return nil, err
	}
	given.Filename, given.Replace = args.Filename, args.Replace
	got, err := a.takeScript(ctx, given)
	if err != nil {
		return nil, err
	}
	state := map[string]string{scriptNew: "copied", scriptSame: "here already, with the same words", scriptReplaced: "replaced the one here",
		scriptDiffers: "not copied: one of that name is here and says something else"}[got.State]
	out := object{"script": args.Filename, "state": state, "copied_from": p.Machine, "copied_to": a.name()}
	if given.Edited > 0 && got.State != scriptDiffers {
		out["last_edited"] = time.Unix(given.Edited, 0).UTC().Format(time.RFC3339)
	}
	if got.Undo != "" {
		out["undo"] = got.Undo
		tagUndo(a.Machine, out, "undo")
	}
	if got.Filename != args.Filename && got.State == scriptNew {
		out["called_here"] = got.Filename
	}
	switch got.State {
	case scriptDiffers:
		out["next"] = "Tell the person that " + a.name() + " has another script of that name, and that nothing was changed. If they want it replaced, ask again with replace."
	default:
		out["next"] = "It is on both machines now. To use it on " + a.name() + ", leave machine out of film_part or show_script."
	}
	return a.did("Copy the script “"+short(args.Filename, 60)+"” from "+p.Machine, out, nil)
}

func advice(machine string, differs bool) string {
	if differs {
		return "Tell the person that " + machine + " has another script of that name, and that nothing there was changed. If they want it replaced, ask again with replace."
	}
	return "To use it there, give machine “" + machine + "” to film_part or show_script."
}

// scriptProjects says which of Studio's projects each saved script is in, as PiPrompter here has it.
func (a asker) scriptProjects(ctx context.Context) (map[string]string, error) {
	var got struct {
		Projects []theirProject `json:"projects"`
		Scripts  []struct {
			Filename string `json:"filename"`
			Source   string `json:"source"`
			Project  string `json:"project"`
		} `json:"scripts"`
	}
	if err := a.app(ctx, thePrompter, "GET", "/scripts", nil, &got); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, s := range got.Scripts {
		for _, p := range got.Projects {
			if s.Source == "saved" && p.ID == s.Project && p.Studio != "" {
				out[s.Filename] = p.Studio
			}
		}
	}
	return out, nil
}

func (a asker) sendProject(ctx context.Context, args struct {
	Project string `json:"project"`
	Replace bool   `json:"replace"`
}) (any, error) {
	project := a.studioID(ctx, args.Project)
	order, _, err := a.running().Order(project)
	if err != nil {
		return nil, asRefusal(err)
	}
	in, err := a.scriptProjects(ctx)
	if err != nil {
		return nil, err
	}
	p, err := a.reach(ctx)
	if err != nil {
		return nil, err
	}
	name := a.projectName(project)
	if err := a.meetNow(); err != nil {
		return a.did("Send "+name+" to "+p.Machine, nil, mcp.Refusal("The project couldn't be sent to "+p.Machine+": "+cmp.Or(err.Error(), "it didn't say why")))
	}
	names := []string{}
	for _, x := range order.Parts {
		if x.Script != nil && x.Script.Source == "saved" && !slices.Contains(names, x.Script.Filename) {
			names = append(names, x.Script.Filename)
		}
	}
	for _, f := range slices.Sorted(maps.Keys(in)) {
		if in[f] == project && !slices.Contains(names, f) {
			names = append(names, f)
		}
	}
	scripts, differs, wrong := []object{}, false, 0
	for i, f := range names {
		if i == mostScripts {
			scripts = append(scripts, object{"problem": "Only the first 50 scripts were sent. Send the others with send_script."})
			break
		}
		one, err := a.sendOne(ctx, p, f, project, args.Replace)
		if err != nil {
			one = object{"script": f, "problem": err.Error()}
			wrong++
		}
		differs = differs || one["state"] == scriptDiffers
		scripts = append(scripts, one)
	}
	out := object{"project": project, "sent_to": p.Machine, "parts": len(order.Parts), "scripts": scripts, "not_sent": "Recordings and edits stay on " + a.name() + ".",
		"next": advice(p.Machine, differs)}
	if wrong > 0 {
		out["problems"] = "The parts are there, but not every script. Tell the person which."
	}
	return a.did("Send "+name+" to "+p.Machine, out, nil)
}
