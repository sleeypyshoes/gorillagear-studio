package hub

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

func TestWhatGoes(t *testing.T) {
	type rs = []premiere.Range
	for _, c := range []struct {
		what         string
		pieces, want rs
	}{
		{"remove", rs{{Start: 50, End: 60}, {Start: 0, End: 10}, {Start: 5, End: 12}}, rs{{Start: 0, End: 12}, {Start: 50, End: 60}}},
		{"remove", rs{{Start: 90, End: 400}}, rs{{Start: 90, End: 100}}},
		{"keep", rs{{Start: 50, End: 60}, {Start: 10, End: 20}, {Start: 20.01, End: 30}}, rs{{Start: 0, End: 10}, {Start: 30, End: 50}, {Start: 60, End: 100}}},
		{"keep", rs{{Start: 0, End: 40}}, rs{{Start: 40, End: 100}}},
		{"keep", rs{{Start: 0, End: 100}}, nil},
		{"keep", rs{{Start: 200, End: 300}}, nil},
		{"remove", rs{{Start: 0, End: 100}}, nil},
		{"remove", rs{{Start: 5, End: 5}}, nil},
		{"remove", rs{{Start: -5, End: 5}}, nil},
	} {
		got, err := goes(c.what, c.pieces, 100)
		if (err == nil) != (c.want != nil) || err == nil && !reflect.DeepEqual(got, c.want) {
			t.Error(c, got, err)
		}
	}
}

func TestWordsOnATimeline(t *testing.T) {
	run := []shoots.Line{{Text: "one two", Start: 10, End: 12, Words: []shoots.Word{{Text: "one", Start: 10, End: 11}, {Text: "two", Start: 11, End: 12}}}}
	clip := []shoots.Line{{Text: "one two", Start: 3, End: 5}, {Text: "only here", Start: 20, End: 22}}
	said := func(media string) []shoots.Line { return map[string][]shoots.Line{"run": run, "clip": clip}[media] }
	clips := []premiere.Clip{
		{Media: "clip", Video: true, Start: 100, End: 130, In: 0},
		{Media: "clip", Start: 100, End: 130, In: 0},
		{Media: "run", Track: 2, Start: 101, End: 105, In: 8, Speed: 1}, // "one two" at 103, "two" at 104
		{Media: "run", Track: 3, Start: 500, End: 504, In: 8, Speed: 2},
		{Media: "", Start: 0, End: 1},
	}
	got := words(clips, said)
	if len(got) != 2 || got[0].Start != 103 || len(got[0].Words) != 2 || got[0].Words[1].Start != 104 || got[1].Text != "only here" || got[1].Start != 120 {
		t.Error(got)
	}
	if run[0].Words[1].Start != 11 {
		t.Error("the file's own times were changed")
	}
	got = words([]premiere.Clip{{Media: "run", Start: 0, End: 5, In: 11}, {Media: "clip", Start: 10, End: 14, In: 4}}, said)
	if len(got) != 2 || got[0].Text != "two" || got[0].unsure || got[0].Start != 0 || !got[1].unsure {
		t.Error(got)
	}
}

func TestSubtitlesFromLines(t *testing.T) {
	got := cues([]shoots.Line{
		{Text: strings.Repeat("word ", 40), Start: 10, End: 30},
		{Start: 0, End: 5, Words: []shoots.Word{{Text: "a", Start: 0, End: 1}, {Text: "b", Start: 1, End: 2}, {Text: "c", Start: 4, End: 5}}},
	}, cueLetters)
	if len(got) != 5 || got[0].text != "a b" || got[0].end != 2.25 || got[1].text != "c" {
		t.Error(got)
	}
	if last := got[4].end; last < 29.99 || last > 30.01 {
		t.Error("it stays on past the time it was given:", last)
	}
	for i, c := range got {
		if len(c.text) > cueLetters || c.end <= c.start || i > 0 && c.start < got[i-1].end {
			t.Error(i, c)
		}
	}
	back := shoots.SRT(srt(got))
	if len(back) != 5 || back[1].Text != "c" || back[1].Start != 4 {
		t.Error(back)
	}
}

func TestAboveThePictures(t *testing.T) {
	clips := []premiere.Clip{{Video: true, Track: 0, Start: 0, End: 100}, {Video: true, Track: 2, Start: 50, End: 60}, {Track: 7, Start: 0, End: 100}}
	if got := above(clips, 0, 50); got != 1 {
		t.Error(got)
	}
	if got := above(clips, 45, 51); got != 3 {
		t.Error(got)
	}
}
