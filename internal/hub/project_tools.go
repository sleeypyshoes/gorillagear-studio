package hub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
	"github.com/sleeypyshoes/gorillagear-studio/internal/interview"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// The running order for an AI: everything the Projects page can do, with the same rules. It gets no step a person
// doesn't have, and what ends in an upload waits for a yes, as it does everywhere else.

// asRequest is what a tool gives a function the page's own routes use, so that both do exactly the same.
func asRequest(ctx context.Context, send any, values ...string) *http.Request {
	data, _ := json.Marshal(send)
	r, _ := http.NewRequestWithContext(ctx, http.MethodPost, "/", io.NopCloser(bytes.NewReader(data)))
	for i := 0; i+1 < len(values); i += 2 {
		r.SetPathValue(values[i], values[i+1])
	}
	return r
}

// asRefusal turns what the page would be told into what an AI is told: a plain sentence, not a failure of the connection.
func asRefusal(err error) error {
	if err == nil {
		return nil
	}
	return mcp.Refusal(plainRefusal(projectProblem(err)).Error())
}

func (h *Hub) projectReads() []mcp.Tool {
	return []mcp.Tool{
		{Name: "list_projects", Title: "See the projects", Reads: true,
			Description: "Studio's projects (one project is one video), the folder each is in (in, by the id in folders, with at its place there), and their parts in order: each part's id, how it is filmed, its script (with missing, if that script isn't on this machine), and its recordings, with how many takes the cameras made (camera_takes) and how many lines were read on the prompter (reads). Also the part being filmed now, recordings that have no part yet with Studio's guess for each, its length, and the first words said in it (heard). Before you ask where such a recording goes, say in a sentence what it is about from those words, and offer to play it with play_recording. A guess whose why is day only means that it was made on the day that part was planned for: say so. Also projects found in a folder that aren't in the list, and clips on a camera card that are waiting to be told what they are for.",
			Do:          plainTool(h.toolProjects)},
	}
}

func (a asker) projectTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "film_part", Title: "Say which part is being filmed", Required: []string{"project", "part"},
			Description: "Film this: every recording made from now on goes into this part, and its script goes on the prompter if it has one: reader_can_see_it says whether a screen really shows it. It records nothing itself: start the read with control_prompter. Give an empty part to finish filming.",
			Input:       object{"project": text("The project's id, from list_projects"), "part": text("The part's id, or empty to finish")}, Do: withArgs(a.filmPart)},
		{Name: "place_recording", Title: "Put a recording in a part", Required: []string{"recording"},
			Description: "Sort a recording: put it in a part, move it to another, or take it out of its part. Nothing moves on disk, and it can be changed again. One that is for no project can be archived, with archive.",
			Input: object{"recording": text("The recording's id, from list_projects"), "project": text("The project's id"), "part": text("The part's id"),
				"take_out": yesNo("true: it has no part any more, and is one to sort")}, Do: withArgs(a.placeRecording)},
		{Name: "make_edit", Title: "Make a project's edit", Required: []string{"project"},
			Description: "Ready to edit: write one timeline of the whole project from its parts' recordings, with a marked gap for each part not filmed yet. A part that was recorded but has no edit of its own yet gets one first, by itself: making names those, and calling this again gives the result. Later it adds what was filmed since as timelines of their own. It says where the file is, and left_out says why any part isn't in it: tell the person.",
			Input: object{"project": text("The project's id, from list_projects"),
				"fresh": object{"type": "boolean", "description": "true: make the whole edit again, not only what is new. For after a recording was corrected, cleaned or given another read. The file there was stays"}}, Do: withArgs(a.makeEdit)},
		{Name: "open_edit", Title: "Open a project's edit", Required: []string{"project"},
			Description: "Open a project on this machine's screen. With cameras it opens in AnySync, the whole project on one timeline, to check the syncs before it goes to an editor. With sound only it opens in the person's sound editor. Name another program in in to use that: an edit has to be made first, with make_edit. In Premiere it does what premiere_open_edit does: Premiere is started if it is closed, with the project's own Premiere project open and the edit in it. The answer says what was really opened.",
			Input: object{"project": text("The project's id, from list_projects"),
				"in": pick("Which program. Leave it out for the usual one", "anysync", "audition", "reaper", "premiere", "resolve")}, Do: withArgs(a.openEdit)},
		{Name: "archive_project", Title: "Put a project away", Required: []string{"project", "away"},
			Description: "Put a project in the Archive, out of the list in every app, or bring it back. Nothing in it is changed or deleted.",
			Input:       object{"project": text("The project's id, from list_projects"), "away": object{"type": "boolean", "description": "true puts it away, false brings it back"}}, Do: withArgs(a.archiveProject)},
		{Name: "add_found_project", Title: "Add a project found in a folder", Required: []string{"project"},
			Description: "Add a project that list_projects found in a folder on this machine (carried on a drive, or fetched) and that isn't in the list. It comes with its parts and its recordings fall into them. dismiss_found_project stops offering it.",
			Input:       object{"project": text("Its id, from found_in_folders in list_projects")}, Do: withArgs(a.addFound)},
		{Name: "place_footage", Title: "Say what clips on a card are for", Required: []string{"to"}, Risky: true,
			Description: "Answer “What is it for?” for clips on a camera card that were filmed without the prompter: they are copied into a recording in that part's folder, and nothing on the card is changed. Give a shooting's key for all of it, or a clip's device and id for one. If After filming is set to Automatic, an upload follows by itself.",
			Input: object{"to": text("One of the choices in footage_to_place, from list_projects"), "shooting": text("A shooting's key, for everything filmed in one go"),
				"device": text("One clip's device"), "clip": text("One clip's id")}, Do: withArgs(a.placeFootage)},
	}
}

