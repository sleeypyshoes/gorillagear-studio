package hub

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/mcp"
	"github.com/sleeypyshoes/gorillagear-studio/internal/premiere"
)

// Single clips: seeing them all at once, and placing, moving and removing them on an AI's own copy. Every change is tried on
// paper first, one after the other, so that a list with a mistake in it changes nothing. Nothing is ever written over.

const (
	mostChanges = 60
	mostAdded   = 50 // files in one call
	mostInList  = 300
	mostTracks  = 40
	sameMoment  = 0.02 // seconds: less than a frame
)

// What an AI may bring into a Premiere project: pictures and sound, never another project or an edit.
var bringable = strings.Fields(".mp4 .mov .mxf .m4v .avi .mts .m2ts .mpg .mpeg .webm .braw .r3d .wav .mp3 .aif .aiff .m4a .aac .flac .ogg .png .jpg .jpeg .tif .tiff .psd .ai .bmp .gif .webp .heic")

func (h *Hub) clipTools() []mcp.Tool {
	return []mcp.Tool{
		{Name: "premiere_clips", Title: "See every clip", Reads: true, Required: []string{"timeline"},
			Description: "Every clip on a timeline in one go, by track, with Premiere's own track names: V1 is the lowest picture, A1 the first sound. For each: its id, name, start and end on the timeline, where in its source it begins (from), its item in the project, what it is linked to, its level in decibels, and how its picture is scaled and placed when that was changed. off is one that is switched off. black is every stretch with no picture on the V tracks asked for: ask for V1 alone to find holes in the main picture, as a see-through graphic above one counts as picture. Read it again before each round of changes, as the person may be editing too. For a long timeline ask for some tracks or a stretch of time.",
			Input: object{"timeline": text("The timeline's id, from premiere_project"), "tracks": object{"type": "array", "maxItems": mostTracks, "items": object{"type": "string"}, "description": "Only these, such as V3 or A2. All if left out"},
				"start": seconds("Only what is there after this moment"), "end": seconds("Only what is there before this moment")}, Do: withArgs(h.premiereClips)},
		{Name: "premiere_files", Title: "See the project's files", Reads: true,
			Description: "What is in the Premiere project that is open: its files, timelines and folders, with the id of each, for placing them with premiere_change.",
			Input:       object{"folder": text("One of its folders, with / between a folder and one inside it. Leave it out for the top"), "find": text("Part of a name")}, Do: withArgs(h.premiereFiles)},
	}
}

func (a asker) clipEdits() []mcp.Tool {
	return []mcp.Tool{
		{Name: "premiere_change", Title: "Change clips", Required: []string{"timeline", "changes"},
			Description: "Place, move, trim and remove clips on your copy, set how loud they are, switch them off and on, name tracks and take the empty ones away: up to 60 changes in one call, done in order. Read premiere_clips first. The whole list is checked before anything is done, and a clip never goes where another one is: remove or move that one first. Removing leaves the gap, and premiere_cut closes gaps. A clip that is moved keeps its effects, and a graphic its words. Trimming changes where a clip begins or ends without moving what it shows, as far as its source goes, so a hole in the picture is filled by trimming the clip beside it with alone. To swap a clip, remove it and place the other in the same list. What is linked to a clip, such as its sound, moves in time, is trimmed and goes with it unless alone is true; a change of track is for that clip only. Tracks are written as Premiere shows them, V1 or A1. One above the last is made. Look with premiere_look afterwards.",
			Input: object{"timeline": text(ownCopy), "changes": object{"type": "array", "minItems": 1, "maxItems": mostChanges, "description": "In the order they are to be done", "items": object{"type": "object", "additionalProperties": false, "required": []string{"do"},
				"properties": object{"do": pick("place puts something from the project on the timeline and needs item, at, seconds, and track or sound_track or both. move needs clip, and at or track or both. trim needs clip, and either at, its new beginning, or end. A still picture is only trimmed at its end. remove needs clip. level needs clip and db. switch needs clip and on. name needs track and name. tidy takes away every empty track and needs nothing else, and only name can follow it, with the new numbers",
					"place", "move", "trim", "remove", "level", "switch", "name", "tidy"),
					"clip": text("Its id, from premiere_clips"), "item": text("Its id, from premiere_files, premiere_add_files or premiere_clips"),
					"track": text("Such as V3 or A2. To place only the sound of something, use sound_track alone"), "sound_track": text("With place: where its sound goes. If it's left out, only the picture is placed"),
					"at": seconds("When it begins on the timeline"), "end": seconds("With trim: when it ends on the timeline"), "from": seconds("With place: where in the source to begin. The start if left out"), "seconds": seconds("With place: how long it is"),
					"db":    object{"type": "number", "minimum": -60, "maximum": 12, "description": "Decibels. 0 is as recorded"},
					"on":    object{"type": "boolean", "description": "false switches the clip off, true on"},
					"alone": object{"type": "boolean", "description": "With move, trim or remove: true leaves what it is linked to where it is"}, "name": text("The track's new name")}}}},
			Do: withArgs(a.premiereChange)},
		{Name: "premiere_add_files", Title: "Bring files into Premiere", Required: []string{"timeline", "files"},
			Description: "Bring videos, sounds and pictures on this computer into the Premiere project, into a folder in it. The files stay where they are and nothing is put on a timeline: premiere_change places them, by the ids in the answer. One that is in that folder already isn't brought in twice.",
			Input: object{"timeline": text(ownCopy), "files": object{"type": "array", "minItems": 1, "maxItems": mostAdded, "items": object{"type": "string"}, "description": "The full path of each"},
				"folder": text("The folder in the project, made at the top if it isn't there. Added files if left out")}, Do: withArgs(a.premiereAddFiles)},
		{Name: "premiere_save", Title: "Save the Premiere project", Risky: true,
			Description: "Save the Premiere project that is open, as Ctrl+S does. Everything in it is saved, what the person changed too, so do it when they ask or when a piece of work is done. The file as it was is backed up first. Only for a project you have a copy to work on in.",
			Do:          plainTool(a.premiereSave)},
	}
}

