package hub

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// What an AI needs to run a read with somebody from start to end: what is really on the screen, whether the sound is being
// kept, what to read again, and the scripts, parts and settings around it. PiPrompter's side is its assist.py.

func number(what string) object { return object{"type": "number", "description": what} }
func whole(what string) object  { return object{"type": "integer", "description": what} }
func yesNo(what string) object  { return object{"type": "boolean", "description": what} }

const dayWanted = "The day it is planned for, such as 2026-12-31. Empty for no day"

const (
	partScene = "The scene's id, from studio_kit: film_part then sets up its lights, gimbals, sliders and live camera. It takes the place of a look"
	partLook  = "Or a look's id: film_part then sets the lights and nothing else"
)

func (h *Hub) assistReads() []mcp.Tool {
	return []mcp.Tool{
		{Name: "recording_status", Title: "See what is being recorded", Reads: true,
			Description: "What is happening at the prompter right now: whether the sound is being recorded, for how long and into which file; the script that is really on the screen and the line it is at; the cameras; and anything wrong; and what is being played back. screens has each screen that can show the script, by name and type, such as an iPad, and whether it is awake; remotes has the phones, tablets and computers that have the prompter's remote open. A device that has gone to sleep usually drops out of both. other_machines has every other machine with a Studio of its own, such as an iPad that runs the Studio app by itself, and what its own prompter shows: its script, screens and cameras aren't this machine's, and any tool works there with its name as the machine. Look here before you say that something is recording. While it says that the sound is on, go by how_to_behave in studio_status, where silent is the usual: with no headphones, your voice goes into the recording.",
			Do:          plainTool(h.toolRecording)},
		{Name: "audio_status", Title: "Check the microphone", Reads: true,
			Description: "The microphone in use, the others there are, and its level right now, with advice if it is too quiet, too loud or silent, and whether the last recording was too quiet: if it was, say so before the next one, and offer the gain it gives. It listens for about 3 seconds, so have the person say something first. “Waiting for a mic” means that nothing has been heard since it was plugged in, so there may be only an adapter with no microphone in it: have them check it and speak, and look again, before anything is recorded. If they hear you through speakers in the same room, suggest headphones before they read.",
			Do:          plainTool(h.toolSound)},
		{Name: "check_recording", Title: "Check a recording", Reads: true,
			Description: "How a recording went, line by line: the prompter's own flags for what to read again and why, the sound (level, clipping, room noise, long pauses), the words that were said beside the script's, and the full path of each sound file. Lines with nothing wrong are left out unless you ask for all of them. The words come from the accurate transcript where there is one, and otherwise from a rough one that makes mistakes: a word that differs is a reason to listen, not proof. A freestyle has no script, so its words are only what was said. If they are still being made out, ask again in a minute.",
			Input: object{"session": text("The recording's id, from list_sessions. Leave it out for the latest one"),
				"all_lines": yesNo("true: every line, not only those with something to look at")}, Do: withArgs(h.toolCheck)},
		{Name: "look_at_cameras", Title: "Look through the cameras", Reads: true,
			Description: "A still picture of what each camera sees right now, to help with the framing, the light or what is in the shot. It isn't video: look again to see what has changed. A camera filming in log is flat and grey as recorded, so its picture comes with a viewing LUT on, which makes it look normal; it says so. It works once the person has switched on “See through the cameras” in Studio's Settings, Accounts and AI.",
			Input: object{"camera": text("One camera's id, from camera_status. Leave it out for all of them"),
				"as_recorded": yesNo("true: without the viewing LUT, as the camera records it")}, Do: withArgs(h.toolSee)},
	}
}

