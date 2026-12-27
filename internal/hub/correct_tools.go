package hub

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
)

// Putting a recording right after it was made, for an AI: where its takes were cut, its sound, and playing it back.
// PiPrompter's side is its assist.py and correct.py, from 0.33.0. Cutting something out, and a line made good that has no
// take, are from 0.37.0.

func (a asker) correctTools() []mcp.Tool {
	session := text("The recording's id, from list_sessions. Leave it out for the latest one")
	lines := object{"type": "array", "items": object{"type": "integer"}, "description": "The lines' numbers, from check_recording. For fit and repeats, leave it out for every line that needs it"}
	return []mcp.Tool{
		{Name: "correct_recording", Title: "Correct where takes were cut", Required: []string{"how"},
			Description: "Put right a take that begins or ends in the wrong place, so that nothing has to be read again when the words are there. Start with fit: it moves takes to the words that were heard, for the lines given or all that check_recording says were cut wrong. times sets a line's start or end yourself. split gives the rest of a take to another line. join makes one of two reads of a line. cut takes a stumble out of the middle of a take, from one time to another; repeats cuts out the words that were said twice, for the lines given or all in lines_said_twice. read_again and good_as_it_is change whether a line is to be read again: when the person says that a line is good, good_as_it_is keeps it, clears its warning and has it in the edit, also one with no take. The sound itself is never changed, the takes there were are kept, and the undo it answers with goes to undo_delete. Play the line back afterwards with play_recording.",
			Input: object{"session": session, "how": pick("What to do", "fit", "times", "split", "join", "cut", "repeats", "read_again", "good_as_it_is"), "lines": lines, "line": whole("The line, for times, split, join and cut"),
				"start": number("times: where the take starts, in seconds into its sound file. Leave it out to keep it"), "end": number("times: where it ends. Leave it out to keep it"),
				"from": number("cut: where what goes begins, in seconds into the sound file"), "until": number("cut: and where it ends"),
				"run": text("times: the sound file, from check_recording. Only for a line with no take, when there are several files"),
				"at":  number("split: where, in seconds into the sound file"), "to": whole("split: the line the second part belongs to. Leave it out for the next line; the same line makes two reads of it"),
				"read": whole("split: which read of the line. Leave it out for the one in use"), "reads": object{"type": "array", "items": object{"type": "integer"}, "description": "join: the numbers of the reads, which check_recording calls takes"}}, Do: withArgs(a.correct)},
		{Name: "play_recording", Title: "Play a recording back", Required: []string{"what"},
			Description: "Play a recording through this machine's speakers for the person to hear: read is all of it, with the reads in use; line is one line, or one read of it. Then pause, carry_on, next and back (a line), and stop. Say nothing yourself while it plays. Refused while somebody is reading. recording_status says what is being played, also when the person started it.",
			Input: object{"what": pick("What to do", "read", "line", "pause", "carry_on", "next", "back", "stop"), "session": session,
				"line": whole("The line, from check_recording. With read, where to start"), "read": whole("Another read of the line than the one in use")}, Do: withArgs(a.play)},
		{Name: "clean_sound", Title: "Clean a recording's sound", Required: []string{"do"}, Risky: true,
			Description: "A recording's sound: look says which version the edit uses and what is there. clean takes the noise out on this computer, with the person's own settings, and costs nothing. better sends it to their online service (Auphonic) for studio sound and uses credit they pay for, so only when they ask for that: look says how much it would use. use changes which version the edit has. The original is always kept. It takes minutes: look again to see how it went, and make the edit again afterwards.",
			Input:       object{"do": pick("What to do", "look", "clean", "better", "use"), "session": session, "version": pick("For use", "original", "clean", "better")}, Do: withArgs(a.cleanSound)},
	}
}

// latest is the recording that was named, or the last one made.
func (h *Hub) latest(ctx context.Context, stamp string) (string, error) {
	if stamp != "" {
		return stamp, nil
	}
	list, err := h.sessions(ctx)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return "", mcp.Refusal("Nothing has been recorded yet.")
	}
	return list[0].Stamp, nil
}

const editAgain = "The edit was made before this. To have it in there, make it again: work_on_session with edit, then make_edit for the project with fresh."

