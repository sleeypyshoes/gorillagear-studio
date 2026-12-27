package hub

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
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
			Description: "The project open in Premiere Pro on this computer: its file and its timelines, with how long each is in seconds, which is on screen, and which are copies you may work on. studio_edits are the edits Studio has made that premiere_open_edit can bring in. Start here for anything in Premiere.",
			Do:          plainTool((asker{h, who}).premiereProject)},
		{Name: "premiere_timeline", Title: "Look at a timeline", Reads: true, Required: []string{"timeline"},
			Description: "What is on one timeline in Premiere: tracks, clips with their times and effects, transitions and markers. Long ones come in pages: pass pagination.nextOffset as from.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project"), "from": object{"type": "integer", "minimum": 0, "description": "The first clip to show. Leave it out to begin at the start"}},
			Do:          withArgs(h.premiereTimeline)},
		{Name: "premiere_words", Title: "Read what is said", Reads: true, Required: []string{"timeline"},
			Description: "What is said on a timeline, line by line, in seconds on that timeline, with every take of a line and how the presenter marked it. From PiPrompter's notes of the shoot. For other footage, use premiere_listen first: those lines are marked heard, and a computer made out the words, so some are wrong. Read this to choose what to cut. A long timeline comes in parts: pass next as from.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project"), "from": seconds("Where to begin. Leave it out for the start")},
			Do:          withArgs(h.premiereWords)},
		{Name: "premiere_templates", Title: "See the graphics templates", Reads: true,
			Description: "The graphics templates with words in them on this computer: the ones that come with Premiere, such as name titles and credits, and any the person has installed. Each is shown with its places for words, in order, and the example in each. For ones the person made or likes, ask for the name.",
			Input:       object{"find": text("A word in the name or group, such as lower third. Leave it out for all")},
			Do:          withArgs(h.premiereTemplates)},
	}
	if !who.Does() {
		return list
	}
	list = append(list, mcp.Tool{Name: "premiere_copy_timeline", Title: "Work on a copy", Required: []string{"timeline"}, Risky: true,
		Description: "Work on a copy of a timeline. The project's file is backed up and the timeline is copied. The person's own timeline is never edited.",
		Input:       object{"timeline": text("The timeline's id, from premiere_project")}, Do: withArgs((asker{h, who}).premiereCopy)})
	list = append(list, mcp.Tool{Name: "premiere_open_edit", Title: "Bring a project's edit into Premiere", Required: []string{"project"}, Risky: true,
		Description: "Bring the finished edit of one of Studio's projects into the project open in Premiere Pro, so there is no file to look for. Its timelines come in as new ones, which you may then work on. The project's file is backed up first, and what is in it already isn't changed. The edit has to be made first, with make_edit. premiere_project lists the edits there are.",
		Input:       object{"project": text("The Studio project's id, from premiere_project or list_projects")}, Do: withArgs((asker{h, who}).premiereOpenEdit)})
	list = append(list, (asker{h, who}).premiereEdits()...)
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

func (a asker) premiereOpenEdit(ctx context.Context, args struct {
	Project string `json:"project"`
}) (any, error) {
	id := a.studioID(ctx, args.Project)
	p, _, err := a.projectNow(id)
	if err != nil {
		return nil, asRefusal(projectProblem(err))
	}
	if p.Edit == nil {
		return nil, mcp.Refusal("That project has no edit yet. Make one with make_edit first.")
	}
	file := filepath.Join(p.Edit.Folder, p.Edit.File)
	if !isThere(file) {
		return nil, mcp.Refusal("That edit isn't on this machine any more. Make it again with make_edit, fresh.")
	}
	was, err := a.premiere.Project(ctx)
	if err != nil {
		return nil, premiereSays(err)
	}
	if was.Path == "" {
		return nil, mcp.Refusal("No saved project is open in Premiere. Ask the person to open the one the edit should go in, or to make and save a new one. The edit is " + file)
	}
	what := "bring the edit “" + short(p.Edit.File, 60) + "” into Premiere"
	note := "Into the project “" + short(was.Name, 60) + "”. Its file is backed up first, as you last saved it. The edit comes in as new timelines, and nothing that is there is changed."
	return a.wait("premiere edit "+was.Path+" "+file, what, note, func(ctx context.Context) (any, error) {
		if !a.premiere.On() {
			return nil, mcp.Refusal("Premiere has been switched off in Studio.")
		}
		if err := a.mayWork(was.Path, ""); err != nil {
			return nil, err
		}
		backup, err := a.premiere.Backup(ctx, was.Path)
		if err != nil {
			return nil, premiereSays(err)
		}
		made, err := a.premiere.Import(ctx, was.Path, file)
		if err != nil {
			return nil, premiereSays(err)
		}
		list, longest := []object{}, made[0]
		a.copiesMu.Lock()
		for _, t := range made {
			a.copies = append(a.copies, workCopy{ai: a.who.ID, project: was.Path, timeline: t.ID})
			list = append(list, object{"timeline": t.ID, "name": t.Name, "seconds": t.Length})
			if t.Length > longest.Length {
				longest = t
			}
		}
		a.copiesMu.Unlock()
		a.worked(worked{project: was.Path, studio: p.ID, what: "Brought “" + short(p.Edit.File, 60) + "” into Premiere"}, func(e *edits.Edit) error {
			_, err := e.Add(edits.Long, longest.Name, longest.ID, longest.Length)
			return err
		})
		return object{"project": was.Name, "timelines": list, "backup": backup,
			"next": "These are yours to edit. The longest holds the whole video, with each part's own timeline inside it: to change what is in a part, work on that part's timeline."}, nil
	})
}

// workCopy is a timeline one AI was let loose on, in one project.
type workCopy struct {
	ai, project, timeline string
	subtitled             bool
}

func premiereSays(err error) error {
	var said premiere.Failed
	switch {
	case err == nil:
		return nil
	case errors.Is(err, premiere.ErrMissing), errors.Is(err, premiere.ErrNoNode):
		return mcp.Refusal(sentence(err) + ".")
	case errors.Is(err, premiere.ErrLocked):
		return mcp.Refusal("Nothing was done. An earlier change in Premiere failed, and it may have been half done, so editing is locked. Look at the timeline and tell the person what you see. Then ask with premiere_carry_on.")
	case errors.As(err, &said):
		return mcp.Refusal("Premiere couldn't do that. It said: " + clean(said.Error()))
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, premiere.ErrStopped):
		return mcp.Refusal("Premiere didn't answer. Check that it's open, with no message waiting on its screen. Look at the project before trying again: the last thing may have been done.")
	}
	log.Print(err)
	return mcp.Refusal("The part that talks to Premiere couldn't be started.")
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
		a.copies = append(a.copies, workCopy{ai: a.who.ID, project: p.Path, timeline: made.ID})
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