func (a asker) assistTools(recording string) []mcp.Tool {
	script := object{"filename": text("A script that is there, from list_scripts"), "source": pick("From list_scripts. Leave it out for saved", "saved", "extras", "samples"),
		"script_name": text("Or a new script: what to call it"), "script_text": text("and all its words, in Markdown")}
	with := func(more object) object {
		out := object{}
		for _, from := range []object{script, more} {
			for k, v := range from {
				out[k] = v
			}
		}
		return out
	}
	return []mcp.Tool{
		{Name: "add_part", Title: "Add a part to a project", Required: []string{"project", "name"},
			Description: "Add a part to the end of a project's running order, with its day, its script and its scene or look if you have them. Make the project first with add_project.",
			Input: with(object{"project": text("The project's id"), "name": text("What the part is called"), "day": text(dayWanted),
				"kind": pick("How it is filmed. voiceover is read from the prompter for its sound alone, with no cameras. Leave it out for camera", projects.Kinds...), "scene": text(partScene), "look": text(partLook)}), Do: withArgs(a.addPart)},
		{Name: "update_part", Title: "Change a part", Required: []string{"project", "part"},
			Description: "Rename a part, change how it is filmed the day it is planned for, or the scene or look it is filmed with, or move it in the order. Only what you give is changed.",
			Input: object{"project": text("The project's id"), "part": text("The part's id"), "name": text("Its new name"), "day": text(dayWanted),
				"kind": pick("How it is filmed", projects.Kinds...), "position": whole("Its new place in the order: 1 is first"),
				"scene": text(partScene + ". none takes it off"), "look": text(partLook + ". none takes it off")}, Do: withArgs(a.updatePart)},
		{Name: "set_part_script", Title: "Give a part its script", Required: []string{"project", "part"},
			Description: "Attach a script to a part, change which it is, or take it off. You can write a new script and attach it in one go. film_part then puts it on the prompter.",
			Input:       with(object{"project": text("The project's id"), "part": text("The part's id"), "remove": yesNo("true: the part has no script any more. The script itself stays")}), Do: withArgs(a.setPartScript)},
		{Name: "remove_part", Title: "Remove a part", Required: []string{"project", "part"}, Risky: true,
			Description: "Delete a part of a project: it goes in the recycle bin with its recordings, and its script if nothing else uses it. No recording is removed from the disk. Only when the person asks for it. undo_delete or restore brings it all back. If there is anything in it: " + binRule,
			Input:       object{"project": text("The project's id"), "part": text("The part's id"), "code": text("From the first call, once the person has said yes in the chat")}, Do: withArgs(a.removePart)},
		{Name: "rename_project", Title: "Rename a project", Required: []string{"project", "name"},
			Description: "Give a project another name, in every app.",
			Input:       object{"project": text("The project's id"), "name": text("Its new name")}, Do: withArgs(a.renameProject)},
		{Name: "delete_project", Title: "Delete a project", Required: []string{"project"}, Risky: true,
			Description: "Delete a project: it goes in the recycle bin with its recordings and its scripts, but for scripts that another project uses. No recording is removed from the disk. It also deletes one that is only on the prompter, from list_scripts. Only when the person asks for it. undo_delete or restore brings it all back. To only put it out of the way, use archive_project. If there is anything in it: " + binRule,
			Input:       object{"project": text("The project's id"), "code": text("From the first call, once the person has said yes in the chat")}, Do: withArgs(a.deleteProject)},
		{Name: "update_script", Title: "Edit a script", Required: []string{"filename"},
			Description: "Give a saved script new words, or another name. The old words are kept, and undo_delete brings them back. On the prompter it changes there too. Read it first with read_script, and give all of its words, with any camera marks, not only the changed ones. " + scriptMarks,
			Input:       object{"filename": text("From list_scripts. Only one whose source is saved"), "text": text("All of its words, in Markdown"), "name": text("Its new name")}, Do: withArgs(a.updateScript)},
		{Name: "delete_script", Title: "Delete a script", Required: []string{"filename"}, Risky: true,
			Description: "Delete a saved script. Only when the person asks for it. It goes in the recycle bin: undo_delete or restore brings it back.",
			Input:       object{"filename": text("From list_scripts. Only one whose source is saved")}, Do: withArgs(a.deleteScript)},
		{Name: "undo_delete", Title: "Bring something back", Required: []string{"undo"},
			Description: "Put back a project, a part, a recording or a script that was deleted or archived, a look or a scene that was deleted or saved again, a script's old words, or a recording's takes as they were before correct_recording.",
			Input:       object{"undo": text("The undo you were given when it was deleted or changed")}, Do: withArgs(a.undo)},
		{Name: "clear_prompter", Title: "Clear the prompter",
			Description: "Take the script off the prompter's screen. The script itself stays. Refused while somebody is reading.",
			Do:          withArgs(func(ctx context.Context, _ struct{}) (any, error) { return a.clearPrompter(ctx) })},
		{Name: "set_microphone", Title: "Set the microphone",
			Description: "Choose the microphone, its input level, or the prompter's own gain. It answers with the level it hears afterwards. Refused while recording.",
			Input:       object{"microphone": whole("A microphone's id, from audio_status"), "input_level": number("The computer's input level for it, in per cent"), "gain": number("The prompter's own gain, in decibels")}, Do: withArgs(a.setMicrophone)},
		{Name: "prompter_settings", Title: "Set how the script looks",
			Description: "How the script looks and moves on the prompter. With nothing given, it only says how it is now.",
			Input: object{"text_size": number("20 to 160"), "line_height": number("1 to 3"), "eye_line": number("How far down the screen the line being read is, 5 to 80 per cent"), "side_margin": number("0 to 40 per cent"),
				"mirror": yesNo("Mirrored left to right, for a glass"), "upside_down": yesNo("Turned top to bottom"), "moves": pick("voice follows the reader, steady scrolls at one speed", "voice", "steady"), "words_a_minute": number("The speed, when it is steady")}, Do: withArgs(a.prompterSettings)},
		{Name: "redo_line", Title: "Read lines again", Risky: true,
			Description: "Have the person read lines again. The prompter shows each in turn, and every new take is saved with the line it belongs to. This records. " + recording + " To only move the script to a line, give go_to, which records nothing by itself. While lines are being read again, go_to goes back to one of them, or adds another. If the words are there and the take was only cut wrong, use correct_recording and read nothing again.",
			Input: object{"session": text("The recording's id. Leave it out for the one on the prompter"), "lines": object{"type": "array", "items": object{"type": "integer"}, "description": "The lines' numbers, from check_recording. Leave it out for every line that is flagged"},
				"go_to":     whole("Only move the script to this line"),
				"no_screen": yesNo("true: start even if no screen shows the script. Only when the person says that they don't need to see it")}, Do: withArgs(a.redoLine)},
		{Name: "open_page", Title: "Show a screen of Studio", Required: []string{"page"},
			Description: "Turn Studio's window on this machine to any of its screens, for the person to see. It uses the window that is open, also one in a browser, and opens one only if there is none: window in the answer says which it was. prompter is the script as it is read; remote is what runs the prompter, with the takes. It works while recording too. Only say that it is showing when the answer does: showing is true once the screen itself has said so.",
			Input: object{"page": pick("Which screen. clips is the clips coming in from a card or camera, rescue is getting lost clips back and repairing videos", screenNames...), "settings": pick("With settings: which entry of it", settingsEntries...),
				"setting": text("With settings: a setting there to go to, by its name, such as Voice control"), "new_window": yesNo("Open Studio's own window afresh. Only when the person can't find the one that is open"),
				"screen": text("Another device's screen, by its name in devices_joined_in of studio_status, such as a tablet that looks at this Studio. Left out: this machine's own. One that is asleep can't be woken from here, and the answer says so")}, Do: withArgs(a.openPageFor)},
	}
}