type footageToPlace struct {
	Ask *struct {
		Say string `json:"say"`
	} `json:"ask"`
	For []struct {
		To   string `json:"to"`
		Name string `json:"name"`
	} `json:"for"`
	Older []struct {
		Key   string `json:"key"`
		About string `json:"about"`
	} `json:"older"`
	List struct {
		Rows []struct {
			State string `json:"state"`
			Name  string `json:"name"`
			About string `json:"about"`
			Dev   string `json:"dev"`
			ID    string `json:"id"`
		} `json:"rows"`
	} `json:"list"`
}

// footage is what PiPrompter has on a card and in no recording, if it is open and new enough to say.
func (h *Hub) footage(ctx context.Context) (footageToPlace, error) {
	var got footageToPlace
	err := h.app(ctx, "piprompter", "GET", "/footage", nil, &got)
	got.List.Rows = slices.DeleteFunc(got.List.Rows, func(r struct {
		State string `json:"state"`
		Name  string `json:"name"`
		About string `json:"about"`
		Dev   string `json:"dev"`
		ID    string `json:"id"`
	}) bool {
		return r.State != "unmatched"
	})
	return got, err
}

func (h *Hub) toolProjects(ctx context.Context) (any, error) {
	v, err := h.running().Look(h.recordings())
	if err != nil {
		return nil, asRefusal(err)
	}
	found, _ := h.foundProjects()
	said := h.abouts(ctx, v, true)
	v.Hear(fits(said))
	list, loose := h.withReads(ctx, v)
	for _, l := range loose {
		id, _ := l["id"].(string)
		if a, ok := said[id]; ok {
			heard := object{"seconds": a.Seconds, "words": a.Words}
			if a.Begins != "" {
				heard["begins"] = a.Begins
			}
			if a.Note != "" {
				heard["note"] = a.Note
			}
			l["heard"] = heard
		}
	}
	out := object{"projects": list, "folders": v.Folders, "filming": v.Filming, "no_part_yet": loose, "today": v.Today, "found_in_folders": found}
	// After a move on the page the files follow by themselves: say so while paths may still be the old ones
	if f := h.followingNow(); f.Going || f.Waiting != "" || len(f.Failed) > 0 {
		say := "Files of projects that were moved into a folder are still on their way to their new place, so folders and paths here may be the old ones for a moment. Look again shortly."
		if f.Waiting != "" {
			say = "Files of projects that were moved into a folder are waiting to follow, because " + f.Waiting + " has them open. They follow by themselves once it is closed, and paths here are the old ones until then."
		}
		out["files_following"] = object{"note": say, "waiting_for": f.Waiting, "could_not_move": f.Failed}
	}
	if f, err := h.footage(ctx); err == nil && len(f.For) > 0 && (len(f.Older) > 0 || len(f.List.Rows) > 0) {
		clips := []object{}
		for _, r := range f.List.Rows {
			clips = append(clips, object{"device": r.Dev, "clip": r.ID, "name": r.Name, "about": r.About})
		}
		out["footage_to_place"] = object{"shootings": f.Older, "clips": clips, "choices": f.For,
			"next": "Ask the person what each is for unless they have said, then use place_footage."}
	}
	return out, nil
}

