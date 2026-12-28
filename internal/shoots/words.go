package shoots

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Word is one word, in seconds from the start of the file it is heard in.
type Word struct {
	Text       string
	Start, End float64
}

// Line is one go at a line of the script, or a stretch of free speech.
type Line struct {
	Text       string
	Start, End float64
	Words      []Word // empty if only the whole line's time is known
	Heard      bool   // made out by a computer, with no script to go by
	Note       string // "good" or "bad", as the presenter marked it, or "false start"
}

const mostWords = 32 << 20

// Said is what PiPrompter heard in one file of a shoot, on that file's own
// time. It is empty if the file is in no shoot, or nothing is known of it.
func Said(media string) []Line {
	root := filepath.Dir(media)
	for range 6 {
		if _, err := os.Stat(filepath.Join(root, "shoot.json")); err == nil {
			misc := miscIn(root)
			if lines := inRun(filepath.Join(misc, "Session"), filepath.Base(media)); len(lines) > 0 {
				return lines
			}
			return inClip(filepath.Join(misc, "Subtitles"), media)
		}
		root = filepath.Dir(root)
	}
	return nil
}

// miscIn is where PiPrompter puts what isn't footage, sound or timelines.
func miscIn(root string) string {
	list, _ := os.ReadDir(root)
	for _, d := range list {
		if d.IsDir() && slices.Contains([]string{"misc", "other", "data"}, strings.ToLower(d.Name())) {
			return filepath.Join(root, d.Name())
		}
	}
	return root
}

func contents(path string) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, mostWords+1))
	if err != nil || len(data) > mostWords {
		return nil
	}
	return data
}

// inRun reads the lines of the prompter's own long recording, word by word.
// The edit gives a recording other names, one for each version of its sound.
func inRun(session, name string) []Line {
	run := name
	var called map[string]map[string]string
	if json.Unmarshal(contents(filepath.Join(session, "sound files.json")), &called) == nil {
		for own, versions := range called {
			for _, v := range versions {
				if strings.EqualFold(v, name) {
					run = own
				}
			}
		}
	}
	run = strings.TrimPrefix(strings.TrimPrefix(run, "clean_"), "enhanced_")
	files, _ := filepath.Glob(filepath.Join(globbed(session), "lines_*.jsonl"))
	out := []Line{}
	for _, file := range files {
		out = append(out, inLog(contents(file), run)...)
	}
	slices.SortStableFunc(out, byStart)
	return out
}

// take is a line of PiPrompter's log: one go at a sentence.
type take struct {
	ID         int      `json:"id"`
	Done       float64  `json:"at"` // when it was over, by the clock
	Long       float64  `json:"duration"`
	Sentence   *int     `json:"sentence"`
	Text       string   `json:"text"` // as the script has it
	Master     string   `json:"master"`
	At         *float64 `json:"masterAt"`
	Lead       float64  `json:"audioLead"`
	Rating     string   `json:"rating"`
	FalseStart bool     `json:"falseStart"`
	ByHand     bool     `json:"byHand"`
	Words      [][]any  `json:"words"`

	began float64
	line  Line
}

