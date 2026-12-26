package shoots

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/suite"
)

// Subtitles are the .srt files AnySync has made on this machine. It leaves a
// note of each in the shared Studio folder (src/engine/subtitles.js there).
// Only their words can be changed here, never their times.
type Subtitles struct {
	Dir string // the shared Studio folder
}

// Subtitled is the note of one file.
type Subtitled struct {
	ID        string    `json:"-"`
	File      string    `json:"file"`
	Name      string    `json:"name"`     // the shoot's
	Timeline  string    `json:"timeline"` // the one it matches
	Engine    string    `json:"engine"`   // what listened, where there was no script
	Made      time.Time `json:"made"`
	Unsure    [][]any   `json:"unsure"`              // a subtitle's number, then the words in it the engine wasn't sure of
	Corrected bool      `json:"corrected,omitempty"` // the words have been changed since, and the first version kept
}

// Cue is one subtitle in a file.
type Cue struct {
	Number     int      `json:"number"`
	Start, End float64  `json:"-"`
	Text       string   `json:"text"`
	Unsure     []string `json:"unsure,omitempty"`
}

var (
	ErrNoSubtitles = errors.New("there are no subtitles like that, or the file has been moved")
	ErrChanged     = errors.New("the file has changed since it was read")
)

const longestCue = 200

var noteName = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s Subtitles) note(id string) string { return filepath.Join(s.Dir, "subtitles", id+".json") }

func (s Subtitles) find(id string) (Subtitled, []byte, error) {
	var was Subtitled
	if !noteName.MatchString(id) {
		return was, nil, ErrNoSubtitles
	}
	f, err := os.Open(s.note(id))
	if err != nil {
		return was, nil, ErrNoSubtitles
	}
	defer f.Close()
	if suite.ReadJSON(f, &was) != nil || !strings.EqualFold(filepath.Ext(was.File), ".srt") || !filepath.IsAbs(was.File) {
		return was, nil, ErrNoSubtitles
	}
	was.ID = id
	info, err := os.Lstat(was.File)
	if err != nil || !info.Mode().IsRegular() {
		return was, nil, ErrNoSubtitles
	}
	data := contents(was.File)
	if data == nil {
		return was, nil, ErrNoSubtitles
	}
	return was, data, nil
}

// All is every file that is still there, newest first.
func (s Subtitles) All() []Subtitled {
	notes, _ := os.ReadDir(filepath.Join(s.Dir, "subtitles"))
	out := []Subtitled{}
	for _, n := range notes {
		if was, _, err := s.find(strings.TrimSuffix(n.Name(), ".json")); err == nil {
			out = append(out, was)
		}
	}
	slices.SortStableFunc(out, func(a, b Subtitled) int { return b.Made.Compare(a.Made) })
	return out
}

// rowsOf splits a file into its rows, and says where each subtitle's words are.
func rowsOf(data []byte) (rows []string, cues []Cue, words [][2]int) {
	rows = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i := 0; i < len(rows); i++ {
		from, to, ok := strings.Cut(rows[i], "-->")
		if !ok || i == 0 {
			continue
		}
		number, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rows[i-1], "\ufeff")))
		start, ok1 := clock(from)
		end, ok2 := clock(to)
		if err != nil || !ok1 || !ok2 {
			continue
		}
		first := i + 1
		for i+1 < len(rows) && strings.TrimSpace(rows[i+1]) != "" {
			i++
		}
		cues = append(cues, Cue{Number: number, Start: start, End: end, Text: strings.Join(strings.Fields(strings.Join(rows[first:i+1], " ")), " ")})
		words = append(words, [2]int{first, i + 1})
	}
	return rows, cues, words
}

func version(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data))[:12] }

// Read is what a file says, and its version, which a correction has to name.
func (s Subtitles) Read(id string) (Subtitled, []Cue, string, error) {
	was, data, err := s.find(id)
	if err != nil {
		return was, nil, "", err
	}
	_, cues, _ := rowsOf(data)
	for i := range cues {
		for _, u := range was.Unsure {
			if len(u) < 2 || u[0] != float64(cues[i].Number) {
				continue
			}
			for _, w := range u[1:] {
				if word, ok := w.(string); ok {
					cues[i].Unsure = append(cues[i].Unsure, word)
				}
			}
		}
	}
	return was, cues, version(data), nil
}

// Correct changes the words of some subtitles, by number. The first time, the
// file as it was is kept beside it. It gives that copy's path, and the new version.
func (s Subtitles) Correct(id, read string, texts map[int]string) (kept, now string, err error) {
	was, data, err := s.find(id)
	if err != nil {
		return "", "", err
	}
	if version(data) != read {
		return "", "", ErrChanged
	}
	rows, cues, words := rowsOf(data)
	clean := map[int]string{}
	for number, text := range texts {
		text = strings.Join(strings.Fields(text), " ")
		at := slices.IndexFunc(cues, func(c Cue) bool { return c.Number == number })
		switch {
		case at < 0 || slices.ContainsFunc(cues[at+1:], func(c Cue) bool { return c.Number == number }):
			return "", "", fmt.Errorf("there is no one subtitle %d", number)
		case text == "":
			return "", "", fmt.Errorf("subtitle %d would be empty", number)
		case len([]rune(text)) > longestCue || strings.Contains(text, "-->"):
			return "", "", fmt.Errorf("subtitle %d is too long, or has an arrow in it", number)
		}
		clean[at] = text
	}
	out := []string{}
	next := 0
	for at := range cues {
		if text, ok := clean[at]; ok {
			out = append(append(out, rows[next:words[at][0]]...), text)
			next = words[at][1]
		}
	}
	out = append(out, rows[next:]...)
	end := "\n"
	if strings.Contains(string(data), "\r\n") {
		end = "\r\n"
	}

	kept = strings.TrimSuffix(was.File, filepath.Ext(was.File)) + " (before corrections).srt"
	if !was.Corrected {
		if err := suite.WriteFile(kept, data); err != nil {
			return "", "", errors.New("a copy of the file couldn't be kept, so nothing was changed")
		}
	}
	changed := []byte(strings.Join(out, end))
	if err := suite.WriteFile(was.File, changed); err != nil {
		return "", "", errors.New("the file couldn't be written")
	}
	was.Corrected = true
	was.Unsure = slices.DeleteFunc(was.Unsure, func(u []any) bool {
		if len(u) == 0 {
			return true
		}
		n, _ := u[0].(float64)
		_, done := texts[int(n)]
		return done
	})
	if err := suite.WriteJSON(s.note(id), was); err != nil {
		return "", "", errors.New("the words were changed, but Studio couldn't make a note of it")
	}
	return kept, version(changed), nil
}