// ---- One id for each project

// theirProject is a project as PiPrompter lists it: its own id, and Studio's if it is in Studio.
type theirProject struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Studio   string `json:"studio"`
	Archived bool   `json:"archived"`
}

func (p theirProject) one() string { return cmp.Or(p.Studio, p.ID) }

func (h *Hub) theirProjects(ctx context.Context) []theirProject {
	var got struct {
		Projects []theirProject `json:"projects"`
	}
	h.app(ctx, thePrompter, "GET", "/scripts", nil, &got)
	return got.Projects
}

// studioID takes either app's id for a project, and gives Studio's.
func (h *Hub) studioID(ctx context.Context, id string) string {
	if _, _, err := h.running().Order(id); err == nil {
		return id
	}
	for _, p := range h.theirProjects(ctx) {
		if p.ID == id && p.Studio != "" {
			return p.Studio
		}
	}
	return id
}

// prompterID is the other way round.
func (h *Hub) prompterID(ctx context.Context, id string) string {
	for _, p := range h.theirProjects(ctx) {
		if p.Studio == id && id != "" {
			return p.ID
		}
	}
	return id
}

// ---- Looking

func (h *Hub) now(ctx context.Context) (object, error) {
	var got object
	err := h.app(ctx, thePrompter, "GET", "/assist", nil, &got)
	return got, err
}

func (h *Hub) toolRecording(ctx context.Context) (any, error) {
	there := make(chan []object, 1)
	go func() { there <- h.otherPrompters(ctx) }()
	got, err := h.now(ctx)
	if err != nil {
		return nil, err
	}
	if list := <-there; len(list) > 0 {
		got["other_machines"] = list
	}
	if a, ok := find(h.Apps(ctx), cameras); ok && a.Running {
		got["cameras_recording"] = slices.Contains(a.Busy, "recording")
	}
	return got, nil
}

func (h *Hub) toolSound(ctx context.Context) (any, error) {
	var got object
	err := h.app(ctx, thePrompter, "GET", "/assist/sound", nil, &got)
	return got, err
}

