package hub

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
	"github.com/sleeypyshoes/gorillagear-studio/internal/projects"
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
	// A Studio project's own Premiere folder holds only its cuts: what Studio makes for them goes with its own files
	if top := projectAbove(project); top != "" {
		folder = filepath.Join(top, ownFiles, "Subtitles")
	}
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
	h.edit.bringMu.Lock()
	shoot := h.edit.captions[project]
	h.edit.bringMu.Unlock()
	if slices.Contains(shoot, timeline) {
		return true, false
	}
	e, ok := h.edits.In(project)
	if !ok || e.Brought == nil {
		return false, false
	}
	inside = slices.Contains(e.Brought.Inside, timeline)
	return inside || slices.Contains(e.Brought.Subtitled, timeline), inside
}

// ---- One shoot's own Premiere project, which AnySync makes with the timelines in it and no subtitles

// asMade is how far apart AnySync writes a Premiere project and the timeline files beside it, at the most.
const asMade = 2 * time.Minute

// justMade says whether a shoot's Premiere project is as AnySync made it: not open now, and not saved by Premiere since. Only
// then are subtitles added by themselves, as Premiere can't say whether a timeline has any, and the person's own work is
// left alone.
func justMade(project, shoot string) bool {
	made, err := os.Stat(project)
	if err != nil || !strings.EqualFold(filepath.Ext(project), ".prproj") || openNow(project) {
		return false
	}
	return slices.ContainsFunc(shoots.Timelines(shoot), func(file string) bool {
		at, err := os.Stat(file)
		return err == nil && strings.EqualFold(filepath.Ext(file), ".xml") && made.ModTime().Sub(at.ModTime()).Abs() < asMade
	})
}

// openNow says whether Premiere has a project open, by the file it keeps beside it.
func openNow(project string) bool {
	return isThere(strings.TrimSuffix(project, filepath.Ext(project)) + ".prlock")
}

// asWritten says the same of the Premiere project of a project's whole edit, which was noted as soon as it was made.
func asWritten(p projects.Shown, project string) bool {
	made, err := os.Stat(project)
	return err == nil && !openNow(project) && made.ModTime().UnixMilli() < p.Edit.At+5000
}

// withWords leaves out the timelines that others are cut from: subtitles there are of no use to anybody.
func withWords(list []premiere.Timeline) []premiere.Timeline {
	return slices.DeleteFunc(slices.Clone(list), func(t premiere.Timeline) bool {
		return strings.HasSuffix(t.Name, " - Multicam") || strings.HasSuffix(t.Name, " - Everything in sync")
	})
}

// captionShoot waits for a shoot's project to open, and gives its timelines their subtitles. It isn't saved: that is up to
// the person, and until they do it gets them again the next time.
func (h *Hub) captionShoot(ctx context.Context, file string, whole bool) (brought, error) {
	open, err := h.onScreen(ctx, file)
	if err != nil {
		return brought{}, err
	}
	out := brought{project: open.Path, was: true}
	if len(open.Timelines) == 0 {
		return out, nil
	}
	wanted := open.Timelines
	if whole {
		wanted = withWords(wanted)
	}
	list, lines, err := h.caption(ctx, open.Path, wanted)
	out.lines, out.wrong = lines, err
	own := []string{}
	for _, c := range list {
		if len(c.lines) > 0 {
			own = append(own, c.timeline.ID)
		}
	}
	h.edit.bringMu.Lock()
	if h.edit.captions == nil {
		h.edit.captions = map[string][]string{}
	}
	h.edit.captions[open.Path] = own
	h.edit.bringMu.Unlock()
	if err == nil && len(own) > 0 && open.Active != nil { // each was put on screen in turn
		err = h.premiere.Show(ctx, premiere.Place{Project: open.Path, Timeline: open.Active.ID})
	}
	return out, err
}
