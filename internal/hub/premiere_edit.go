package hub

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// Putting an edit together in Premiere: cut the synced footage down, then
// titles, sound levels and subtitles. Only ever on a copy the person said yes to.

func seconds(what string) object {
	return object{"type": "number", "minimum": 0, "description": what + ", in seconds"}
}

const ownCopy = "One of your own copies, from premiere_copy_timeline or premiere_open_edit"

func (a asker) premiereEdits() []mcp.Tool {
	piece := object{"type": "object", "additionalProperties": false, "required": []string{"start", "end"},
		"properties": object{"start": seconds("Where it begins"), "end": seconds("Where it ends")}}
	line := object{"type": "object", "additionalProperties": false, "required": []string{"start", "end", "text"},
		"properties": object{"start": seconds("When it is said"), "end": seconds("When it is over"), "text": text("The words")}}
	return []mcp.Tool{
		{Name: "premiere_listen", Title: "Listen to what is said", Required: []string{"timeline", "track"},
			Description: "For footage with no words in premiere_words: listen to the files on one sound track, on this computer. Nothing is uploaded and nothing in Premiere changes. Pick the track with the clearest voice. It takes about a minute for every twenty of sound: call it again until its state is done, then read premiere_words. It hears English only and has no punctuation.",
			Input:       object{"timeline": text("The timeline's id, from premiere_project"), "track": object{"type": "integer", "minimum": 0, "description": "The sound track, counted from 0: 0 is A1 in Premiere"}},
			Do:          withArgs(a.premiereListen)},
		{Name: "premiere_cut", Title: "Cut a copy down", Required: []string{"timeline", "length", "what", "pieces"},
			Description: "Cut your copy of a timeline down, on every track at once so it stays in sync, and close the gaps. Give every piece in one call: the times are those before any cut, and all of them change afterwards. Leave a little air around speech. A long cut takes minutes, and the person should leave Premiere alone until it ends.",
			Input: object{"timeline": text(ownCopy), "length": seconds("How long the timeline was when you read it, from premiere_project"), "what": pick("Whether the pieces are what stays or what goes", "keep", "remove"),
				"pieces": object{"type": "array", "minItems": 1, "maxItems": mostPieces, "items": piece, "description": "In seconds on the timeline"}},
			Do: withArgs(a.premiereCut)},
		{Name: "premiere_title", Title: "Add a title", Required: []string{"timeline", "text", "at"},
			Description: "Put a title on your copy, above the pictures, in one of Premiere's own plain designs. Do this after cutting.",
			Input: object{"timeline": text(ownCopy), "text": text("The words, such as a person's name"), "second": text("A second line, for a name title only, such as what they do"),
				"design": pick("title is large and in the middle, name sits at the bottom. title if left out", "title", "name"), "at": seconds("When it comes on"), "seconds": seconds("How long it stays. 5 if left out")},
			Do: withArgs(a.premiereTitle)},
		{Name: "premiere_template", Title: "Add a graphic", Required: []string{"timeline", "template", "lines", "at"},
			Description: "Put one of the person's Premiere graphics templates on your copy, above the pictures, with your words in it. Read premiere_templates first. Do this after cutting, and in order of time: each one before another needs a track more. Then look at it with premiere_look. premiere_change moves it to another time or track, with its words.",
			Input: object{"timeline": text(ownCopy), "template": text("Its name, from premiere_templates"),
				"lines": object{"type": "array", "minItems": 1, "maxItems": 40, "items": object{"type": "string", "maxLength": 1000}, "description": "What to write in each of its places for words, in their order. Give one for each: any left out keep the template's example words"},
				"at":    seconds("When it comes on"), "seconds": seconds("How long it stays. 5 if left out")},
			Do: withArgs(a.premiereTemplate)},
		{Name: "premiere_look", Title: "Look at the picture", Required: []string{"timeline", "at"},
			Description: "Still pictures from your copy, as the video would show them at those moments, graphics and all. Use it to see what is in the shot before choosing where a graphic goes, and to check each graphic you add: its words, its place, and that it covers nobody's face. Subtitles may be missing from the pictures even when they are there. It doesn't show movement.",
			Input: object{"timeline": text(ownCopy),
				"at": object{"type": "array", "minItems": 1, "maxItems": mostPictures, "items": object{"type": "number", "minimum": 0}, "description": "The moments, in seconds on the timeline"}},
			Do: withArgs(a.premiereLook)},
		a.addSoundsTool(), a.transitionTool(),
		{Name: "premiere_sound", Title: "Set the sound", Required: []string{"timeline"},
			Description: "On your copy, set how loud every clip on one sound track is, or switch the track off or on. Or name one clip instead, to set how loud that one is and to fade it. You can't hear it: say what you set and ask the person to listen.",
			Input: object{"timeline": text(ownCopy), "track": object{"type": "integer", "minimum": 0, "description": "The sound track, counted from 0: 0 is A1 in Premiere"},
				"clip": text("Or one sound clip: its id, from premiere_clips"), "fade_in": seconds("With clip: how long it takes to come up"), "fade_out": seconds("With clip: how long it takes to go"),
				"db": object{"type": "number", "minimum": -60, "maximum": 12, "description": "Decibels. 0 is as recorded"}, "heard": object{"type": "boolean", "description": "false switches the track off, true on"}},
			Do: withArgs(a.premiereSound)},
		{Name: "premiere_subtitles", Title: "Add subtitles", Required: []string{"timeline"},
			Description: "Put subtitles on your copy, on a track of their own. Do this last, and once: each call adds another track, and only the person can delete one. Left to itself it uses premiere_words, without the ums and uhs. Where those are marked heard, pass lines instead, with the words put right and with capitals and full stops.",
			Input: object{"timeline": text(ownCopy), "lines": object{"type": "array", "minItems": 1, "maxItems": 5000, "items": line, "description": "What is said, in order"},
				"look":  text("The name of a graphics template from premiere_templates, for subtitles in that design: each is then a graphic of its own, which takes a few seconds, so a long video takes minutes. Choose one made for a line or two of words, and look at a few with premiere_look afterwards. Leave it out for Premiere's own subtitles, which can be switched off by whoever is watching"),
				"again": object{"type": "boolean", "description": "true once the person has deleted the last ones"}},
			Do: withArgs(a.premiereSubtitles)},
		{Name: "premiere_carry_on", Title: "Carry on after a failure", Risky: true,
			Description: "Only when a change was refused because editing is locked: ask the person to unlock it. First look at the timeline and tell them what the failed change left behind. It undoes nothing and tries nothing again.",
			Do:          plainTool(a.premiereCarryOn)},
	}
}