func (h *Hub) toolCheck(ctx context.Context, a struct {
	Session string `json:"session"`
	All     bool   `json:"all_lines"`
}) (any, error) {
	stamp, err := h.latest(ctx, a.Session)
	if err != nil {
		return nil, err
	}
	a.Session = stamp
	var got object
	if err := h.app(ctx, thePrompter, "GET", "/assist/recording/"+url.PathEscape(a.Session)+"?words=1&sound=1", nil, &got); err != nil {
		return nil, err
	}
	lines, ok := got["lines"].([]any)
	unread, wrong, twice, next := []any{}, []any{}, []any{}, []string{}
	noRead := func(line object) bool { // a line that was read and only not kept has something to say of it
		check, _ := line["check"].(string)
		return line["takes"] == 0.0 && check == ""
	}
	for _, v := range lines {
		line, _ := v.(object)
		if noRead(line) {
			unread = append(unread, line["line"])
		}
		if line["cut_wrong"] != nil {
			wrong = append(wrong, line["line"])
		}
		if line["said_twice"] != nil {
			twice = append(twice, line["line"])
		}
	}
	if len(wrong) > 0 {
		got["lines_cut_wrong"] = wrong
		next = append(next, "The words of lines_cut_wrong are in the sound, and only the take was cut in the wrong place. Don't have them read again: correct_recording with fit puts them right.")
	}
	if len(twice) > 0 {
		got["lines_said_twice"] = twice
		next = append(next, "In lines_said_twice the reader began again: said_twice has the first go, which correct_recording with repeats cuts out. Say which words those are, and that you can cut them.")
	}
	if end, _ := got["ending"].(object); end != nil {
		next = append(next, "The person said they had finished, and ending has the lines from there on. Offer to leave them out of the edit: correct_recording with leave_out and those lines.")
	}
	if len(next) > 0 {
		got["next"] = strings.Join(next, " ") + " If correct_recording or play_recording isn't in your list of tools, use_tool runs it."
	}
	if len(unread) > 0 {
		got["lines_with_no_read"] = unread
	}
	if ok && !a.All {
		look := slices.DeleteFunc(slices.Clone(lines), func(v any) bool {
			line, _ := v.(object)
			sound, _ := line["sound"].(object)
			problems, _ := sound["problems"].([]any)
			again, _ := line["read_again"].(bool)
			check, _ := line["check"].(string)
			return !again && check == "" && len(problems) == 0
		})
		silent := 0 // with no read, and nothing else to say of them
		for _, v := range look {
			if line, _ := v.(object); noRead(line) {
				silent++
			}
		}
		got["lines"], got["lines_with_nothing_wrong"] = look, len(lines)-len(look)-(len(unread)-silent)
	}
	return got, nil
}

const (
	mostPictures = 6
	mostPicture  = 1 << 20
	mostSeen     = 3 << 20 // of all of them together
)

func (h *Hub) toolSee(ctx context.Context, args struct {
	Camera string `json:"camera"`
	Plain  bool   `json:"as_recorded"`
}) (any, error) {
	if now, err := h.connections().Settings(); err != nil || !now.Sees {
		return nil, mcp.Refusal("The person hasn't let AIs see through the cameras. It is a switch in Studio: Settings, Accounts and AI, See through the cameras.")
	}
	var got struct {
		Cameras []struct {
			ID      string        `json:"id"`
			Name    string        `json:"name"`
			Enabled bool          `json:"enabled"`
			State   camerasColour `json:"state"`
		} `json:"cameras"`
	}
	if err := h.app(ctx, cameras, "GET", "/api/state", nil, &got); err != nil {
		return nil, err
	}
	view := "?view=1" // with the viewing LUT, for one in log
	if args.Plain {
		view = ""
	}
	out, told, size, known := mcp.Pictures{}, []object{}, 0, false
	for _, c := range got.Cameras {
		if args.Camera != "" && c.ID != args.Camera || args.Camera == "" && !c.Enabled {
			continue
		}
		known = true
		var picture string
		err := h.app(ctx, cameras, "GET", "/snapshot/"+url.PathEscape(c.ID)+".jpg"+view, nil, &picture)
		switch {
		case err != nil:
			told = append(told, object{"camera": c.ID, "name": c.Name, "problem": "It has no picture now."})
		case !strings.HasPrefix(picture, "\xff\xd8") || len(picture) > mostPicture || size+len(picture) > mostSeen || len(out.Images) == mostPictures:
			told = append(told, object{"camera": c.ID, "name": c.Name, "problem": "Its picture couldn't be sent. Ask for this camera alone."})
		default:
			size += len(picture)
			this := object{"camera": c.ID, "name": c.Name}
			if log, says, lut, _ := c.State.logged(); log {
				this["colour"] = says
				if lut != "" && !args.Plain {
					this["shown_with"] = "The viewing LUT " + lut + ". The recording itself stays in log."
				} else {
					this["shown_with"] = "No viewing LUT: this is flat because it is in log. Don't judge the light by it."
				}
			}
			told = append(told, this)
			out.Images = append(out.Images, mcp.Image{Name: c.Name, Type: "image/jpeg", Data: []byte(picture)})
		}
	}
	if !known {
		return nil, mcp.Refusal("There's no camera to look through. camera_status says which there are.")
	}
	out.Text = object{"cameras": told}
	return out, nil
}