// ---- Seeing

func trackOf(label string) (video bool, index int, ok bool) {
	label = strings.ToUpper(strings.TrimSpace(label))
	var n int
	if len(label) < 2 || label[0] != 'V' && label[0] != 'A' {
		return false, 0, false
	}
	for _, d := range label[1:] {
		if d < '0' || d > '9' || n > 999 {
			return false, 0, false
		}
		n = n*10 + int(d-'0')
	}
	return label[0] == 'V', n - 1, n > 0
}

func (h *Hub) premiereClips(ctx context.Context, args struct {
	Timeline string   `json:"timeline"`
	Tracks   []string `json:"tracks"`
	Start    float64  `json:"start"`
	End      float64  `json:"end"`
}) (any, error) {
	if args.Timeline == "" {
		return nil, mcp.Refusal("Say which timeline.")
	}
	want := map[string]bool{}
	for _, t := range args.Tracks {
		video, index, ok := trackOf(t)
		if !ok {
			return nil, mcp.Refusal("Tracks are written as V1 or A1.")
		}
		want[premiere.Label(video, index)] = true
	}
	tracks, err := h.premiere.Tracks(ctx, args.Timeline, true)
	if err != nil {
		return nil, premiereSays(err)
	}
	h.readTimeline(args.Timeline)
	list, count, end, pictures, seen := []object{}, 0, 0.0, false, [][2]float64{}
	for _, t := range tracks {
		label := premiere.Label(t.Video, t.Index)
		for _, c := range t.Clips {
			end = max(end, c.End)
		}
		if len(want) > 0 && !want[label] {
			continue
		}
		pictures = pictures || t.Video
		clips := []object{}
		for _, c := range t.Clips {
			if c.End <= args.Start || args.End > 0 && c.Start >= args.End {
				continue
			}
			clips = append(clips, shownClip(c))
			if t.Video && !bool(t.Muted) && (c.Enabled == nil || bool(*c.Enabled)) {
				seen = append(seen, [2]float64{c.Start, c.End})
			}
		}
		count += len(clips)
		one := object{"track": label, "name": t.Name, "clips": clips}
		if t.Muted {
			one["heard"] = false
			if t.Video {
				delete(one, "heard")
				one["seen"] = false
			}
		}
		if t.Locked {
			one["locked"] = true
		}
		changes := [][2]float64{}
		for _, c := range t.Changes {
			changes = append(changes, [2]float64{round(c.Start), round(c.End)})
		}
		if len(changes) > 0 {
			one["transitions"] = changes
		}
		list = append(list, one)
	}
	out := object{"timeline": args.Timeline, "seconds": round(end), "clips": count, "tracks": list}
	if until := end; pictures {
		if args.End > 0 {
			until = min(end, args.End)
		}
		out["black"] = holes(seen, args.Start, until)
	}
	return out, nil
}

// holes are the stretches that nothing covers.
func holes(covered [][2]float64, start, end float64) [][2]float64 {
	slices.SortFunc(covered, func(a, b [2]float64) int { return cmp.Compare(a[0], b[0]) })
	exact := func(s float64) float64 { return math.Round(s*1000) / 1000 }
	out := [][2]float64{}
	for _, c := range append(covered, [2]float64{end, end}) {
		if to := min(c[0], end); to-start > sameMoment {
			out = append(out, [2]float64{exact(start), exact(to)})
		}
		start = max(start, c[1])
	}
	return out
}

