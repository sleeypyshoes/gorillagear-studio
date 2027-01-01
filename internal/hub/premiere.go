package hub

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Editing in Premiere Pro, on the computer it is on. Off until the person
// switches it on. An AI may look, and works only on a copy of a timeline, made
// after a yes. What it is shown and what the person is asked are written here,
// not taken from the program that talks to Premiere.

func (h *Hub) premiereTools(who connect.AI) []mcp.Tool {
	if !h.premiere.On() {
		return nil
	}
	list := []mcp.Tool{
		{Name: "premiere_project", Title: "See the Premiere project", Reads: true,
			Description: "The project open in Premiere Pro on this computer: its file and its timelines, with how long each is in seconds, which is on screen, and which are copies you may work on. studio_edits are the edits Studio has made that premiere_open_edit can bring in. Start here for anything in Premiere. If Premiere is closed, premiere_open_edit starts it with a Studio project's edit, and premiere_open_sync with any footage AnySync has synced.",
			Do:          plainTool((asker{h, who}).premiereProject)},
		{Name: "premiere_timeline", Title: "Look at a timeline", Reads: true, Required: []string{"timeline"},
			Description: "What is on one timeline in Premiere: its settings, tracks, clips with their times and the names of their effects, transitions and markers. premiere_clips is shorter, and shows every clip at once. An index counts from 0, so 0 is V1 or A1 in Premiere: each track also has that as its label. Long ones come in pages: pass pagination.nextOffset as from.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project"), "from": object{"type": "integer", "minimum": 0, "description": "The first clip to show. Leave it out to begin at the start"}},
			Do:          withArgs(h.premiereTimeline)},
		{Name: "premiere_words", Title: "Read what is said", Reads: true, Required: []string{"timeline"},
			Description: "What is said on a timeline, line by line, in seconds on that timeline, with every take of a line and how the presenter marked it. From PiPrompter's notes of the shoot, spelt as in the script. Timelines inside the timeline are read too. For other footage, use premiere_listen first: those lines are marked heard, and a computer made out the words, so some are wrong. Read this to choose what to cut. A long timeline comes in parts: pass next as from.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project"), "from": seconds("Where to begin. Leave it out for the start")},
			Do:          withArgs(h.premiereWords)},
		{Name: "premiere_templates", Title: "See the graphics templates", Reads: true,
			Description: "The graphics templates with words in them on this computer: the ones that come with Premiere, such as name titles and credits, and any the person has installed. Each is shown with its places for words, in order, and the example in each. For ones the person made or likes, ask for the name.",
			Input:       object{"find": text("A word in the name or group, such as lower third. Leave it out for all")},
			Do:          withArgs(h.premiereTemplates)},
	}
	list = append(list, h.clipTools()...)
	if !who.Does() {
		return list
	}
	list = append(list, mcp.Tool{Name: "premiere_copy_timeline", Title: "Work on a copy", Required: []string{"timeline"}, Risky: true,
		Description: "Work on a copy of a timeline. The project's file is backed up and the timeline is copied. The person's own timeline is never edited.",
		Input:       object{"timeline": text("The timeline's id, from premiere_project")}, Do: withArgs((asker{h, who}).premiereCopy)})
	list = append(list, mcp.Tool{Name: "premiere_open_edit", Title: "Open a project's edit in Premiere", Required: []string{"project"}, Risky: true,
		Description: "Open the finished edit of one of Studio's projects in Premiere Pro, ready to work on. Premiere needn't be open. The edit gets a Premiere project of its own, named after Studio's project and kept with it: made if there isn't one, opened if there is. The edit is brought in unless it's there already, with its subtitles on tracks of their own, and the timeline with the whole video is put on screen. The edit has to be made first, with make_edit. premiere_project lists the edits there are.",
		Input: object{"project": text("The Studio project's id, from premiere_project or list_projects"),
			"into":          pick("own is the project's own Premiere project, and what is used if this is left out. open is the one open in Premiere now, only when the person asked for that", "own", "open"),
			"they_said_yes": object{"type": "boolean", "description": "With open, when that project isn't part of this one: true once you have asked the person and they said yes to it by name"},
			"again":         object{"type": "boolean", "description": "true to bring the edit in once more, as new timelines, when it's there already"}},
		Do: withArgs((asker{h, who}).premiereOpenEdit)},
		h.premiereSyncedTool(asker{h, who}),
		mcp.Tool{Name: "premiere_show_timeline", Title: "Open a timeline", Required: []string{"timeline"},
			Description: "Open a timeline on the screen in Premiere, any one in the project, so the person can see it. Nothing on it is changed.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project")}, Do: withArgs((asker{h, who}).premiereShow)})
	list = append(list, (asker{h, who}).premiereEdits()...)
	list = append(list, (asker{h, who}).clipEdits()...)
	return append(list, (asker{h, who}).premiereVideos()...)
}