// withReads says of each recording what it holds of both kinds: the cameras' takes and the prompter's reads.
func (h *Hub) withReads(ctx context.Context, v projects.View) (list, loose []object) {
	reads, session := map[string]int{}, map[string]string{}
	stamps := h.stamps(ctx)
	if all, err := h.sessions(ctx); err == nil {
		for _, s := range all {
			reads[s.Stamp] = s.Takes
		}
		for _, s := range h.recordings() {
			session[projects.ID(s)] = stamps[s.Dir]
		}
	}
	tell := func(thing any) object {
		var o object
		b, _ := json.Marshal(thing)
		json.Unmarshal(b, &o)
		return o
	}
	talks := map[string]*interview.About{}
	for _, s := range h.recordings() {
		talks[projects.ID(s)] = s.Interview
	}
	recording := func(o object, id string) object {
		if a := talks[id]; a != nil {
			o["interview"] = a
		}
		o["camera_takes"] = o["takes"]
		delete(o, "takes")
		if s := session[id]; s != "" {
			o["session"], o["reads"] = s, reads[s]
		}
		return o
	}
	list, loose = []object{}, []object{}
	lost := h.lost(ctx)
	for _, p := range v.Projects {
		o, parts := tell(p), []object{}
		for _, x := range p.Parts {
			part, recs := tell(x), []object{}
			for _, r := range x.Recordings {
				recs = append(recs, recording(tell(r), r.ID))
			}
			part["recordings"] = recs
			if s, ok := part["script"].(object); ok && x.Script != nil && x.Script.Filename != "" {
				if why := lost(x.Script.Filename, x.Script.Source); why != "" {
					s["missing"], s["why"] = true, why
				}
			}
			parts = append(parts, part)
		}
		o["parts"] = parts
		list = append(list, o)
	}
	for _, l := range v.Loose {
		loose = append(loose, recording(tell(l), l.ID))
	}
	return list, loose
}

func (a asker) projectName(id string) string {
	v, _ := a.running().Look(nil)
	for _, p := range v.Projects {
		if p.ID == id {
			return "“" + short(p.Name, 60) + "”"
		}
	}
	return "a project"
}

func (a asker) filmPart(ctx context.Context, args struct {
	Project string `json:"project"`
	Part    string `json:"part"`
}) (any, error) {
	args.Project = a.studioID(ctx, args.Project)
	said, err := a.film(asRequest(ctx, args))
	if args.Part == "" {
		return a.did("Finish filming", object{"filming": false}, asRefusal(err))
	}
	lights := object{"has": said.Set, "result": map[string]string{"ready": "set now", "not": "not set", "asks": "not yet: Multicam asks the person first, as the live camera would have to move"}[said.Scene], "why_not": said.Unset}
	if said.Set == "" {
		lights = object{"has": "nothing", "result": "left as they were", "why_not": "This part has no look or scene. update_part gives it one."}
	}
	out := object{"filming": err == nil, "script": said.Script, "why_not": said.Why, "look_or_scene": lights,
		"next": "Nothing is recording. Start the read with control_prompter when the person is ready."}
	if said.Script == "ready" { // which only says that PiPrompter has it
		out["script"] = "on the prompter"
		_, can := a.bringUp(ctx)
		can.tell(out)
	}
	if own, name, e := a.running().Behave(args.Project); err == nil && e == nil && own != (behave.Rules{}) {
		out[howKey+"_here"] = howIn(projectRules{args.Project, name, own}, a.usualRules())
	}
	return a.did("Film a part of "+a.projectName(args.Project), out, asRefusal(err))
}

func (a asker) placeRecording(ctx context.Context, args struct {
	Recording string `json:"recording"`
	Project   string `json:"project"`
	Part      string `json:"part"`
	TakeOut   bool   `json:"take_out"`
}) (any, error) {
	if !args.TakeOut && (args.Project == "" || args.Part == "") {
		return nil, mcp.Refusal("Say which project and part, or take it out.")
	}
	if args.Project = a.studioID(ctx, args.Project); args.TakeOut {
		args.Project, args.Part = "", ""
	}
	err := a.place(asRequest(ctx, args, "id", args.Recording))
	a.orderChanged(err)
	what := "Put a recording in " + a.projectName(args.Project)
	if args.TakeOut {
		what = "Take a recording out of its part"
	}
	return a.did(what, object{"placed": err == nil}, asRefusal(err))
}

