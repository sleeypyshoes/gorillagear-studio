package shoots

import (
	"path/filepath"
	"testing"
)

func TestWhatWasSaid(t *testing.T) {
	root := filepath.Join(t.TempDir(), "2026-12-23 1010 Lucy [two]")
	write(t, filepath.Join(root, "shoot.json"), "{}")
	session := filepath.Join(root, "Misc", "Session")
	write(t, filepath.Join(session, "sound files.json"), `{"run_1.wav":{"raw":"Lucy - Sound 1 Original.wav","clean":"Lucy - Sound 2 Cleaned.wav"}}`)
	write(t, filepath.Join(session, "lines_x.jsonl"), `{"master":"audio_x/run_1.wav","masterAt":20,"audioLead":0.5,"rating":"good","words":[["Second",0,400],["line",500,900]]}
not json
{"master":"audio_x/run_1.wav","masterAt":10,"audioLead":0.5,"falseStart":true,"words":[["First",0,400]]}
{"master":"audio_x/run_2.wav","masterAt":1,"words":[["Other",0,400]]}
{"master":"audio_x/run_1.wav","words":[["Nowhere",0,400]]}
`)
	subs := filepath.Join(root, "Misc", "Subtitles")
	write(t, filepath.Join(subs, "C0001.srt"), "1\r\n00:00:01,500 --> 00:00:03,000\r\nHello\r\nthere\r\n\r\n2\r\nnonsense\r\n")
	write(t, filepath.Join(subs, "C0002.srt"), "1\n00:00:01,000 --> 00:00:03,000\nWhose\n")
	write(t, filepath.Join(subs, "C0002 camera B.srt"), "1\n00:00:01,000 --> 00:00:03,000\nWhose\n")

	for _, name := range []string{"run_1.wav", "clean_run_1.wav", "Lucy - Sound 1 Original.wav", "Lucy - Sound 2 Cleaned.wav"} {
		got := Said(filepath.Join(root, "Audio", name))
		if len(got) != 2 || got[0].Text != "First" || got[0].Note != "false start" || got[1].Text != "Second line" || got[1].Note != "good" || got[1].Start != 20.5 || got[1].End != 21.4 {
			t.Error(name, got)
		}
	}
	if got := Said(filepath.Join(root, "Footage", "Wide", "C0001.MP4")); len(got) != 1 || got[0].Text != "Hello there" || got[0].Start != 1.5 || got[0].End != 3 {
		t.Error(got)
	}
	for _, path := range []string{filepath.Join(root, "Footage", "A", "C0002.MP4"), filepath.Join(root, "Footage", "A", "C0003.MP4"), filepath.Join(t.TempDir(), "C0001.MP4")} {
		if got := Said(path); len(got) != 0 {
			t.Error(path, got)
		}
	}
}

func TestPartOfALine(t *testing.T) {
	words := Line{}.of([]Word{{"one", 1, 2}, {"two", 2, 3}, {"three", 3, 4}})
	if got, unsure, any := words.Between(2, 3.2); !any || unsure || got.Text != "two" || got.Start != 2 || got.End != 3 {
		t.Error(got, unsure, any)
	}
	if _, _, any := words.Between(5, 9); any {
		t.Error("something of nothing")
	}
	whole := Line{Text: "one two three", Start: 1, End: 4}
	if got, unsure, any := whole.Between(0, 9); !any || unsure || got.End != 4 {
		t.Error(got, unsure, any)
	}
	if got, unsure, any := whole.Between(2, 9); !any || !unsure || got.Start != 2 {
		t.Error(got, unsure, any)
	}
	if _, _, any := whole.Between(3.9, 9); any {
		t.Error("a sliver counted")
	}
}