// own is the copy an AI may work on, once it is on screen.
func (a asker) own(ctx context.Context, timeline string) (premiere.Place, premiere.Timeline, error) {
	none := premiere.Timeline{}
	p, err := a.premiere.Project(ctx)
	if err != nil {
		return premiere.Place{}, none, premiereSays(err)
	}
	i := slices.IndexFunc(p.Timelines, func(t premiere.Timeline) bool { return t.ID != "" && t.ID == timeline })
	if i < 0 || !a.mayEdit(p, timeline) {
		return premiere.Place{}, none, mcp.Refusal("You may only change a copy you made. Ask for one with premiere_copy_timeline, or bring one of Studio's edits in with premiere_open_edit. After Studio has been closed, that means a new one.")
	}
	if err := a.mayWork(p.Path, timeline); err != nil {
		return premiere.Place{}, none, err
	}
	at := premiere.Place{Project: p.Path, Timeline: timeline}
	return at, p.Timelines[i], premiereSays(a.premiere.Show(ctx, at))
}

// longest is how long one change may take. An AI that stops waiting doesn't
// stop it: a cut left half done is worse than one nobody waited for.
const longest = 20 * time.Minute

// change does one change at a time. An AI that gave up and tries again is told
// to wait, not given a second go.
func (a asker) change(ctx context.Context, timeline string, do func(context.Context, premiere.Place, premiere.Timeline) (any, error)) (any, error) {
	if !a.editing.TryLock() {
		return nil, mcp.Refusal("Premiere is still busy with the last change. Wait a minute, then look at the timeline before doing more.")
	}
	defer a.editing.Unlock()
	a.edit.busy.Store(true)
	defer a.edit.busy.Store(false)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), longest)
	defer cancel()
	at, t, err := a.own(ctx, timeline)
	if err != nil {
		return nil, err
	}
	return do(ctx, at, t)
}

// ---- Cutting

const (
	mostPieces = 500
	shortest   = 0.04 // seconds: a frame
)

// goes is what to take out of a timeline that long, in order and apart.
func goes(what string, pieces []premiere.Range, length float64) ([]premiere.Range, error) {
	list := []premiere.Range{}
	for _, p := range pieces {
		if p.Start < 0 || p.End <= p.Start {
			return nil, mcp.Refusal("Each piece has to end after it starts.")
		}
		if p.End = min(p.End, length); p.End > p.Start {
			list = append(list, p)
		}
	}
	slices.SortFunc(list, func(a, b premiere.Range) int { return cmp.Compare(a.Start, b.Start) })
	joined := list[:0]
	for _, p := range list {
		if n := len(joined); n > 0 && p.Start-joined[n-1].End < shortest {
			joined[n-1].End = max(joined[n-1].End, p.End)
		} else {
			joined = append(joined, p)
		}
	}
	if what == "keep" {
		out, at := []premiere.Range{}, 0.0
		for _, p := range joined {
			out, at = append(out, premiere.Range{Start: at, End: p.Start}), p.End
		}
		joined = append(out, premiere.Range{Start: at, End: length})
	}
	joined = slices.DeleteFunc(joined, func(p premiere.Range) bool { return p.End-p.Start < shortest })
	total := 0.0
	for _, p := range joined {
		total += p.End - p.Start
	}
	switch {
	case total > length-1:
		return nil, mcp.Refusal("That would leave nothing on the timeline.")
	case len(joined) == 0:
		return nil, mcp.Refusal("There's nothing to take out.")
	}
	return joined, nil
}