func inLog(log []byte, run string) []Line {
	takes := []take{}
	rows := bufio.NewScanner(bytes.NewReader(log))
	rows.Buffer(nil, mostWords)
	for rows.Scan() {
		var t take
		if json.Unmarshal(rows.Bytes(), &t) == nil {
			takes = append(takes, t)
		}
	}
	// A very short line can have been left without its place in the recording. The lines around it say what the clock was
	// when the recording began.
	for i := range takes {
		t := &takes[i]
		if t.began = -1; t.At != nil {
			t.began = *t.At + t.Lead
			continue
		}
		best := -1
		for j, o := range takes {
			if o.At != nil && o.Master != "" && !o.ByHand && o.Done > 0 && o.Long > 0 && (best < 0 || math.Abs(o.Done-t.Done) < math.Abs(takes[best].Done-t.Done)) {
				best = j
			}
		}
		if best >= 0 && t.Master == "" && t.Done > 0 && t.Long > 0 && math.Abs(takes[best].Done-t.Done) < 60 {
			o := takes[best]
			t.Master, t.began = o.Master, t.Done-t.Long-(o.Done-o.Long-*o.At-o.Lead)
		}
	}
	kept := []take{}
	for _, t := range takes {
		if t.Master == "" || t.At == nil && t.began < 0 || !strings.EqualFold(filepath.Base(filepath.FromSlash(t.Master)), run) {
			continue
		}
		t.line.Note = t.Rating
		if t.FalseStart {
			t.line.Note = "false start"
		}
		words := []Word{}
		for _, w := range t.Words {
			if len(w) != 3 {
				continue
			}
			text, ok := w[0].(string)
			from, ok2 := w[1].(float64)
			to, ok3 := w[2].(float64)
			if ok && ok2 && ok3 && strings.TrimSpace(text) != "" {
				words = append(words, Word{strings.TrimSpace(text), t.began + from/1000, t.began + max(from, to)/1000})
			}
		}
		if len(words) == 0 {
			continue
		}
		t.line = t.line.of(spelt(t.Text, words, t.FalseStart))
		// One that was cut again by hand is the same words in the same place: the newest is right
		kept = slices.DeleteFunc(kept, func(o take) bool {
			return o.Sentence != nil && t.Sentence != nil && *o.Sentence == *t.Sentence &&
				min(o.line.End, t.line.End)-max(o.line.Start, t.line.Start) > 0.5*min(o.line.End-o.line.Start, t.line.End-t.line.Start)
		})
		kept = append(kept, t)
	}
	out := []Line{}
	for _, t := range kept {
		out = append(out, t.line)
	}
	return out
}

func globbed(path string) string {
	return strings.NewReplacer("[", "?", "*", "?").Replace(path)
}

func byStart(a, b Line) int {
	switch {
	case a.Start < b.Start:
		return -1
	case a.Start > b.Start:
		return 1
	}
	return 0
}

// of is the line with only these of its words.
func (l Line) of(words []Word) Line {
	said := make([]string, len(words))
	for i, w := range words {
		said[i] = w.Text
	}
	l.Words, l.Text, l.Start, l.End = words, strings.Join(said, " "), words[0].Start, words[len(words)-1].End
	return l
}

// inClip reads the subtitles PiPrompter makes for each camera's clip. Two
// cameras can have clips of one name: then it can't be told whose they are.
func inClip(folder, media string) []Line {
	stem := strings.TrimSuffix(filepath.Base(media), filepath.Ext(media))
	if two, _ := filepath.Glob(filepath.Join(globbed(folder), globbed(stem)+" camera *.srt")); len(two) > 0 {
		return nil
	}
	return SRT(string(contents(filepath.Join(folder, stem+".srt"))))
}

// SRT reads subtitles.
func SRT(text string) []Line {
	out := []Line{}
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	for _, block := range strings.Split(text, "\n\n") {
		rows := strings.Split(strings.Trim(block, "\n"), "\n")
		at := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "-->") })
		if at < 0 {
			continue
		}
		from, to, _ := strings.Cut(rows[at], "-->")
		start, ok := clock(from)
		end, ok2 := clock(to)
		said := strings.Join(strings.Fields(strings.Join(rows[at+1:], " ")), " ")
		if ok && ok2 && end > start && said != "" {
			out = append(out, Line{Text: said, Start: start, End: end})
		}
	}
	slices.SortStableFunc(out, byStart)
	return out
}

func clock(s string) (float64, bool) {
	s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
	total := 0.0
	parts := strings.Split(strings.Replace(s, ",", ".", 1), ":")
	for _, p := range parts {
		n, err := strconv.ParseFloat(p, 64)
		if err != nil || n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return 0, false
		}
		total = total*60 + n
	}
	return total, len(parts) == 3
}

// Between is what is left of a line in a piece of the file, and whether some of
// it is cut off without it being known which words. It is false if nothing is.
func (l Line) Between(from, to float64) (left Line, unsure, any bool) {
	if len(l.Words) > 0 {
		words := []Word{}
		for _, w := range l.Words {
			if mid := (w.Start + w.End) / 2; mid >= from && mid < to {
				words = append(words, w)
			}
		}
		if len(words) == 0 {
			return l, false, false
		}
		left = l.of(words)
		left.Start, left.End = max(left.Start, from), min(left.End, to)
		return left, false, true
	}
	start, end := max(l.Start, from), min(l.End, to)
	if end-start < 0.2 {
		return l, false, false
	}
	unsure = start-l.Start > 0.2 || l.End-end > 0.2
	l.Start, l.End = start, end
	return l, unsure, true
}