func (a asker) correct(ctx context.Context, args struct {
	Session string   `json:"session"`
	How     string   `json:"how"`
	Lines   []int    `json:"lines"`
	Line    int      `json:"line"`
	Start   *float64 `json:"start"`
	End     *float64 `json:"end"`
	Run     string   `json:"run"`
	From    *float64 `json:"from"`
	Until   *float64 `json:"until"`
	At      *float64 `json:"at"`
	To      int      `json:"to"`
	Read    int      `json:"read"`
	Reads   []int    `json:"reads"`
}) (any, error) {
	stamp, err := a.latest(ctx, args.Session)
	if err != nil {
		return nil, err
	}
	lines := args.Lines
	if len(lines) == 0 && args.Line > 0 {
		lines = []int{args.Line}
	}
	if args.Line == 0 && len(lines) == 1 {
		args.Line = lines[0]
	}
	if args.How != "fit" && args.How != "repeats" && len(lines) == 0 {
		return nil, mcp.Refusal("Say which line, by its number from check_recording.")
	}
	send, what := object{"recording": stamp, "how": args.How}, ""
	switch args.How {
	case "fit":
		what = "Fit takes to the words that were heard"
		if len(lines) > 0 {
			send["lines"] = lines
		}
	case "repeats":
		what = "Cut out words that were said twice"
		if len(lines) > 0 {
			send["lines"] = lines
		}
	case "cut":
		if args.From == nil || args.Until == nil {
			return nil, mcp.Refusal("Say from where until where to cut, in seconds into the sound file.")
		}
		what = fmt.Sprintf("Cut something out of the take of line %d", args.Line)
		send["line"], send["from"], send["until"] = args.Line, args.From, args.Until
	case "times":
		if args.Start == nil && args.End == nil {
			return nil, mcp.Refusal("Give the start, the end, or both, in seconds into the sound file.")
		}
		what = fmt.Sprintf("Move where line %d is cut", args.Line)
		send["line"], send["start"], send["end"], send["run"] = args.Line, args.Start, args.End, args.Run
	case "split":
		if args.At == nil {
			return nil, mcp.Refusal("Say where to split it, in seconds into the sound file.")
		}
		what = fmt.Sprintf("Split the take of line %d", args.Line)
		send["line"], send["at"] = args.Line, args.At
		if args.To > 0 {
			send["to"] = args.To
		}
		if args.Read > 0 {
			send["take"] = args.Read
		}
	case "join":
		if len(args.Reads) < 2 {
			return nil, mcp.Refusal("Say which two reads of the line to join.")
		}
		what = fmt.Sprintf("Join two reads of line %d", args.Line)
		send["line"], send["takes"] = args.Line, args.Reads
	case "read_again", "good_as_it_is":
		what = "Change which lines are to be read again"
		send["how"], send["lines"], send["again"] = "flag", lines, args.How == "read_again"
	default:
		return nil, mcp.Refusal("Pick fit, times, split, join, cut, repeats, read_again or good_as_it_is.")
	}
	var got object
	if err := a.assistDo(ctx, "correct", send, &got); err != nil {
		return a.did(what, nil, err)
	}
	if code, _ := got["undo"].(string); code != "" {
		got["undo"] = "correction|" + stamp + "|" + code
	}
	if behind, _ := got["edit_behind"].(bool); behind {
		got["next"] = editAgain
	}
	return a.did(what, got, nil)
}

func (a asker) play(ctx context.Context, args struct {
	What    string `json:"what"`
	Session string `json:"session"`
	Line    int    `json:"line"`
	Read    int    `json:"read"`
}) (any, error) {
	send := object{"what": args.What}
	if args.What == "read" || args.What == "line" {
		stamp, err := a.latest(ctx, args.Session)
		if err != nil {
			return nil, err
		}
		send["recording"] = stamp
		if args.Line > 0 {
			send["line"] = args.Line
		}
		if args.Read > 0 {
			send["take"] = args.Read
		}
	}
	var got object
	if args.What == "stop" { // everything that plays, on every page of the prompter. One before 0.37.0 stops only what it plays itself
		if a.app(ctx, thePrompter, "POST", "/sound/stop", object{}, &got) == nil {
			return got, nil
		}
	}
	err := a.assistDo(ctx, "play", send, &got)
	return got, err
}

