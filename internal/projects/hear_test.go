package projects

import "testing"

func TestTheWordsBetterTheGuess(t *testing.T) {
	part := func(id string) ShownPart { return ShownPart{Part: Part{ID: id}} }
	day := &Guess{"p", "a", "day"}
	for name, c := range map[string]struct {
		was  *Guess
		said map[string]float64
		want *Guess
	}{
		"read from it":                {nil, map[string]float64{"a": 0.05, "b": 0.8}, &Guess{"p", "b", "words"}},
		"over the day":                {day, map[string]float64{"a": 0, "b": 0.8}, &Guess{"p", "b", "words"}},
		"one script on two parts":     {nil, map[string]float64{"a": 0.8, "b": 0.8}, nil},
		"too little":                  {nil, map[string]float64{"b": 0.2}, nil},
		"only the day, not its words": {day, map[string]float64{"a": 0.02}, nil},
		"the day's part has none":     {day, map[string]float64{"b": 0.02}, day},
		"nothing heard":               {day, nil, day},
		"a name stays":                {&Guess{"p", "a", "name"}, map[string]float64{"a": 0.02}, &Guess{"p", "a", "name"}},
		"put away":                    {nil, map[string]float64{"z": 0.9}, nil},
	} {
		v := View{Projects: []Shown{{ID: "p", Parts: []ShownPart{part("a"), part("b")}}, {ID: "old", Archived: true, Parts: []ShownPart{part("z")}}},
			Loose: []Loose{{Recording: Recording{ID: "r"}, Guess: c.was}}}
		before := v.Loose
		v.Hear(map[string]map[string]float64{"r": c.said})
		got := v.Loose[0].Guess
		if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
			t.Errorf("%s: %+v", name, got)
		}
		if before[0].Guess != c.was {
			t.Error(name, "it changed what it was given")
		}
	}
}
