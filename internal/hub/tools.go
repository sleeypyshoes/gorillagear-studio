package hub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

type object = map[string]any

const (
	longestScript = 200_000
	syncAgain     = 10 * time.Minute // how long AnySync is given before a shoot may be asked for again
)

// scriptMarks is what PiPrompter 0.31.0 and newer know.
const scriptMarks = "To cut to a camera at a word, put a mark straight before it: [camera: Wide] by its name in camera_status, [camera: 2] by its number, or [camera: auto] to let Multicam choose again. It works while Multicam's Auto is on and is never read aloud. Leave the marks out unless the person wants them. " +
	"For words in another language, put [language: Spanish] before them, with the language's English name: it counts to the end of the paragraph, or to [language: English]. That needs PiPrompter 0.37.0 or newer. " +
	"To change the lights at a word: [lights: Dawn] brings on a saved look by its name in studio_kit, [lights: Dawn, 4 seconds] fades it in, [lights: blue, 40%] or [lights: breathe, red and blue on Shelf strip] sets a colour or an animation, and [flash] is one burst of light. A look counts for all the words after its mark, so put one at the very start too, and a line read again gets the right light. light_cues puts them in a script that is there. When the read is stopped, part way or at its end, the lights go back by themselves to how they were before its first mark, so don't put them back yourself, and lights_back then brings back what the last mark set (PiPrompter 0.46.0 and Multicam 0.46.0 or newer; older ones leave the lights as the last mark set them). Lights need PiPrompter 0.38.0 and Multicam 0.39.0 or newer; an older PiPrompter shows these marks as words to read."

func text(what string) object { return object{"type": "string", "description": what} }

func pick(what string, from ...string) object {
	return object{"type": "string", "enum": from, "description": what}
}

// tools is what one AI is shown. Each opens the app it needs, but for those that only say how things are.
func (h *Hub) tools(who connect.AI) []mcp.Tool {
	list := h.eachTool(who)
	for i, t := range list {
		list[i].Do = func(ctx context.Context, args json.RawMessage) (any, error) {
			h.seen.usedByAI()
			if !asItIs[t.Name] {
				ctx = mayOpen(ctx)
			}
			return t.Do(ctx, args)
		}
	}
	return list
}