func (a asker) makeEdit(ctx context.Context, args struct {
	Project string `json:"project"`
	Fresh   bool   `json:"fresh"`
}) (any, error) {
	args.Project = a.studioID(ctx, args.Project)
	what := "Make the edit of " + a.projectName(args.Project)
	if done := a.untoldEdit(args.Project); done != nil && !args.Fresh {
		said, err := a.editSaid(args.Project, *done.Report, done.err)
		return a.did(what, said, err)
	}
	do := func(ctx context.Context) (any, error) {
		report, err := a.Hub.makeEdit(asRequest(ctx, args, "id", args.Project), aiWaits)
		if err != nil && !args.Fresh && strings.HasPrefix(err.Error(), nothingNew) {
			return nil, mcp.Refusal(nothingNew + " To make the whole edit again, for a recording that was corrected or cleaned since, use fresh.")
		}
		return a.editSaid(args.Project, report, err)
	}
	// Making a recording's own edit can end in an upload, which has to be said first
	if names := a.toMake(args.Project, args.Fresh, true); len(names) > 0 {
		if uploads, who := a.uploadFollows(ctx); uploads {
			return a.wait("make_edit "+args.Project, "make the edits of "+strings.Join(names, ", ")+" and upload them, then the project’s", "After filming uploads each one by itself."+who, do)
		}
	}
	said, err := do(ctx)
	return a.did(what, said, err)
}

// editSaid is what an AI is told about a project's edit.
func (a asker) editSaid(project string, report Edited, err error) (any, error) {
	if err != nil {
		return nil, asRefusal(err)
	}
	if report.Whole && len(report.Making) > 0 {
		return object{"making": report.Making, "next": "Every part is edited, and AnySync is making the project's edit of them now. Call make_edit again in a minute for the result."}, nil
	}
	if len(report.Making) > 0 {
		return object{"making": report.Making, "next": "These parts were recorded but had no edit of their own, so those are being made first. The project's edit follows by itself. Tell the person which are being made, then call make_edit again in a minute or two for the result."}, nil
	}
	out := object{"gaps": report.Gaps, "without": report.Without, "left_out": report.Left, "missing": report.Missing}
	if p, _, perr := a.projectNow(project); perr == nil && p.Edit != nil {
		e, _ := editorNamed("premiere")
		if own, ok := editorNamed(a.editorsNow().Sound); ok && p.Edit.Session != "" {
			e = own
			out["for_premiere"] = filepath.Join(p.Edit.Folder, p.Edit.File)
		}
		out["sound_only"] = p.Edit.SoundOnly
		if len(report.Notes) > 0 {
			out["notes"] = report.Notes
		}
		out["file"], out["next"] = filepath.Join(p.Edit.Folder, cmp.Or(fileFor(e, *p.Edit), p.Edit.File)), e.steps+" Or call open_edit, on the machine it is on, or premiere_open_edit to bring it into Premiere yourself."
		if p.Edit.Premiere != "" {
			out["file"], out["plain_timeline"] = filepath.Join(p.Edit.Folder, p.Edit.Premiere), filepath.Join(p.Edit.Folder, p.Edit.File)
			out["next"] = "file is a finished Premiere project: each part is a timeline of its own, cut from its own multicam, and one more has them all in order. premiere_open_edit opens it, or the person can double-click it. plain_timeline is the same edit to import, if Premiere won't open the project, or for DaVinci Resolve."
		}
	}
	return out, nil
}

