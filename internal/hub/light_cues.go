package hub

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
)

// Light cues for an AI to set before a read, so that it needn't watch the lines and switch the lights by hand. They are the light
// marks a person can write in a script, put before the words they are for.

const (
	longestFade = 60  // seconds, as Multicam has it
	longestCue  = 120 // letters in a mark, as PiPrompter reads them
	oldCue      = 60  // ... before it knew colours and animations
)

var (
	anyMark   = regexp.MustCompile(`(?i)\[[ \t]*(?:(?:camera|language|lights)[ \t]*:[^\[\]\n]*|flash)[ \t]*\]`)
	lightMark = regexp.MustCompile(`(?i)\[[ \t]*(?:lights[ \t]*:[^\[\]\n]*|flash)[ \t]*\][ \t]?`)
	aWord     = regexp.MustCompile(`[\p{L}\p{N}]+(?:['’][\p{L}\p{N}]+)*`)
)

type lightCue struct {
	Before  string   `json:"before"`
	Look    string   `json:"look"`
	Seconds *float64 `json:"seconds"`
	Flash   bool     `json:"flash"`
}

type scriptWord struct {
	at   int
	word string
}

// scriptWords is each word with where it begins. What is in a mark isn't one.
func scriptWords(script string) []scriptWord {
	blank := anyMark.ReplaceAllStringFunc(script, func(m string) string { return strings.Repeat(" ", len(m)) })
	out := []scriptWord{}
	for _, at := range aWord.FindAllStringIndex(blank, -1) {
		out = append(out, scriptWord{at[0], strings.ToLower(strings.ReplaceAll(blank[at[0]:at[1]], "’", "'"))})
	}
	return out
}

// cuePlace is where a mark for these words goes: straight before them, and before any quote or star they open with. With no words
// it is the start of what is read, after a heading. It also says how many places there are.
func cuePlace(script, before string) (int, int) {
	words, want := scriptWords(script), scriptWords(before)
	place := func(at int) int {
		for at > 0 {
			if c := script[at-1]; c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ']' {
				break
			}
			at--
		}
		return at
	}
	if len(want) == 0 {
		for _, w := range words {
			line := script[strings.LastIndexByte(script[:w.at], '\n')+1:]
			if !strings.HasPrefix(line, "#") {
				return place(w.at), 1
			}
		}
		return 0, 0
	}
	at, times := 0, 0
	for i := 0; i+len(want) <= len(words); i++ {
		if slices.EqualFunc(words[i:i+len(want)], want, func(a, b scriptWord) bool { return a.word == b.word }) {
			if times == 0 {
				at = place(words[i].at)
			}
			times++
		}
	}
	return at, times
}

