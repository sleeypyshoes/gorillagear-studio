package library

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// Finding a sound by what it is like, with no AI: by the words of its title,
// what is written about it and the folder it is in, and words that mean much
// the same.

var alikeWords = [][]string{
	{"whoosh", "swoosh", "swish", "swipe", "transition", "sweep", "woosh"},
	{"hit", "impact", "boom", "thump", "slam", "thud", "punch", "bang"},
	{"riser", "rise", "build", "buildup", "tension", "suspense"},
	{"ding", "bell", "chime", "ping"},
	{"click", "tap", "press", "button", "switch"},
	{"pop", "bubble", "plop"},
	{"wind", "breeze", "gale"},
	{"storm", "thunder", "lightning"},
	{"rain", "rainfall", "downpour"},
	{"water", "splash", "sea", "wave", "river", "stream"},
	{"door", "gate", "latch"},
	{"creak", "squeak", "hinge"},
	{"footstep", "step", "walking", "walk", "foot"},
	{"clap", "clapping", "applause", "cheer"},
	{"typing", "keyboard", "typewriter", "key"},
	{"paper", "page", "book"},
	{"money", "coin", "cash"},
	{"scary", "eerie", "spooky", "creepy", "ghost", "horror", "ominous", "dark"},
	{"calm", "relax", "gentle", "soft", "peaceful", "mellow", "chill"},
	{"happy", "cheerful", "upbeat", "bright", "fun", "playful"},
	{"funny", "comedy", "joke", "silly", "cartoon", "fail"},
	{"sad", "emotional", "melancholy"},
	{"ambience", "ambient", "atmosphere", "background", "room", "tone"},
	{"glitch", "static", "noise", "interference"},
	{"glass", "smash", "break", "shatter"},
	{"camera", "shutter", "photo"},
	{"car", "engine", "traffic", "road", "highway"},
	{"city", "street", "town"},
	{"fire", "flame", "crackle", "campfire"},
	{"clock", "tick", "ticking", "timer"},
}

var (
	meansToo = func() map[string][]string {
		m := map[string][]string{}
		for _, group := range alikeWords {
			for _, w := range group {
				m[stem(w)] = append(m[stem(w)], group...)
			}
		}
		for w, group := range m {
			for i := range group {
				group[i] = stem(group[i])
			}
			m[w] = group
		}
		return m
	}()
	empty = map[string]bool{"a": true, "an": true, "the": true, "of": true, "and": true, "for": true, "with": true, "in": true, "on": true, "to": true, "some": true, "like": true,
		"sound": true, "effect": true, "sfx": true, "fx": true, "music": true, "song": true, "track": true}
)

func words(s string) []string {
	list := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i := range list {
		list[i] = stem(list[i])
	}
	return list
}

// stem takes the plural off, which is all that English needs here.
func stem(w string) string {
	switch {
	case len(w) > 4 && (strings.HasSuffix(w, "shes") || strings.HasSuffix(w, "ches") || strings.HasSuffix(w, "sses")):
		return w[:len(w)-2]
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		return w[:len(w)-1]
	}
	return w
}

// Ask is what to find. All of it can be left out.
type Ask struct {
	Words   string
	Kind    string  // Effect or Music
	Longest float64 // seconds
}

// Find gives the ones that fit, the best first. With no words it gives all, as
// they were.
func Find(list []Sound, ask Ask) []Sound {
	var want []string
	for _, w := range words(ask.Words) {
		if !empty[w] && !slices.Contains(want, w) {
			want = append(want, w)
		}
	}
	for _, w := range words(ask.Words) { // "calm music" asks for music
		if ask.Kind == "" && (w == "music" || w == "song" || w == "track") {
			ask.Kind = Music
		} else if ask.Kind == "" && (w == "sfx" || w == "fx" || w == "effect") {
			ask.Kind = Effect
		}
	}
	type scored struct {
		s Sound
		n int
	}
	var got []scored
	for _, s := range list {
		if ask.Kind != "" && s.Kind != ask.Kind || ask.Longest > 0 && s.Seconds > ask.Longest {
			continue
		}
		n := 0
		title, group, rest := words(s.Title), words(s.Group), words(s.About+" "+s.words+" "+s.Maker)
		for _, w := range want {
			best := score(w, title, group, rest)
			for _, too := range meansToo[w] {
				best = max(best, score(too, title, group, rest)-3)
			}
			if best > 0 {
				n += best + 6 // one that fits more of the words comes before one that fits a word better
			}
		}
		if n > 0 || len(want) == 0 {
			got = append(got, scored{s, n})
		}
	}
	slices.SortStableFunc(got, func(a, b scored) int { return cmp.Compare(b.n, a.n) })
	found := make([]Sound, len(got))
	for i := range got {
		found[i] = got[i].s
	}
	return found
}

func score(w string, title, group, rest []string) int {
	switch {
	case slices.Contains(title, w):
		return 8
	case len(w) > 3 && slices.ContainsFunc(title, func(t string) bool { return strings.HasPrefix(t, w) || len(t) > 3 && strings.HasPrefix(w, t) }):
		return 6
	case slices.Contains(group, w):
		return 5
	case slices.Contains(rest, w):
		return 4
	}
	return 0
}

// Groups are the names of the groups, in order, and how many are in each.
func Groups(list []Sound) []Group {
	all := []Group{}
	for _, s := range list {
		i := slices.IndexFunc(all, func(g Group) bool { return g.Name == s.Group && g.Kind == s.Kind })
		if i < 0 {
			all, i = append(all, Group{Name: s.Group, Kind: s.Kind}), len(all)
		}
		all[i].Count++
	}
	return all
}

type Group struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}