// eachTool leaves out for an AI that may only look what it can't do.
func (h *Hub) eachTool(who connect.AI) []mcp.Tool {
	list := []mcp.Tool{
		{Name: "studio_status", Title: "See the suite", Reads: true,
			Description: "The machine Studio is on and the one linked to it, each phone, tablet and computer that joined in, with its battery if it says so (devices_joined_in), the phones, tablets and computers with a Studio of their own (machines_beside), how each machine is doing (condition: its battery and whether power is coming in, temperature, free space and Wi-Fi), what it is doing now and who is using it, their apps (installed, open, busy recording or prompting) and their latest shoots with how each is getting on. Start here.",
			Do:          plainTool(h.toolStatus)},
		{Name: "get_shoot", Title: "Look at a shoot", Reads: true, Required: []string{"shoot"},
			Description: "One shoot on this machine: each step, what went wrong, its devices, the takes of its cameras (camera_takes), the prompter's own sound for it with each file's length and path, and the full paths of its folder, its edit and its timelines. edit_is_empty is true for a Premiere project with nothing in it yet.",
			Input:       object{"shoot": text("The shoot's key, from studio_status")}, Do: withArgs(h.toolShoot)},
		{Name: "list_sessions", Title: "List recordings", Reads: true,
			Description: "PiPrompter's sessions on this machine, newest first: name, project, reads (how many times lines were read; this isn't a count of files), whether each is backed up, and in work how far its copying, own edit, sync and upload are. own edit done means that this one recording has been cut, not that its project has an edit: project_edit says whether that one is made (make_edit makes it, and premiere_open_edit opens it). editor_file is what opens for this one recording, and empty is true if it is a Premiere project with nothing in it yet: then never say that its edit is ready there. interviews are those by link, which PiPrompter doesn't make: who was in each, how long, and whether everyone's own recording has arrived.",
			Do:          plainTool(h.toolSessions)},
		{Name: "list_scripts", Title: "List scripts", Reads: true,
			Description: "PiPrompter's projects and scripts, the script that is loaded, and what the prompter's screen really shows with the line it is at. A project's id is the same one list_projects gives. One that is archived has been put away.",
			Do:          plainTool(h.toolScripts)},
		{Name: "read_script", Title: "Read a script", Reads: true, Required: []string{"filename", "source"},
			Description: "The words of one script, in Markdown.",
			Input:       object{"filename": text("From list_scripts"), "source": pick("From list_scripts", "saved", "extras", "samples")}, Do: withArgs(h.toolRead)},
		{Name: "camera_status", Title: "See the cameras", Reads: true,
			Description: "Multicam's cameras: connected, recording, battery, space left, settings and the choices for each, which one is live, and the take being recorded. colour says whether a camera is filming in log: its picture as recorded is then flat and grey on purpose, so don't judge the light by it. colour_settings has the white balance temperature (kelvin), picture profile, gamma, colour mode and Creative Look, with the choices, or why one is locked; not_offered_now names those the camera doesn't give over this connection, so say that rather than guess. Name a camera to get every setting it has, with the choices.",
			Input:       object{"camera": text("One camera's id, for every setting it has. Leave it out for all the cameras in short")}, Do: withArgs(h.toolCameras)},
		{Name: "list_takes", Title: "List takes", Reads: true,
			Description: "Multicam's takes, newest first: when each began and ended, and how many camera switches and marks it has. interviews are those by link, with who was in each and whether everyone's own recording has arrived.",
			Do:          plainTool(h.toolTakes)},
	}
	list = append(list, h.assistReads()...)
	list = append(list, h.projectReads()...)
	list = append(list, h.binReads()...)
	list = append(list, h.settingsReads()...)
	list = append(list, h.kitReads()...)
	list = append(list, h.interviewReads()...)
	list = append(list, h.subtitleTools(who)...)
	list = append(list, h.premiereTools(who)...)
	list = append(list, h.editorTools(who)...)
	list = append(list, h.soundTools(who)...)
	list = append(list, h.rescueTools(who)...)
	list = append(list, h.footageTools(who)...)
	if !who.Does() {
		return list
	}
	ask := asker{h, who}
	recording := "Waits for the person's yes."
	if who.Can != connect.Do {
		recording = "The person lets you do this without asking, so only do it when they tell you to."
	}
	list = append(list, ask.projectTools()...)
	list = append(list, ask.organiseTools()...)
	list = append(list, ask.fetchTools()...)
	list = append(list, ask.sendTools()...)
	list = append(list, ask.projectFolderTools()...)
	list = append(list, ask.assistTools(recording)...)
	list = append(list, ask.correctTools()...)
	list = append(list, ask.settingsTools()...)
	list = append(list, ask.behaveTools()...)
	list = append(list, ask.kitTools()...)
	list = append(list, ask.addKitTools()...)
	list = append(list, ask.interviewTools(recording)...)
	list = append(list, ask.setupTools()...)
	list = append(list, ask.binTools()...)
	list = append(list, ask.afterTools()...)
	return append(list,
		mcp.Tool{Name: "open_app", Title: "Open an app", Required: []string{"app"},
			Description: "Start one of the suite's apps and show it to the person, on its page in the Studio window that is open. The answer is open_page's: window says which window it was, and only say that it is showing when the answer does. For Premiere and other editing programs, use open_edit. Not while anything is recording or prompting.",
			Input:       object{"app": text("The app's id, from studio_status, such as piprompter"), "own_window": yesNo("Open it in a window of its own instead, beside Studio's. Only when the person asks for that")}, Do: withArgs(ask.openApp)},
		mcp.Tool{Name: "add_script", Title: "Add a script", Required: []string{"name", "text"},
			Description: "Save a new script in PiPrompter. It never replaces one, and what's on the prompter stays there. In Markdown: headings are section names, and everything else is read aloud, but for camera marks. " + scriptMarks,
			Input:       object{"name": text("What to call it"), "text": text("The whole script"), "project": text("A project's id. Leave it out for none")}, Do: withArgs(ask.addScript)},
		mcp.Tool{Name: "show_script", Title: "Put a script on the prompter", Required: []string{"filename", "source"},
			Description: "Put a script on the prompter, ready to read, and see that the screen really shows it: reader_can_see_it says so. Refused while somebody is reading.",
			Input: object{"filename": text("From list_scripts"), "source": pick("From list_scripts", "saved", "extras", "samples"),
				"screens": object{"type": "array", "items": object{"type": "string"}, "description": "The screens it is to show on, by the names in devices_joined_in of studio_status, and this machine's name for its own. Left out: this machine's own. When more than one is awake and the person hasn't said which, ask. A screen that is asleep can't be woken from here"}}, Do: withArgs(ask.showScript)},
		mcp.Tool{Name: "add_project", Title: "Start a new project", Required: []string{"name"},
			Description: "Make a project, in Studio and in PiPrompter, and switch the prompter to it. It answers with the project's id, which every other tool takes. Then add_part gives it parts.",
			Input:       object{"name": text("What to call it")}, Do: withArgs(ask.addProject)},
		mcp.Tool{Name: "control_prompter", Title: "Run the prompter", Required: []string{"do"}, Risky: true,
			Description: "Run the read in PiPrompter: start or stop it, and the cameras that record with it; top, a fresh take from the top of the script; again, back to the start of the line; pause and resume; freestyle, record without a script, with sound_only for one with no cameras. Start, stop, top and freestyle start or end a recording. Starting answers once the sound is being recorded, or says why it isn't, with a warning if no camera is connected. A read isn't started while no screen shows the script: the prompter is brought up first, and if that doesn't work you are told why. From then on your voice would go into the recording: go by the answer, which says whether you may speak. " + recording,
			Input: object{"do": pick("What to do", "start", "stop", "top", "again", "pause", "resume", "freestyle"),
				"sound_only": yesNo("For freestyle alone. true: this one recording is sound only, and Record stays as it is set. Leave it out to go by Record"),
				"no_screen":  yesNo("For start and top. true: start even if no screen shows the script. Only when the person says that they don't need to see it, such as when they read from paper")}, Do: withArgs(ask.prompter)},
		mcp.Tool{Name: "sync_shoot", Title: "Sync a shoot", Required: []string{"shoot"},
			Description: "Have AnySync line up footage and sound on this computer and write its timelines for Premiere, Resolve and Final Cut: one of Studio's own shoots, or any folder of footage, filmed with anything. A folder works best with one folder inside for each camera and each sound recorder. Its footage is never changed: the timelines go in a SYNCS folder in it, and a Premiere project in a Premiere folder, which is still empty, with the .xml to import, unless it is among the files sync_progress lists. So don't open AnySync's page for this. For a shoot PiPrompter is looking after, use work_on_session. It takes minutes: look again with get_shoot for a shoot, and sync_progress for a folder. Several folders can be asked for at once, such as one for each day, and are done one after the other. For the video for producers and directors, use make_review_video. To move a camera or a clip by a set amount afterwards, use adjust_sync.",
			Input:       object{"shoot": text(shootOrFolder), "again": yesNo("true: from the start, even if its sync is up to date. For one that came out wrong")}, Do: withArgs(ask.sync)},
		mcp.Tool{Name: "work_on_session", Title: "Work on a recording", Required: []string{"session", "what"}, Risky: true,
			Description: "Have PiPrompter do the work on a session that comes after filming: copy the clips and make the edit, or that and the sync, or all of it and the upload. Only finish with an upload when the person asks for one.",
			Input:       object{"session": text("The session's id, from list_sessions"), "what": pick("How far to go", "edit", "sync", "upload")}, Do: withArgs(ask.work)},
		mcp.Tool{Name: "record_cameras", Title: "Start or stop recording", Required: []string{"recording"}, Risky: true,
			Description: "Start or stop recording on every camera in Multicam, without the prompter. " + recording,
			Input:       object{"recording": object{"type": "boolean", "description": "true starts, false stops"}}, Do: withArgs(ask.record)},
		mcp.Tool{Name: "check_request", Title: "Check for a yes", Required: []string{"request"}, Reads: true,
			Description: "How something that waits for the person's yes in Studio is getting on. It holds on for up to 20 seconds.",
			Input:       object{"request": text("The id you were given")}, Do: withArgs(ask.check)},
	)
}