// editsForPremiere are Studio's projects with an edit on this machine, the newest first.
func (h *Hub) editsForPremiere() []object {
	v, err := h.running().Look(h.recordings())
	if err != nil {
		return []object{}
	}
	list := slices.DeleteFunc(v.Projects, func(p projects.Shown) bool {
		return p.Edit == nil || p.Archived || !isThere(filepath.Join(p.Edit.Folder, p.Edit.File))
	})
	slices.SortStableFunc(list, func(a, b projects.Shown) int { return cmp.Compare(b.Edit.At, a.Edit.At) })
	out := []object{}
	for _, p := range list {
		out = append(out, object{"project": p.ID, "name": p.Name, "edit": filepath.Join(p.Edit.Folder, p.Edit.File), "made": time.UnixMilli(p.Edit.At).Format(time.RFC3339)})
	}
	return out
}

// workCopy is a timeline one AI was let loose on, in one project.
type workCopy struct {
	ai, project, timeline string
	subtitled             bool
	within                bool // the subtitles, or some, are in a timeline inside it
}

func premiereSays(err error) error {
	var said premiere.Failed
	switch {
	case err == nil:
		return nil
	case errors.Is(err, premiere.ErrMissing), errors.Is(err, premiere.ErrNoNode):
		return mcp.Refusal(sentence(err) + ".")
	case errors.Is(err, premiere.ErrLocked):
		var lock premiere.Locked
		errors.As(err, &lock)
		return mcp.Refusal("Nothing was done. " + faultSays(lock.Fault) + " It may have been half done, so editing is locked. Look at the timeline and tell the person what you see. Then ask with premiere_carry_on.")
	case errors.As(err, &said) && !said.Quiet():
		return mcp.Refusal("Premiere couldn't do that. It said: " + clean(said.Error()))
	case said.Quiet(), errors.Is(err, context.DeadlineExceeded), errors.Is(err, premiere.ErrStopped):
		why, _ := silence()
		return mcp.Refusal(why)
	}
	log.Print(err)
	return mcp.Refusal("The part that talks to Premiere couldn't be started.")
}

// whatFailed is each change in words. Any other is named as the program names it.
var whatFailed = map[string]string{
	"import_fcp_xml": "bringing an edit in", "duplicate_sequence": "copying a timeline", "create_project_backup": "backing up the project",
	"ripple_remove_timeline_ranges": "cutting", "set_active_sequence": "opening a timeline", "create_caption_track": "adding subtitles", "add_track": "adding a track",
	"delete_track": "taking a track away", "rename_track": "naming a track", "mute_track": "switching a track off or on", "add_title": "adding a graphic",
	"adjust_audio_levels": "setting the sound", "move_clip": "moving a clip", "move_clip_to_track": "moving a clip to another track", "remove_from_timeline": "removing a clip",
	"enable_disable_clip": "switching a clip off or on", "trim_clip": "trimming a clip", "set_clip_duration": "making a clip longer or shorter", "overwrite_clip": "placing a clip",
	"set_item_in_out": "choosing a piece of a file", "import_media": "bringing files in", "create_bin": "making a folder in the project", "open_project": "opening a project",
	"save_project": "saving the project", "add_audio_transition_to_clip": "adding a fade", "add_transition_to_clip": "adding a transition",
	"auto_reframe_sequence": "making another shape of a timeline", "delete_sequence": "deleting a timeline Studio had made", "export_frame": "taking a still",
	"export_as_fcp_xml": "writing a timeline to a file", "export_sequence_job_start": "making a video",
}