func (a asker) premiereCut(ctx context.Context, args struct {
	Timeline string           `json:"timeline"`
	Length   float64          `json:"length"`
	What     string           `json:"what"`
	Pieces   []premiere.Range `json:"pieces"`
}) (any, error) {
	if args.What != "keep" && args.What != "remove" {
		return nil, mcp.Refusal("Say whether the pieces are to keep or to remove.")
	}
	if len(args.Pieces) == 0 || len(args.Pieces) > mostPieces {
		return nil, mcp.Refusal(fmt.Sprintf("Give between 1 and %d pieces.", mostPieces))
	}
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		if math.Abs(args.Length-t.Length) > 0.1 {
			return nil, mcp.Refusal(outOfDate(t.Length, args.Length))
		}
		out, err := goes(args.What, args.Pieces, t.Length)
		if err != nil {
			return nil, err
		}
		if done, err := a.takeOut(ctx, at, out); err != nil {
			said := sentence(premiereSays(err))
			if done > 0 {
				said = fmt.Sprintf("Only the cuts from %.0f seconds on were made. %s", out[len(out)-done].Start, said)
			}
			_, err = a.did("cut a copy of a timeline in Premiere", nil, mcp.Refusal(said+" Look at the timeline before going on, or start again with a new copy."))
			return nil, err
		}
		now := t.Length
		if p, err := a.premiere.Project(ctx); err == nil {
			for _, v := range p.Timelines {
				if v.ID == t.ID {
					now = v.Length
				}
			}
		}
		note := clock(t.Length) + " became " + clock(now)
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Cut, note: note, what: "Cut: " + note, changed: true}, func(e *edits.Edit) error {
			if v := e.On(t.ID); v != nil {
				v.Seconds = now
			}
			return nil
		})
		answer := object{"timeline": t.ID, "cuts": len(out), "seconds_before": round(t.Length), "seconds_now": round(now), "next": "Every time has changed: read the timeline again before doing more."}
		a.copiesMu.Lock()
		if slices.ContainsFunc(a.copies, func(c workCopy) bool {
			return c.project == at.Project && c.timeline == t.ID && c.subtitled && !c.within
		}) {
			answer["check"] = "This timeline has a subtitle track, and Premiere may not have moved it along with the cuts. Ask the person to look. If it's out of step, they delete that track and you add new ones with premiere_subtitles, passing again."
		}
		a.copiesMu.Unlock()
		return a.did("cut a copy of a timeline in Premiere", answer, nil)
	})
}

func outOfDate(now, was float64) string {
	return fmt.Sprintf("The timeline is %.2f seconds long now, not %.2f, so those times are out of date. Read it again first.", now, was)
}

// takeOut cuts all of these, in lots, and says how many were done. It goes from the end, so that what is still to come out hasn't moved.
func (h *Hub) takeOut(ctx context.Context, at premiere.Place, out []premiere.Range) (done int, err error) {
	for left := out; len(left) > 0; {
		from := max(0, len(left)-premiere.MostRanges)
		if err := h.premiere.Remove(ctx, at, left[from:]); err != nil {
			return done, err
		}
		done += len(left) - from
		left = left[:from]
	}
	return done, nil
}

func round(s float64) float64 { return math.Round(s*100) / 100 }

// ---- What is said

type spoken struct {
	shoots.Line
	unsure bool // cut into, with no telling which words are left
}