func shownClip(c premiere.Clip) object {
	exact := func(s float64) float64 { return math.Round(s*1000) / 1000 }
	one := object{"clip": c.ID, "name": c.Name, "start": exact(c.Start), "end": exact(c.End), "from": exact(c.In)}
	if c.Item != "" {
		one["item"] = c.Item
	}
	if c.Speed != 0 && c.Speed != 1 {
		one["speed"] = c.Speed
	}
	if c.Enabled != nil && !*c.Enabled {
		one["off"] = true
	}
	if len(c.Linked) > 0 {
		one["linked"] = c.Linked
	}
	if c.DB != nil {
		one["db"] = math.Round(*c.DB*10)/10 + 0 // never -0
	}
	if c.Moves {
		one["db_changes"] = true
	}
	picture := object{}
	for what, is := range c.Picture {
		n, number := is.(float64)
		switch {
		case what == "animated":
			if list, _ := is.([]any); len(list) > 0 {
				picture[what] = list
			}
		case what == "position":
			if xy, _ := is.([]any); len(xy) == 2 && (xy[0] != 0.5 || xy[1] != 0.5) {
				picture[what] = xy
			}
		case number && n != map[string]float64{"scale": 100, "opacity": 100}[what]:
			picture[what] = math.Round(n*100) / 100
		}
	}
	if len(picture) > 0 {
		one["picture"] = picture
	}
	return one
}

func (h *Hub) premiereFiles(ctx context.Context, args struct {
	Folder string `json:"folder"`
	Find   string `json:"find"`
}) (any, error) {
	p, err := h.premiere.Project(ctx)
	if err != nil {
		return nil, premiereSays(err)
	}
	all, err := h.premiere.In(ctx, p.Path, strings.Trim(args.Folder, "/ "))
	if err != nil {
		return nil, premiereSays(err)
	}
	list, more := []object{}, 0
	for _, i := range all {
		if !strings.Contains(strings.ToLower(i.Name), strings.ToLower(strings.TrimSpace(args.Find))) {
			continue
		}
		if len(list) == mostInList {
			more++
			continue
		}
		one := object{"item": i.ID, "name": i.Name}
		if i.Kind == "bin" {
			one["folder"] = true
		}
		if i.Media != "" {
			one["file"] = i.Media
		}
		list = append(list, one)
	}
	out := object{"project": p.Name, "items": list}
	if more > 0 {
		out["not_shown"] = more
	}
	return out, nil
}

// ---- Changing

type clipChange struct {
	Do         string   `json:"do"`
	Clip       string   `json:"clip"`
	Item       string   `json:"item"`
	Track      string   `json:"track"`
	SoundTrack string   `json:"sound_track"`
	At         *float64 `json:"at"`
	End        *float64 `json:"end"`
	From       float64  `json:"from"`
	Seconds    float64  `json:"seconds"`
	DB         *float64 `json:"db"`
	On         *bool    `json:"on"`
	Alone      bool     `json:"alone"`
	Name       string   `json:"name"`
}

// spot is a clip on paper: where it is, or will be by then.
type spot struct {
	id         string
	name       string
	video      bool
	track      int
	start, end float64
	from       float64 // where in its source it begins
	speed      float64
	linked     []string
	unsure     bool // Premiere can't say what it is linked to
}

// paper is a timeline to try changes on.
type paper struct {
	spots        []*spot
	tracks       map[bool]int // true for pictures
	locked       map[string]bool
	changes      map[string][][2]float64 // fades and transitions, by track
	video, audio int                     // how many there are now
	most         map[bool]int            // and before the empty ones go
	tidied       bool
}

func onPaper(tracks []premiere.Track) *paper {
	p := &paper{tracks: map[bool]int{}, locked: map[string]bool{}, changes: map[string][][2]float64{}}
	for _, t := range tracks {
		p.tracks[t.Video]++
		p.locked[premiere.Label(t.Video, t.Index)] = bool(t.Locked)
		for _, c := range t.Changes {
			l := premiere.Label(t.Video, t.Index)
			p.changes[l] = append(p.changes[l], [2]float64{c.Start, c.End})
		}
		for _, c := range t.Clips {
			p.spots = append(p.spots, &spot{c.ID, c.Name, t.Video, t.Index, c.Start, c.End, c.In, c.Speed, c.Linked, c.Linked == nil})
		}
	}
	p.most = map[bool]int{}
	p.video, p.audio = p.tracks[true], p.tracks[false]
	return p
}

func (p *paper) find(id string) *spot {
	for _, s := range p.spots {
		if s.id == id && id != "" {
			return s
		}
	}
	return nil
}