func (a asker) openEdit(ctx context.Context, args struct {
	Project string `json:"project"`
	In      string `json:"in"`
}) (any, error) {
	if !a.hasScreen() {
		return nil, mcp.Refusal("This machine has no screen to open it on.")
	}
	id := a.studioID(ctx, args.Project)
	p, _, err := a.projectNow(id)
	if err != nil {
		return nil, asRefusal(projectProblem(err))
	}
	if args.In == "premiere" && a.premiere.On() {
		return a.premiereOpenEdit(ctx, premiereAsk{Project: id})
	}
	what := "Open the edit of " + a.projectName(id)
	if args.In == "" && (p.Edit == nil || !p.Edit.SoundOnly) {
		args.In = "anysync"
	}
	if args.In != "anysync" {
		done, err := a.openInEditor(id, args.In)
		if err != nil {
			return a.did(what, nil, asRefusal(err))
		}
		said := object{"started": done.Editor, "edit_open_in_it": done.Opened, "file": done.File}
		if !done.Opened {
			said["next"] = done.Editor + " was started, but this edit isn't open in it: Studio can't do that part. The person has to. " + done.Steps + " Its folder was opened for them."
		}
		return a.did(what, said, nil)
	}
	if err := a.showsInSync(a.Apps(ctx)); err != nil {
		return nil, asRefusal(err)
	}
	flat, err := a.syncTimeline(id)
	if err != nil {
		return nil, asRefusal(err)
	}
	if !flat.Pictures() {
		return nil, mcp.Refusal("It has sound only, so there is nothing to line up in AnySync. Leave in out, and it opens in the person's sound editor.")
	}
	a.turn(Go{Page: "sync", In: "project:" + id})
	return a.did(what, object{"showing": "sync", "parts": flat.Parts, "note": "Studio's window turns to it within a few seconds, if one is open on this machine."}, nil)
}

func (a asker) archiveProject(ctx context.Context, args struct {
	Project string `json:"project"`
	Away    bool   `json:"away"`
}) (any, error) {
	args.Project = a.studioID(ctx, args.Project)
	name := a.projectName(args.Project)
	err := a.running().Archive(args.Project, args.Away)
	a.orderChanged(err)
	what := "Bring " + name + " back from the Archive"
	if args.Away {
		what = "Put " + name + " in the Archive"
	}
	return a.did(what, object{"archived": args.Away && err == nil}, asRefusal(err))
}

func (a asker) addFound(_ context.Context, args struct {
	Project string `json:"project"`
}) (any, error) {
	found, err := a.foundProjects()
	i := slices.IndexFunc(found, func(f shoots.Found) bool { return f.ID == args.Project })
	if err == nil && i < 0 {
		return nil, mcp.Refusal("No project with that id is waiting in a folder. Look at found_in_folders in list_projects.")
	}
	if err == nil {
		err = a.running().Adopt(found[i])
	}
	a.orderChanged(err)
	if err != nil {
		return a.did("Add a project found in a folder", nil, asRefusal(err))
	}
	return a.did("Add “"+short(found[i].Name, 60)+"”, found in a folder", object{"project": found[i].ID, "parts": len(found[i].Parts)}, nil)
}

func (a asker) placeFootage(ctx context.Context, args struct {
	To       string `json:"to"`
	Shooting string `json:"shooting"`
	Device   string `json:"device"`
	Clip     string `json:"clip"`
}) (any, error) {
	f, err := a.footage(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(f.For, func(c struct {
		To   string `json:"to"`
		Name string `json:"name"`
	}) bool {
		return c.To == args.To
	})
	if i < 0 {
		return nil, mcp.Refusal("That isn't one of the choices. Look at footage_to_place in list_projects.")
	}
	send := object{"do": "bring", "key": args.Shooting, "to": args.To}
	if args.Shooting == "" {
		if args.Device == "" || args.Clip == "" {
			return nil, mcp.Refusal("Give a shooting's key, or a clip's device and id.")
		}
		send = object{"do": "pick", "dev": args.Device, "id": args.Clip, "to": args.To}
	}
	what := "copy clips from the card for " + short(f.For[i].Name, 80)
	do := func(ctx context.Context) (any, error) {
		err := a.app(ctx, "piprompter", "POST", "/footage/clip", send, nil)
		return object{"copying": err == nil, "next": "Look at list_projects and list_sessions to see how it's getting on."}, err
	}
	// As with work_on_session: the work that follows the copying can end in an upload by itself. If that can't be told, it is taken to.
	var after struct {
		Auto        *bool  `json:"auto"`
		Destination string `json:"destination"`
	}
	err = a.app(ctx, "piprompter", "GET", "/delivery", nil, &after)
	if err != nil || after.Auto == nil || *after.Auto && after.Destination != "none" {
		return a.wait("footage "+args.To+" "+args.Shooting+args.Device+args.Clip, what, "After filming is set to upload by itself, so the clips are copied, edited and uploaded.", do)
	}
	said, err := do(ctx)
	return a.did("Copy clips from the card for "+short(f.For[i].Name, 80), said, err)
}