func (a asker) lightCues(ctx context.Context, args struct {
	Filename string     `json:"filename"`
	Cues     []lightCue `json:"cues"`
	Clear    bool       `json:"clear"`
}) (any, error) {
	if len(args.Cues) == 0 && !args.Clear {
		return nil, mcp.Refusal("Say which cues to set, or clear to take them out.")
	}
	var prompter struct {
		Colours []string `json:"colours"`
	}
	if a.app(ctx, thePrompter, "GET", "/light-marks", nil, &prompter) != nil {
		return nil, mcp.Refusal("PiPrompter on " + a.Machine + " can't change the lights during a read: it isn't open, or it is older than 0.38.0. The cues would be shown as words to read, so none were set.")
	}
	read, err := a.toolRead(ctx, scriptArgs{Filename: args.Filename, Source: "saved"})
	if err != nil {
		return nil, err
	}
	script, _ := read.(object)["script"].(string)
	if args.Clear {
		script = lightMark.ReplaceAllString(script, "")
	}
	var lights struct {
		Looks []KnownLook `json:"looks"`
	}
	if slices.ContainsFunc(args.Cues, func(c lightCue) bool { return !c.Flash }) {
		if err := a.app(ctx, cameras, "GET", "/api/lights", nil, &lights); err != nil {
			return nil, err
		}
	}
	saved := func(look string) int {
		i := slices.IndexFunc(lights.Looks, func(l KnownLook) bool { return l.ID == look })
		if i < 0 {
			i = slices.IndexFunc(lights.Looks, func(l KnownLook) bool { return strings.EqualFold(l.Name, look) })
		}
		return i
	}
	if err := a.sayable(ctx, args.Cues, saved); err != nil {
		return nil, err
	}
	type placed struct {
		at   int
		mark string
	}
	marks := []placed{}
	for _, c := range args.Cues {
		mark := "[flash]"
		if c.Flash == (c.Look != "") || c.Flash && c.Seconds != nil {
			return nil, mcp.Refusal("Each cue is a look, a colour or an animation, with seconds if it should fade in, or a flash.")
		}
		if !c.Flash {
			name := strings.Join(strings.Fields(c.Look), " ")
			if i := saved(name); i >= 0 {
				name = lights.Looks[i].Name
			}
			if strings.ContainsAny(name, "[]\n") {
				return nil, mcp.Refusal(fmt.Sprintf("The look “%s” has a bracket in its name, which a cue can't have. Rename it with change_setup. Nothing was changed.", short(name, 60)))
			}
			mark = "[lights: " + name + "]"
			if c.Seconds != nil && *c.Seconds != 0 {
				if *c.Seconds < 0 || *c.Seconds > longestFade {
					return nil, mcp.Refusal("A look can take up to 60 seconds to come. Nothing was changed.")
				}
				mark = "[lights: " + name + ", " + strconv.FormatFloat(*c.Seconds, 'f', -1, 64) + " seconds]"
			}
		}
		if prompter.Colours == nil && len([]rune(mark)) > oldCue {
			return nil, mcp.Refusal(fmt.Sprintf("“%s” is too long a cue for this PiPrompter, which would show it as words to read. Update it, or say it shorter. Nothing was changed.", short(mark, 60)))
		}
		at, times := cuePlace(script, c.Before)
		switch {
		case times == 0:
			return nil, mcp.Refusal(fmt.Sprintf("“%s” isn't in the script. Give the words as read_script has them. Nothing was changed.", short(c.Before, 80)))
		case times > 1:
			return nil, mcp.Refusal(fmt.Sprintf("“%s” is in the script %d times. Give more of the words that follow. Nothing was changed.", short(c.Before, 80), times))
		}
		marks = append(marks, placed{at, mark})
	}
	slices.SortStableFunc(marks, func(a, b placed) int { return a.at - b.at })
	var out strings.Builder
	from := 0
	for _, m := range marks {
		out.WriteString(script[from:m.at] + m.mark + " ")
		from = m.at
	}
	out.WriteString(script[from:])
	var got scriptChanged
	if err := a.assistDo(ctx, "edit_script", object{"filename": args.Filename, "text": out.String()}, &got); err != nil {
		return a.did("Set light cues in a script", nil, err)
	}
	a.scriptMoved(args.Filename, projects.Script{Title: got.Title, Filename: got.Filename, Source: got.Source})
	said := object{"filename": got.Filename, "cues": cuesIn(out.String()), "next": "They come by themselves as the words are read, and again when a line is read again. You needn't watch."}
	if got.Before != "" {
		said["undo"] = scriptUndo(got.Before, got.Filename, "")
	}
	return a.did("Set light cues in a script", said, nil)
}

// sayable asks Multicam about the cues that aren't a saved look: a colour, an animation, and on which lights.
func (a asker) sayable(ctx context.Context, cues []lightCue, saved func(string) int) error {
	names := []string{}
	for _, c := range cues {
		if name := strings.Join(strings.Fields(c.Look), " "); !c.Flash && name != "" && saved(name) < 0 {
			if len([]rune(name)) > longestCue-20 || strings.ContainsAny(name, "[]") {
				return mcp.Refusal(fmt.Sprintf("“%s” is too long for a cue, or has a bracket in it. Nothing was changed.", short(name, 60)))
			}
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	var said struct {
		Unknown map[string]string `json:"unknown"`
	}
	if a.app(ctx, cameras, "POST", "/api/lights/cue/check", object{"names": names}, &said) != nil || said.Unknown == nil {
		return mcp.Refusal(fmt.Sprintf("There is no saved look “%s”, and this Multicam only takes saved looks in a script. Set the lights that way with set_lights, or animate_lights, and save it with save_setup first. Nothing was changed.", short(names[0], 60)))
	}
	for _, name := range names {
		if why := said.Unknown[name]; why != "" {
			return mcp.Refusal(short(why, 200) + ". Nothing was changed.")
		}
	}
	return nil
}

// cuesIn is every light cue a script has, with the words it comes at.
func cuesIn(script string) []object {
	out, words := []object{}, scriptWords(script)
	for _, at := range lightMark.FindAllStringIndex(script, -1) {
		after := []string{}
		for _, w := range words {
			if w.at >= at[1] && len(after) < 5 {
				after = append(after, w.word)
			}
		}
		out = append(out, object{"cue": strings.TrimFunc(script[at[0]:at[1]], unicode.IsSpace), "at": strings.Join(after, " ")})
	}
	return out
}