// soundOf is the prompter's own sound for a shoot, if this machine's prompter made it.
func (h *Hub) soundOf(ctx context.Context, s shoots.Shoot) any {
	stamp := h.stamps(ctx)[s.Dir]
	if stamp == "" {
		return nil
	}
	var got struct {
		Runs  []object `json:"runs"`
		Again []int    `json:"read_again"`
	}
	if h.app(ctx, thePrompter, "GET", "/assist/recording/"+url.PathEscape(stamp)+"?sound=1", nil, &got) != nil {
		return nil
	}
	return object{"session": stamp, "takes": got.Runs, "lines_to_read_again": append([]int{}, got.Again...), "next": "check_recording says more, line by line."}
}

// stamps finds the prompter's id for a recording by the folder it is in.
func (h *Hub) stamps(ctx context.Context) map[string]string {
	var work struct {
		Jobs []struct {
			Stamp string `json:"stamp"`
			Facts struct {
				Shoot string `json:"shoot"`
			} `json:"facts"`
		} `json:"jobs"`
	}
	h.app(ctx, thePrompter, "GET", "/jobs", nil, &work)
	out := map[string]string{}
	for _, j := range work.Jobs {
		if j.Facts.Shoot != "" {
			out[filepath.Clean(j.Facts.Shoot)] = j.Stamp
		}
	}
	return out
}

// ---- Parts and scripts

type scriptFor struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
	NewName  string `json:"script_name"`
	NewText  string `json:"script_text"`
}

// find gives the script that was named, or saves the one that was written. nil if neither was.
func (a asker) script(ctx context.Context, want scriptFor, project string) (*projects.Script, error) {
	if want.NewText != "" {
		if want.Filename != "" {
			return nil, mcp.Refusal("Give a script that is there, or a new one, not both.")
		}
		if len(want.NewText) > longestScript {
			return nil, mcp.Refusal("That script is too long.")
		}
		var made projects.Script
		err := a.app(ctx, thePrompter, "POST", "/scripts", object{"name": want.NewName, "text": want.NewText, "project": a.known(ctx, project)}, &made)
		return &made, err
	}
	if want.Filename == "" {
		if want.NewName != "" {
			return nil, mcp.Refusal("A new script needs its words too.")
		}
		return nil, nil
	}
	var got struct {
		Scripts []projects.Script `json:"scripts"`
	}
	if err := a.app(ctx, thePrompter, "GET", "/scripts", nil, &got); err != nil {
		return nil, err
	}
	source := cmp.Or(want.Source, "saved")
	for _, s := range got.Scripts {
		if s.Filename == want.Filename && s.Source == source {
			return &s, nil
		}
	}
	return nil, noSuchScript
}

const noSuchScript = mcp.Refusal("There's no script with that filename. Look at list_scripts.")

// known is PiPrompter's id for a project, or none if it doesn't know it yet.
func (a asker) known(ctx context.Context, project string) string {
	for _, p := range a.theirProjects(ctx) {
		if p.Studio == project || p.ID == project {
			return p.ID
		}
	}
	return ""
}

func dayOK(day string) error {
	if _, err := time.Parse("2006-01-02", day); err != nil && day != "" {
		return mcp.Refusal("Write the day as year, month and day, such as 2026-12-31.")
	}
	return nil
}

func (a asker) addPart(ctx context.Context, args struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Day     string `json:"day"`
	Scene   string `json:"scene"`
	Look    string `json:"look"`
	scriptFor
}) (any, error) {
	if err := dayOK(args.Day); err != nil {
		return nil, err
	}
	scene, look, err := a.sceneOrLook(ctx, args.Scene, args.Look)
	if err != nil {
		return nil, err
	}
	project := a.studioID(ctx, args.Project)
	if _, _, err := a.running().Order(project); err != nil { // before a script is saved for it
		return nil, asRefusal(err)
	}
	if args.NewText != "" && args.NewName == "" {
		args.NewName = args.Name
	}
	script, err := a.script(ctx, args.scriptFor, project)
	if err != nil {
		return nil, err
	}
	id, err := a.running().AddPart(project, args.Name, args.Kind, projects.Edit{Day: &args.Day, Script: script, Scene: scene, Look: look})
	a.orderChanged(err)
	return a.did("Add the part “"+short(args.Name, 60)+"” to "+a.projectName(project), object{"part": id, "project": project, "script": script, "next": "film_part puts its script on the prompter."}, asRefusal(err))
}