// words is what is said on a timeline, in its own time. The same speech is on
// many tracks: the one that knows most is believed, and others fill its gaps.
func words(clips []premiere.Clip, said func(string) []shoots.Line) []spoken {
	type track struct {
		video bool
		n     int
	}
	known, on := map[string][]shoots.Line{}, map[track][]spoken{}
	for _, c := range clips {
		if c.Media == "" || retimed(c) {
			continue
		}
		lines, ok := known[c.Media]
		if !ok {
			lines = said(c.Media)
			known[c.Media] = lines
		}
		for _, l := range lines {
			left, unsure, any := l.Between(c.In, c.In+c.End-c.Start)
			if !any {
				continue
			}
			by := c.Start - c.In
			left.Start, left.End = left.Start+by, left.End+by
			for i := range left.Words {
				left.Words[i].Start, left.Words[i].End = left.Words[i].Start+by, left.Words[i].End+by
			}
			k := track{c.Video, c.Track}
			on[k] = append(on[k], spoken{left, unsure})
		}
	}
	tracks := [][]spoken{}
	for _, t := range on {
		tracks = append(tracks, t)
	}
	// Best first: words with times of their own, then the presenter's script,
	// then what a computer made out. Of two alike, the one with the most lines
	worth := func(t []spoken) int {
		n := len(t)
		for _, l := range t {
			switch {
			case l.Heard:
			case len(l.Words) > 0:
				n += 1 << 20
			default:
				n += 1 << 10
			}
		}
		return n
	}
	slices.SortFunc(tracks, func(a, b []spoken) int { return worth(b) - worth(a) })
	out := []spoken{}
	for _, t := range tracks {
		before := out
		for _, l := range t {
			if !slices.ContainsFunc(before, func(o spoken) bool {
				return min(o.End, l.End)-max(o.Start, l.Start) > 0.3*min(o.End-o.Start, l.End-l.Start)
			}) {
				out = append(out, l)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b spoken) int { return cmp.Compare(a.Start, b.Start) })
	return out
}

const linesAtOnce = 300

func (h *Hub) premiereWords(ctx context.Context, args struct {
	Timeline string  `json:"timeline"`
	From     float64 `json:"from"`
}) (any, error) {
	if args.Timeline == "" {
		return nil, mcp.Refusal("Say which timeline.")
	}
	all, err := h.spokenOn(ctx, args.Timeline)
	if err != nil {
		return nil, premiereSays(err)
	}
	h.readTimeline(args.Timeline)
	if len(all) == 0 {
		return nil, mcp.Refusal("Nothing is known of what is said here. Use premiere_listen on the sound track with the voice, then read this again.")
	}
	out := object{"lines": []object{}}
	list := []object{}
	for _, l := range all {
		if l.Start < args.From {
			continue
		}
		if len(list) == linesAtOnce {
			out["next"] = l.Start
			break
		}
		v := object{"start": l.Start, "end": l.End, "text": l.Text}
		if l.Note != "" {
			v["marked"] = l.Note
		}
		if l.Heard {
			v["heard"] = true
		}
		if l.unsure {
			v["part"] = "cut into: not all of these words are left"
		}
		list = append(list, v)
	}
	out["lines"] = list
	return out, nil
}

// said is what is said in a file: from PiPrompter's notes, or as it was heard.
func (h *Hub) said(media string) []shoots.Line {
	if lines := shoots.Said(media); len(lines) > 0 {
		return lines
	}
	lines, _ := h.hearing.Heard(media)
	return lines
}

// hears is how to start PiPrompter's own program for listening to a file. One
// from before it could would open its window.
func (h *Hub) hears(ctx context.Context) ([]string, error) {
	app, _ := find(h.Apps(ctx), "piprompter")
	switch {
	case !app.Installed || len(app.Launch) == 0:
		return nil, mcp.Refusal("Listening needs PiPrompter on this computer.")
	case app.Provides["hear.file"] == nil:
		return nil, mcp.Refusal("This PiPrompter is too old to listen to a file. Ask the person to update it.")
	}
	return append(slices.Clone(app.Launch), "-m", "autocue.hear"), nil
}

// measures is the folder with ffprobe that came with PiPrompter, for how long a file is.
func (h *Hub) measures(ctx context.Context) string {
	app, _ := find(h.Apps(ctx), "piprompter")
	if !app.Installed || len(app.Launch) == 0 {
		return ""
	}
	beside := filepath.Dir(app.Launch[0])
	for _, dir := range []string{"_internal/tools", "../Frameworks/tools", "../Resources/tools"} {
		for _, name := range []string{"ffprobe.exe", "ffprobe"} {
			if st, err := os.Stat(filepath.Join(beside, dir, name)); err == nil && st.Mode().IsRegular() {
				return filepath.Join(beside, dir)
			}
		}
	}
	return ""
}

const listenFor = 20 * time.Second // how long one call holds on

func (a asker) premiereListen(ctx context.Context, args struct {
	Timeline string `json:"timeline"`
	Track    *int   `json:"track"`
}) (any, error) {
	if args.Timeline == "" || args.Track == nil || *args.Track < 0 {
		return nil, mcp.Refusal("Say which timeline, and which of its sound tracks.")
	}
	clips, err := a.clipsInside(ctx, args.Timeline)
	if err != nil {
		return nil, premiereSays(err)
	}
	files := []string{}
	for _, c := range clips {
		if !c.Video && c.outer == *args.Track && c.Media != "" && !slices.Contains(files, c.Media) {
			files = append(files, c.Media)
		}
	}
	if len(files) == 0 {
		return nil, mcp.Refusal("There are no sound files on that track.")
	}
	wrong := []object{}
	late := time.After(listenFor)
	for i, file := range files {
		for tried := false; ; tried = true {
			if said := a.hearing.Wrong(file); said != "" {
				wrong = append(wrong, object{"file": filepath.Base(file), "problem": said})
				break
			}
			if _, ok := a.hearing.Heard(file); ok || tried || len(shoots.Said(file)) > 0 {
				break
			}
			program, err := a.hears(ctx)
			if err != nil {
				return nil, err
			}
			done, err := a.hearing.Listen(program, file)
			if errors.Is(err, shoots.ErrHearing) {
				return nil, mcp.Refusal("It's still listening to another file. Try again in a minute.")
			} else if err != nil {
				wrong = append(wrong, object{"file": filepath.Base(file), "problem": err.Error()})
				break
			}
			select {
			case <-done:
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-late:
				_, part := a.hearing.Now()
				return object{"state": "listening", "file": filepath.Base(file), "percent": math.Round(part * 100), "files_after_it": len(files) - i - 1,
					"next": "Call this again to go on."}, nil
			}
		}
	}
	out := object{"state": "done", "files": len(files) - len(wrong), "next": "Read premiere_words."}
	if len(wrong) > 0 {
		out["not_heard"] = wrong
	}
	return out, nil
}

// ---- Subtitles

const (
	cueLetters    = 84 // two lines of 42
	designLetters = 42 // in a template: most have room for one line
	mostDesigned  = 150
	cueGap        = 0.7 // a silence this long ends one
	cueStays      = 0.25
)

type cue struct {
	start, end float64
	text       string
}

// cues makes subtitles of lines, by the word where the times of words are known
// and otherwise by sharing the line's time out by length.
func cues(lines []shoots.Line, most int) []cue {
	out := []cue{}
	for _, l := range lines {
		ws, n, stays := l.Words, len(out), cueStays
		if len(ws) == 0 {
			stays = 0 // its end is where the line's time ends, not where a word does
			said := strings.Fields(l.Text)
			letters := 0
			for _, w := range said {
				letters += len([]rune(w)) + 1
			}
			at := l.Start
			for _, w := range said {
				long := (l.End - l.Start) * float64(len([]rune(w))+1) / float64(letters)
				ws = append(ws, shoots.Word{Text: w, Start: at, End: at + long})
				at += long
			}
		}
		now := cue{}
		for _, w := range ws {
			if now.text != "" && (w.Start-now.end > cueGap || len([]rune(now.text))+1+len([]rune(w.Text)) > most) {
				out, now = append(out, now), cue{}
			}
			if now.text == "" {
				now = cue{w.Start, w.End, w.Text}
			} else {
				now.end, now.text = w.End, now.text+" "+w.Text
			}
		}
		if now.text != "" {
			out = append(out, now)
		}
		for i := range out[n:] {
			out[n+i].end += stays
		}
	}
	slices.SortStableFunc(out, func(a, b cue) int { return cmp.Compare(a.start, b.start) })
	for i := range out {
		if i+1 < len(out) {
			out[i].end = min(out[i].end, out[i+1].start)
		}
	}
	return slices.DeleteFunc(out, func(c cue) bool { return c.end-c.start < shortest })
}

var ums = []string{"um", "uh", "er", "erm", "ah", "mm", "hmm", "uhm"} // PiPrompter's subtitles.py has the same

// withoutUms is a line as it is read: nobody wants a subtitle that says um. Its other words keep their times.
func withoutUms(l shoots.Line) shoots.Line {
	um := func(w string) bool {
		return slices.Contains(ums, strings.ToLower(strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })))
	}
	l.Words = slices.DeleteFunc(slices.Clone(l.Words), func(w shoots.Word) bool { return um(w.Text) })
	l.Text = strings.Join(slices.DeleteFunc(strings.Fields(l.Text), um), " ")
	return l
}

