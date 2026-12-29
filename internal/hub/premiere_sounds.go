package hub

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/edits"
	"github.com/sleeypyshoes/gorillagear-studio/internal/library"
	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

// Sound effects, music and transitions, on an AI's own copy. A sound is copied into the project's Sounds folder first, so that
// the edit keeps it. It goes on a track with nothing but such sounds, never among the voices.

const (
	soundsBin     = "Sounds" // the folder on the disk is called that too (internal/library)
	mostPut       = 30       // in one call
	mostLoops     = 60       // pieces of one sound, end to end
	overlap       = 0.04     // of those pieces: a frame, so that none of the joins is a gap
	softEnd       = 0.3      // a sound that is cut off goes quiet this fast, unless told otherwise
	nearCut       = 0.25     // how far from the time that was given a cut may be
	soundTracksUp = 24
)

func (a asker) addSoundsTool() mcp.Tool {
	db := object{"type": "number", "minimum": -60, "maximum": 12, "description": "How loud, in decibels. 0, which is used if it's left out, is as the file is"}
	return mcp.Tool{Name: "premiere_add_sounds", Title: "Add sounds and music", Required: []string{"timeline", "sounds"},
		Description: "Put sound effects and music from find_sounds on your copy, each at its own moment. They go on sound tracks of their own, under the voices, which are left alone. The files are copied into the project's Sounds folder, with a note of their licences. Studio's own are even in level: under a voice, about -10 is a clear effect, -20 to -24 a background. Give everything in one call if you can. You can't hear it, so say what you put where and ask the person to listen. premiere_sound changes one afterwards, by its clip. premiere_change moves one or takes it off.",
		Input: object{"timeline": text(ownCopy), "sounds": object{"type": "array", "minItems": 1, "maxItems": mostPut, "items": object{"type": "object", "additionalProperties": false, "required": []string{"sound", "at"},
			"properties": object{"sound": text("Its id, from find_sounds"), "at": seconds("When it begins, on the timeline"), "seconds": seconds("How long it is heard. All of it if left out"), "from": seconds("Where in the file to begin. The start if left out"),
				"db": db, "fade_in": seconds("How long it takes to come up. None if left out"), "fade_out": seconds("How long it takes to go. If it's left out, a sound that is cut off goes in 0.3"),
				"loop": object{"type": "boolean", "description": "true repeats it until seconds is up. Only for one that says it can be put end to end"}}}, "description": "Each sound and where it goes"}},
		Do: withArgs(a.premiereAddSounds)}
}

func (a asker) transitionTool() mcp.Tool {
	return mcp.Tool{Name: "premiere_transition", Title: "Add a transition", Required: []string{"timeline", "at", "kind"},
		Description: "Put a transition at a cut on your copy, or at the very start or end of a clip. Most cuts want none: use it for a change of place, time or chapter. dissolve melts one picture into the next, and needs a little more footage on both sides of the cut than is shown: without it a picture can stand still for a moment. Do this after cutting. The sound isn't changed.",
		Input: object{"timeline": text(ownCopy), "at": seconds("When the cut is, from premiere_timeline"), "kind": pick("dissolve, or through black or white", premiere.Dissolve, premiere.Black, premiere.White),
			"seconds": seconds("How long it takes. 0.6 if left out"), "track": object{"type": "integer", "minimum": 0, "description": "The video track, counted from 0: 0 is V1, the lowest, and is used if it's left out"}},
		Do: withArgs(a.premiereTransition)}
}

type soundAsk struct {
	Sound   string   `json:"sound"`
	At      float64  `json:"at"`
	Seconds float64  `json:"seconds"`
	From    float64  `json:"from"`
	DB      float64  `json:"db"`
	FadeIn  float64  `json:"fade_in"`
	FadeOut *float64 `json:"fade_out"`
	Loop    bool     `json:"loop"`
}

// placing is a sound with everything about it settled.
type placing struct {
	soundAsk
	title  string
	file   string
	out    float64 // of fading
	pieces []piece
	track  int
}

// piece is a stretch of the file, from when it is heard.
type piece struct{ at, from, to float64 }

func (p placing) end() float64 {
	last := p.pieces[len(p.pieces)-1]
	return last.at + last.to - last.from
}