type soundVersions struct {
	Used    string `json:"used"`
	Edit    string `json:"edit"`
	OldEdit bool   `json:"oldEdit"`
	Off     bool   `json:"off"`
	Runs    []struct {
		Have map[string]any `json:"have"`
	} `json:"runs"`
	Stages map[string]struct {
		State    string   `json:"state"`
		Asked    bool     `json:"asked"`
		Progress *float64 `json:"progress"`
		Message  string   `json:"message"`
	} `json:"stages"`
	Enhance struct {
		Key     bool    `json:"key"`
		Service string  `json:"service"`
		Minutes float64 `json:"minutes"`
	} `json:"enhance"`
}

// PiPrompter's names for the versions of a recording's sound, and what an AI is told.
var versions = map[string]string{"raw": "original", "clean": "clean", "enhanced": "better"}

func (s soundVersions) told(stamp string) object {
	have := []string{}
	for _, name := range []string{"raw", "clean", "enhanced"} {
		for _, r := range s.Runs {
			if r.Have[name] != nil {
				have = append(have, versions[name])
				break
			}
		}
	}
	out := object{"session": stamp, "uses": versions[s.Used], "versions": have, "cleaning_is_off": s.Off}
	for stage, name := range map[string]string{"clean": "cleaning", "enhance": "better_sound"} {
		at := s.Stages[stage]
		if at.State == "" || at.State == "waiting" && !at.Asked {
			continue
		}
		o := object{"state": at.State}
		if at.Progress != nil && at.State == "running" {
			o["progress"] = *at.Progress
		}
		if at.Message != "" {
			o["says"] = clean(at.Message)
		}
		out[name] = o
	}
	if s.Edit != "" {
		out["edit_was_made_with"] = versions[s.Edit]
	}
	if s.OldEdit {
		out["next"] = editAgain
	}
	if s.Enhance.Key {
		out["better_would_use"] = fmt.Sprintf("about %g minutes of %s credit", s.Enhance.Minutes, s.Enhance.Service)
	} else {
		out["better_would_use"] = "nothing yet: it needs the person's Auphonic key first, in Settings, Sound"
	}
	return out
}

func (a asker) cleanSound(ctx context.Context, args struct {
	Do      string `json:"do"`
	Session string `json:"session"`
	Version string `json:"version"`
}) (any, error) {
	stamp, err := a.latest(ctx, args.Session)
	if err != nil {
		return nil, err
	}
	path := "/recording-sound/" + url.PathEscape(stamp)
	var now soundVersions
	if err := a.app(ctx, thePrompter, "GET", path, nil, &now); err != nil {
		return nil, err
	}
	do := func(ctx context.Context, send object) (any, error) {
		var got soundVersions
		if err := a.app(ctx, thePrompter, "POST", path, send, &got); err != nil {
			return nil, err
		}
		return got.told(stamp), nil
	}
	switch args.Do {
	case "look":
		return now.told(stamp), nil
	case "clean":
		if now.Off {
			return nil, mcp.Refusal("Sound cleaning is switched off. The person can turn it on in Settings, Sound.")
		}
		said, err := do(ctx, object{"do": "again"})
		return a.did("Clean the sound of a recording", said, err)
	case "use":
		kind := map[string]string{"original": "raw", "clean": "clean", "better": "enhanced"}[args.Version]
		if kind == "" {
			return nil, mcp.Refusal("Say which version: original, clean or better.")
		}
		said, err := do(ctx, object{"do": "keep", "kind": kind})
		return a.did("Use the "+args.Version+" sound of a recording", said, err)
	case "better":
		if !now.Enhance.Key {
			return nil, mcp.Refusal("Better sound is made online by Auphonic, and needs the person's own key for it first: Settings, Sound. Nothing was sent. clean works without one.")
		}
		var credit struct {
			Needs   float64  `json:"needs"`
			Left    *float64 `json:"left"`
			Enough  bool     `json:"enough"`
			Problem string   `json:"problem"`
		}
		if err := a.app(ctx, thePrompter, "GET", path+"/credit", nil, &credit); err != nil {
			return nil, err
		}
		if credit.Problem != "" {
			return nil, mcp.Refusal("Nothing was sent. " + clean(credit.Problem))
		}
		if !credit.Enough {
			return nil, mcp.Refusal(fmt.Sprintf("Nothing was sent: it needs about %g minutes of credit, and there isn't that much left.", credit.Needs))
		}
		note := fmt.Sprintf("It is sent to %s, and uses about %g minutes of your credit there.", now.Enhance.Service, credit.Needs)
		return a.wait("better sound "+stamp, "make better sound online for a recording", note, func(ctx context.Context) (any, error) {
			return do(ctx, object{"do": "enhance"})
		})
	}
	return nil, mcp.Refusal("Pick look, clean, better or use.")
}