// sceneOrLook finds what a part is to be filmed with. "none" takes it off, and nothing given leaves it as it is.
func (a asker) sceneOrLook(ctx context.Context, scene, look string) (s, l *projects.Scene, err error) {
	const none = "none"
	if scene != "" && scene != none && look != "" && look != none {
		return nil, nil, mcp.Refusal("A part has a scene or a look, not both. A scene has the lights in it.")
	}
	switch scene {
	case "":
	case none:
		s = &projects.Scene{}
	default:
		all, err := a.scenes(ctx)
		if err != nil {
			return nil, nil, err
		}
		i := slices.IndexFunc(all, func(x KnownScene) bool { return x.ID == scene })
		if i < 0 {
			return nil, nil, mcp.Refusal("There's no scene with that id. studio_kit lists them.")
		}
		s = &projects.Scene{ID: scene, Name: all[i].Name}
	}
	switch look {
	case "":
	case none:
		l = &projects.Scene{}
	default:
		all, err := a.looks(ctx)
		if err != nil {
			return nil, nil, err
		}
		i := slices.IndexFunc(all, func(x KnownLook) bool { return x.ID == look })
		if i < 0 {
			return nil, nil, mcp.Refusal("There's no look with that id. studio_kit lists them.")
		}
		l = &projects.Scene{ID: look, Name: all[i].Name}
	}
	return s, l, nil
}

func (a asker) partName(project, part string) (string, error) {
	p, _, err := a.running().Order(project)
	if err != nil {
		return "", asRefusal(err)
	}
	for _, x := range p.Parts {
		if x.ID == part {
			return "“" + short(x.Name, 60) + "”", nil
		}
	}
	return "", asRefusal(projects.ErrGone)
}

func (a asker) updatePart(ctx context.Context, args struct {
	Project  string  `json:"project"`
	Part     string  `json:"part"`
	Name     *string `json:"name"`
	Kind     *string `json:"kind"`
	Day      *string `json:"day"`
	Position *int    `json:"position"`
	Scene    string  `json:"scene"`
	Look     string  `json:"look"`
}) (any, error) {
	if args.Name == nil && args.Kind == nil && args.Day == nil && args.Position == nil && args.Scene == "" && args.Look == "" {
		return nil, mcp.Refusal("Say what to change.")
	}
	if args.Day != nil {
		if err := dayOK(*args.Day); err != nil {
			return nil, err
		}
	}
	project := a.studioID(ctx, args.Project)
	name, err := a.partName(project, args.Part)
	if err != nil {
		return nil, err
	}
	scene, look, err := a.sceneOrLook(ctx, args.Scene, args.Look)
	if err != nil {
		return nil, err
	}
	e := projects.Edit{Name: args.Name, Kind: args.Kind, Day: args.Day, Scene: scene, Look: look}
	if args.Position != nil {
		to := *args.Position - 1
		e.To = &to
	}
	err = a.running().EditPart(project, args.Part, e)
	a.orderChanged(err)
	return a.did("Change the part "+name, object{"changed": err == nil}, asRefusal(err))
}

func (a asker) setPartScript(ctx context.Context, args struct {
	Project string `json:"project"`
	Part    string `json:"part"`
	Remove  bool   `json:"remove"`
	scriptFor
}) (any, error) {
	project := a.studioID(ctx, args.Project)
	name, err := a.partName(project, args.Part)
	if err != nil {
		return nil, err
	}
	script := &projects.Script{}
	what := "Take the script off " + name
	if !args.Remove {
		if args.NewText != "" && args.NewName == "" {
			args.NewName = strings.Trim(name, "“”")
		}
		if script, err = a.script(ctx, args.scriptFor, project); err != nil {
			return nil, err
		}
		if script == nil {
			return nil, mcp.Refusal("Say which script, or give a new one, or say to remove it.")
		}
		what = "Give " + name + " the script “" + short(script.Title, 60) + "”"
	}
	err = a.running().EditPart(project, args.Part, projects.Edit{Script: script})
	a.orderChanged(err)
	out := object{"script": script}
	if args.Remove {
		out["script"] = nil
	}
	return a.did(what, out, asRefusal(err))
}

func (a asker) removePart(ctx context.Context, args struct {
	Project string `json:"project"`
	Part    string `json:"part"`
	Code    string `json:"code"`
}) (any, error) {
	project := a.studioID(ctx, args.Project)
	name, err := a.partName(project, args.Part)
	if err != nil {
		return nil, err
	}
	return a.deleteWith(ctx, thing{Kind: "part", ID: args.Part}, "the part "+name+" of "+a.projectName(project), args.Code)
}

func (a asker) deleteProject(ctx context.Context, args struct {
	Project string `json:"project"`
	Code    string `json:"code"`
}) (any, error) {
	project := a.studioID(ctx, args.Project)
	if _, _, err := a.running().Order(project); err != nil {
		if p, ok := a.theirs(ctx, args.Project); ok {
			return a.deleteWith(ctx, thing{"project", thePrompter, p.ID}, "the project “"+short(p.Name, 60)+"” from the prompter's list", args.Code)
		}
		return nil, asRefusal(err)
	}
	return a.deleteWith(ctx, thing{Kind: "project", ID: project}, "the project "+a.projectName(project), args.Code)
}