// settle works out which pieces of a file that long are heard, and when.
func settle(s soundAsk, long float64) (placing, error) {
	p := placing{soundAsk: s}
	left := long - s.From
	switch {
	case s.At < 0 || s.From < 0 || s.Seconds < 0 || s.FadeIn < 0 || s.FadeOut != nil && *s.FadeOut < 0:
		return p, mcp.Refusal("Times can't be less than 0.")
	case s.DB < -60 || s.DB > 12:
		return p, mcp.Refusal("The level goes from -60 to 12 decibels.")
	case left < 0.05:
		return p, mcp.Refusal(fmt.Sprintf("It is only %.1f seconds long, so nothing is left from there.", long))
	case s.Loop && s.Seconds == 0:
		return p, mcp.Refusal("Say how many seconds to repeat it for.")
	}
	want := s.Seconds
	if want == 0 || !s.Loop && want > left {
		want = left
	}
	for at, from := 0.0, s.From; at < want-overlap-0.01; from = 0 {
		if len(p.pieces) == mostLoops || long < 1 && at > 0 {
			return p, mcp.Refusal("It is too short to repeat for that long.")
		}
		to := math.Min(long, from+want-at)
		p.pieces = append(p.pieces, piece{s.At + at, from, to})
		at += to - from - overlap
	}
	if len(p.pieces) == 0 {
		return p, mcp.Refusal("That's too short to hear.")
	}
	last := p.pieces[len(p.pieces)-1]
	if s.FadeOut != nil {
		p.out = *s.FadeOut
	} else if last.to < long-0.05 {
		p.out = softEnd
	}
	first := p.pieces[0]
	p.FadeIn, p.out = math.Min(p.FadeIn, (first.to-first.from)/2), math.Min(p.out, (last.to-last.from)/2)
	return p, nil
}

// spare is how much of a file's end is left alone: how long one is that was made smaller depends on who reads it, and Premiere
// refuses an end that is after its own.
func spare(file string) float64 {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".mp3", ".m4a":
		return 0.06
	}
	return 0.002
}