// inWay is a clip on a track at that time, other than those that are going.
func (p *paper) inWay(video bool, track int, start, end float64, but ...*spot) *spot {
	for _, s := range p.spots {
		if s.video == video && s.track == track && s.start < end-sameMoment && s.end > start+sameMoment && !slices.Contains(but, s) {
			return s
		}
	}
	return nil
}

// changing is whether a fade or a transition touches a stretch of a track.
func (p *paper) changing(video bool, track int, start, end float64) bool {
	return slices.ContainsFunc(p.changes[premiere.Label(video, track)], func(c [2]float64) bool { return c[0] <= end+sameMoment && c[1] >= start-sameMoment })
}

// group is a clip and what goes along with it.
func (p *paper) group(s *spot, alone bool) ([]*spot, error) {
	if alone {
		return []*spot{s}, nil
	}
	if s.unsure {
		return nil, mcp.Refusal("Premiere can't say what that clip is linked to. Give alone as true to change only this one.")
	}
	all := []*spot{s}
	for _, id := range s.linked {
		if o := p.find(id); o != nil && !slices.Contains(all, o) {
			all = append(all, o)
		}
	}
	return all, nil
}

// onto reads a track's name, and makes room for one that isn't there yet: only the next one up.
func (p *paper) onto(label string) (video bool, track int, err error) {
	video, track, ok := trackOf(label)
	switch {
	case !ok:
		return false, 0, mcp.Refusal("Tracks are written as V1 or A1.")
	case p.tidied && track >= p.tracks[video]:
		return false, 0, mcp.Refusal(fmt.Sprintf("There's no track %s once the empty ones are gone.", premiere.Label(video, track)))
	case track > p.tracks[video] || track >= mostTracks:
		return false, 0, mcp.Refusal(fmt.Sprintf("There's no track %s. The next new one would be %s.", premiere.Label(video, track), premiere.Label(video, p.tracks[video])))
	case p.locked[premiere.Label(video, track)]:
		return false, 0, mcp.Refusal(fmt.Sprintf("Track %s is locked. The person can unlock it.", premiere.Label(video, track)))
	}
	p.tracks[video] = max(p.tracks[video], track+1)
	return video, track, nil
}

// free is the lowest track with nothing at that time, a new one if need be.
func (p *paper) free(video bool, start, end float64) int {
	for t := 0; ; t++ {
		if t < p.tracks[video] && (p.locked[premiere.Label(video, t)] || p.inWay(video, t, start, end) != nil) {
			continue
		}
		p.tracks[video] = max(p.tracks[video], t+1)
		return t
	}
}

func taken(video bool, track int, by *spot) error {
	return mcp.Refusal(fmt.Sprintf("“%s” is on %s there, from %.2f to %.2f. Nothing is ever written over.", short(by.name, 60), premiere.Label(video, track), by.start, by.end))
}

// step is a change with everything about it settled.
type step struct {
	clipChange
	video, audio         int  // tracks to place on
	picture, sound       bool // which of the two were asked for
	spot                 *spot
	source               float64 // where in its source it is to begin
	to                   int     // the track to move to
	trackFirst, retracks bool
	retimes              bool
	drop                 []premiere.Track // the empty ones, the highest first
}