// faultSays is the change that failed and locked editing, for an AI.
func faultSays(f *premiere.Fault) string {
	if f == nil {
		return "An earlier change in Premiere failed, and it isn't known which."
	}
	what := whatFailed[f.Tool]
	if what == "" {
		what = strings.ReplaceAll(f.Tool, "_", " ")
	}
	say := "An earlier change in Premiere failed: " + what + ", at " + f.At.Local().Format("15:04 on 2 January") + "."
	if f.Said == "" {
		return say + " Premiere never answered."
	}
	return say + " Premiere said: " + strings.TrimRight(clean(f.Said), ".") + "."
}

// premiereRuns is whether Premiere is running on this machine, whether Studio's panel is in it or not.
var premiereRuns = func() bool {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
		suite.Quiet(cmd)
		out, _ := cmd.Output()
		list := strings.ToLower(string(out))
		return strings.Contains(list, `"adobe premiere pro.exe"`) || strings.Contains(list, `"adobe premiere.exe"`)
	case "darwin":
		return exec.Command("pgrep", "-f", `Adobe Premiere( Pro)?( [0-9]+)?\.app/Contents/MacOS/`).Run() == nil
	}
	return false
}

// silence is why Premiere doesn't answer, as far as can be told from outside it: for an AI, and for the person.
func silence() (ai, person string) {
	switch {
	case premiere.Heard():
		return "Premiere is open, but it didn't answer. A message box is probably waiting on its screen: ask the person to look, and to close it. Or it's busy with something long. Look at the project before trying again: the last thing may have been done.",
			"Premiere is open but isn’t answering. Look for a message waiting on its screen, then try again."
	case premiereRuns():
		return "Premiere is open, but Studio can't see into it. It may still be starting: try again in a minute. If it goes on, ask the person to look for a message on its screen, or to close Premiere and open it again.",
			"Premiere is open, but Studio can’t see into it. It may still be starting. If it has started, look for a message on its screen, or close Premiere and open it again."
	}
	return "Premiere is closed. premiere_open_edit starts it, with a project's own Premiere project open in it, and premiere_open_sync with footage AnySync has synced. If you were in the middle of something, look at the project before going on: the last thing may not have been saved.",
		"Premiere is closed. Open it, wait until it has started, then try again."
}

func (a asker) premiereProject(ctx context.Context) (any, error) {
	p, err := a.premiere.Project(ctx)
	if err != nil {
		return nil, premiereSays(err)
	}
	list := []object{}
	for _, t := range p.Timelines {
		list = append(list, object{"timeline": t.ID, "name": t.Name, "seconds": t.Length, "video_tracks": t.Video, "audio_tracks": t.Audio,
			"on_screen": p.Active != nil && p.Active.ID == t.ID, "yours_to_edit": a.mayEdit(p, t.ID)})
	}
	return object{"project": p.Name, "file": p.Path, "timelines": list, "studio_edits": a.editsForPremiere()}, nil
}

func (a asker) mayEdit(p premiere.Project, timeline string) bool {
	a.copiesMu.Lock()
	defer a.copiesMu.Unlock()
	return p.Path != "" && slices.ContainsFunc(a.copies, func(c workCopy) bool {
		return c.ai == a.who.ID && c.project == p.Path && c.timeline == timeline
	})
}