// designed puts subtitles on as graphics, in one of the templates, on one track above everything. Each comes in at the
// template's own length and is then cut to its own, so they go on in order.
func (a asker) designed(ctx context.Context, at premiere.Place, t premiere.Timeline, design premiere.Template, list []cue) (any, error) {
	const what = "add subtitles in Premiere"
	clips, video, _, err := a.premiere.Clips(ctx, t.ID)
	if err != nil {
		return nil, premiereSays(err)
	}
	track := above(clips, 0, math.Inf(1))
	if track >= video {
		if err := a.premiere.AddTrack(ctx, at, true); err != nil {
			return a.did(what, nil, premiereSays(err))
		}
	}
	unsure, put := 0, 0
	for _, c := range list {
		if c.start >= t.Length {
			break
		}
		got, err := a.premiere.Title(ctx, at, design.Name, []string{c.text}, track, c.start, min(c.end, t.Length)-c.start)
		if err != nil {
			return a.did(what, nil, mcp.Refusal(fmt.Sprintf("The first %d were added, then it stopped at %s. %s Ask the person to delete what is on video track %d before trying again.", put, clock(c.start), sentence(premiereSays(err)), track+1)))
		}
		put++
		if !got.Worded() || got.Length.Status != "verified" {
			unsure++
		}
	}
	out := object{"timeline": t.ID, "subtitles": put, "template": design.Name, "video_track": track, "next": "Look at a few with premiere_look: long ones may not fit the design."}
	if unsure > 0 {
		out["check"] = fmt.Sprintf("Premiere can't confirm the words or the length of %d of them. Ask the person to look.", unsure)
	}
	a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Subtitles, note: "In the “" + short(design.Name, 40) + "” design", what: fmt.Sprintf("Subtitles, %d lines", put), changed: true}, nil)
	return a.did(what, out, nil)
}