// settle tries a change on paper, and leaves the paper as the timeline will be.
func (p *paper) settle(c clipChange) (step, error) {
	s := step{clipChange: c}
	if p.tidied && c.Do != "name" {
		return s, mcp.Refusal("Only name can come after tidy, as the tracks have new numbers by then.")
	}
	if c.At != nil && *c.At < 0 || c.End != nil && *c.End < 0 || c.From < 0 || c.Seconds < 0 {
		return s, mcp.Refusal("Times can't be less than 0.")
	}
	if slices.Contains([]string{"move", "trim", "remove", "level", "switch"}, c.Do) {
		if s.spot = p.find(c.Clip); s.spot == nil {
			return s, mcp.Refusal("There's no clip with that id by then. They are in premiere_clips.")
		}
	}
	free := func(who ...*spot) error {
		for _, w := range who {
			if l := premiere.Label(w.video, w.track); p.locked[l] {
				return mcp.Refusal(fmt.Sprintf("Track %s is locked. The person can unlock it.", l))
			}
		}
		return nil
	}
	switch c.Do {
	case "place":
		if c.Item == "" || c.At == nil || c.Seconds < 0.04 || c.Track == "" && c.SoundTrack == "" {
			return s, mcp.Refusal("To place something, give item, at, seconds, and track or sound_track.")
		}
		end := *c.At + c.Seconds
		for _, on := range []struct {
			label string
			video bool
			track *int
			asked *bool
		}{{c.Track, true, &s.video, &s.picture}, {c.SoundTrack, false, &s.audio, &s.sound}} {
			if on.label == "" {
				continue
			}
			video, track, err := p.onto(on.label)
			if err != nil {
				return s, err
			}
			if video != on.video {
				return s, mcp.Refusal("With place, track is where the picture goes, such as V3, and sound_track where the sound goes, such as A2.")
			}
			if by := p.inWay(video, track, *c.At, end); by != nil {
				return s, taken(video, track, by)
			}
			*on.track, *on.asked = track, true
		}
		// The half nobody asked for comes in too, where Premiere has one, and is taken off again: it needs somewhere empty
		if !s.picture {
			s.video = p.free(true, *c.At, end)
		} else if !s.sound {
			s.audio = p.free(false, *c.At, end)
		}
		for _, half := range []struct {
			asked, video bool
			track        int
		}{{s.picture, true, s.video}, {s.sound, false, s.audio}} {
			if half.asked {
				p.spots = append(p.spots, &spot{name: "the one placed before", video: half.video, track: half.track, start: *c.At, end: end})
			}
		}
	case "move":
		if c.At == nil && c.Track == "" {
			return s, mcp.Refusal("Say when it is to begin, or on which track.")
		}
		all, err := p.group(s.spot, c.Alone)
		if err != nil {
			return s, err
		}
		by, to := 0.0, s.spot.track
		if c.At != nil {
			by = *c.At - s.spot.start
		}
		if c.Track != "" {
			video, track, err := p.onto(c.Track)
			if err != nil {
				return s, err
			}
			if video != s.spot.video {
				return s, mcp.Refusal("A picture stays on the V tracks, and a sound on the A tracks.")
			}
			to = track
		}
		s.to, s.retracks, s.retimes = to, to != s.spot.track, math.Abs(by) >= 0.001
		if !s.retracks && !s.retimes {
			return s, mcp.Refusal("It is there already.")
		}
		if !s.retimes {
			all = all[:1]
		}
		if err := free(all...); err != nil {
			return s, err
		}
		for _, m := range all {
			on := m.track
			if m == s.spot {
				on = to
			}
			if m.start+by < 0 {
				return s, mcp.Refusal(fmt.Sprintf("“%s”, which is linked to it, would begin before the timeline does.", short(m.name, 60)))
			}
			if o := p.inWay(m.video, on, m.start+by, m.end+by, all...); o != nil {
				return s, taken(m.video, on, o)
			}
			// Premiere would leave it behind, or put it on the wrong clip
			if p.changing(m.video, m.track, m.start, m.end) || p.changing(m.video, on, m.start+by, m.end+by) || p.changing(m.video, on, m.start, m.end) {
				return s, mcp.Refusal(fmt.Sprintf("“%s” has a fade or a transition on it, or would touch one, and Studio can't move those. Remove the clip and place it again, or ask the person to move it.", short(m.name, 60)))
			}
		}
		if s.retracks && s.retimes {
			// Premiere does the two one after the other, so one of the ways there has to be clear
			at := s.spot
			s.trackFirst = p.inWay(at.video, to, at.start, at.end, at) == nil
			if !s.trackFirst && p.inWay(at.video, at.track, at.start+by, at.end+by, all...) != nil {
				return s, mcp.Refusal("Other clips are in the way of that move. Move it to an empty track at its new time first, then to the one you want.")
			}
		}
		s.spot.track = to
		for _, m := range all {
			m.start, m.end = m.start+by, m.end+by
		}
	case "trim":
		if (c.At == nil) == (c.End == nil) {
			return s, mcp.Refusal("Give either at, for a new beginning, or end. The other side is a change of its own.")
		}
		all, err := p.group(s.spot, c.Alone)
		if err != nil {
			return s, err
		}
		if err := free(all...); err != nil {
			return s, err
		}
		var first, last float64 // how far each side goes
		if c.At != nil {
			first = *c.At - s.spot.start
		} else {
			last = *c.End - s.spot.end
		}
		if math.Abs(first+last) < 0.001 {
			return s, mcp.Refusal("It is like that already.")
		}
		for _, m := range all {
			start, end, name := m.start+first, m.end+last, short(m.name, 60)
			switch {
			case m.speed != 0 && m.speed != 1:
				return s, mcp.Refusal(fmt.Sprintf("“%s” runs at another speed, and Studio can't trim those.", name))
			case end-start < 0.04:
				return s, mcp.Refusal(fmt.Sprintf("Nothing would be left of “%s”.", name))
			case start < 0 || m.from+first < 0:
				return s, mcp.Refusal(fmt.Sprintf("“%s” has nothing before that: its source, or the timeline, begins later.", name))
			case p.changing(m.video, m.track, m.start, m.end) || p.changing(m.video, m.track, start, end):
				return s, mcp.Refusal(fmt.Sprintf("“%s” has a fade or a transition on it, or would touch one, and Studio can't trim those.", name))
			}
			if o := p.inWay(m.video, m.track, start, end, all...); o != nil {
				return s, taken(m.video, m.track, o)
			}
		}
		s.source = s.spot.from + first
		for _, m := range all {
			m.start, m.end, m.from = m.start+first, m.end+last, m.from+first
		}
	case "tidy":
		p.most = map[bool]int{true: p.tracks[true], false: p.tracks[false]}
		for _, video := range []bool{true, false} {
			for t := p.tracks[video] - 1; t >= 0 && p.tracks[video] > 1; t-- {
				if l := premiere.Label(video, t); p.locked[l] || slices.ContainsFunc(p.spots, func(o *spot) bool { return o.video == video && o.track == t }) {
					continue
				}
				s.drop = append(s.drop, premiere.Track{Video: video, Index: t})
				p.tracks[video]--
				for _, o := range p.spots {
					if o.video == video && o.track > t {
						o.track--
					}
				}
				for n := t; n <= p.tracks[video]; n++ {
					p.locked[premiere.Label(video, n)] = p.locked[premiere.Label(video, n+1)]
				}
			}
		}
		if len(s.drop) == 0 {
			return s, mcp.Refusal("No track is empty.")
		}
		p.tidied = true
	case "remove":
		all, err := p.group(s.spot, c.Alone)
		if err != nil {
			return s, err
		}
		if err := free(all...); err != nil {
			return s, err
		}
		p.spots = slices.DeleteFunc(p.spots, func(o *spot) bool { return slices.Contains(all, o) })
		for _, m := range all { // its fades go with it
			l := premiere.Label(m.video, m.track)
			p.changes[l] = slices.DeleteFunc(p.changes[l], func(c [2]float64) bool { return c[0] >= m.start-sameMoment && c[1] <= m.end+sameMoment })
		}
	case "level":
		switch {
		case c.DB == nil || *c.DB < -60 || *c.DB > 12:
			return s, mcp.Refusal("Give a level from -60 to 12 decibels.")
		case s.spot.video:
			return s, mcp.Refusal("That's a picture. The level belongs to a clip on an A track.")
		}
	case "switch":
		if c.On == nil {
			return s, mcp.Refusal("Say whether the clip is on.")
		}
	case "name":
		if c.Name = strings.TrimSpace(c.Name); c.Name == "" || len(c.Name) > 60 {
			return s, mcp.Refusal("A track's name is between 1 and 60 letters.")
		}
		s.clipChange = c
		video, track, err := p.onto(c.Track)
		if err != nil {
			return s, err
		}
		s.picture, s.to = video, track
	default:
		return s, mcp.Refusal("The changes are place, move, trim, remove, level, switch, name and tidy.")
	}
	return s, nil
}