// theirs is a project that only PiPrompter has, by the id list_scripts gives it.
func (a asker) theirs(ctx context.Context, id string) (theirProject, bool) {
	list := a.theirProjects(ctx)
	i := slices.IndexFunc(list, func(p theirProject) bool { return id != "" && (p.one() == id || p.ID == id) })
	if i < 0 {
		return theirProject{}, false
	}
	return list[i], true
}

const keepsAll = "None of its recordings or scripts is deleted, and it can be put back."

// deleteTheirs takes away a project that isn't in Studio's running order, only in PiPrompter's own list.
func (a asker) deleteTheirs(ctx context.Context, p theirProject) (any, error) {
	return a.wait("delete project "+p.ID, "delete the project “"+short(p.Name, 60)+"” from the prompter's list", keepsAll, func(ctx context.Context) (any, error) {
		var got struct {
			Scripts    int    `json:"scripts"`
			Recordings int    `json:"recordings"`
			Undo       string `json:"undo"`
		}
		if err := a.assistDo(ctx, "delete_project", object{"project": p.ID}, &got); err != nil {
			return nil, err
		}
		return object{"deleted": true, "kept": kept(got.Recordings, got.Scripts), "undo": "prompter|" + got.Undo}, nil
	})
}

// kept says what a project leaves behind.
func kept(recordings, scripts int) object {
	return object{"recordings": recordings, "scripts": scripts, "says": "All of them stay where they are, with no project."}
}

// holds counts a project's recordings and scripts, before it goes.
func (a asker) holds(ctx context.Context, project string) (recordings, scripts int) {
	names := map[string]bool{}
	if p, _, err := a.projectNow(project); err == nil {
		for _, x := range p.Parts {
			recordings += len(x.Recordings)
			if x.Script != nil && x.Script.Filename != "" {
				names[x.Script.Source+"|"+x.Script.Filename] = true
			}
		}
	}
	list, _ := a.scripts(ctx)
	for _, s := range list {
		if s.Project != "" && s.Project == a.known(ctx, project) {
			names[s.Source+"|"+s.Filename] = true
		}
	}
	return recordings, len(names)
}

type listedScript struct {
	Filename string `json:"filename"`
	Source   string `json:"source"`
	Project  string `json:"project"`
}

func (h *Hub) scripts(ctx context.Context) ([]listedScript, error) {
	var got struct {
		Scripts []listedScript `json:"scripts"`
	}
	err := h.app(ctx, thePrompter, "GET", "/scripts", nil, &got)
	return got.Scripts, err
}

// lost says which parts' scripts aren't on this machine. Nothing is said when PiPrompter isn't open to ask.
func (h *Hub) lost(ctx context.Context) func(filename, source string) string {
	list, err := h.scripts(ctx)
	return func(filename, source string) string {
		if err != nil || slices.ContainsFunc(list, func(s listedScript) bool { return s.Filename == filename && s.Source == source }) {
			return ""
		}
		why := "This script isn't on " + h.Machine + ", so it can't be shown or read here. It was deleted or renamed, or is on another machine."
		if h.snapshot().Link != "" {
			why += " list_scripts for the linked machine says whether it is there."
		}
		return why + " set_part_script gives the part another."
	}
}

func isUndo(undo, kind string, parts int) ([]string, bool) {
	is := strings.Split(undo, "|")
	return is, is[0] == kind && len(is) == parts
}
