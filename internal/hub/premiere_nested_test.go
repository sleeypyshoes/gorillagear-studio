package hub

import (
	"slices"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// The way AnySync's edit of a whole project is made: parts on the whole, and the synced sound inside a part.
func TestTimelinesInsideTimelines(t *testing.T) {
	all := []premiere.Timeline{
		{ID: "old-storm", Name: "The storm", Length: 30}, {ID: "old", Name: "Whole", Length: 60},
		{ID: "whole", Name: "Whole", Length: 60}, {ID: "storm", Name: "The storm", Length: 30}, {ID: "sync", Name: "In sync", Length: 90},
	}
	part := []premiere.Clip{
		{Source: "In sync", Start: 0, End: 10, In: 20},  // 20 to 30 of the sound
		{Source: "In sync", Start: 10, End: 20, In: 50}, // 50 to 60
		{Video: true, Media: "camera", Start: 0, End: 20, In: 5},
	}
	on := map[string][]premiere.Clip{
		"whole": {
			{Source: "The storm", Start: 30, End: 45, In: 2, Track: 0},
			{Source: "The storm", Start: 30, End: 45, In: 2, Track: 0, Video: true},
			{Media: "music", Start: 0, End: 60, Track: 1},
			{Source: "a logo", Start: 0, End: 5, Video: true, Track: 1},
		},
		"storm":     part,
		"old-storm": {{Media: "wrong", Start: 0, End: 30}},
		"sync":      {{Media: "voice", Start: 10, End: 90, In: 0, Track: 2}},
	}
	read := func(id string) ([]premiere.Clip, error) { return on[id], nil }
	got, err := flatten("whole", all, read)
	if err != nil {
		t.Fatal(err)
	}
	voice := []inside{}
	for _, c := range got {
		switch c.Media {
		case "voice":
			voice = append(voice, c)
		case "wrong":
			t.Error("the part of another edit was read")
		case "camera":
			if c.Start != 30 || c.End != 45 || c.In != 7 || !c.Video {
				t.Error(c)
			}
		}
	}
	// The part is on from 2 to 17, so the first piece loses 2 at the front, and the second 3 at the end
	if len(voice) != 2 || voice[0].Start != 30 || voice[0].End != 38 || voice[0].In != 12 || voice[1].Start != 38 || voice[1].End != 45 || voice[1].In != 40 {
		t.Fatal(voice)
	}
	if voice[0].outer != 0 || voice[0].Track != voice[1].Track {
		t.Error("both are on the timeline's first track:", voice)
	}
	clips := []premiere.Clip{}
	for _, c := range got {
		clips = append(clips, c.Clip)
	}
	lines := words(clips, func(media string) []shoots.Line {
		if media != "voice" {
			return nil
		}
		return []shoots.Line{{Text: "Empty.", Start: 41, End: 41.5, Words: []shoots.Word{{Text: "Empty.", Start: 41, End: 41.5}}}}
	})
	if len(lines) != 1 || lines[0].Start != 39 || lines[0].Text != "Empty." {
		t.Error(lines)
	}

	// Pictures, not a graphic
	if rows := lanes(tracksOf(on["whole"]), all); rows[0].Name != "Graphics" || rows[1].Name != "Video 1" {
		t.Error(rows)
	}
	// One inside itself comes to an end
	on["storm"] = []premiere.Clip{{Source: "Whole", Start: 0, End: 30}}
	if _, err := flatten("whole", all, read); err != nil {
		t.Error(err)
	}
}

// tracksOf sorts clips onto the tracks they say they are on.
func tracksOf(clips []premiere.Clip) []premiere.Track {
	out := []premiere.Track{}
	for _, c := range clips {
		i := slices.IndexFunc(out, func(t premiere.Track) bool { return t.Video == c.Video && t.Index == c.Track })
		if i < 0 {
			i, out = len(out), append(out, premiere.Track{Video: c.Video, Index: c.Track})
		}
		out[i].Clips = append(out[i].Clips, c)
	}
	return out
}

// A cut made by a person from AnySync's multicam, as Premiere tells it: its camera is no graphic, and tracks keep their names.
func TestLanesOfAMulticam(t *testing.T) {
	all := []premiere.Timeline{{ID: "cut", Name: "Full cut", Length: 60}, {ID: "cams", Name: "So India has[1]-Script 1 - multicam, recording 1 (used by Auto cut)", Length: 90}, {ID: "sync", Name: "Script 1 - Everything in sync", Length: 90}}
	cam := premiere.Clip{Name: "So India has[2]-Script 1 - multicam, recording 1 (used by Auto cut)", Source: "Script 1 - multicam, recording 1 (used by Auto cut)", End: 60, In: 80, Video: true}
	rows := lanes([]premiere.Track{
		{Video: true, Index: 0, Name: "Video 1", Clips: []premiere.Clip{cam}},
		{Video: true, Index: 1, Name: "Graphics 1", Clips: []premiere.Clip{{Media: `C:\Tear left.mov`, End: 2}, {Media: `C:\Strap.aegraphic`, Start: 3, End: 4}}},
		{Video: true, Index: 2, Name: "Video 3", Clips: []premiere.Clip{{Source: "Graphic", End: 2}}},
		{Video: true, Index: 3, Name: "Empty"},
		{Index: 0, Name: "Audio 1", Clips: []premiere.Clip{{Source: "Script 1 - Everything in sync", End: 60}}},
		{Index: 1, Name: "Whooshes", Clips: []premiere.Clip{{Media: `C:\01.wav`, End: 1}}},
	}, all)
	got := []string{}
	for _, r := range rows {
		got = append(got, r.Name+"/"+r.Kind)
	}
	if want := []string{"Graphics/graphics", "Graphics 1/graphics", "Video 1/video", "Sound 1/sound", "Whooshes/sound"}; !slices.Equal(got, want) {
		t.Error(got)
	}
}
