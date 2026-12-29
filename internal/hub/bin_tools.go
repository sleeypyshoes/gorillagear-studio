package hub

import (
	"context"
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/connect"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// The Archive and the recycle bin for an AI. One thing with nothing in it is archived, deleted or restored when it is asked to. For
// recordings, for what has recordings or scripts in it, and for anything that can't be undone, it says in the chat what would go, and
// needs a yes there: the first call only gives a code.

const binRule = "The first call deletes nothing and gives you a code: tell the person what it says would go, and call it again with the code only once they have said yes to that in the chat."

func (h *Hub) binReads() []mcp.Tool {
	return []mcp.Tool{
		{Name: "list_bin", Title: "See the recycle bin and the Archive", Reads: true,
			Description: "What has been deleted and can still be restored, and what is archived: projects, parts, recordings, scripts, looks and scenes, with how much room each takes here, how long its recordings are, and whether they are on Google Drive too. Each has an item to give restore, or empty_bin. It also has projects that are only in the prompter's own list (state: prompter).",
			Do:          plainTool(h.toolBin)},
	}
}

func (a asker) binTools() []mcp.Tool {
	items := object{"type": "array", "items": object{"type": "string"}}
	list := func(what string) object {
		o := object{"description": what}
		for k, v := range items {
			o[k] = v
		}
		return o
	}
	code := text("From the first call, once the person has said yes in the chat")
	return []mcp.Tool{
		{Name: "delete_recording", Title: "Delete recordings", Required: []string{"recordings"}, Risky: true,
			Description: "Put one or more recordings in the recycle bin, whether they were uploaded or not. No file is removed, and restore brings them back. Only when the person asks for it. " + binRule,
			Input:       object{"recordings": list("Their ids, from list_projects or list_sessions"), "code": code}, Do: withArgs(a.deleteRecordings)},
		{Name: "archive", Title: "Archive something", Required: []string{"kind", "id"},
			Description: "Put a project, a part, a recording, a script, a look or a scene in the Archive: out of the lists, kept for good, and back whenever it is restored. A part's recordings go with it.",
			Input:       object{"kind": pick("What it is", "project", "part", "recording", "script", "look", "scene"), "id": text("Its id. For a script, its filename from list_scripts. For a look or a scene, its id from studio_kit")}, Do: withArgs(a.archive)},
		{Name: "restore", Title: "Restore from the recycle bin or the Archive", Required: []string{"items"},
			Description: "Bring things back as they were, with what went with them.",
			Input:       object{"items": list("Each one's item, from list_bin")}, Do: withArgs(a.restore)},
		{Name: "empty_bin", Title: "Delete permanently", Risky: true,
			Description: "Delete permanently, from this machine, everything in the recycle bin, everything in the Archive, both, or only some of it. What is archived goes in one step: it needn't be put in the recycle bin first. It can't be undone. Google Drive isn't touched, and Premiere projects somebody has saved and what the person put in a folder stay. " + binRule,
			Input: object{"what": pick("Which to empty. Leave it out for the recycle bin alone", binAlone, archiveToo, bothOfThem),
				"items": list("Each one's item, from list_bin, whether it is in the recycle bin or the Archive. Leave it out for everything"), "code": code}, Do: withArgs(a.empty)},
		{Name: "dismiss_found_project", Title: "Stop offering a found project", Required: []string{"project"},
			Description: "Stop offering a project that list_projects found in a folder. Its folder isn't touched.",
			Input:       object{"project": text("Its id, from found_in_folders in list_projects")}, Do: withArgs(a.dismissFound)},
	}
}

// What empty_bin empties.
const (
	binAlone   = "recycle_bin"
	archiveToo = "archive"
	bothOfThem = "both"
)

func (t thing) item() string { return strings.Join([]string{"bin", t.App, t.Kind, t.ID}, "|") }

func thingOf(item string) (thing, bool) {
	is := strings.SplitN(item, "|", 4)
	if len(is) != 4 || is[0] != "bin" || is[3] == "" {
		return thing{}, false
	}
	return thing{Kind: is[2], App: is[1], ID: is[3]}, true
}

func (h *Hub) toolBin(ctx context.Context) (any, error) {
	v, err := h.binned(ctx)
	if err != nil {
		return nil, asRefusal(err)
	}
	list := map[string][]object{projects.Deleted: {}, projects.Archived: {}, "prompter": {}}
	for _, k := range v.Items {
		o := object{"item": k.item(), "kind": k.Kind, "name": k.Name}
		if k.At > 0 {
			o["since"] = k.At
		}
		if k.In != "" {
			o["in"] = k.In
		}
		if k.Recordings > 0 {
			o["recordings"], o["here"], o["size"], o["length"], o["not_on_google_drive"] = k.Recordings, k.Here, gigabytes(k.Bytes), long(k.Seconds), k.Only
		}
		if k.Kind == "clip" {
			o["size"], o["may_be_the_only_copy"] = gigabytes(k.Bytes), true
		}
		list[k.State] = append(list[k.State], o)
	}
	out := object{"recycle_bin": list[projects.Deleted], "archive": list[projects.Archived], "only_on_the_prompter": list["prompter"]}
	if v.Total > 0 {
		out["free"], out["disk"] = gigabytes(int64(v.Free)), gigabytes(int64(v.Total))
	}
	if len(v.Not) > 0 {
		out["not_shown"] = v.Not
	}
	return out, nil
}

// yes says whether the person has said yes in the chat to this, as it is now. If not, it gives what to ask them.
func (a asker) yes(what, code string, size int64, says string) (object, bool) {
	key, now := a.who.ID+" "+what, time.Now()
	was, _ := a.toClear.LoadAndDelete(key)
	if c, ok := was.(toClear); ok && code != "" && code == c.code && c.size == size && now.Sub(c.given) <= askFor {
		return nil, true
	}
	c := toClear{strings.ToLower(rand.Text()[:8]), size, now}
	a.toClear.Store(key, c)
	return object{"deleted": false, "code": c.code, "would": says,
		"next": "Nothing has been deleted. Tell the person this in the chat. Only if they then say yes, call this again with the code."}, false
}

// copies says which of the recordings are the only copy, as far as is known.
func (g Goes) copies() string {
	switch {
	case g.Recordings == 0:
		return ""
	case g.Here == 0:
		return " None of the recordings is on this machine now."
	case g.Only == 0:
		return " All of it is on Google Drive too."
	case g.Only == g.Recordings:
		return " Nothing of it is known to be on Google Drive: this may be the only copy."
	}
	return fmt.Sprintf(" %d of the %d recordings aren't known to be on Google Drive.", g.Only, g.Recordings)
}

// stops says what is being done for it now, which deleting stops.
func (g Goes) stops() string {
	if len(g.Doing) == 0 {
		return ""
	}
	return " Deleting stops what is being done now, and restoring carries on with it. " + strings.Join(g.Doing, ". ") + "."
}

const canRestore = " It can be restored from the recycle bin."

// deleteWith puts something in the recycle bin, after a yes if there is anything in it.
func (a asker) deleteWith(ctx context.Context, t thing, what, code string) (any, error) {
	g, err := a.goes(ctx, t)
	if err != nil {
		return nil, asRefusal(err)
	}
	inside, note := g.inside(), g.stops()
	if inside != "" {
		note = "With " + inside + "." + g.copies() + note
	}
	if a.who.Can == connect.All && inside != "" {
		if ask, ok := a.yes("delete "+t.key(), code, g.Bytes+int64(g.Recordings+len(g.Scripts)), "Delete "+what+". "+note+canRestore); !ok {
			return ask, nil
		}
	}
	return a.wait("delete "+t.key(), "delete "+what, strings.TrimSpace(note+canRestore), func(ctx context.Context) (any, error) {
		back, err := a.put(ctx, "delete", t)
		if err != nil {
			return nil, asRefusal(err)
		}
		return object{"deleted": true, "with": inside, "undo": back.item()}, nil
	})
}

func (a asker) deleteRecordings(ctx context.Context, args struct {
	Recordings []string `json:"recordings"`
	Code       string   `json:"code"`
}) (any, error) {
	if len(args.Recordings) == 0 || len(args.Recordings) > 50 {
		return nil, mcp.Refusal("Say which recordings, up to 50 at a time.")
	}
	var all Goes
	things, names, keys := []thing{}, []string{}, []string{}
	for _, id := range args.Recordings {
		t, err := a.theirRecording(ctx, id)
		if err != nil {
			return nil, err
		}
		if slices.Contains(things, t) {
			continue
		}
		g, err := a.goes(ctx, t)
		if err != nil {
			return nil, asRefusal(err)
		}
		things, names, keys = append(things, t), append(names, "“"+short(g.Name, 60)+"”"), append(keys, t.key())
		all.Recordings++
		all.Here += g.Here
		all.Only += g.Only
		all.Bytes += g.Bytes
		all.Seconds += g.Seconds
		all.Doing = append(all.Doing, g.Doing...)
	}
	slices.Sort(keys)
	what := strings.Join(names, ", ")
	note := all.inside() + ", " + gigabytes(all.Bytes) + " here." + all.copies() + all.stops() + " No file is removed yet, and they can be restored from the recycle bin."
	if a.who.Can == connect.All {
		if ask, ok := a.yes("delete "+strings.Join(keys, " "), args.Code, all.Bytes+int64(all.Recordings), "Delete "+what+". "+note); !ok {
			return ask, nil
		}
	}
	return a.wait("delete "+strings.Join(keys, " "), "delete "+short(what, 200), note, func(ctx context.Context) (any, error) {
		done, not := []string{}, []string{}
		for i, t := range things {
			back, err := a.put(ctx, "delete", t)
			if err != nil {
				not = append(not, names[i]+": "+asRefusal(err).Error())
				continue
			}
			done = append(done, back.item())
		}
		if len(done) == 0 {
			return nil, mcp.Refusal(strings.Join(not, " "))
		}
		return object{"deleted": len(done), "restore_with": done, "not_deleted": not}, nil
	})
}

func (a asker) archive(ctx context.Context, args struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}) (any, error) {
	t := thing{Kind: args.Kind, ID: args.ID}
	var err error
	switch args.Kind {
	case "project":
		t.ID = a.studioID(ctx, args.ID)
		if _, _, gone := a.running().Order(t.ID); gone != nil {
			t.App = thePrompter
		}
	case "recording":
		t, err = a.theirRecording(ctx, args.ID)
	case "script":
		t.App = thePrompter
	case "look", "scene":
		t.App = cameras
	case "part":
	default:
		return nil, mcp.Refusal("Pick project, part, recording, script, look or scene.")
	}
	if err != nil {
		return nil, err
	}
	back, err := a.put(ctx, "archive", t)
	return a.did("Put a "+args.Kind+" in the Archive", object{"archived": err == nil, "undo": back.item()}, asRefusal(err))
}

