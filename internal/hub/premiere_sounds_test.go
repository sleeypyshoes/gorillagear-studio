package hub

import (
	"math"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

func TestHowASoundIsCut(t *testing.T) {
	none := 0.0
	for _, c := range []struct {
		ask    soundAsk
		long   float64
		pieces int
		end    float64 // -1: refused
		out    float64
	}{
		{soundAsk{At: 5}, 2, 1, 7, 0},
		{soundAsk{At: 5, Seconds: 1}, 2, 1, 6, softEnd},
		{soundAsk{At: 5, Seconds: 1, FadeOut: &none}, 2, 1, 6, 0},
		{soundAsk{At: 5, Seconds: 9, From: 0.5}, 2, 1, 6.5, 0}, // no more than there is
		{soundAsk{At: 5, Seconds: 25, Loop: true}, 10, 3, 30, softEnd},
		{soundAsk{At: 5, Seconds: 0.4}, 2, 1, 5.4, 0.2}, // no more than half of it
		{soundAsk{At: 5, Loop: true}, 10, 0, -1, 0},
		{soundAsk{At: 5, From: 3}, 2, 0, -1, 0},
		{soundAsk{At: 5, DB: 20}, 2, 0, -1, 0},
		{soundAsk{At: 5, Seconds: 900, Loop: true}, 2, 0, -1, 0},
		{soundAsk{At: -1}, 2, 0, -1, 0},
	} {
		p, err := settle(c.ask, c.long)
		if err != nil {
			if c.end >= 0 {
				t.Error(c, err)
			}
			continue
		}
		if c.end < 0 || len(p.pieces) != c.pieces || math.Abs(p.end()-c.end) > 0.001 || math.Abs(p.out-c.out) > 0.001 {
			t.Error(c, p)
		}
		for i := 1; i < len(p.pieces); i++ {
			if last := p.pieces[i-1]; p.pieces[i].at >= last.at+last.to-last.from {
				t.Error("a gap between two pieces", p)
			}
		}
	}
}

func TestSoundsStayAwayFromTheVoices(t *testing.T) {
	clips := []premiere.Clip{
		{Track: 0, Media: "/shoot/voice.wav", Start: 0, End: 10},
		{Track: 1, Media: `C:\Projects\The Last Shot\Sounds\Wind.wav`, Start: 0, End: 30},
		{Track: 9, Video: true, Media: "/a.mp4", Start: 0, End: 60},
	}
	at := func(from, to float64) placing {
		return placing{soundAsk: soundAsk{At: from}, pieces: []piece{{from, 0, to - from}}}
	}
	list := []placing{at(20, 40), at(25, 26), at(35, 36), at(50, 51)}
	if n := tracksFor(list, clips, 2); n != 4 {
		t.Error(n)
	}
	for i, want := range []int{2, 3, 1, 1} { // track 0 is free at 20, but it's the voice's
		if list[i].track != want {
			t.Error(i, list[i].track)
		}
	}
	// A track with nothing on it is used before one is added
	if list = list[:1]; tracksFor(list, clips[:1], 3) != 3 || list[0].track != 1 {
		t.Error(list)
	}
}

func TestTheCutThatIsMeant(t *testing.T) {
	clips := []premiere.Clip{{ID: "a", Video: true, Start: 0, End: 10}, {ID: "b", Video: true, Start: 10, End: 20}, {ID: "c", Video: true, Track: 1, Start: 14, End: 16}, {ID: "s", Start: 5, End: 6}}
	for _, c := range []struct {
		track int
		at    float64
		id    string
		start bool
	}{{0, 10.1, "b", true}, {0, 20, "b", false}, {0, 0, "a", true}, {1, 15.9, "c", false}, {0, 5, "", false}, {0, 14, "", false}} {
		if got, start, ok := cutNear(clips, c.track, c.at); got.ID != c.id || start != c.start || ok != (c.id != "") {
			t.Error(c, got, start, ok)
		}
	}
}