// doStep does one change for real.
func (a asker) doStep(ctx context.Context, at premiere.Place, s step) (placed []string, err error) {
	switch s.Do {
	case "place":
		picture, sound, err := a.premiere.Put(ctx, at, s.Item, s.video, s.audio, *s.At, s.From, s.From+s.Seconds)
		if err != nil {
			return nil, err
		}
		for _, half := range []struct {
			id    string
			asked bool
		}{{picture, s.picture}, {sound, s.sound}} {
			if half.id == "" {
				continue
			} else if half.asked {
				placed = append(placed, half.id)
			} else if err := a.premiere.TakeOff(ctx, at, half.id, true); err != nil {
				return placed, err
			}
		}
		switch {
		case s.picture && picture == "":
			return placed, premiere.Failed("there is no picture in it to place")
		case s.sound && sound == "":
			return placed, premiere.Failed("there is no sound in it to place")
		}
		return placed, nil
	case "move":
		retrack := func() error {
			if !s.retracks {
				return nil
			}
			id, err := a.premiere.ToTrack(ctx, at, s.spot.id, s.to)
			s.spot.id = id // later changes in the list mean this one
			return err
		}
		if s.trackFirst {
			if err := retrack(); err != nil {
				return nil, err
			}
		}
		if s.retimes {
			if err := a.premiere.Move(ctx, at, s.spot.id, *s.At, s.Alone); err != nil {
				return nil, err
			}
		}
		if !s.trackFirst {
			return nil, retrack()
		}
		return nil, nil
	case "trim":
		if s.At != nil {
			err = a.premiere.Begin(ctx, at, s.spot.id, s.source, s.Alone)
		} else {
			err = a.premiere.End(ctx, at, s.spot.id, *s.End, s.Alone)
		}
		if err != nil && strings.Contains(err.Error(), "ffprobe") {
			err = premiere.Failed("the file couldn't be measured. Studio does that with PiPrompter's tools, so PiPrompter has to be on this computer, and graphics can't be measured. The clip was left as it is")
		}
		return nil, err
	case "tidy":
		for _, t := range s.drop {
			if err := a.premiere.DropTrack(ctx, at, t.Video, t.Index); err != nil {
				return nil, err
			}
		}
		return nil, nil
	case "remove":
		return nil, a.premiere.TakeOff(ctx, at, s.spot.id, s.Alone)
	case "level":
		return nil, a.premiere.Level(ctx, at, s.spot.id, *s.DB)
	case "switch":
		return nil, a.premiere.Enable(ctx, at, s.spot.id, *s.On)
	}
	return nil, a.premiere.NameTrack(ctx, at, s.picture, s.to, s.Name)
}