func srt(list []cue) string {
	stamp := func(s float64) string {
		ms := int64(math.Round(s * 1000))
		return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
	}
	var b strings.Builder
	for i, c := range list {
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(c.start), stamp(c.end), c.text)
	}
	return b.String()
}

func (a asker) premiereSubtitles(ctx context.Context, args struct {
	Timeline string `json:"timeline"`
	Look     string `json:"look"`
	Again    bool   `json:"again"`
	Lines    []struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Text  string  `json:"text"`
	} `json:"lines"`
}) (any, error) {
	design := premiere.Template{}
	if args.Look != "" {
		var err error
		if design, err = a.template(ctx, args.Look); err != nil {
			return nil, err
		}
	}
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		mine := func(c workCopy) bool { return c.ai == a.who.ID && c.project == at.Project && c.timeline == t.ID }
		a.copiesMu.Lock()
		done := slices.ContainsFunc(a.copies, func(c workCopy) bool { return mine(c) && c.subtitled })
		a.copiesMu.Unlock()
		if done && !args.Again {
			return nil, mcp.Refusal("Subtitles were already added to this timeline, or at least tried. They come in with an edit from Studio, on each part, and show through in the whole video. Ask the person to delete any subtitle track there is in Premiere, on the parts too if this is the whole video, then pass again.")
		}
		lines := []shoots.Line{}
		for _, l := range args.Lines {
			said := strings.Join(strings.Fields(strings.ReplaceAll(l.Text, "-->", " ")), " ")
			if l.Start < 0 || l.End <= l.Start || said == "" {
				return nil, mcp.Refusal("Each line needs words, and has to end after it starts.")
			}
			lines = append(lines, shoots.Line{Text: said, Start: l.Start, End: l.End})
		}
		if len(lines) == 0 {
			all, err := a.spokenOn(ctx, t.ID)
			if err != nil {
				return nil, premiereSays(err)
			}
			unsure := 0
			for _, l := range all {
				if l.unsure {
					unsure++
				}
				if said := withoutUms(l.Line); said.Text != "" {
					lines = append(lines, said)
				}
			}
			switch {
			case len(lines) == 0:
				return nil, mcp.Refusal("Nothing is known of what is said here. Use premiere_listen first, or pass the words as lines.")
			case unsure > 0:
				return nil, mcp.Refusal(fmt.Sprintf("%d of the lines are cut into, and it isn't known which of their words are left. Nothing was added. Read premiere_words, ask the person what is said in the ones marked part, and pass all the lines.", unsure))
			}
		}
		if design.Name != "" && len(cues(lines, designLetters)) > mostDesigned {
			return nil, mcp.Refusal(fmt.Sprintf("That's too many for a template: %d at most. Leave look out, and the person can choose a look in Premiere.", mostDesigned))
		}
		a.copiesMu.Lock() // before it is tried: one that failed may still have added them
		a.copies[slices.IndexFunc(a.copies, mine)].subtitled = true
		a.copiesMu.Unlock()
		if design.Name != "" {
			return a.designed(ctx, at, t, design, cues(lines, designLetters))
		}
		file, count, sure, err := a.premiere.Subtitles(ctx, at, srt(cues(lines, cueLetters)), subtitlesFolder(at.Project))
		if err != nil {
			return a.did("add subtitles in Premiere", nil, premiereSays(err))
		}
		out := object{"timeline": t.ID, "subtitles": count, "file": file, "next": "They have Premiere's plain look. The person can choose another in Premiere: click one, and its look is under Properties, with a style for the whole track. Or, on a new copy, pass look for a graphics template."}
		if !sure {
			out["check"] = "Premiere can't confirm that they are on the timeline. Ask the person to look, above the pictures. If there's no subtitle track, the CC button at the top of the timeline may be hiding it."
		}
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Subtitles, note: "From what’s said in the cut", what: fmt.Sprintf("Subtitles, %d lines", count), changed: true}, nil)
		return a.did("add subtitles in Premiere", out, nil)
	})
}

// ---- Titles and sound

var designs = map[string]string{"": "Basic Title", "title": "Basic Title", "name": "Basic Lower Third"}

// above is the lowest video track with nothing on it, or over it, all that time.
func above(clips []premiere.Clip, from, to float64) int {
	track := 0
	for _, c := range clips {
		if c.Video && c.Start < to && c.End > from {
			track = max(track, c.Track+1)
		}
	}
	return track
}

