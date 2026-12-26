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
		rows := bufio.NewScanner(bytes.NewReader(contents(file)))
		rows.Buffer(nil, mostWords)
		for rows.Scan() {
			var t struct {
				Master     string   `json:"master"`
				At         *float64 `json:"masterAt"`
				Lead       float64  `json:"audioLead"`
				Rating     string   `json:"rating"`
				FalseStart bool     `json:"falseStart"`
				Words      [][]any  `json:"words"`
			}
			if json.Unmarshal(rows.Bytes(), &t) != nil || t.At == nil || t.Master == "" || !strings.EqualFold(filepath.Base(filepath.FromSlash(t.Master)), run) {
				continue
			}
			line := Line{Note: t.Rating}
			if t.FalseStart {
				line.Note = "false start"
			}
			for _, w := range t.Words {
				if len(w) != 3 {
					continue
				}
				text, ok := w[0].(string)
				from, ok2 := w[1].(float64)
				to, ok3 := w[2].(float64)
				if ok && ok2 && ok3 && strings.TrimSpace(text) != "" {
					began := *t.At + t.Lead
					line.Words = append(line.Words, Word{strings.TrimSpace(text), began + from/1000, began + max(from, to)/1000})
				}
			}
			if len(line.Words) > 0 {
				out = append(out, line.of(line.Words))
			}
		}
	}
	slices.SortStableFunc(out, byStart)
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
