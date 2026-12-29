package timeline

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

// A project's edit laid out flat: every clip where it plays, with nothing inside anything else. Audition can't open a timeline
// that holds other timelines, and AnySync shows the clips themselves.

// Flat is an edit as plain clips on tracks.
type Flat struct {
	Name   string      `json:"name"`
	FPS    float64     `json:"fps"`
	Width  int         `json:"width"`
	Height int         `json:"height"`
	Length float64     `json:"seconds"`
	Parts  []FlatPart  `json:"parts"`
	Tracks []FlatTrack `json:"tracks"`
}

type FlatPart struct {
	Number int     `json:"number"`
	Name   string  `json:"name"`
	Start  float64 `json:"start"`
	Length float64 `json:"length"`
	Gap    string  `json:"gap,omitempty"` // why there is nothing here
}

type FlatTrack struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // "video" or "audio"
	Clips []Clip `json:"clips"`
}

// Clip is a stretch of one file. All times are in seconds.
type Clip struct {
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	Start  float64 `json:"start"`
	Length float64 `json:"length"`
	In     float64 `json:"in"`
	Whole  float64 `json:"whole"` // how long the file is, or 0
	Rate   int     `json:"-"`     // of its sound, in samples a second, or 0
	Sides  int     `json:"-"`     // how many channels, or 0
	On     bool    `json:"on"`    // heard, or the camera that is live
	track  string
	kind   string
}

// Pictures says whether there is anything to see in it.
func (f Flat) Pictures() bool {
	return slices.ContainsFunc(f.Tracks, func(t FlatTrack) bool { return t.Kind == "video" })
}

const (
	picture  = "video"
	sound    = "audio"
	deepest  = 8 // timelines inside timelines
	maxClips = 50000
)

// Flatten lays the parts out one after another, as Join does.
func Flatten(name string, parts []Part) (Flat, error) {
	f := Flat{Name: name, Parts: []FlatPart{}, Tracks: []FlatTrack{}}
	at := 0.0
	var clips []Clip
	for _, p := range parts {
		here := FlatPart{Number: p.Number, Name: p.Name, Start: at}
		for i, dir := range p.Folders {
			r, _, ok := load(dir, fmt.Sprintf("f%d-%d-", p.Number, i))
			if !ok {
				continue
			}
			if f.FPS == 0 {
				f.FPS = r.fps
				if s := r.main.find("media", "video", "format", "samplecharacteristics"); s != nil {
					f.Width, f.Height = int(number(s.get("width"))), int(number(s.get("height")))
				}
			}
			long := math.Max(1, math.Round(r.seconds()*f.FPS)) / f.FPS
			for _, c := range r.clips() {
				if c.Start+c.Length > long {
					c.Length = long - c.Start
				}
				if c.Length <= 0 {
					continue
				}
				c.Start += at
				clips = append(clips, c)
			}
			at += long
			here.Length += long
		}
		if here.Length == 0 {
			here.Gap = "Not recorded yet"
			if len(p.Folders) > 0 {
				here.Gap = "Recorded but not edited yet"
			}
			here.Length = gapFor
			at += gapFor
		}
		f.Parts = append(f.Parts, here)
	}
	if len(clips) == 0 {
		return f, ErrNone
	}
	f.Length = at
	f.Tracks = tracks(clips)
	return f, nil
}

func (n *node) find(names ...string) *node {
	for _, name := range names {
		if n == nil {
			return nil
		}
		n = n.kid(name)
	}
	return n
}

