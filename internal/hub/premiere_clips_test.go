package hub

import (
	"slices"
	"strings"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

func sec(s float64) *float64 { return &s }

// V1 has a film from 0 to 10, linked to its sound on A1, and another from 10 to 20. V2 has a graphic from 4 to 6. A2 is locked.
func lucysFilm() *paper {
	clip := func(id string, video bool, track int, start, end float64, linked ...string) premiere.Clip {
		return premiere.Clip{ID: id, Name: id, Video: video, Track: track, Start: start, End: end, Linked: append([]string{}, linked...)}
	}
	return onPaper([]premiere.Track{
		{Video: true, Index: 0, Clips: []premiere.Clip{clip("film", true, 0, 0, 10, "sound"), clip("next", true, 0, 10, 20)}},
		{Video: true, Index: 1, Clips: []premiere.Clip{clip("graphic", true, 1, 4, 6)}},
		{Index: 0, Clips: []premiere.Clip{clip("sound", false, 0, 0, 10, "film")}},
		{Index: 1, Locked: true, Clips: []premiere.Clip{clip("music", false, 1, 0, 20)}},
	})
}

func TestChangesOnPaper(t *testing.T) {
	for name, c := range map[string]struct {
		do   []clipChange
		says string // "" when all of it can be done
	}{
		"a linked clip takes its sound along":    {[]clipChange{{Do: "move", Clip: "film", At: sec(30)}, {Do: "place", Item: "i", Track: "V1", SoundTrack: "A1", At: sec(0), Seconds: 10}}, ""},
		"alone leaves the sound":                 {[]clipChange{{Do: "move", Clip: "film", At: sec(30), Alone: true}, {Do: "place", Item: "i", SoundTrack: "A1", At: sec(0), Seconds: 1}}, "“sound” is on A1"},
		"onto another":                           {[]clipChange{{Do: "move", Clip: "graphic", Track: "V1"}}, "“film” is on V1 there, from 0.00 to 10.00"},
		"to where it was itself":                 {[]clipChange{{Do: "move", Clip: "graphic", At: sec(5)}}, ""},
		"right beside another":                   {[]clipChange{{Do: "place", Item: "i", Track: "V2", At: sec(6), Seconds: 2}, {Do: "place", Item: "i", Track: "V2", At: sec(2), Seconds: 2}}, ""},
		"onto one that was placed just before":   {[]clipChange{{Do: "place", Item: "i", Track: "V2", At: sec(8), Seconds: 2}, {Do: "place", Item: "i", Track: "V2", At: sec(9), Seconds: 2}}, "the one placed before"},
		"where one was removed":                  {[]clipChange{{Do: "remove", Clip: "graphic"}, {Do: "place", Item: "i", Track: "V2", At: sec(4), Seconds: 2}}, ""},
		"removing takes the sound":               {[]clipChange{{Do: "remove", Clip: "film"}, {Do: "level", Clip: "sound", DB: sec(-3)}}, "no clip with that id"},
		"a new track":                            {[]clipChange{{Do: "move", Clip: "graphic", Track: "V3"}}, ""},
		"two up":                                 {[]clipChange{{Do: "move", Clip: "graphic", Track: "V4"}}, "The next new one would be V3"},
		"a locked track":                         {[]clipChange{{Do: "remove", Clip: "music"}}, "A2 is locked"},
		"a sound among the pictures":             {[]clipChange{{Do: "move", Clip: "sound", Track: "V2"}}, "A picture stays"},
		"the level of a picture":                 {[]clipChange{{Do: "level", Clip: "film", DB: sec(0)}}, "That's a picture"},
		"no change":                              {[]clipChange{{Do: "move", Clip: "graphic", At: sec(4), Track: "v2"}}, "there already"},
		"before the start, by what it's tied to": {[]clipChange{{Do: "move", Clip: "film", At: sec(-1)}}, "less than 0"},
		"a word there is no change for":          {[]clipChange{{Do: "delete", Clip: "film"}}, "The changes are"},
		"a name for a track":                     {[]clipChange{{Do: "name", Track: "A3", Name: "Effects"}}, ""},
		"a longer picture into another":          {[]clipChange{{Do: "trim", Clip: "film", End: sec(12)}}, "“next” is on V1 there"},
		"longer, once there is room":             {[]clipChange{{Do: "remove", Clip: "next"}, {Do: "trim", Clip: "film", End: sec(12), Alone: true}}, ""},
		"its sound is trimmed too":               {[]clipChange{{Do: "trim", Clip: "film", End: sec(8)}, {Do: "place", Item: "i", SoundTrack: "A1", At: sec(8), Seconds: 2}}, ""},
		"alone, it isn't":                        {[]clipChange{{Do: "trim", Clip: "film", End: sec(8), Alone: true}, {Do: "place", Item: "i", SoundTrack: "A1", At: sec(8), Seconds: 2}}, "“sound” is on A1"},
		"before its source":                      {[]clipChange{{Do: "trim", Clip: "graphic", At: sec(3)}}, "nothing before that"},
		"both sides at once":                     {[]clipChange{{Do: "trim", Clip: "graphic", At: sec(4.5), End: sec(5)}}, "either at"},
		"nothing left":                           {[]clipChange{{Do: "trim", Clip: "graphic", At: sec(6)}}, "Nothing would be left"},
		"no empty track":                         {[]clipChange{{Do: "tidy"}}, "No track is empty"},
		"tidy, and a name":                       {[]clipChange{{Do: "remove", Clip: "graphic"}, {Do: "tidy"}, {Do: "name", Track: "V1", Name: "Main"}}, ""},
		"a name for one that is gone":            {[]clipChange{{Do: "remove", Clip: "graphic"}, {Do: "tidy"}, {Do: "name", Track: "V2", Name: "x"}}, "no track V2 once"},
		"a clip after tidy":                      {[]clipChange{{Do: "remove", Clip: "graphic"}, {Do: "tidy"}, {Do: "remove", Clip: "film"}}, "Only name can come after"},
		"no name":                                {[]clipChange{{Do: "name", Track: "A1"}}, "between 1 and 60"},
	} {
		p, said := lucysFilm(), ""
		for _, one := range c.do {
			if _, err := p.settle(one); err != nil {
				said = err.Error()
				break
			}
		}
		if c.says == "" && said != "" || !strings.Contains(said, c.says) {
			t.Errorf("%s: %q", name, said)
		}
	}
}

func TestWhichWayAClipGoes(t *testing.T) {
	p := lucysFilm()
	s, err := p.settle(clipChange{Do: "move", Clip: "graphic", Track: "V1", At: sec(25)})
	if err != nil || s.trackFirst || !s.retimes || !s.retracks {
		t.Errorf("V1 is taken at its old time, so the time goes first: %+v %v", s, err)
	}
	s, err = p.settle(clipChange{Do: "move", Clip: "next", Track: "V2", At: sec(12)})
	if err != nil || !s.trackFirst {
		t.Errorf("%+v %v", s, err)
	}
	// Only the sound of something: its picture needs somewhere empty until it is taken off
	s, err = p.settle(clipChange{Do: "place", Item: "i", SoundTrack: "A1", At: sec(12), Seconds: 2})
	if err != nil || s.picture || !s.sound || s.audio != 0 || s.video != 0 {
		t.Errorf("%+v %v", s, err)
	}
	s, err = p.settle(clipChange{Do: "place", Item: "i", SoundTrack: "A1", At: sec(14), Seconds: 2})
	if err != nil || s.video != 0 {
		t.Errorf("%+v %v", s, err)
	}
}

func TestTheEmptyTracksGo(t *testing.T) {
	p := lucysFilm()
	for _, c := range []clipChange{{Do: "move", Clip: "graphic", Track: "V3"}, {Do: "remove", Clip: "film"}} {
		if _, err := p.settle(c); err != nil {
			t.Fatal(err)
		}
	}
	s, err := p.settle(clipChange{Do: "tidy"}) // V2 and A1 are empty, V3 was made on the way, and A2 is locked
	if err != nil || len(s.drop) != 2 || s.drop[0].Index != 1 || !s.drop[0].Video || s.drop[1].Index != 0 || s.drop[1].Video {
		t.Fatalf("%+v %v", s.drop, err)
	}
	if p.most[true] != 3 || p.tracks[true] != 2 || p.find("graphic").track != 1 || p.find("music").track != 0 || !p.locked["A1"] {
		t.Errorf("%+v", p)
	}
}

func TestWhereItIsBlack(t *testing.T) {
	got := holes([][2]float64{{12, 14}, {1, 5}, {4, 10}, {10.01, 11}}, 0, 20)
	if want := [][2]float64{{0, 1}, {11, 12}, {14, 20}}; !slices.Equal(got, want) {
		t.Error(got)
	}
	if got := holes(nil, 3, 3); len(got) != 0 {
		t.Error(got)
	}
}

func TestAFadeIsNotLeftBehind(t *testing.T) {
	p := lucysFilm()
	p.changes["V2"] = [][2]float64{{5.5, 6}}
	if _, err := p.settle(clipChange{Do: "move", Clip: "graphic", At: sec(15)}); err == nil || !strings.Contains(err.Error(), "has a fade") {
		t.Error(err)
	}
	for _, c := range []clipChange{{Do: "remove", Clip: "graphic"}, {Do: "move", Clip: "next", Track: "V2", At: sec(5)}} {
		if _, err := p.settle(c); err != nil {
			t.Error(err)
		}
	}
}

func TestNamesOfTracks(t *testing.T) {
	for label, want := range map[string]int{"V1": 0, "a12": 11, " V3 ": 2, "V0": -1, "V": -1, "3": -1, "": -1, "V-1": -1, "V99999999999999999999": -1} {
		_, n, ok := trackOf(label)
		if ok != (want >= 0) || ok && n != want {
			t.Errorf("%q: %d %v", label, n, ok)
		}
	}
	if summed(map[string]int{"place": 2, "remove": 1, "name": 1}) != "Placed 2 clips, removed 1 clip, named a track" {
		t.Error(summed(map[string]int{"place": 2, "remove": 1, "name": 1}))
	}
}