func plainTool(do func(context.Context) (any, error)) func(context.Context, json.RawMessage) (any, error) {
	return withArgs(func(ctx context.Context, _ struct{}) (any, error) { return do(ctx) })
}

func withArgs[A any](do func(context.Context, A) (any, error)) func(context.Context, json.RawMessage) (any, error) {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var a A
		if err := mcp.Args(raw, &a); err != nil {
			return nil, err
		}
		return do(ctx, a)
	}
}

// ---- Asking the apps

var slow = func() *http.Client { c := *suite.Client; c.Timeout = 45 * time.Second; return &c }()

const appAnswer = 8 << 20

// since is the first version of an app that answers there.
var since = map[string]string{
	"piprompter " + aboutPath:           "0.37.0",
	"piprompter " + settingsPath:        "0.37.0",
	"multicam /api/animations":          "0.36.0",
	"multicam /api/lights/animate":      "0.36.0",
	"multicam /api/lights/back":         "0.36.0",
	"multicam /api/lights/places":       "0.36.0",
	"multicam /api/lights/still":        "0.36.0",
	"multicam /api/removed":             "0.36.0",
	"multicam /api/room":                "0.44.0",
	"multicam /api/room/back":           "0.44.0",
	"multicam /api/scenes":              "0.28.0",
	"multicam /api/scenes/order":        "0.28.0",
	"multicam /api/setup/accounts/give": "0.45.0",
	"multicam /api/setup/accounts/take": "0.45.0",
	"multicam /api/setup/back":          "0.45.0",
	"multicam /api/setup/give":          "0.33.0",
	"multicam /api/setup/remember":      "0.45.0",
	"multicam /api/setup/take":          "0.33.0",
	"piprompter /api/interview":         "0.39.0",
	"piprompter /api/lend-microphone":   "0.32.0",
	"piprompter /api/room":              "0.35.0",
	"piprompter /api/room/open":         "0.35.0",
	"piprompter /api/room?devices=1":    "0.35.0",
	"piprompter /bin":                   "0.37.0",
	"piprompter /bin/about":             "0.37.0",
	"piprompter /cloud/orders":          "0.35.0",
	"piprompter /control":               "0.20.0",
	"piprompter /copy-setup/give":       "0.45.0",
	"piprompter /copy-setup/take":       "0.45.0",
	"piprompter /fetch":                 "0.31.0",
	"piprompter /fetch/others":          "0.34.0",
	"piprompter /projects/studio":       "0.27.0",
	"piprompter /scripts":               "0.20.0",
	"piprompter /scripts/open":          "0.20.0",
}

// app asks one of the apps on this machine. The hub asks as a program on the
// machine itself, so what an AI may have is decided here, not there.
func (h *Hub) app(ctx context.Context, id, method, path string, send, get any) error {
	return h.appUpTo(ctx, appAnswer, id, method, path, send, get)
}

// appUpTo is the same, for an answer of up to most bytes.
func (h *Hub) appUpTo(ctx context.Context, most int, id, method, path string, send, get any) error {
	a, ok := find(h.Apps(ctx), id)
	if !ok || !a.Installed {
		return mcp.Refusal(cmp.Or(a.Name, id) + " isn't on this machine.")
	}
	if !a.Running || a.Port == 0 {
		var err error
		if a, err = h.openFor(ctx, a); err != nil {
			return err
		}
	}
	var data io.Reader
	if send != nil {
		b, err := json.Marshal(send)
		if err != nil {
			return err
		}
		data = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, suite.LocalURL(a.Port)+path, data)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := slow.Do(req)
	if err != nil {
		return mcp.Refusal(a.Name + " didn't answer.")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(most)+1))
	if err != nil || len(body) > most {
		return mcp.Refusal(a.Name + "'s answer couldn't be read.")
	}
	if res.StatusCode != http.StatusOK {
		var p struct {
			Error string `json:"error"`
		}
		json.Unmarshal(body, &p)
		switch {
		case p.Error != "":
			return mcp.Refusal(a.Name + " said: " + clean(p.Error))
		case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusMethodNotAllowed:
			needs := "a newer version"
			v := since[id+" "+path]
			if v == "" && strings.HasPrefix(path, "/assist") {
				v = "0.30.0"
			} else if strings.HasPrefix(path, "/api/looks/") && strings.HasSuffix(path, "/copy") {
				v = "0.41.0"
			}
			if v != "" {
				needs = v + " or newer"
			}
			return mcp.Refusal(fmt.Sprintf("%s %s on %s is too old for that: it needs %s. Nothing is wrong with the connection. Tell the person to update %s there.", a.Name, a.Version, h.name(), needs, a.Name))
		}
		return mcp.Refusal(a.Name + " refused that.")
	}
	if s, ok := get.(*string); ok {
		*s = string(body)
		return nil
	}
	if get != nil && json.Unmarshal(body, get) != nil {
		return mcp.Refusal(a.Name + "'s answer wasn't understood.")
	}
	return nil
}