// tracks sorts clips into tracks by what they are: a camera, or a version of the sound. Two that would lie on each other get
// a track each.
func tracks(clips []Clip) []FlatTrack {
	slices.SortStableFunc(clips, func(a, b Clip) int { return cmp.Compare(a.Start, b.Start) })
	type key struct{ kind, name string }
	var order []key
	by := map[key][]Clip{}
	for _, c := range clips {
		k := key{c.kind, c.track}
		if _, had := by[k]; !had {
			order = append(order, k)
		}
		by[k] = append(by[k], c)
	}
	slices.SortStableFunc(order, func(a, b key) int {
		if a.kind != b.kind {
			return cmp.Compare(b.kind, a.kind) // pictures first
		}
		return cmp.Compare(a.name, b.name)
	})
	out := []FlatTrack{}
	for _, k := range order {
		var lanes [][]Clip
	each:
		for _, c := range by[k] {
			for i, lane := range lanes {
				if last := lane[len(lane)-1]; last.Start+last.Length <= c.Start+0.0005 {
					lanes[i] = append(lane, c)
					continue each
				}
			}
			lanes = append(lanes, []Clip{c})
		}
		for i, lane := range lanes {
			name := k.name
			if i > 0 {
				name = fmt.Sprintf("%s (%d)", name, i+1)
			}
			out = append(out, FlatTrack{Name: name, Kind: k.kind, Clips: lane})
		}
	}
	return out
}

// ---- One recording, taken apart

type reader struct {
	files     map[string]*node // written out in full once, then named
	sequences map[string]*node
	angles    map[string]*node
	out       []Clip
}

// clips is everything that plays on a recording's timeline.
func (r recording) clips() []Clip {
	d := reader{files: map[string]*node{}, sequences: map[string]*node{}, angles: map[string]*node{}}
	for _, k := range r.kids {
		k.walk(func(n *node) {
			switch id := n.id(); {
			case id == "" || len(n.kids) == 0:
			case n.name == "file":
				d.files[id] = n
			case n.name == "sequence":
				d.sequences[id] = n
			case n.name == "clip":
				d.angles[id] = n
			}
		})
	}
	d.read(r.main, 0, 0, r.seconds(), true, picture, 0)
	d.read(r.main, 0, 0, r.seconds(), true, sound, 0)
	// A sound with two sides is there once for each. It is one clip
	slices.SortStableFunc(d.out, func(a, b Clip) int {
		return cmp.Or(cmp.Compare(a.kind, b.kind), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Start, b.Start), cmp.Compare(a.In, b.In))
	})
	same := func(a, b Clip) bool {
		near := func(x, y float64) bool { return math.Abs(x-y) < 0.001 }
		return a.kind == b.kind && a.Path == b.Path && near(a.Start, b.Start) && near(a.In, b.In) && near(a.Length, b.Length)
	}
	var out []Clip
	for _, c := range d.out {
		if n := len(out); n > 0 && same(out[n-1], c) {
			out[n-1].On = out[n-1].On || c.On
			continue
		}
		out = append(out, c)
	}
	return out
}

func isOff(n *node) bool { return strings.EqualFold(n.get("enabled"), "false") }

// read takes what plays between from and to on a timeline, and puts it at at. on is false inside something switched off.
func (d *reader) read(seq *node, at, from, to float64, on bool, kind string, deep int) {
	fps, media := rate(seq), seq.find("media", kind)
	if fps == 0 || media == nil || deep > deepest {
		return
	}
	for _, track := range media.kids {
		if track.name != "track" {
			continue
		}
		heard := on && !isOff(track)
		for i, item := range track.kids {
			if item.name != "clipitem" {
				continue
			}
			start, end, in := edges(track.kids, i, fps)
			if end <= start || end <= from || start >= to {
				continue
			}
			if start < from {
				in, start = in+from-start, from
			}
			d.item(item, at+start-from, min(end, to)-start, in, heard && !isOff(item), kind, trackName(track), deep)
		}
	}
}

// edges is where a clip begins and ends on its track, and where in its source it begins, in seconds. Beside a crossfade
// the edge is written -1, with the frames it lends: the cut is then in the middle of the crossfade.
func edges(track []*node, i int, fps float64) (start, end, in float64) {
	item := track[i]
	own := rate(item)
	if own == 0 {
		own = fps
	}
	s, e := number(item.get("start")), number(item.get("end"))
	in, out := number(item.get("in"))/own, number(item.get("out"))/own
	middle := func(n int) (float64, float64, bool) {
		if n < 0 || n >= len(track) || track[n].name != "transitionitem" {
			return 0, 0, false
		}
		a, b := number(track[n].get("start"))/fps, number(track[n].get("end"))/fps
		return a, (a + b) / 2, true
	}
	start, end = s/fps, e/fps
	if a, mid, ok := middle(i - 1); s < 0 && ok {
		start, in = mid, in+mid-a
	} else if s < 0 {
		start = end - (out - in)
	}
	if _, mid, ok := middle(i + 1); e < 0 && ok {
		end = mid
	} else if e < 0 {
		end = start + out - in
	}
	return start, end, in
}

