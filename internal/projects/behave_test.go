package projects

import (
	"encoding/json"
	"testing"

	"github.com/sleeypyshoes/gorillagear-studio/internal/behave"
)

func TestHowToBehaveGoesAlongWithAProject(t *testing.T) {
	laptop, pi := two(t)
	film, _ := laptop.Add("The Last Shot")
	set := func(s Store, r behave.Rules) {
		t.Helper()
		if _, err := s.SetBehave(film, func(now *behave.Rules) { *now = r }); err != nil {
			t.Fatal(err)
		}
	}
	is := func(s Store) behave.Rules { r, _, _ := s.Behave(film); return r }
	chatty := behave.Rules{Talk: behave.Chatty, Words: "The guest is Sam."}
	set(laptop, chatty)
	meet(t, laptop, pi)
	if is(pi) != chatty {
		t.Fatal(is(pi))
	}
	// Renamed on one and changed on the other: both are kept
	pi.Rename(film, "Last Shot")
	silent := behave.Rules{Take: behave.Answers}
	set(laptop, silent)
	meet(t, laptop, pi)
	if is(pi) != silent || is(laptop) != silent || names(t, laptop) != "Last Shot:;" {
		t.Error(is(pi), is(laptop), names(t, laptop))
	}
	// An older Studio keeps the time but not the thing, and doesn't take it away
	s, _ := laptop.Share()
	s.Behaves, s.Knows = nil, []string{knowsLooks, knowsFolders}
	s.Changed[behaveKey+film] += 5000
	if err := laptop.Meet(s); err != nil || is(laptop) != silent {
		t.Error("an older one took it away", is(laptop), err)
	}
	// A copy has them too
	twin, err := laptop.Copy(film, "", "")
	if r, _, _ := laptop.Behave(twin); err != nil || r != silent {
		t.Error(r, err)
	}
	// Back to the usual, on both
	set(laptop, behave.Rules{})
	meet(t, laptop, pi)
	if rules, _, _ := pi.Behaves(); len(rules) != 1 || is(pi) != (behave.Rules{}) {
		t.Error("it came back", rules)
	}
	// What isn't one of the choices isn't taken in
	var bad Shared
	s, _ = laptop.Share()
	data, _ := json.Marshal(s)
	json.Unmarshal(data, &bad)
	bad.Behaves = map[string]behave.Rules{film: {Talk: "rude"}}
	if pi.Meet(bad) != ErrShared {
		t.Error("it was taken in")
	}
	if _, err := laptop.SetBehave("nope", func(*behave.Rules) {}); err != ErrGone {
		t.Error(err)
	}
}