func (a asker) premiereTitle(ctx context.Context, args struct {
	Timeline string  `json:"timeline"`
	Text     string  `json:"text"`
	Second   string  `json:"second"`
	Design   string  `json:"design"`
	At       float64 `json:"at"`
	Seconds  float64 `json:"seconds"`
}) (any, error) {
	design, ok := designs[args.Design]
	long := cmp.Or(args.Seconds, 5)
	lines := []string{strings.TrimSpace(args.Text)}
	if args.Second = strings.TrimSpace(args.Second); args.Second != "" {
		lines = append(lines, args.Second)
	}
	switch {
	case !ok:
		return nil, mcp.Refusal("The design is title or name.")
	case lines[0] == "" || len(lines[0])+len(args.Second) > 400:
		return nil, mcp.Refusal("A title needs a few words.")
	case args.Second != "" && args.Design != "name":
		return nil, mcp.Refusal("Only a name title has a second line.")
	case args.At < 0 || long < 0.5 || long > 600:
		return nil, mcp.Refusal("A title stays on for between half a second and ten minutes.")
	}
	return a.graphic(ctx, args.Timeline, design, lines, args.At, long)
}

// graphic puts a template with words in it on the AI's own copy, where it covers nothing.
func (a asker) graphic(ctx context.Context, timeline, template string, lines []string, from, long float64) (any, error) {
	return a.change(ctx, timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		if from >= t.Length {
			return nil, mcp.Refusal("That's after the end of the timeline.")
		}
		long := min(long, t.Length-from)
		track := 0
		for added := false; ; added = true {
			clips, video, _, err := a.premiere.Clips(ctx, t.ID)
			if err != nil {
				return nil, premiereSays(err)
			}
			// Nothing is ever put where a picture is: it would be cut away. Nor before one: a template
			// goes in at its own length, which isn't known here, and is only then made as long as asked.
			if track = above(clips, from, t.Length); track < video {
				break
			}
			if added {
				return nil, mcp.Refusal("There's no free track above the pictures. Ask the person to add one at the top.")
			}
			if err := a.premiere.AddTrack(ctx, at, true); err != nil {
				return nil, premiereSays(err)
			}
		}
		got, err := a.premiere.Title(ctx, at, template, lines, track, from, long)
		if err != nil {
			return a.did("add a graphic in Premiere", nil, premiereSays(err))
		}
		out := object{"timeline": t.ID, "at": round(from), "seconds": round(long), "video_track": track, "track": premiere.Label(true, track)}
		check := []string{}
		if !got.Worded() {
			check = append(check, "Premiere can't confirm the words in it.")
		}
		if got.Length.Status != "verified" {
			check = append(check, "Premiere can't confirm how long it stays.")
		}
		if n := len(got.Left); n > 0 {
			check = append(check, fmt.Sprintf("The template's example words are still in %d of its places, such as “%s”.", n, got.Left[0].Example))
		}
		if len(check) > 0 {
			out["check"] = strings.Join(append(check, "Ask the person to look at it."), " ")
		}
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Graphics, what: "“" + short(lines[0], 60) + "” at " + clock(from), changed: true}, nil)
		return a.did("add a graphic in Premiere", out, nil)
	})
}

// mostTemplates is how many are shown in one answer.
const mostTemplates = 60

func (h *Hub) premiereTemplates(ctx context.Context, args struct {
	Find string `json:"find"`
}) (any, error) {
	all, err := h.premiere.Templates(ctx)
	if err != nil {
		return nil, premiereSays(err)
	}
	find, list, found := strings.ToLower(strings.TrimSpace(args.Find)), []object{}, 0
	for _, t := range all {
		if !strings.Contains(strings.ToLower(t.Group+"/"+t.Name), find) {
			continue
		}
		if found++; found > mostTemplates {
			continue
		}
		places := []object{}
		for _, f := range t.Fields {
			places = append(places, object{"label": f.Label, "example": f.Example})
		}
		list = append(list, object{"template": t.Name, "group": t.Group, "lines": places})
	}
	out := object{"templates": list, "found": found}
	if found > mostTemplates {
		out["next"] = fmt.Sprintf("Only the first %d are here. Pass a word as find.", mostTemplates)
	}
	return out, nil
}

func (a asker) premiereTemplate(ctx context.Context, args struct {
	Timeline string   `json:"timeline"`
	Template string   `json:"template"`
	Lines    []string `json:"lines"`
	At       float64  `json:"at"`
	Seconds  float64  `json:"seconds"`
}) (any, error) {
	long := cmp.Or(args.Seconds, 5)
	if args.At < 0 || long < 0.5 || long > 600 {
		return nil, mcp.Refusal("A graphic stays on for between half a second and ten minutes.")
	}
	t, err := a.template(ctx, args.Template)
	switch {
	case err != nil:
		return nil, err
	case len(args.Lines) == 0:
		return nil, mcp.Refusal("Say what to write in it.")
	case len(args.Lines) > len(t.Fields):
		return nil, mcp.Refusal(fmt.Sprintf("Too many lines: that template has room for %d.", len(t.Fields)))
	}
	return a.graphic(ctx, args.Timeline, t.Name, args.Lines, args.At, long)
}