func trackName(track *node) string {
	for _, a := range track.attr {
		if a.Name.Local == "TrackName" {
			return a.Value
		}
	}
	return ""
}

func (d *reader) item(item *node, at, length, in float64, on bool, kind, track string, deep int) {
	if len(d.out) >= maxClips {
		return
	}
	if s := item.kid("sequence"); s != nil {
		if whole := d.sequences[s.id()]; whole != nil {
			d.read(whole, at, in, in+length, on, kind, deep+1)
		}
		return
	}
	if m := item.kid("multiclip"); m != nil {
		for _, angle := range m.kids {
			if angle.name != "angle" || kind != picture {
				continue
			}
			clip := angle.kid("clip")
			if clip == nil {
				continue
			}
			if whole := d.angles[clip.id()]; whole != nil {
				clip = whole
			}
			inside := clip.find("media", "video", "track", "clipitem")
			if inside == nil {
				continue
			}
			fps := rate(inside)
			if fps == 0 {
				continue
			}
			// A camera lies in it from its own first frame, some way in
			began, long := number(inside.get("mediadelay"))/fps, number(inside.get("duration"))/fps
			a, b := max(in, began), min(in+length, began+long)
			if b > a {
				d.file(inside, at+a-in, b-a, a-began, on && strings.EqualFold(angle.get("activevideoangle"), "true"), kind, "")
			}
		}
		return
	}
	d.file(item, at, length, in, on, kind, track)
}

func (d *reader) file(item *node, at, length, in float64, on bool, kind, track string) {
	f := item.kid("file")
	if f == nil {
		return
	}
	if whole := d.files[f.id()]; whole != nil {
		f = whole
	}
	path := localPath(strings.TrimSpace(f.get("pathurl")))
	if path == "" {
		return
	}
	c := Clip{Path: path, Name: item.get("name"), Start: at, Length: length, In: max(0, in), On: on, kind: kind}
	if fps := rate(f); fps > 0 {
		c.Whole = number(f.get("duration")) / fps
	}
	if a := f.find("media", "audio"); a != nil {
		c.Sides = int(number(a.get("channelcount")))
		if s := a.kid("samplecharacteristics"); s != nil {
			c.Rate = int(number(s.get("samplerate")))
		}
	}
	c.track = cmp.Or(version(path), camera(path), track, map[string]string{picture: "Picture", sound: "Sound"}[kind])
	d.out = append(d.out, c)
}

// version is which of PiPrompter's versions of the sound a file is: "1 Original", "2 Cleaned" or "3 Enhanced".
func version(path string) string {
	name := filepath.Base(filepath.FromSlash(path))
	i := strings.LastIndex(name, " - Sound ")
	if i < 0 {
		return ""
	}
	name = strings.TrimSuffix(name[i+len(" - Sound "):], filepath.Ext(name))
	name, _, _ = strings.Cut(name, ", part ")
	return name
}

// camera is the folder a clip is in, which is named after its camera.
func camera(path string) string {
	names := strings.Split(filepath.ToSlash(path), "/")
	for i, n := range names {
		if (strings.EqualFold(n, "Footage") || strings.EqualFold(n, "Audio")) && i+2 < len(names) {
			return names[i+1]
		}
	}
	return ""
}

// localPath is the file an address in a timeline stands for, on this machine.
func localPath(address string) string {
	if !strings.HasPrefix(strings.ToLower(address), "file:") {
		return ""
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	p := u.Path
	if len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}