func (h *Hub) premiereTimeline(ctx context.Context, args struct {
	Timeline string `json:"timeline"`
	From     int    `json:"from"`
}) (any, error) {
	if args.Timeline == "" || args.From < 0 {
		return nil, mcp.Refusal("Say which timeline.")
	}
	got, err := h.premiere.Timeline(ctx, args.Timeline, args.From)
	if err != nil {
		return nil, premiereSays(err)
	}
	h.readTimeline(args.Timeline)
	for kind, video := range map[string]bool{"videoTracks": true, "audioTracks": false} {
		list, _ := got[kind].([]any)
		for i, t := range list {
			if one, ok := t.(map[string]any); ok {
				one["label"] = premiere.Label(video, i)
			}
		}
	}
	return got, nil
}

func (a asker) premiereCopy(ctx context.Context, args struct {
	Timeline string `json:"timeline"`
}) (any, error) {
	// By id only: the program would also take a name, and two can share one.
	find := func(ctx context.Context) (premiere.Project, premiere.Timeline, error) {
		p, err := a.premiere.Project(ctx)
		if err != nil {
			return p, premiere.Timeline{}, premiereSays(err)
		}
		i := slices.IndexFunc(p.Timelines, func(t premiere.Timeline) bool { return t.ID != "" && t.ID == args.Timeline })
		if i < 0 {
			return p, premiere.Timeline{}, mcp.Refusal("There's no timeline with that id in the open project.")
		}
		if p.Path == "" {
			return p, premiere.Timeline{}, mcp.Refusal("The project hasn't been saved yet. Ask the person to save it first.")
		}
		return p, p.Timelines[i], nil
	}
	was, timeline, err := find(ctx)
	if err != nil {
		return nil, err
	}
	what := "work on a copy of the timeline “" + short(timeline.Name, 60) + "” in Premiere"
	note := "Project: “" + short(was.Name, 60) + "”. The project’s file is backed up first, as you last saved it. Your own timeline isn’t changed."
	return a.wait("premiere copy "+was.Path+" "+timeline.ID, what, note, func(ctx context.Context) (any, error) {
		if !a.premiere.On() {
			return nil, mcp.Refusal("Premiere has been switched off in Studio.")
		}
		p, t, err := find(ctx)
		if err != nil {
			return nil, err
		}
		if p.Path != was.Path || t.Name != timeline.Name {
			return nil, mcp.Refusal("The project or the timeline has changed since that was asked. Nothing was done.")
		}
		if err := a.mayWork(p.Path, ""); err != nil {
			return nil, err
		}
		backup, err := a.premiere.Backup(ctx, p.Path)
		if err != nil {
			return nil, premiereSays(err)
		}
		made, err := a.premiere.Copy(ctx, p.Path, t.ID)
		if err != nil {
			return nil, premiereSays(err)
		}
		if slices.ContainsFunc(p.Timelines, func(old premiere.Timeline) bool { return old.ID == made.ID }) {
			return nil, mcp.Refusal("Premiere didn't make a new timeline.")
		}
		a.copiesMu.Lock()
		c := workCopy{ai: a.who.ID, project: p.Path, timeline: made.ID}
		c.subtitled, c.within = a.subtitledIn(p.Path, t.ID)
		a.copies = append(a.copies, c)
		a.copiesMu.Unlock()
		a.worked(worked{project: p.Path, what: "Made a copy of “" + short(t.Name, 60) + "” to work on"}, func(e *edits.Edit) error {
			if v := e.On(t.ID); v != nil && v.Kind == edits.Short { // a new go at a short
				v.Timeline = made.ID
				v.Changed()
				return nil
			}
			_, err := e.Add(edits.Long, made.Name, made.ID, t.Length)
			return err
		})
		return object{"timeline": made.ID, "name": made.Name, "copy_of": t.Name, "backup": backup}, nil
	})
}

func (h *Hub) switchPremiere(on bool) error {
	err := h.premiere.SetOn(on)
	if errors.Is(err, premiere.ErrMissing) {
		return problem(http.StatusConflict, "%s.", sentence(err))
	}
	return err
}
