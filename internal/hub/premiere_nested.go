package hub

import (
	"context"
	"math"
	"slices"
	"strconv"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

// A timeline can have others inside it, as clips with no file of their own. A project's edit is made that way: each part is a
// timeline, and so is the synced sound inside a part. What is said is only known of files, so the clips inside are read as if
// they were on the timeline itself.

const deepest = 6 // timelines inside timelines

// inside is a clip, and the sound or video track of the timeline itself that it is on, however deep it lies.
type inside struct {
	premiere.Clip
	outer int
	path  string // of tracks, down to its own
}

// nestedIn finds the timeline that a clip is, or -1. Premiere only gives its name. Two edits brought into one project have
// parts of the same names: the ones that came in together are side by side in the list.
func nestedIn(c premiere.Clip, on int, all []premiere.Timeline) int {
	if c.Media != "" || c.Source == "" {
		return -1
	}
	best := -1
	for i, t := range all {
		if i == on || t.Name != c.Source || c.In+(c.End-c.Start) > t.Length+0.5 {
			continue
		}
		if best < 0 || distance(i, on) < distance(best, on) {
			best = i
		}
	}
	return best
}

// retimed is a clip that runs backwards, or at a speed of its own.
func retimed(c premiere.Clip) bool {
	return bool(c.Reversed) || (c.Speed != 0 && math.Abs(c.Speed-1) > 0.001)
}

func distance(a, b int) int { return max(a-b, b-a) }

// flatten is every clip with a file, on a timeline's own time.
func flatten(id string, all []premiere.Timeline, clips func(string) ([]premiere.Clip, error)) ([]inside, error) {
	known := map[string][]premiere.Clip{}
	read := func(id string) (list []premiere.Clip, err error) {
		list, had := known[id]
		if !had {
			if list, err = clips(id); err == nil {
				known[id] = list
			}
		}
		return list, err
	}
	var look func(id string, depth int) ([]inside, error)
	look = func(id string, depth int) ([]inside, error) {
		list, err := read(id)
		if err != nil {
			return nil, err
		}
		on := slices.IndexFunc(all, func(t premiere.Timeline) bool { return t.ID == id })
		out := []inside{}
		for _, c := range list {
			n := nestedIn(c, on, all)
			if n < 0 {
				out = append(out, inside{c, c.Track, strconv.Itoa(c.Track)})
				continue
			}
			if depth == deepest || retimed(c) {
				continue
			}
			in, err := look(all[n].ID, depth+1)
			if err != nil {
				return nil, err
			}
			until := c.In + c.End - c.Start
			for _, i := range in {
				from, to := max(i.Start, c.In), min(i.End, until)
				if i.Video != c.Video || to <= from {
					continue
				}
				i.In += from - i.Start
				i.Start, i.End = from-c.In+c.Start, to-c.In+c.Start
				i.outer, i.path = c.Track, strconv.Itoa(c.Track)+"/"+i.path
				out = append(out, i)
			}
		}
		return out, nil
	}
	out, err := look(id, 0)
	// Which clip is believed goes by its track, so each track inside a timeline counts as one of its own
	tracks := []string{}
	for i := range out {
		n := slices.Index(tracks, out[i].path)
		if n < 0 {
			n, tracks = len(tracks), append(tracks, out[i].path)
		}
		out[i].Track = n
	}
	return out, err
}

// clipsInside reads a timeline in the open project, with what is in the timelines on it.
func (h *Hub) clipsInside(ctx context.Context, id string) ([]inside, error) {
	p, err := h.premiere.Project(ctx)
	if err != nil {
		return nil, err
	}
	return flatten(id, p.Timelines, func(id string) ([]premiere.Clip, error) {
		clips, _, _, err := h.premiere.Clips(ctx, id)
		return clips, err
	})
}

// spokenOn is what is said on a timeline.
func (h *Hub) spokenOn(ctx context.Context, id string) ([]spoken, error) {
	list, err := h.clipsInside(ctx, id)
	if err != nil {
		return nil, err
	}
	clips := make([]premiere.Clip, len(list))
	for i, c := range list {
		clips[i] = c.Clip
	}
	return words(clips, h.said), nil
}
