package hub

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

// The subtitles that come in with an edit. Every timeline with words gets its own, in its own time, on a subtitle track that
// can be switched off. A timeline inside another shows its subtitles there too, as part of its picture, so the outer one only
// gets those that wouldn't be seen: the whole of a project has none of its own when each part has them.

// captioned is what one timeline gets.
type captioned struct {
	timeline premiere.Timeline
	lines    []shoots.Line // for a subtitle track of its own
	inside   bool          // some show already, from a timeline inside it
	unsure   int           // lines cut into, where it isn't known which words are left: they are left out
}

type span struct{ from, to float64 }

// captionsFor works out what each of these timelines gets, those inside others first.
func captionsFor(list, all []premiere.Timeline, clips func(string) ([]premiere.Clip, error), said func(string) []shoots.Line) ([]captioned, error) {
	known := map[string][]premiere.Clip{}
	read := func(id string) ([]premiere.Clip, error) {
		if got, had := known[id]; had {
			return got, nil
		}
		got, err := clips(id)
		if err == nil {
			known[id] = got
		}
		return got, err
	}
	out, seen := []captioned{}, map[string][]span{} // when subtitles are to be seen on a timeline
	var look func(id string) ([]span, error)
	look = func(id string) ([]span, error) {
		if shown, had := seen[id]; had {
			return shown, nil
		}
		seen[id] = nil // one inside itself comes to an end
		wanted := slices.IndexFunc(list, func(t premiere.Timeline) bool { return t.ID == id })
		if wanted < 0 {
			return nil, nil
		}
		has, err := read(id)
		if err != nil {
			return nil, err
		}
		on := slices.IndexFunc(all, func(t premiere.Timeline) bool { return t.ID == id })
		shown := []span{}
		for _, c := range has {
			n := nestedIn(c, on, all)
			if n < 0 {
				continue
			}
			in, err := look(all[n].ID)
			if err != nil {
				return nil, err
			}
			if !c.Video || retimed(c) { // only its sound is used, or nothing is known of the times
				continue
			}
			for _, s := range in {
				if from, to := max(s.from, c.In), min(s.to, c.In+c.End-c.Start); to > from {
					shown = append(shown, span{from - c.In + c.Start, to - c.In + c.Start})
				}
			}
		}
		deep, err := flatten(id, all, read)
		if err != nil {
			return nil, err
		}
		heard := []premiere.Clip{}
		for _, c := range deep {
			if !c.Video { // the pictures that a multicam chooses from are a timeline as well, with no sound
				heard = append(heard, c.Clip)
			}
		}
		got := captioned{timeline: list[wanted], inside: len(shown) > 0}
		for _, l := range words(heard, said) {
			switch {
			case slices.ContainsFunc(shown, func(s span) bool { return min(s.to, l.End)-max(s.from, l.Start) > 0.5*(l.End-l.Start) }):
			case l.unsure:
				got.unsure++
			default:
				if line := withoutUms(l.Line); line.Text != "" {
					got.lines = append(got.lines, line)
				}
			}
		}
		for _, l := range got.lines {
			shown = append(shown, span{l.Start, l.End})
		}
		seen[id], out = shown, append(out, got)
		return shown, nil
	}
	for _, t := range list {
		if _, err := look(t.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// subtitlesFolder is where the subtitle files for a Premiere project go.
func subtitlesFolder(project string) string {
	folder := filepath.Join(filepath.Dir(project), "Subtitles")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return filepath.Dir(project)
	}
	return folder
}

// caption puts the subtitles on timelines that were just brought into the open project. It stops at the first that fails.
// What it did, or may have done, is in the answer all the same. Editing is held.
func (h *Hub) caption(ctx context.Context, project string, list []premiere.Timeline) (out []captioned, lines int, err error) {
	open, err := h.premiere.Project(ctx)
	if err != nil {
		return nil, 0, err
	}
	if !premiere.SamePath(open.Path, project) {
		return nil, 0, premiere.Failed("another project is open now, so no subtitles were added")
	}
	want, err := captionsFor(list, open.Timelines, func(id string) ([]premiere.Clip, error) {
		clips, _, _, err := h.premiere.Clips(ctx, id)
		return clips, err
	}, h.said)
	if err != nil {
		return nil, 0, err
	}
	for _, c := range want {
		if made := cues(c.lines, cueLetters); len(made) > 0 {
			at := premiere.Place{Project: open.Path, Timeline: c.timeline.ID}
			if err := h.premiere.Show(ctx, at); err != nil { // Premiere only adds them to the one on screen
				return out, lines, err
			}
			_, n, _, err := h.premiere.Subtitles(ctx, at, srt(made), subtitlesFolder(open.Path))
			if err != nil {
				log.Print("Subtitles for an edit that was brought in: ", err)
				return append(out, c), lines, err // it may have added them
			}
			lines += n
		} else {
			c.lines = nil
		}
		out = append(out, c)
	}
	return out, lines, nil
}

// subtitledIn says whether a timeline of an edit came in with subtitles, and whether any of them are in a timeline inside it.
func (h *Hub) subtitledIn(project, timeline string) (any, inside bool) {
	e, ok := h.edits.In(project)
	if !ok || e.Brought == nil {
		return false, false
	}
	inside = slices.Contains(e.Brought.Inside, timeline)
	return inside || slices.Contains(e.Brought.Subtitled, timeline), inside
}