func (a asker) restore(ctx context.Context, args struct {
	Items []string `json:"items"`
}) (any, error) {
	things := []thing{}
	for _, item := range args.Items {
		t, ok := thingOf(item)
		if !ok {
			return nil, mcp.Refusal("That isn't an item from list_bin: " + short(item, 80))
		}
		things = append(things, t)
	}
	if len(things) == 0 {
		return nil, mcp.Refusal("Say what to restore. list_bin gives each one's item.")
	}
	done, not := 0, []string{}
	for _, t := range things {
		if _, err := a.put(ctx, "restore", t); err != nil {
			not = append(not, asRefusal(err).Error())
		} else {
			done++
		}
	}
	if done == 0 {
		return a.did("Restore from the recycle bin", nil, mcp.Refusal(strings.Join(not, " ")))
	}
	return a.did("Restore "+plural(done, "thing")+" from the recycle bin", object{"restored": done, "not_restored": not}, nil)
}

func (a asker) empty(ctx context.Context, args struct {
	What  string   `json:"what"`
	Items []string `json:"items"`
	Code  string   `json:"code"`
}) (any, error) {
	from := map[string][]string{"": {projects.Deleted}, binAlone: {projects.Deleted}, archiveToo: {projects.Archived}, bothOfThem: {projects.Deleted, projects.Archived}}[args.What]
	if from == nil {
		return nil, mcp.Refusal("Pick recycle_bin, archive or both.")
	}
	if len(args.Items) > 0 && args.What == "" {
		from = []string{projects.Deleted, projects.Archived}
	}
	list, err := a.binned(ctx)
	if err != nil {
		return nil, asRefusal(err)
	}
	going := slices.DeleteFunc(list.Items, func(k Kept) bool {
		return !slices.Contains(from, k.State) || len(args.Items) > 0 && !slices.Contains(args.Items, k.item())
	})
	if len(going) == 0 && len(args.Items) == 0 {
		return nil, mcp.Refusal("There is nothing in there.")
	}
	if len(going) == 0 || len(args.Items) > len(going) {
		return nil, mcp.Refusal("Not all of that is in the recycle bin or the Archive. list_bin shows what is.")
	}
	var all Goes
	clips, names, keys := 0, []string{}, []string{}
	for _, k := range going {
		if k.Kind == "clip" {
			clips++
			k.Here, k.Only = 0, 0 // said by itself: the rest is counted in recordings
		}
		all.Recordings += k.Recordings
		all.Here += k.Here
		all.Only += k.Only
		all.Bytes += k.Bytes
		all.Seconds += k.Seconds
		names, keys = append(names, "“"+short(k.Name, 40)+"”"), append(keys, k.item())
	}
	slices.Sort(keys)
	what := strings.Join(names, ", ")
	if len(names) > 12 {
		what = strings.Join(names[:12], ", ") + fmt.Sprintf(" and %d more", len(names)-12)
	}
	note := "This can't be undone."
	if n := len(slices.DeleteFunc(slices.Clone(going), func(k Kept) bool { return k.State != projects.Archived })); n > 0 {
		note = fmt.Sprintf("%d of the %d from the Archive. ", n, len(going)) + note
	}
	if in := all.inside(); in != "" {
		note = in + ", " + gigabytes(all.Bytes) + "." + all.copies() + " " + note
	}
	if clips > 0 {
		note = plural(clips, "camera clip") + " in it may be the only copy. " + note
	}
	if a.who.Can == connect.All {
		if ask, ok := a.yes("forever "+strings.Join(keys, " "), args.Code, all.Bytes+int64(all.Recordings), "Delete "+what+" permanently from this machine. "+note); !ok {
			return ask, nil
		}
	}
	return a.wait("forever "+strings.Join(keys, " "), "delete "+what+" permanently from this machine", note, func(ctx context.Context) (any, error) {
		out := Gone{Left: []string{}, Not: []string{}}
		for _, k := range slices.Backward(going) {
			v, err := a.clearOut(ctx, k)
			out.add(k, v, err)
		}
		if out.Deleted == 0 {
			return nil, mcp.Refusal(strings.Join(out.Not, " "))
		}
		return object{"deleted_permanently": out.Deleted, "freed": gigabytes(out.Freed), "left_in_these_folders": out.Left, "not_deleted": out.Not}, nil
	})
}

func (a asker) dismissFound(_ context.Context, args struct {
	Project string `json:"project"`
}) (any, error) {
	err := a.dismiss(args.Project)
	return a.did("Stop offering a project found in a folder", object{"dismissed": err == nil, "folder": "It is still there."}, asRefusal(err))
}