func (a asker) renameProject(ctx context.Context, args struct {
	Project string `json:"project"`
	Name    string `json:"name"`
}) (any, error) {
	project := a.studioID(ctx, args.Project)
	was := a.projectName(project)
	err := a.running().Rename(project, args.Name)
	a.orderChanged(err)
	return a.did("Rename "+was+" to “"+short(args.Name, 60)+"”", object{"project": project, "renamed": err == nil}, asRefusal(err))
}

type scriptChanged struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
	Title    string `json:"title"`
	Before   string `json:"before"`
	Project  string `json:"project"`
}

func scriptUndo(before, filename, project string) string {
	return strings.Join([]string{"script", before, filename, project}, "|")
}

func (a asker) assistDo(ctx context.Context, do string, with object, get any) error {
	send := object{"do": do}
	for k, v := range with {
		send[k] = v
	}
	err := a.app(ctx, thePrompter, "POST", "/assist/do", send, get)
	if err != nil && strings.HasSuffix(err.Error(), "No such command") {
		needs := cmp.Or(map[string]string{"put_script": "0.41.0", "copy_script": "0.41.0"}[do], "0.33.0")
		if a.who.Name == "" { // the person themselves
			return mcp.Refusal("The prompter on this machine is too old for that: it needs " + needs + " or newer. Update it in Settings.")
		}
		return mcp.Refusal("PiPrompter on " + a.name() + " is too old for that: it needs " + needs + " or newer. Tell the person to update it there.")
	}
	return err
}

func (a asker) updateScript(ctx context.Context, args struct {
	Filename string `json:"filename"`
	Text     string `json:"text"`
	Name     string `json:"name"`
}) (any, error) {
	var got scriptChanged
	err := a.assistDo(ctx, "edit_script", object{"filename": args.Filename, "text": args.Text, "name": args.Name}, &got)
	name := strings.TrimSuffix(filepath.Base(args.Filename), ".md")
	if err != nil {
		return a.did("Change the script “"+short(name, 60)+"”", nil, err)
	}
	a.scriptMoved(args.Filename, projects.Script{Title: got.Title, Filename: got.Filename, Source: got.Source})
	out := object{"filename": got.Filename, "source": got.Source, "title": got.Title}
	if got.Before != "" {
		out["undo"] = scriptUndo(got.Before, got.Filename, "")
	}
	return a.did("Change the script “"+short(name, 60)+"”", out, nil)
}

// scriptMoved follows a saved script that has another name now, in every part that uses it.
func (a asker) scriptMoved(was string, now projects.Script) {
	if now.Filename == "" || was == now.Filename {
		return
	}
	a.running().Relist(scriptKind, "saved/"+was, now.Source+"/"+now.Filename) // and in its folder
	v, err := a.running().Look(nil)
	if err != nil {
		return
	}
	changed := false
	for _, p := range v.Projects {
		for _, x := range p.Parts {
			if x.Script != nil && x.Script.Filename == was && x.Script.Source == "saved" && a.running().EditPart(p.ID, x.ID, projects.Edit{Script: &now}) == nil {
				changed = true
			}
		}
	}
	if changed {
		a.orderChanged(nil)
	}
}

func (a asker) deleteScript(ctx context.Context, args struct {
	Filename string `json:"filename"`
}) (any, error) {
	script, err := a.script(ctx, scriptFor{Filename: args.Filename}, "")
	if err != nil {
		return nil, err
	}
	if script == nil {
		return nil, mcp.Refusal("Say which script.")
	}
	return a.wait("delete script "+args.Filename, "delete the script “"+short(script.Title, 60)+"”", "It goes in the recycle bin, and can be restored.", func(ctx context.Context) (any, error) {
		var got scriptChanged
		if err := a.assistDo(ctx, "delete_script", object{"filename": args.Filename}, &got); err != nil {
			return nil, err
		}
		return object{"deleted": script.Title, "undo": scriptUndo(got.Before, "", got.Project)}, nil
	})
}