func (a asker) premiereChange(ctx context.Context, args struct {
	Timeline string       `json:"timeline"`
	Changes  []clipChange `json:"changes"`
}) (any, error) {
	if len(args.Changes) == 0 || len(args.Changes) > mostChanges {
		return nil, mcp.Refusal(fmt.Sprintf("Give between 1 and %d changes.", mostChanges))
	}
	const what = "change clips in Premiere"
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		tracks, err := a.premiere.Tracks(ctx, t.ID, true)
		if err != nil {
			return nil, premiereSays(err)
		}
		p, steps := onPaper(tracks), []step{}
		for i, c := range args.Changes {
			s, err := p.settle(c)
			if err != nil {
				return nil, mcp.Refusal(fmt.Sprintf("Change %d, %s: %s Nothing was changed.", i+1, c.Do, err))
			}
			steps = append(steps, s)
		}
		if !p.tidied {
			p.most = p.tracks
		}
		for _, kind := range []struct {
			video bool
			has   int
		}{{true, p.video}, {false, p.audio}} {
			for n := kind.has; n < p.most[kind.video]; n++ {
				if err := a.premiere.AddTrack(ctx, at, kind.video); err != nil {
					return a.did(what, nil, mcp.Refusal(sentence(premiereSays(err))+" No clip was changed."))
				}
			}
		}
		if p.most[true]+p.most[false] > p.video+p.audio { // the new ones have to be above the others
			now, err := a.premiere.Tracks(ctx, t.ID, false)
			if err != nil {
				return a.did(what, nil, premiereSays(err))
			}
			is := onPaper(now)
			moved := len(is.spots) != len(onPaper(tracks).spots) || is.tracks[true] < p.most[true] || is.tracks[false] < p.most[false]
			for _, was := range onPaper(tracks).spots {
				s := is.find(was.id)
				moved = moved || s == nil || s.track != was.track
			}
			if moved {
				return a.did(what, nil, mcp.Refusal("The new tracks aren't where they were expected. No clip was changed. Read premiere_clips again."))
			}
		}
		said, counts := []object{}, map[string]int{}
		for i, s := range steps {
			placed, err := a.doStep(ctx, at, s)
			if err != nil {
				if i > 0 {
					a.worked(worked{project: at.Project, timeline: t.ID, what: summed(counts), changed: true}, nil)
				}
				return a.did(what, nil, mcp.Refusal(fmt.Sprintf("%s That was change %d, %s. The %d before it were done and the ones after it weren't. Read premiere_clips before going on.", sentence(premiereSays(err)), i+1, s.Do, i)))
			}
			counts[s.Do]++
			switch {
			case s.Do == "place":
				said = append(said, object{"change": i + 1, "clips": placed})
			case s.retracks && s.spot.id != s.Clip:
				said = append(said, object{"change": i + 1, "clip": s.Clip, "now": s.spot.id})
			}
		}
		out := object{"timeline": t.ID, "done": len(steps)}
		if len(said) > 0 {
			out["new_ids"] = said
		}
		a.worked(worked{project: at.Project, timeline: t.ID, what: summed(counts), changed: true}, nil)
		return a.did(what, out, nil)
	})
}

// summed is a list of changes in a few words, for the person.
func summed(counts map[string]int) string {
	list := []string{}
	for _, k := range [][2]string{{"place", "placed"}, {"move", "moved"}, {"trim", "trimmed"}, {"remove", "removed"}, {"level", "set the level of"}, {"switch", "switched off or on"}} {
		if n := counts[k[0]]; n == 1 {
			list = append(list, k[1]+" 1 clip")
		} else if n > 1 {
			list = append(list, fmt.Sprintf("%s %d clips", k[1], n))
		}
	}
	if counts["name"] > 0 {
		list = append(list, "named a track")
	}
	if counts["tidy"] > 0 {
		list = append(list, "took away the empty tracks")
	}
	all := strings.Join(list, ", ")
	return strings.ToUpper(all[:1]) + all[1:]
}