// template finds one by its name.
func (h *Hub) template(ctx context.Context, name string) (premiere.Template, error) {
	all, err := h.premiere.Templates(ctx)
	if err != nil {
		return premiere.Template{}, premiereSays(err)
	}
	i := slices.IndexFunc(all, func(t premiere.Template) bool { return strings.EqualFold(t.Name, strings.TrimSpace(name)) })
	if i < 0 {
		return premiere.Template{}, mcp.Refusal("There's no template of that name. The names are in premiere_templates.")
	}
	return all[i], nil
}

func (a asker) premiereSound(ctx context.Context, args struct {
	Timeline string   `json:"timeline"`
	Track    *int     `json:"track"`
	Clip     string   `json:"clip"`
	FadeIn   float64  `json:"fade_in"`
	FadeOut  float64  `json:"fade_out"`
	DB       *float64 `json:"db"`
	Heard    *bool    `json:"heard"`
}) (any, error) {
	if args.Clip != "" {
		if args.Track != nil || args.Heard != nil {
			return nil, mcp.Refusal("Give a clip or a track, not both.")
		}
		return a.oneSound(ctx, args.Timeline, args.Clip, args.DB, args.FadeIn, args.FadeOut)
	}
	switch {
	case args.FadeIn != 0 || args.FadeOut != 0:
		return nil, mcp.Refusal("Fades are for one clip. Say which.")
	case args.Track == nil || *args.Track < 0:
		return nil, mcp.Refusal("Say which sound track.")
	case args.DB == nil && args.Heard == nil:
		return nil, mcp.Refusal("Say how loud, or whether it is heard.")
	case args.DB != nil && (*args.DB < -60 || *args.DB > 12):
		return nil, mcp.Refusal("The level goes from -60 to 12 decibels.")
	}
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		clips, _, audio, err := a.premiere.Clips(ctx, t.ID)
		if err != nil {
			return nil, premiereSays(err)
		}
		if *args.Track >= audio {
			return nil, mcp.Refusal("There's no sound track with that index.")
		}
		const what = "change the sound of a copy in Premiere"
		out := object{"timeline": t.ID, "track": *args.Track}
		if args.DB != nil {
			set := 0
			for _, c := range clips {
				if c.Video || c.Track != *args.Track {
					continue
				}
				if err := a.premiere.Level(ctx, at, c.ID, *args.DB); err != nil {
					return a.did(what, nil, mcp.Refusal(fmt.Sprintf("%d clips were set, then it stopped. %s", set, sentence(premiereSays(err)))))
				}
				set++
			}
			out["clips"], out["db"] = set, *args.DB
		}
		if args.Heard != nil {
			if err := a.premiere.Mute(ctx, at, *args.Track, !*args.Heard); err != nil {
				return a.did(what, nil, premiereSays(err))
			}
			out["heard"] = *args.Heard
		}
		done := fmt.Sprintf("Sound track %d", *args.Track+1)
		if args.DB != nil {
			done += fmt.Sprintf(", %+g decibels", *args.DB)
		}
		if args.Heard != nil && !*args.Heard {
			done += ", switched off"
		} else if args.Heard != nil {
			done += ", switched on"
		}
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Sound, what: done, changed: true}, nil)
		return a.did(what, out, nil)
	})
}

// ---- After a failure

func (a asker) premiereCarryOn(ctx context.Context) (any, error) {
	locked := func(ctx context.Context) (premiere.Lock, error) {
		l, err := a.premiere.Locked(ctx)
		if err == nil && !l.On {
			return l, mcp.Refusal("Editing isn't locked. Carry on.")
		}
		return l, premiereSays(err)
	}
	was, err := locked(ctx)
	if err != nil {
		return nil, err
	}
	failed := faultSays(a.premiere.Fault())
	return a.wait("premiere carry on "+was.Revision, "carry on editing in Premiere after a change that failed",
		"Look at the timeline in Premiere first: the change may be half done. Yes undoes nothing.", func(ctx context.Context) (any, error) {
			if !a.premiere.On() {
				return nil, mcp.Refusal("Premiere has been switched off in Studio.")
			}
			now, err := locked(ctx)
			if err != nil {
				return nil, err
			}
			if now.Revision != was.Revision {
				return nil, mcp.Refusal("Something else has failed since that was asked. Look again, then ask again.")
			}
			if err := a.premiere.Unlock(ctx, now); err != nil {
				return nil, premiereSays(err)
			}
			return object{"unlocked": true, "what_failed": failed, "next": "Look at the timeline before changing anything."}, nil
		})
}