func (a asker) undo(ctx context.Context, args struct {
	Undo string `json:"undo"`
}) (any, error) {
	from, undo := undoFrom(args.Undo)
	if from != "" && !a.isMe(from) {
		return nil, mcp.Refusal("That was done on " + from + ", which isn't linked to " + a.name() + " now. Nothing was done.")
	}
	args.Undo = undo
	is := strings.Split(args.Undo, "|")
	if t, ok := thingOf(args.Undo); ok {
		_, err := a.put(ctx, "restore", t)
		return a.did("Restore a "+t.Kind, object{"back": err == nil, "is": t.Kind, "id": t.ID}, asRefusal(err))
	}
	switch {
	case is[0] == "project" && len(is) == 2: // from before the recycle bin
		r, err := a.running().PutBack(is[1])
		a.orderChanged(err)
		if err != nil {
			return nil, mcp.Refusal("That can't be put back any more.")
		}
		return a.did("Put back “"+short(r.Project.Name, 60)+"”", object{"project": r.Project.ID, "part": r.Part, "back": true}, nil)
	case is[0] == "script" && len(is) == 4:
		var got scriptChanged
		err := a.assistDo(ctx, "restore_script", object{"before": is[1], "filename": is[2], "project": is[3]}, &got)
		return a.did("Bring back a script as it was", object{"filename": got.Filename, "source": got.Source, "title": got.Title}, err)
	}
	if is, ok := isUndo(args.Undo, "setup", 2); ok {
		return a.setupBack(ctx, is[1])
	}
	if is, ok := isUndo(args.Undo, "correction", 3); ok {
		var got object
		err := a.assistDo(ctx, "correct", object{"recording": is[1], "how": "undo", "undo": is[2]}, &got)
		if behind, _ := got["edit_behind"].(bool); behind {
			got["next"] = editAgain
		}
		return a.did("Undo a correction to a recording", got, err)
	}
	if is, ok := isUndo(args.Undo, "prompter", 2); ok {
		var got object
		err := a.assistDo(ctx, "restore_project", object{"undo": is[1]}, &got)
		return a.did("Put back a project on the prompter", got, err)
	}
	return nil, mcp.Refusal("That isn't an undo you were given.")
}

// ---- The prompter

func (a asker) clearPrompter(ctx context.Context) (any, error) {
	err := a.assistDo(ctx, "clear", nil, nil)
	return a.did("Clear the prompter", object{"cleared": err == nil}, err)
}

func (a asker) setMicrophone(ctx context.Context, args struct {
	Microphone *int     `json:"microphone"`
	Level      *float64 `json:"input_level"`
	Gain       *float64 `json:"gain"`
}) (any, error) {
	if args.Microphone == nil && args.Level == nil && args.Gain == nil {
		return nil, mcp.Refusal("Say which microphone, or which level or gain.")
	}
	var got object
	err := a.app(ctx, thePrompter, "POST", "/assist/sound", object{"mic": args.Microphone, "level": args.Level, "gain": args.Gain}, &got)
	return a.did("Set the microphone", got, err)
}

func (a asker) prompterSettings(ctx context.Context, args struct {
	TextSize   *float64 `json:"text_size,omitempty"`
	LineHeight *float64 `json:"line_height,omitempty"`
	EyeLine    *float64 `json:"eye_line,omitempty"`
	SideMargin *float64 `json:"side_margin,omitempty"`
	Mirror     *bool    `json:"mirror,omitempty"`
	UpsideDown *bool    `json:"upside_down,omitempty"`
	Moves      *string  `json:"moves,omitempty"`
	Speed      *float64 `json:"words_a_minute,omitempty"`
}) (any, error) {
	var got object
	nothing := args.TextSize == nil && args.LineHeight == nil && args.EyeLine == nil && args.SideMargin == nil && args.Mirror == nil && args.UpsideDown == nil && args.Moves == nil && args.Speed == nil
	if nothing {
		err := a.app(ctx, thePrompter, "GET", "/assist/look", nil, &got)
		return got, err
	}
	err := a.app(ctx, thePrompter, "POST", "/assist/look", args, &got)
	return a.did("Change how the script looks", got, err)
}

func (a asker) redoLine(ctx context.Context, args struct {
	Session  string `json:"session"`
	Lines    []int  `json:"lines"`
	GoTo     *int   `json:"go_to"`
	NoScreen bool   `json:"no_screen"`
}) (any, error) {
	if args.GoTo != nil {
		var got object
		err := a.assistDo(ctx, "line", object{"recording": args.Session, "line": *args.GoTo}, &got)
		return a.did(fmt.Sprintf("Go to line %d", *args.GoTo), got, err)
	}
	what := "record the flagged lines again"
	if len(args.Lines) == 1 {
		what = fmt.Sprintf("record line %d again", args.Lines[0])
	} else if len(args.Lines) > 1 {
		what = fmt.Sprintf("record %d lines again", len(args.Lines))
	}
	return a.recording(ctx, fmt.Sprint("redo ", args.Session, args.Lines), what, func(ctx context.Context) (any, error) {
		if !args.NoScreen {
			if err := a.canBeRead(ctx); err != nil {
				return nil, err
			}
		}
		var got object
		err := a.assistDo(ctx, "redo", object{"recording": args.Session, "lines": args.Lines}, &got)
		if err == nil {
			a.show("prompter")
			a.quietNow(got, a.projectOf(ctx, args.Session))
			if !args.NoScreen {
				a.stillThere(ctx, got)
			}
		}
		return got, err
	})
}

// mayAlways is what to tell an AI that has to ask each time.
const mayAlways = "To stop being asked, the person can press “Always do what I ask” on the question in Studio, or choose Do what I ask in Settings, Accounts and AI."

func (a asker) asksToRecord() bool { return a.who.Can == connect.Do }