func isOurs(media string) bool {
	return filepath.Base(filepath.Dir(filepath.FromSlash(strings.ReplaceAll(media, `\`, "/")))) == soundsBin
}

// tracksFor gives each sound a track: one that holds nothing but such sounds, and nothing at that moment. The answer is how many
// tracks that takes in all.
func tracksFor(list []placing, clips []premiere.Clip, tracks int) int {
	type span struct{ from, to float64 }
	on, theirs := map[int][]span{}, map[int]bool{}
	for _, c := range clips {
		if !c.Video {
			on[c.Track] = append(on[c.Track], span{c.Start, c.End})
			theirs[c.Track] = theirs[c.Track] || !isOurs(c.Media)
		}
	}
	lowest := 0 // below the last of the voices, so that they stay together
	for t := range theirs {
		if theirs[t] {
			lowest = max(lowest, t+1)
		}
	}
	for i := range list {
		p := &list[i]
		for p.track = lowest; slices.ContainsFunc(on[p.track], func(s span) bool { return s.from < p.end() && s.to > p.At }); p.track++ {
		}
		on[p.track] = append(on[p.track], span{p.At, p.end()})
		tracks = max(tracks, p.track+1)
	}
	return tracks
}

// soundFolder is where a Premiere project's sounds are kept: at the top of Studio's project, or beside the file.
func (h *Hub) soundFolder(file string) string {
	if e, ok := h.edits.In(file); ok && e.Project != "" {
		if folder, err := h.projectFolder(e.Project); err == nil && folder != "" {
			return folder
		}
	}
	return filepath.Dir(file)
}

func (a asker) premiereAddSounds(ctx context.Context, args struct {
	Timeline string     `json:"timeline"`
	Sounds   []soundAsk `json:"sounds"`
}) (any, error) {
	if len(args.Sounds) == 0 || len(args.Sounds) > mostPut {
		return nil, mcp.Refusal(fmt.Sprintf("Give between 1 and %d sounds.", mostPut))
	}
	const what = "add sounds in Premiere"
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		type kept struct {
			library.Sound
			file string
		}
		folder, copied := a.soundFolder(at.Project), map[string]kept{}
		list, files, asks := []placing{}, []string{}, []string{}
		for i, s := range args.Sounds {
			k, had := copied[s.Sound]
			if !had {
				sound, file, err := a.soundInto(s.Sound, folder)
				var said library.Problem
				if errors.As(err, &said) {
					return nil, mcp.Refusal(fmt.Sprintf("Sound %d: %s Nothing was put on the timeline.", i+1, sentence(said)))
				} else if err != nil {
					return nil, mcp.Refusal("The sound couldn't be copied into the project's folder. Is the disk full, or read-only? Nothing was put on the timeline.")
				}
				k = kept{sound, file}
				copied[s.Sound] = k
				files = append(files, file)
				if !sound.Free {
					asks = append(asks, fmt.Sprintf("%s: %s", sound.Title, sound.Licence))
				}
			}
			if s.At >= t.Length {
				return nil, mcp.Refusal(fmt.Sprintf("Sound %d begins after the end of the timeline. Nothing was put on it.", i+1))
			}
			p, err := settle(s, k.Seconds-spare(k.file))
			if err != nil {
				return nil, mcp.Refusal(fmt.Sprintf("Sound %d, %s: %s Nothing was put on the timeline.", i+1, k.Title, err))
			}
			p.title, p.file = k.Title, k.file
			list = append(list, p)
		}
		slices.SortStableFunc(list, func(a, b placing) int { return cmp.Compare(a.At, b.At) })

		clips, _, audio, err := a.premiere.Clips(ctx, t.ID)
		if err != nil {
			return nil, premiereSays(err)
		}
		need := tracksFor(list, clips, audio)
		if need > soundTracksUp {
			return nil, mcp.Refusal("That's too many sounds at the same time.")
		}
		stopped := func(put int, err error) (any, error) {
			so := "Nothing was put on the timeline."
			if put > 0 {
				so = fmt.Sprintf("The first %d were put on it, in order of time, then it stopped at “%s”. Look at the timeline before you go on.", put, list[put].title)
			}
			return a.did(what, nil, mcp.Refusal(sentence(premiereSays(err))+" "+so))
		}
		bin, there, err := a.premiere.Bin(ctx, at, soundsBin)
		if err != nil {
			return stopped(0, err)
		}
		has := func(file string) string {
			for _, i := range there {
				if premiere.SamePath(i.Media, file) {
					return i.ID
				}
			}
			return ""
		}
		if fresh := slices.DeleteFunc(files, func(f string) bool { return has(f) != "" }); len(fresh) > 0 {
			got, err := a.premiere.Bring(ctx, at, bin, fresh)
			if err != nil {
				return stopped(0, err)
			}
			there = append(there, got...)
		}
		for ; audio < need; audio++ {
			if err := a.premiere.AddTrack(ctx, at, false); err != nil {
				return stopped(0, err)
			}
		}
		if clips, _, audio, err = a.premiere.Clips(ctx, t.ID); err != nil {
			return stopped(0, err)
		}
		if again := slices.Clone(list); audio < need || tracksFor(again, clips, audio) != audio || !slices.EqualFunc(again, list, func(a, b placing) bool { return a.track == b.track }) {
			return stopped(0, premiere.Failed("the new sound tracks aren't where they were expected"))
		}
		for n, p := range list {
			for _, one := range p.pieces {
				if err := a.premiere.PutSound(ctx, at, has(p.file), p.track, one.at, one.from, one.to); err != nil {
					return stopped(n, err)
				}
			}
		}
		if clips, _, _, err = a.premiere.Clips(ctx, t.ID); err != nil {
			return stopped(len(list)-1, err)
		}
		find := func(p placing, one piece) string {
			for _, c := range clips {
				if !c.Video && c.Track == p.track && math.Abs(c.Start-one.at) < 0.06 && premiere.SamePath(c.Media, p.file) {
					return c.ID
				}
			}
			return ""
		}
		said, wrong, past := []object{}, []string{}, 0.0
		for _, p := range list {
			ids := []string{}
			for i, one := range p.pieces {
				id := find(p, one)
				if id == "" {
					wrong = append(wrong, fmt.Sprintf("“%s” at %s isn't where it was put.", p.title, clock(one.at)))
					continue
				}
				ids = append(ids, id)
				fix := func(name string, err error) {
					if err != nil {
						wrong = append(wrong, fmt.Sprintf("The %s of “%s” at %s wasn't set. %s", name, p.title, clock(one.at), sentence(premiereSays(err))))
					}
				}
				if p.DB != 0 {
					fix("level", a.premiere.Level(ctx, at, id, p.DB))
				}
				if i == 0 && p.FadeIn > 0 {
					_, err := a.premiere.Fade(ctx, at, id, true, p.FadeIn)
					fix("fade in", err)
				}
				if i == len(p.pieces)-1 && p.out > 0 {
					_, err := a.premiere.Fade(ctx, at, id, false, p.out)
					fix("fade out", err)
				}
			}
			past = max(past, p.end()-t.Length)
			said = append(said, object{"sound": p.title, "at": round(p.At), "until": round(p.end()), "track": p.track, "clips": ids})
		}
		out := object{"timeline": t.ID, "added": said, "folder": filepath.Join(folder, soundsBin), "next": "Ask the person to listen: you can't."}
		if past > 0.05 {
			out["past_the_end"] = fmt.Sprintf("The last one goes on for %.1f seconds after the picture ends. The video is that much longer now.", past)
		}
		if len(asks) > 0 {
			out["licences"] = asks
		}
		if len(wrong) > 0 {
			out["check"] = strings.Join(wrong[:min(len(wrong), 8)], " ") + " Ask the person to look."
		}
		did := fmt.Sprintf("%d sounds", len(list))
		if len(list) == 1 {
			did = "“" + short(list[0].title, 60) + "” at " + clock(list[0].At)
		}
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Sound, what: "Added " + did, changed: true}, nil)
		return a.did(what, out, nil)
	})
}

// oneSound sets the level and the fades of one clip.
func (a asker) oneSound(ctx context.Context, timeline, clip string, db *float64, in, out float64) (any, error) {
	switch {
	case db == nil && in == 0 && out == 0:
		return nil, mcp.Refusal("Say how loud, or how to fade it.")
	case db != nil && (*db < -60 || *db > 12):
		return nil, mcp.Refusal("The level goes from -60 to 12 decibels.")
	case in < 0 || out < 0 || in > 30 || out > 30:
		return nil, mcp.Refusal("A fade can take up to 30 seconds.")
	}
	return a.change(ctx, timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		clips, _, _, err := a.premiere.Clips(ctx, t.ID)
		if err != nil {
			return nil, premiereSays(err)
		}
		i := slices.IndexFunc(clips, func(c premiere.Clip) bool { return c.ID == clip && !c.Video })
		if i < 0 {
			return nil, mcp.Refusal("There's no sound clip with that id on this timeline. They are in premiere_timeline.")
		}
		const what = "change a sound in Premiere"
		c, got, done := clips[i], object{"timeline": t.ID, "clip": clip}, []string{}
		if db != nil {
			if err := a.premiere.Level(ctx, at, clip, *db); err != nil {
				return a.did(what, nil, premiereSays(err))
			}
			got["db"] = *db
			done = append(done, fmt.Sprintf("%+g decibels", *db))
		}
		for _, f := range []struct {
			long float64
			up   bool
			key  string
			say  string
		}{{in, true, "fade_in", "fades in"}, {out, false, "fade_out", "fades out"}} {
			if f.long == 0 {
				continue
			}
			long, err := a.premiere.Fade(ctx, at, clip, f.up, min(f.long, (c.End-c.Start)/2))
			if err != nil {
				so := ""
				if len(done) > 0 {
					so = " Set before that: " + strings.Join(done, ", ") + "."
				}
				return a.did(what, nil, mcp.Refusal(sentence(premiereSays(err))+so))
			}
			got[f.key] = round(long)
			done = append(done, f.say)
		}
		a.worked(worked{project: at.Project, timeline: t.ID, step: edits.Sound, what: "“" + short(c.Name, 60) + "” at " + clock(c.Start) + ": " + strings.Join(done, ", "), changed: true}, nil)
		return a.did(what, got, nil)
	})
}

// cutNear finds the clip to put a transition on: the one that begins at the cut, or else the one that ends there.
func cutNear(clips []premiere.Clip, track int, at float64) (clip premiere.Clip, start, ok bool) {
	best := nearCut
	for _, c := range clips {
		if !c.Video || c.Track != track {
			continue
		}
		if d := math.Abs(c.Start - at); d < best || d == best && !start {
			best, clip, start, ok = d, c, true, true
		}
		if d := math.Abs(c.End - at); d < best {
			best, clip, start, ok = d, c, false, true
		}
	}
	return clip, start, ok
}

func (a asker) premiereTransition(ctx context.Context, args struct {
	Timeline string  `json:"timeline"`
	At       float64 `json:"at"`
	Kind     string  `json:"kind"`
	Seconds  float64 `json:"seconds"`
	Track    int     `json:"track"`
}) (any, error) {
	if args.Seconds == 0 {
		args.Seconds = 0.6
	}
	names := map[string]string{premiere.Dissolve: "A dissolve", premiere.Black: "Through black", premiere.White: "Through white"}
	switch {
	case names[args.Kind] == "":
		return nil, mcp.Refusal("The kinds are dissolve, black and white.")
	case args.Seconds < 0.1 || args.Seconds > 5:
		return nil, mcp.Refusal("A transition can take from 0.1 to 5 seconds.")
	}
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		clips, _, _, err := a.premiere.Clips(ctx, t.ID)
		if err != nil {
			return nil, premiereSays(err)
		}
		c, start, ok := cutNear(clips, args.Track, args.At)
		if !ok {
			return nil, mcp.Refusal("There's no cut there on that track. The clips and their times are in premiere_timeline.")
		}
		const what = "add a transition in Premiere"
		where := c.End
		if start {
			where = c.Start
		}
		long, err := a.premiere.Change(ctx, at, c.ID, args.Kind, start, min(args.Seconds, c.End-c.Start))
		if err != nil {
			return a.did(what, nil, premiereSays(err))
		}
		out := object{"timeline": t.ID, "at": round(where), "kind": args.Kind, "seconds": round(long)}
		if long < args.Seconds-0.05 {
			out["check"] = "Premiere made it shorter than asked, most likely for want of footage beside the cut."
		}
		a.worked(worked{project: at.Project, timeline: t.ID, what: names[args.Kind] + " at " + clock(where), changed: true}, nil)
		return a.did(what, out, nil)
	})
}