// ---- Files, and saving

func (a asker) premiereAddFiles(ctx context.Context, args struct {
	Timeline string   `json:"timeline"`
	Files    []string `json:"files"`
	Folder   string   `json:"folder"`
}) (any, error) {
	folder := strings.TrimSpace(args.Folder)
	if folder == "" {
		folder = "Added files"
	}
	switch {
	case len(args.Files) == 0 || len(args.Files) > mostAdded:
		return nil, mcp.Refusal(fmt.Sprintf("Give between 1 and %d files.", mostAdded))
	case len(folder) > 80 || strings.ContainsAny(folder, `/\`):
		return nil, mcp.Refusal("The folder is one at the top of the project, with a short name and no / in it.")
	}
	files := []string{}
	for _, given := range args.Files {
		path := strings.Trim(strings.TrimSpace(given), `"`)
		// A name on another computer would have this one sign in to it
		if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || !filepath.IsAbs(path) {
			return nil, mcp.Refusal("Give the full path of a file on this computer, not " + clean(given) + ". Nothing was brought in.")
		}
		path = filepath.Clean(path)
		if !slices.Contains(bringable, strings.ToLower(filepath.Ext(path))) {
			return nil, mcp.Refusal(clean(filepath.Base(path)) + " isn't a video, a sound or a picture that Studio brings in. Nothing was brought in.")
		}
		if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
			return nil, mcp.Refusal("There's no file at " + clean(path) + ". Nothing was brought in.")
		}
		if !slices.ContainsFunc(files, func(f string) bool { return premiere.SamePath(f, path) }) {
			files = append(files, path)
		}
	}
	const what = "bring files into Premiere"
	return a.change(ctx, args.Timeline, func(ctx context.Context, at premiere.Place, t premiere.Timeline) (any, error) {
		bin, there, err := a.premiere.Bin(ctx, at, folder)
		if err != nil {
			return a.did(what, nil, premiereSays(err))
		}
		is := func(f string) func(premiere.Item) bool {
			return func(i premiere.Item) bool { return premiere.SamePath(i.Media, f) }
		}
		fresh := slices.DeleteFunc(slices.Clone(files), func(f string) bool { return slices.ContainsFunc(there, is(f)) })
		if len(fresh) > 0 {
			got, err := a.premiere.Bring(ctx, at, bin, fresh)
			if err != nil {
				return a.did(what, nil, premiereSays(err))
			}
			there = append(there, got...)
			a.worked(worked{project: at.Project, timeline: t.ID, what: fmt.Sprintf("Brought %d files into “%s”", len(fresh), folder)}, nil)
		}
		list := []object{}
		for _, f := range files {
			if i := slices.IndexFunc(there, is(f)); i >= 0 {
				list = append(list, object{"item": there[i].ID, "name": there[i].Name, "file": f})
			}
		}
		return a.did(what, object{"folder": folder, "items": list, "were_there": len(files) - len(fresh)}, nil)
	})
}

func (a asker) premiereSave(ctx context.Context) (any, error) {
	mine := func(ctx context.Context) (premiere.Project, error) {
		p, err := a.premiere.Project(ctx)
		if err != nil {
			return p, premiereSays(err)
		}
		if !slices.ContainsFunc(p.Timelines, func(t premiere.Timeline) bool { return a.mayEdit(p, t.ID) }) {
			return p, mcp.Refusal("You have nothing of your own in the project that is open. Ask the person to press Ctrl+S.")
		}
		return p, a.mayWork(p.Path, "")
	}
	was, err := mine(ctx)
	if err != nil {
		return nil, err
	}
	return a.wait("premiere save "+was.Path, "save the Premiere project “"+short(was.Name, 60)+"”", "Everything in it is saved, your own changes too. The file as it was is backed up first.", func(ctx context.Context) (any, error) {
		if !a.premiere.On() {
			return nil, mcp.Refusal("Premiere has been switched off in Studio.")
		}
		if !a.editing.TryLock() {
			return nil, mcp.Refusal("Premiere is still busy with the last change. Wait a minute, then save again.")
		}
		defer a.editing.Unlock()
		p, err := mine(ctx)
		if err != nil {
			return nil, err
		}
		if p.Path != was.Path {
			return nil, mcp.Refusal("Another project is open now. Nothing was saved.")
		}
		backup, err := a.premiere.Backup(ctx, p.Path)
		if err != nil {
			return nil, premiereSays(err)
		}
		if err := a.premiere.Save(ctx, p.Path); err != nil {
			return nil, premiereSays(err)
		}
		a.worked(worked{project: p.Path, what: "Saved the project"}, nil)
		return object{"saved": p.Path, "backup": backup}, nil
	})
}
