package shoots

import (
	"regexp"
	"strings"
)

// pair gives the cameras in the takes the ids that the shoot's own devices
// have. Multicam knows a camera by its own id and the name the person gave it
// ("A7 IV"); clips brought in from a card only say which model they are from
// ("ILCE-7M4"). They are paired as PiPrompter pairs them for the edit: by id,
// by name, by model, and then the one that is left with the one that is left.
// One that can't be told is left as it is.
func pair(devices []Device, takes []Take, names map[string]string) {
	used, ours := map[string]bool{}, map[string]bool{}
	for _, t := range takes {
		for _, id := range t.Cameras {
			used[id] = true
		}
	}
	free := []Device{} // cameras with clips that no take speaks of
	for _, d := range devices {
		ours[d.ID] = true
		if d.Kind == "camera" && !used[d.ID] {
			free = append(free, d)
		}
	}
	left := []string{} // cameras in the takes that aren't any device
	for id := range used {
		if !ours[id] {
			left = append(left, id)
		}
	}
	found := map[string]string{}
	match := func(fits func(id string, d Device) bool) {
		of, by := map[string][]string{}, map[string]int{}
		for _, id := range left {
			for _, d := range free {
				if fits(id, d) {
					of[id] = append(of[id], d.ID)
					by[d.ID]++
				}
			}
		}
		stay, taken := []string{}, map[string]bool{}
		for _, id := range left {
			if d := of[id]; len(d) == 1 && by[d[0]] == 1 {
				found[id], taken[d[0]] = d[0], true
			} else {
				stay = append(stay, id)
			}
		}
		rest := []Device{}
		for _, d := range free {
			if !taken[d.ID] {
				rest = append(rest, d)
			}
		}
		left, free = stay, rest
	}
	match(func(id string, d Device) bool { return names[id] != "" && strings.EqualFold(names[id], d.Name) })
	match(func(id string, d Device) bool { return isModel(names[id], d.Name) })
	match(func(string, Device) bool { return true }) // only settles it when there is one of each
	for _, t := range takes {
		for i, id := range t.Cameras {
			if to, ok := found[id]; ok {
				t.Cameras[i] = to
			}
		}
		for i, c := range t.Cuts {
			if to, ok := found[c.Camera]; ok {
				t.Cuts[i].Camera = to
			}
		}
	}
}

var (
	words = regexp.MustCompile(`[a-z0-9]+`)
	sony  = regexp.MustCompile(`^ilce-(\d+)([a-z]*?)(?:m(\d))?$`)
	roman = map[string]string{"1": "i", "2": "ii", "3": "iii", "4": "iv", "5": "v", "6": "vi", "7": "vii"}
)

func joined(text string) string {
	return strings.Join(words.FindAllString(strings.ToLower(text), -1), "")
}

// isModel says whether a camera's name, such as "A7 IV wide", says this model,
// such as "ILCE-7M4".
func isModel(name, model string) bool {
	said := words.FindAllString(strings.ReplaceAll(strings.ToLower(name), "α", "a"), -1)
	model = strings.ToLower(model)
	want := []string{joined(model), joined(strings.TrimPrefix(model, "ilme-"))}
	if m := sony.FindStringSubmatch(model); m != nil {
		body := "a" + m[1] + m[2]
		if m[3] == "" { // the first of its line: "A7" is also how "A7 IV" begins, so only the whole name will do
			if strings.TrimPrefix(strings.Join(said, ""), "sony") == body {
				return true
			}
		} else {
			want = append(want, body+"m"+m[3], body+m[3], body+roman[m[3]])
		}
	}
	for i := range said {
		for j := i + 1; j <= len(said); j++ {
			for _, w := range want {
				if w != "" && strings.Join(said[i:j], "") == w {
					return true
				}
			}
		}
	}
	return false
}