var addresses = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S+`)

// clean takes addresses out of an error: a camera's can hold its password.
func clean(s string) string { return short(addresses.ReplaceAllString(s, "(an address)"), 300) }

// quiet refuses while anything is recording or prompting.
func (h *Hub) quiet(ctx context.Context) error {
	h.forgetApps()
	for _, a := range h.Apps(ctx) {
		if len(a.Busy) > 0 {
			return mcp.Refusal(a.Name + " is " + a.Busy[0] + ". Wait until that's over.")
		}
	}
	return nil
}

// ---- Looking

func (h *Hub) toolStatus(ctx context.Context) (any, error) {
	view := func(m Machine, apps []suite.App, list []shoots.Shoot, version string, st Status) object {
		as, ss := []object{}, []object{}
		for _, a := range apps {
			as = append(as, object{"id": a.ID, "name": a.Name, "version": a.Version, "installed": a.Installed, "open": a.Running, "busy": a.Busy})
		}
		for _, s := range list[:min(len(list), 15)] {
			o := object{"shoot": s.Key, "name": s.Name, "started": s.Started, "status": told(s.Status), "worked_on_by": h.shownAs(s.Machine), "has_edit": s.HasEdit, "notes": len(s.Notes)}
			if s.Interview != nil {
				o["interview"] = s.Interview
			}
			ss = append(ss, o)
		}
		return object{"machine": cmp.Or(chosenName(m.Called), m.Name), "role": "server", "kind": m.Kind, "studio": version, "condition": conditionOf(m.Kind, apps, st), "doing_now": doingNow(m.Name, apps, list), "apps": as, "shoots": ss}
	}
	out := object{"this_machine": view(h.thisMachine(), h.Apps(ctx), h.listed(), Version, h.status(ctx, suite.ShootFolders(h.Dir)))}
	if list := h.devicesNow(); len(list) > 0 {
		out["devices_joined_in"] = list
	}
	if list := h.besideNow(ctx, view); len(list) > 0 {
		out["machines_beside"] = list
	}
	if v := h.guests.room.Look(); v != nil && v.Phase != interview.Over {
		out["interview_now"] = object{"name": v.Name, "guest": v.Guest, "phase": phases[v.Phase], "next": "interview_status says more."}
	}
	if h.snapshot().Link != "" {
		if st, err := h.otherState(ctx); err != nil {
			o := object{"machine": h.linkedName(), "problem": err.Error() + " Nothing can be seen or done there until it does."}
			var s unanswered
			if errors.As(err, &s) && len(s.Using) > 0 {
				if s.Why == isBusy {
					o["in_use_by"] = inUse(s.Using)
				} else {
					o["was_in_use_by"] = inUse(s.Using)
				}
			}
			if v, ok := h.lastStates.Load("other"); ok {
				last := v.(lastState)
				o["last_heard"] = object{"at": last.at.Format("2 January 15:04"), "condition": conditionOf(last.State.Machine.Kind, last.State.Apps, last.State.Status), "was_doing": doingNow(last.State.Machine.Name, last.State.Apps, last.State.Shoots)}
			}
			out["linked_machine"] = o
		} else {
			v := view(st.Machine, st.Apps, st.Shoots, st.Version, st.Status)
			if len(st.Using) > 0 {
				v["in_use_by"] = inUse(st.Using)
			}
			v["note"] = "To see or do things on this one, give its name as the machine to any other tool. Left out, a tool works on " + h.name() + "."
			out["linked_machine"] = v
		}
	}
	return out, nil
}

func told(status string) string {
	return cmp.Or(map[string]string{
		shoots.Filmed: "filmed, nothing done yet", shoots.Queued: "waiting its turn", shoots.Start: "waiting for the person to start it",
		shoots.Upload: "edit ready, waiting for the person to upload it", shoots.Working: "being worked on", shoots.Ready: "ready",
		shoots.Check: "ready, with things to check", shoots.Stopped: "stopped, something failed", shoots.CutOff: "cut off part way, it will carry on",
		shoots.Newer: "made by a newer version", shoots.Damaged: "its progress can't be read",
	}[status], status)
}

func (h *Hub) shoot(key string) (shoots.Shoot, error) {
	for _, s := range h.listed() {
		if s.Is(key) {
			return s, nil
		}
	}
	return shoots.Shoot{}, mcp.Refusal("There's no shoot with that key on this machine.")
}

type shootArgs struct {
	Shoot string `json:"shoot"`
}

func (h *Hub) toolShoot(ctx context.Context, a shootArgs) (any, error) {
	s, err := h.shoot(a.Shoot)
	if err != nil {
		return nil, err
	}
	takes := []object{}
	for _, t := range s.Takes {
		takes = append(takes, object{"id": t.ID, "start": t.Start, "end": t.End, "cameras": t.Cameras, "switches": len(t.Cuts)})
	}
	out := object{"machine": h.name(), "shoot": s.Key, "name": s.Name, "started": s.Started, "status": told(s.Status), "worked_on_by": h.shownAs(s.Machine),
		"steps": s.Steps, "notes": s.Notes, "devices": s.Devices, "camera_takes": takes, "prompter_sound": h.soundOf(ctx, s), "folder": s.Dir, "timelines": shoots.Timelines(s.Dir)}
	if s.Edit != "" {
		out["edit"], out["edit_is_empty"] = s.Edit, s.Empty()
	}
	if s.Interview != nil {
		out["interview"] = s.Interview
	}
	return out, nil
}

type session struct {
	Stamp    string  `json:"stamp"`
	Name     string  `json:"name"`
	Updated  float64 `json:"updated"`
	Lines    int     `json:"lines"`
	Takes    int     `json:"takes"`
	Mode     string  `json:"mode"`
	Cleared  bool    `json:"cleared"`
	Project  string  `json:"project"`
	Drive    bool    `json:"drive"`
	Computer string  `json:"computer"`
}

func (h *Hub) sessions(ctx context.Context) ([]session, error) {
	var got struct {
		Recordings []session `json:"recordings"`
	}
	err := h.app(ctx, "piprompter", "GET", "/recordings", nil, &got)
	return got.Recordings, err
}

func (h *Hub) toolSessions(ctx context.Context) (any, error) {
	list, err := h.sessions(ctx)
	if err != nil {
		return nil, err
	}
	var work struct {
		Jobs []struct {
			Stamp string   `json:"stamp"`
			Told  []string `json:"told"`
			Facts struct {
				Shoot string `json:"shoot"`
			} `json:"facts"`
			Stages map[string]struct {
				State    string   `json:"state"`
				Asked    bool     `json:"asked"`
				Progress *float64 `json:"progress"`
			} `json:"stages"`
		} `json:"jobs"`
	}
	if err := h.app(ctx, "piprompter", "GET", "/jobs", nil, &work); err != nil {
		return nil, err
	}
	names := map[string]string{"clean": "clean sound", "enhance": "better sound", "ingest": "copy clips", "conform": "own edit", "sync": "sync", "deliver": "upload"}
	out, one := []object{}, map[string]string{}
	for _, p := range h.theirProjects(ctx) {
		one[p.ID] = p.one()
	}
	folders, made := map[string]shoots.Shoot{}, map[string]bool{}
	all := h.recordings()
	for _, s := range all {
		folders[filepath.Clean(s.Dir)] = s
	}
	if shown, err := h.running().Look(all); err == nil {
		for _, p := range shown.Projects {
			made[p.ID] = p.Edit != nil
		}
	}
	for _, s := range list[:min(len(list), 40)] {
		v := object{"session": s.Stamp, "name": s.Name, "updated": int64(s.Updated * 1000), "lines": s.Lines, "reads": s.Takes, "kind": s.Mode, "project": cmp.Or(one[s.Project], s.Project),
			"on_drive": s.Drive, "on_computer": s.Computer, "only_on_drive": s.Cleared}
		if has, ok := made[one[s.Project]]; ok {
			v["project_edit"] = map[bool]string{true: "made", false: "not made yet"}[has]
		}
		for _, j := range work.Jobs {
			if j.Stamp != s.Stamp {
				continue
			}
			steps := object{}
			for id, st := range j.Stages {
				state := st.State
				if state == "waiting" && !st.Asked {
					state = "not asked for"
				}
				if state == "running" && st.Progress != nil {
					state = fmt.Sprintf("running, %.0f%%", *st.Progress*100)
				}
				steps[cmp.Or(names[id], id)] = state
			}
			v["work"], v["notes"] = steps, j.Told
			if of := folders[filepath.Clean(j.Facts.Shoot)]; j.Facts.Shoot != "" && of.Edit != "" {
				v["editor_file"] = object{"file": of.Edit, "empty": of.Empty()}
			}
		}
		out = append(out, v)
	}
	return object{"sessions": out, "all": len(list), "interviews": h.interviews()}, nil
}

func (h *Hub) toolScripts(ctx context.Context) (any, error) {
	var got struct {
		Projects []theirProject `json:"projects"`
		Scripts  []struct {
			Title    string   `json:"title"`
			Filename string   `json:"filename"`
			Source   string   `json:"source"`
			Path     []string `json:"path"`
			Project  string   `json:"project"`
			Folder   string   `json:"folder,omitempty"`
			Edited   int64    `json:"edited"`
		} `json:"scripts"`
		Loaded    any  `json:"loaded"`
		Prompting bool `json:"prompting"`
	}
	if err := h.app(ctx, "piprompter", "GET", "/scripts", nil, &got); err != nil {
		return nil, err
	}
	all := len(got.Scripts)
	got.Scripts = got.Scripts[:min(all, 300)]
	one, list := map[string]string{}, []object{}
	for _, p := range got.Projects {
		one[p.ID] = p.one()
		list = append(list, object{"id": p.one(), "name": p.Name, "archived": p.Archived, "in_studio": p.Studio != ""})
	}
	at, _ := h.running().Listed(scriptKind)
	for i := range got.Scripts {
		got.Scripts[i].Folder = at.In[got.Scripts[i].Source+"/"+got.Scripts[i].Filename]
		got.Scripts[i].Edited *= 1000
		got.Scripts[i].Project = cmp.Or(one[got.Scripts[i].Project], got.Scripts[i].Project)
	}
	out := object{"projects": list, "scripts": got.Scripts, "all": all, "on_prompter": got.Loaded, "being_read": got.Prompting}
	if now, err := h.now(ctx); err == nil { // an older prompter can't say
		out["on_screen"] = object{"script": now["script"], "screens": now["screens"], "problems": now["problems"]}
	}
	return out, nil
}

type scriptArgs struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
}

func (h *Hub) toolRead(ctx context.Context, a scriptArgs) (any, error) {
	if a.Filename == "" {
		return nil, mcp.Refusal("Say which script.") // with no name, PiPrompter gives the one on screen
	}
	var words string
	path := "/scripts/download?" + url.Values{"filename": {a.Filename}, "source": {a.Source}}.Encode()
	if err := h.app(ctx, "piprompter", "GET", path, nil, &words); err != nil {
		return nil, notOpenOr(err, "PiPrompter has no script like that.")
	}
	if len(words) > 2*longestScript {
		return nil, mcp.Refusal("That script is too long to pass on.")
	}
	return object{"filename": a.Filename, "script": words}, nil
}

func (h *Hub) toolCameras(ctx context.Context, args struct {
	Camera string `json:"camera"`
}) (any, error) {
	// Only these: a camera's own options can hold its address and password.
	var got struct {
		Take     any `json:"take"`
		Switcher struct {
			On   bool   `json:"on"`
			Live string `json:"camera_name"`
		} `json:"switcher"`
		Cameras []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
			Held    bool   `json:"held"`
			State   struct {
				Connected      bool           `json:"connected"`
				Error          string         `json:"error"`
				Model          string         `json:"model"`
				Lens           string         `json:"lens"`
				Recording      bool           `json:"recording"`
				Unsure         bool           `json:"recording_unsure"`
				RecordingFor   *float64       `json:"recording_for"`
				RecordingLimit *float64       `json:"recording_limit"`
				Battery        any            `json:"battery"`
				Charging       any            `json:"charging"`
				Storage        any            `json:"storage"`
				Settings       map[string]any `json:"settings"`
				Options        map[string]any `json:"options"`
				camerasColour
			} `json:"state"`
		} `json:"cameras"`
	}
	if err := h.app(ctx, "multicam", "GET", "/api/state", nil, &got); err != nil {
		return nil, err
	}
	cams := []object{}
	for _, c := range got.Cameras {
		if args.Camera != "" && c.ID != args.Camera {
			continue
		}
		v := object{"id": c.ID, "name": c.Name, "on": c.Enabled, "on_hold": c.Held, "connected": c.State.Connected, "model": c.State.Model, "lens": c.State.Lens,
			"recording": c.State.Recording, "battery": c.State.Battery, "charging": c.State.Charging, "storage": c.State.Storage, "settings": c.State.Settings, "choices": c.State.Options}
		if c.State.Unsure {
			v["recording"] = "not sure: look at the camera"
		}
		if c.State.RecordingFor != nil {
			v["recording_for_seconds"], v["stops_by_itself_after_seconds"] = c.State.RecordingFor, c.State.RecordingLimit
		}
		if c.State.Error != "" {
			v["problem"] = clean(c.State.Error)
		}
		if c.State.Connected {
			c.State.tell(v, args.Camera != "")
		}
		cams = append(cams, v)
	}
	if args.Camera != "" && len(cams) == 0 {
		return nil, mcp.Refusal("There's no camera with that id. camera_status with no camera says which there are.")
	}
	return object{"cameras": cams, "live_switching": got.Switcher.On, "live_camera": got.Switcher.Live, "take": got.Take}, nil
}

func (h *Hub) toolTakes(ctx context.Context) (any, error) {
	var got struct {
		Takes []object `json:"takes"`
	}
	if err := h.app(ctx, "multicam", "GET", "/api/takes", nil, &got); err != nil {
		return nil, err
	}
	return object{"takes": append([]object{}, got.Takes[:min(len(got.Takes), 50)]...), "all": len(got.Takes), "interviews": h.interviews()}, nil
}

// ---- Doing

type asker struct {
	*Hub
	who connect.AI
}

// did notes what was done for the person to see, and passes the result on.
func (a asker) did(what string, result any, err error) (any, error) {
	how := "Done"
	if err != nil {
		how = "It didn’t work"
		if strings.HasSuffix(what, "Premiere") {
			a.onPage(func(e *edits.Edit) error { e.Did(a.who.Name, "It couldn’t "+what, time.Now()); return nil })
		}
	}
	a.asked.noted(a.who.Name, what, how)
	return result, err
}

// wait does something after a yes in Studio, or straight away for an AI whose person lets it do what they ask.
func (a asker) wait(key, what, note string, then func(context.Context) (any, error)) (any, error) {
	do := func(ctx context.Context) (any, error) { return then(mayOpen(ctx)) }
	if a.who.Can == connect.All {
		// It isn't left half done if the AI stops listening
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // an app may have to open first
		defer cancel()
		said, err := do(ctx)
		return a.did(what, said, err)
	}
	r, err := a.asked.ask(a.who, key, what, note, do)
	if err != nil {
		return nil, err
	}
	always := mayAlways
	if strings.HasPrefix(a.who.ID, linkedAI) { // what it may do is set where it is connected
		always = "To stop being asked, the person can choose Do what I ask in Settings, Accounts and AI, in Studio on the machine you are connected to."
	} else {
		a.asked.offers(r.ID)
	}
	go a.tellAsks()
	where := "in GORILLAGEAR Studio on " + a.name() + ", or on the prompter or its remote"
	if a.openToNetwork(a.snapshot()) {
		where += fmt.Sprintf(", or from another device at http://%s.local:%d", a.Machine, a.Port())
	}
	return object{"state": waiting, "request": r.ID, "what": r.What, "where": where, "to_stop_asking": always,
		"next": "Nothing has happened yet. Tell the person what is waiting and where, then call check_request with this id."}, nil
}

// recording does something that starts or ends a recording: after a yes, or
// straight away for an AI the person lets record without asking.
func (a asker) recording(ctx context.Context, key, what string, do func(context.Context) (any, error)) (any, error) {
	if a.asksToRecord() {
		return a.wait(key, what, "", do)
	}
	said, err := do(ctx)
	return a.did(what, said, err)
}

func (a asker) check(ctx context.Context, args struct {
	Request string `json:"request"`
}) (any, error) {
	return a.asked.check(ctx, a.who, args.Request, waitFor)
}

func (a asker) openApp(ctx context.Context, args struct {
	App string `json:"app"`
	Own bool   `json:"own_window"`
}) (any, error) {
	if !a.hasScreen() {
		return nil, mcp.Refusal("This machine has no screen to open it on.")
	}
	if err := a.quiet(ctx); err != nil {
		return nil, err
	}
	app, ok := find(a.Apps(ctx), args.App)
	if e, editor := editorNamed(args.App); editor && !ok {
		return nil, mcp.Refusal(e.name + " isn't one of the suite's apps, so it isn't opened here. open_edit with in set to " + e.id + " starts it for a project.")
	}
	if !ok || !app.Installed {
		return nil, mcp.Refusal("That app isn't on this machine.")
	}
	if page := appScreens[app.ID]; page != "" && app.Framed && !args.Own {
		a.starting.Lock()
		_, err := a.startQuietly(ctx, app)
		a.starting.Unlock()
		if err != nil {
			return nil, mcp.Refusal(err.Error())
		}
		return a.turnToPage(ctx, screens[page], page, false)
	}
	var err error
	window := false
	switch {
	case len(app.Launch) > 0:
		defer a.forgetApps()
		err = a.start(app.Launch[0], append(slices.Clone(app.Launch[1:]), "--window")...)
	case app.Running && app.HasPage:
		err = a.openPage(suite.LocalURL(app.Port)+app.Page, "", &window)
	default:
		return nil, mcp.Refusal(app.Name + " isn't answering. Restarting the machine usually fixes that.")
	}
	if err != nil {
		err = mcp.Refusal(app.Name + " couldn't be opened.")
	}
	return a.did("Open "+app.Name, object{"opened": app.Name}, err)
}

func (a asker) addScript(ctx context.Context, args struct {
	Name    string `json:"name"`
	Text    string `json:"text"`
	Project string `json:"project"`
}) (any, error) {
	if len(args.Text) > longestScript {
		return nil, mcp.Refusal("That script is too long.")
	}
	var made struct {
		Filename string `json:"filename"`
		Source   string `json:"source"`
		Title    string `json:"title"`
	}
	args.Project = a.prompterID(ctx, args.Project)
	err := a.app(ctx, "piprompter", "POST", "/scripts", args, &made)
	return a.did("Add the script “"+short(cmp.Or(made.Title, args.Name), 60)+"”", made, err)
}

func (a asker) showScript(ctx context.Context, ask struct {
	scriptArgs
	Screens []string `json:"screens"`
}) (any, error) {
	args := ask.scriptArgs
	if err := a.quiet(ctx); err != nil {
		return nil, err
	}
	if len(ask.Screens) > 0 {
		return a.showScriptOn(ctx, args, ask.Screens)
	}
	err := a.openScript(ctx, args)
	out := object{"on_prompter": args.Filename}
	if err == nil {
		now, can := a.bringUp(ctx)
		if now != nil {
			out["on_screen"], out["screens"], out["problems"] = now["script"], now["screens"], now["problems"]
		}
		can.tell(out)
	}
	name := strings.TrimSuffix(filepath.Base(args.Filename), ".md")
	return a.did("Put “"+short(name, 60)+"” on the prompter", out, err)
}

func (a asker) addProject(ctx context.Context, args struct {
	Name string `json:"name"`
}) (any, error) {
	name := short(args.Name, 80)
	if name == "" {
		return nil, mcp.Refusal("Say what to call it.")
	}
	if v, err := a.running().Look(nil); err == nil {
		for _, p := range v.Projects {
			if strings.EqualFold(p.Name, name) && !p.Archived {
				return nil, mcp.Refusal("There's a project called that already. Its id is " + p.ID + ".")
			}
		}
	}
	// PiPrompter makes it in Studio too. If it isn't open, is busy or couldn't, Studio does, and tells it when it can
	var got struct {
		ID     string `json:"id"`
		Studio string `json:"studio"`
	}
	why := a.app(ctx, "piprompter", "POST", "/control", object{"do": "new_project", "name": name}, &got)
	id := got.Studio
	if _, _, err := a.running().Order(id); err != nil {
		if id, err = a.running().Add(name); err != nil {
			return a.did("Start the project “"+name+"”", nil, asRefusal(err))
		}
		a.tellPrompter(ctx)
	}
	out := object{"project": id, "name": name, "next": "add_part gives it parts."}
	if why != nil {
		out["prompter"] = "It is in Studio. The prompter wasn't switched to it: " + why.Error()
	}
	return a.did("Start the project “"+name+"”", out, nil)
}

func (a asker) prompter(ctx context.Context, args struct {
	Do        string `json:"do"`
	SoundOnly bool   `json:"sound_only"`
	NoScreen  bool   `json:"no_screen"`
}) (any, error) {
	what, ok := map[string]string{"start": "start the read and record", "stop": "stop the read and the recording", "top": "record a fresh take from the top",
		"freestyle": "record without a script", "again": "go back to the start of the line", "pause": "pause the script", "resume": "carry on with the script"}[args.Do]
	if !ok {
		return nil, mcp.Refusal("Pick start, stop, top, again, pause, resume or freestyle.")
	}
	body := object{"do": args.Do}
	if args.SoundOnly {
		if args.Do != "freestyle" {
			return nil, mcp.Refusal("sound_only is for a freestyle. For a read, film a voiceover part, or change Record in the settings.")
		}
		what, body["sound_only"] = "record sound only, without a script", true
	}
	do := func(ctx context.Context) (any, error) {
		reads := args.Do == "start" || args.Do == "top"
		if reads && !args.NoScreen {
			if err := a.canBeRead(ctx); err != nil {
				return nil, err
			}
		}
		var got object
		err := a.app(ctx, "piprompter", "POST", "/control", body, &got)
		switch {
		case err != nil:
		case args.Do == "stop":
			got["next"] = "check_recording says how it went, and what to read again."
		case args.Do == "start" || args.Do == "top" || args.Do == "freestyle":
			a.show("prompter")
			a.quietNow(got, a.running().FilmingNow())
			if reads && !args.NoScreen {
				a.stillThere(ctx, got)
			}
			if args.SoundOnly && got["sound_only"] != true {
				got["cameras"] = "This PiPrompter is too old to leave the cameras out of one recording, so it went by Record. It needs 0.38.0 or newer."
			}
		}
		return got, err
	}
	switch args.Do {
	case "again", "pause", "resume": // these only move the script
		said, err := do(ctx)
		return a.did(what, said, err)
	}
	return a.recording(ctx, "prompter "+args.Do, what, do)
}

// toSync is a shoot that AnySync may be given now.
func (a asker) toSync(key string) (shoots.Shoot, error) {
	s, err := a.shoot(key)
	if err != nil {
		return s, err
	}
	switch s.Status {
	case shoots.Working, shoots.Queued, shoots.CutOff:
		return s, mcp.Refusal("That shoot is being worked on already.")
	case shoots.Newer, shoots.Damaged:
		return s, mcp.Refusal("That shoot can't be synced from here: " + told(s.Status) + ".")
	}
	return s, nil
}

func (a asker) sync(ctx context.Context, args struct {
	Shoot string `json:"shoot"`
	Again bool   `json:"again"`
}) (any, error) {
	s, loose, err := a.toWorkOn(args.Shoot)
	if err != nil {
		return nil, err
	}
	var more []string
	if args.Again {
		more = []string{"--again"}
	}
	if loose {
		return a.queueFootage(ctx, s, "Sync “"+short(s.Name, 60)+"”", false, more...)
	}
	if a.syncJobs.has(s.Dir) {
		return nil, errAtWork
	}
	err = a.startSync(ctx, s, more...)
	if errors.Is(err, errNoAnySync) || errors.Is(err, errJustSynced) {
		return nil, err
	}
	return a.did("Sync “"+short(s.Name, 60)+"”", object{"started": true, "next": "It works in the background and waits while anything records. Its timelines show in get_shoot when it's finished."}, err)
}

const (
	errNoAnySync  = mcp.Refusal("AnySync isn't on this machine.")
	errJustSynced = mcp.Refusal("AnySync was asked to do that one a few minutes ago. Look at the shoot to see how it went.")
)

// startSync has AnySync sync a folder, in the background.
func (h *Hub) startSync(ctx context.Context, s shoots.Shoot, more ...string) error {
	app, ok := find(h.Apps(ctx), "anysync")
	if !ok || !app.Installed || len(app.Launch) == 0 {
		return errNoAnySync
	}
	h.syncMu.Lock()
	defer h.syncMu.Unlock()
	if time.Since(h.synced[s.Dir]) < syncAgain {
		return errJustSynced
	}
	if h.start(app.Launch[0], append(append(slices.Clone(app.Launch[1:]), "--sync", s.Dir), more...)...) != nil {
		return mcp.Refusal("AnySync couldn't be started.")
	}
	if h.synced == nil {
		h.synced = map[string]time.Time{}
	}
	h.synced[s.Dir] = time.Now()
	return nil
}

// syncing says whether AnySync was asked to do a folder a short while ago.
func (h *Hub) syncing(s shoots.Shoot) bool {
	h.syncMu.Lock()
	defer h.syncMu.Unlock()
	return time.Since(h.synced[s.Dir]) < syncAgain
}

func (a asker) work(ctx context.Context, args struct {
	Session string `json:"session"`
	What    string `json:"what"`
}) (any, error) {
	stage := map[string]string{"edit": "conform", "sync": "sync", "upload": "deliver"}[args.What]
	if stage == "" {
		return nil, mcp.Refusal("Pick edit, sync or upload.")
	}
	list, err := a.sessions(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(list, func(s session) bool { return s.Stamp == args.Session })
	if i < 0 {
		return nil, mcp.Refusal("There's no session with that id.")
	}
	name := "“" + short(list[i].Name, 60) + "”"
	do := func(ctx context.Context) (any, error) {
		err := a.app(ctx, "piprompter", "POST", "/jobs", object{"stamp": args.Session, "stage": stage}, nil)
		return object{"started": err == nil, "next": "Look at list_sessions to see how it's getting on."}, err
	}
	uploads, note := a.uploadFollows(ctx)
	if stage != "deliver" && !uploads {
		said, err := do(ctx)
		return a.did(map[string]string{"conform": "Make the edit of ", "sync": "Edit and sync "}[stage]+name, said, err)
	}
	note = "It copies the clips, makes the edit and uploads it." + note
	return a.wait("work "+args.Session+" "+stage, "finish and upload "+name, note, do)
}

// uploadFollows says whether an upload comes by itself after a recording's edit, and who it is then shared with. If that
// can't be told, it is taken to.
func (h *Hub) uploadFollows(ctx context.Context) (bool, string) {
	var send struct {
		Auto        *bool    `json:"auto"`
		Destination string   `json:"destination"`
		Emails      []string `json:"emails"`
	}
	err := h.app(ctx, thePrompter, "GET", "/delivery", nil, &send)
	who := ""
	switch n := len(send.Emails); {
	case err != nil:
		who = " PiPrompter couldn’t say who it’s shared with."
	case n == 1:
		who = " Then it’s shared with 1 person, set in PiPrompter."
	case n > 1:
		who = fmt.Sprintf(" Then it’s shared with %d people, set in PiPrompter.", n)
	}
	return err != nil || send.Auto == nil || *send.Auto && send.Destination != "none", who
}

func (a asker) record(ctx context.Context, args struct {
	Recording *bool `json:"recording"`
}) (any, error) {
	if args.Recording == nil {
		return nil, mcp.Refusal("Say whether to start or stop.")
	}
	on := *args.Recording
	what := "stop recording on every camera"
	if on {
		what = "start recording on every camera"
	}
	return a.recording(ctx, what, what, func(ctx context.Context) (any, error) {
		var got struct {
			OK     bool               `json:"ok"`
			Errors map[string]*string `json:"errors"`
		}
		if err := a.app(ctx, "multicam", "POST", "/api/record_all", object{"on": on, "source": "assistant"}, &got); err != nil {
			return nil, err
		}
		if len(got.Errors) == 0 {
			return nil, mcp.Refusal("There are no cameras to do that with.")
		}
		problems := object{}
		for id, e := range got.Errors {
			if e != nil {
				problems[id] = clean(*e)
			}
		}
		return object{"every_camera_did": got.OK, "problems": problems}, nil
	})
}
