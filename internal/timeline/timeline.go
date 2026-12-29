// Package timeline puts the timelines of several recordings into one file, in
// the order of the video. It reads and writes Final Cut Pro 7 XML, which
// PiPrompter and AnySync make, and Premiere and DaVinci Resolve bring in.
package timeline

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sleeypyshoes/gorillagear-studio/internal/shoots"
)

const (
	maxFile = 64 << 20
	gapFor  = 10 // seconds left for a part that isn't there yet
)

var ErrNone = errors.New("none of the recordings has a timeline yet")

// Part is one part of the video, with the folders of its recordings in order.
type Part struct {
	Number  int
	Name    string
	Folders []string
}

// Report is what the person should know about what was made.
type Report struct {
	Used    []string `json:"-"`       // the folders whose timelines went in
	Gaps    []string `json:"gaps"`    // parts with a gap
	Without []string `json:"without"` // parts with a recording that has no timeline yet
	Missing int      `json:"missing"` // clips and sounds that couldn't be found
}

type node struct {
	name string
	attr []xml.Attr
	text string
	kids []*node
}

func el(name string, kids ...*node) *node { return &node{name: name, kids: kids} }
func leaf(name string, text any) *node    { return &node{name: name, text: fmt.Sprint(text)} }
func (n *node) with(name, value string) *node {
	n.attr = append(n.attr, xml.Attr{Name: xml.Name{Local: name}, Value: value})
	return n
}

func (n *node) kid(name string) *node {
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
	}
	return nil
}

func (n *node) get(name string) string {
	if k := n.kid(name); k != nil {
		return strings.TrimSpace(k.text)
	}
	return ""
}

func (n *node) id() string {
	for _, a := range n.attr {
		if a.Name.Local == "id" {
			return a.Value
		}
	}
	return ""
}

func (n *node) walk(do func(*node)) {
	do(n)
	for _, k := range n.kids {
		k.walk(do)
	}
}

func parse(data []byte) (*node, error) {
	top := &node{}
	open := []*node{top}
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		in := open[len(open)-1]
		switch t := t.(type) {
		case xml.StartElement:
			n := &node{name: t.Name.Local, attr: slices.Clone(t.Attr)}
			in.kids = append(in.kids, n)
			open = append(open, n)
		case xml.EndElement:
			if len(open) == 1 || in.name != t.Name.Local {
				return nil, errors.New("is damaged")
			}
			open = open[:len(open)-1]
		case xml.CharData:
			in.text += string(t)
		}
	}
	if len(open) != 1 || top.kid("xmeml") == nil {
		return nil, errors.New("isn't a timeline")
	}
	return top.kid("xmeml"), nil
}

// Name is one timeline in a file.
type Name struct {
	Name    string
	Seconds float64
}

// Names are the timelines that a file brings into an editor: those in its folders, not the ones that are only inside another.
func Names(file string) ([]Name, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	top, err := parse(data)
	if err != nil {
		return nil, err
	}
	list := []Name{}
	var look func(*node)
	look = func(n *node) {
		for _, k := range n.kids {
			switch k.name {
			case "project", "children", "bin":
				look(k)
			case "sequence":
				if fps := rate(k); fps > 0 {
					list = append(list, Name{k.get("name"), number(k.get("duration")) / fps})
				}
			}
		}
	}
	look(top)
	return list, nil
}

func (n *node) write(b *bytes.Buffer) {
	b.WriteString("<" + n.name)
	for _, a := range n.attr {
		b.WriteString(" " + a.Name.Local + `="`)
		xml.EscapeText(b, []byte(a.Value))
		b.WriteString(`"`)
	}
	text := n.text
	if len(n.kids) > 0 {
		text = strings.TrimSpace(text)
	}
	if text == "" && len(n.kids) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteString(">")
	xml.EscapeText(b, []byte(text))
	for _, k := range n.kids {
		k.write(b)
	}
	b.WriteString("</" + n.name + ">")
}

// ---- One recording

type recording struct {
	kids []*node // its bins and timelines
	main *node   // the timeline to use
	fps  float64
}

func (r recording) seconds() float64 { return number(r.main.get("duration")) / r.fps }

func number(s string) float64 { n, _ := strconv.ParseFloat(s, 64); return n }

func rate(n *node) float64 {
	r := n.kid("rate")
	if r == nil {
		return 0
	}
	fps := number(r.get("timebase"))
	if strings.EqualFold(r.get("ntsc"), "true") {
		fps = fps * 1000 / 1001
	}
	return fps
}

// newest finds the best timeline file in a shoot: PiPrompter's, which holds the
// cut, or else AnySync's, or else whatever there is. An interview's has to have
// the guest in it: PiPrompter only knows the cameras and the microphone here.
func newest(root *os.Root) (string, bool) {
	best, rank, when := "", 0, int64(0)
	guest, _ := root.Stat(guestFolder)
	interview := guest != nil && guest.IsDir()
	for _, folder := range shoots.XML {
		f, err := root.Open(filepath.FromSlash(folder))
		if err != nil {
			continue
		}
		files, _ := f.ReadDir(-1)
		f.Close()
		for _, x := range files {
			info, err := x.Info()
			name := strings.ToLower(x.Name())
			if err != nil || !info.Mode().IsRegular() || !strings.HasSuffix(name, ".xml") || strings.HasPrefix(name, ".") {
				continue
			}
			r := 1
			if strings.HasSuffix(name, " - premiere.xml") {
				r = 4
			} else if strings.HasSuffix(name, " - audition.xml") {
				r = 3 // a voiceover's cut. The one beside it, Takes, is every run whole
			} else if strings.HasSuffix(name, " synced.xml") {
				r = 2
			}
			if interview && hasGuest(root, folder+"/"+x.Name()) {
				r += 10
			}
			if at := info.ModTime().UnixNano(); r > rank || r == rank && at > when {
				best, rank, when = folder+"/"+x.Name(), r, at
			}
		}
	}
	return best, best != ""
}

// guestFolder is where Studio's interviews keep what the guest's own device recorded.
const guestFolder = "Guest"

// hasGuest says whether a timeline uses anything from the guest's folder.
func hasGuest(root *os.Root, name string) bool {
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return false
	}
	top, err := parse(data)
	if err != nil {
		return false
	}
	found := false
	top.walk(func(n *node) {
		if n.name == "pathurl" {
			parts := strings.Split(strings.TrimSpace(n.text), "/")
			found = found || len(parts) > 1 && parts[len(parts)-2] == guestFolder
		}
	})
	return found
}

// load reads a recording's timelines. It says false if there are none it can use.
func load(dir, prefix string) (recording, int, bool) {
	var r recording
	root, err := os.OpenRoot(dir)
	if err != nil {
		return r, 0, false
	}
	defer root.Close()
	name, ok := newest(root)
	if !ok {
		return r, 0, false
	}
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return r, 0, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(data) > maxFile {
		return r, 0, false
	}
	top, err := parse(data)
	if err != nil {
		return r, 0, false
	}
	r.kids = top.kids
	if p := top.kid("project"); p != nil {
		r.kids = nil
		if c := p.kid("children"); c != nil {
			r.kids = c.kids
		}
	}
	var whole []*node // timelines written out in full, and not just named inside another
	top.walk(func(n *node) {
		if n.name == "sequence" && n.kid("media") != nil && n.id() != "" && number(n.get("duration")) > 0 && rate(n) > 0 {
			whole = append(whole, n)
		}
	})
	if len(whole) == 0 {
		return r, 0, false
	}
	r.main = whole[0] // AnySync's first has the clips close together, and its second the whole day
	if strings.HasSuffix(strings.ToLower(name), " - premiere.xml") {
		r.main = whole[len(whole)-1] // PiPrompter's last is the cut
	}
	r.fps = rate(r.main)
	// Every file numbers its things from 1, so each recording gets numbers of its own.
	missing, find := 0, finder(dir)
	top.walk(func(n *node) {
		for i, a := range n.attr {
			if a.Name.Local == "id" {
				n.attr[i].Value = prefix + a.Value
			}
		}
		switch n.name {
		case "masterclipid", "linkclipref":
			if t := strings.TrimSpace(n.text); t != "" {
				n.text = prefix + t
			}
		case "pathurl":
			if to, ok := find(strings.TrimSpace(n.text)); ok {
				n.text = to
			} else {
				missing++
			}
		}
	})
	return r, missing, true
}

// Has says whether a recording has a timeline that can be used.
func Has(dir string) bool {
	_, _, ok := load(dir, "")
	return ok
}

// finder says where a clip is on this machine. The timeline may have been made on another one.
func finder(dir string) func(string) (string, bool) {
	var byName map[string][]string
	return func(address string) (string, bool) {
		was := address // PiPrompter gives a voiceover's sound by its name alone, so that the folder can be moved
		if strings.Contains(address, ":") {
			u, err := url.Parse(address)
			if err != nil || u.Scheme != "file" {
				return address, false
			}
			was = u.Path
		}
		local := was
		if len(was) > 2 && was[0] == '/' && was[2] == ':' {
			local = was[1:] // /D:/Shoots
		}
		if info, err := os.Stat(filepath.FromSlash(local)); err == nil && info.Mode().IsRegular() && filepath.IsAbs(filepath.FromSlash(local)) {
			return address, true
		}
		if byName == nil {
			byName = map[string][]string{}
			filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err == nil && d.Type().IsRegular() {
					byName[strings.ToLower(d.Name())] = append(byName[strings.ToLower(d.Name())], path)
				}
				return nil
			})
		}
		// Two cameras can each have a C0001.MP4: the one with the most of the same folders is it.
		best, most, tie := "", 0, false
		for _, p := range byName[strings.ToLower(was[strings.LastIndex(was, "/")+1:])] {
			switch same := alike(filepath.ToSlash(p), was); {
			case same > most:
				best, most, tie = p, same, false
			case same == most:
				tie = true
			}
		}
		if best == "" || tie {
			return address, false
		}
		return Address(best), true
	}
}

// alike counts how many names two paths share, from the end.
func alike(a, b string) int {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < len(x) && n < len(y) && strings.EqualFold(x[len(x)-1-n], y[len(y)-1-n]) {
		n++
	}
	return n
}

// Address is a path the way editing programs write one.
func Address(path string) string {
	return "file://localhost" + (&url.URL{Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}).EscapedPath()
}

// ---- All of them

type place struct {
	at, length int
	rec        *recording
	name       string
}

// Join makes one file of the parts, in their order. With whole, it has a
// timeline of the whole video as well, with a marked gap for each part that
// isn't there. Without, it only holds each part's own timelines, for an edit
// that has begun.
func Join(name string, parts []Part, whole bool) ([]byte, Report, error) {
	rep := Report{Gaps: []string{}, Without: []string{}}
	type loaded struct {
		Part
		recs []*recording
	}
	var all []loaded
	n := 0
	for _, p := range parts {
		l := loaded{Part: p}
		for _, dir := range p.Folders {
			n++
			r, missing, ok := load(dir, fmt.Sprintf("r%d-", n))
			if !ok {
				if !slices.Contains(rep.Without, p.Name) {
					rep.Without = append(rep.Without, p.Name)
				}
				continue
			}
			rep.Used = append(rep.Used, dir)
			rep.Missing += missing
			l.recs = append(l.recs, &r)
		}
		if len(l.recs) == 0 {
			rep.Gaps = append(rep.Gaps, p.Name)
		}
		all = append(all, l)
	}
	if len(rep.Used) == 0 {
		return nil, rep, ErrNone
	}
	children := el("children")
	var first *recording
	for _, l := range all {
		inside := el("children")
		for i, r := range l.recs {
			if first == nil {
				first = r
			}
			if len(l.recs) == 1 {
				inside.kids = r.kids
			} else {
				inside.kids = append(inside.kids, el("bin", leaf("name", fmt.Sprintf("Recording %d", i+1)), el("children", r.kids...)))
			}
		}
		if len(l.recs) > 0 {
			children.kids = append(children.kids, el("bin", leaf("name", fmt.Sprintf("%02d %s", l.Number, l.Name)), inside))
		}
	}
	if whole {
		var places []place
		var marks []*node
		at := 0
		frames := func(seconds float64) int { return max(1, int(math.Round(seconds*first.fps))) }
		for _, l := range all {
			label := fmt.Sprintf("%d. %s", l.Number, l.Name)
			if len(l.recs) == 0 {
				long := frames(gapFor)
				why := "Still to film"
				if len(l.Folders) > 0 {
					why = "Recorded but not edited yet"
				}
				marks = append(marks, el("marker", leaf("name", why+": "+label), leaf("comment", "A gap, ready for this part"), leaf("in", at), leaf("out", at+long)))
				at += long
				continue
			}
			marks = append(marks, el("marker", leaf("name", label), leaf("comment", ""), leaf("in", at), leaf("out", -1)))
			for _, r := range l.recs {
				long := frames(r.seconds())
				places = append(places, place{at, long, r, label})
				at += long
			}
		}
		children.kids = append(children.kids, video(name, first, places, marks, at))
	}
	doc := el("xmeml", el("project", leaf("name", name), children)).with("version", "4")
	var b bytes.Buffer
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE xmeml>\n")
	doc.write(&b)
	b.WriteString("\n")
	return b.Bytes(), rep, nil
}

// video is the timeline of the whole video. Each recording's own timeline is one
// clip in it, a picture and two sides of sound, linked so they move as one.
func video(name string, first *recording, places []place, marks []*node, length int) *node {
	speed := first.main.kid("rate")
	tracks := [3]*node{el("track"), el("track"), el("track")}
	for side := range 2 {
		tracks[side+1].with("currentExplodedTrackIndex", strconv.Itoa(side)).with("totalExplodedTrackCount", "2").with("premiereTrackType", "Stereo")
	}
	kinds := [3]string{"video", "audio", "audio"}
	for i, p := range places {
		id := func(t int) string { return fmt.Sprintf("video-clipitem-%d", i*3+t+1) }
		for t, track := range tracks {
			item := el("clipitem", leaf("name", p.name), leaf("enabled", "TRUE"), leaf("duration", p.length), speed,
				leaf("start", p.at), leaf("end", p.at+p.length), leaf("in", 0), leaf("out", p.length), el("sequence").with("id", p.rec.main.id())).with("id", id(t))
			if t > 0 {
				item.with("premiereChannelType", "stereo")
				item.kids = append(item.kids, el("sourcetrack", leaf("mediatype", "audio"), leaf("trackindex", t)))
			}
			for to, kind := range kinds {
				index := max(1, to)
				item.kids = append(item.kids, el("link", leaf("linkclipref", id(to)), leaf("mediatype", kind), leaf("trackindex", index), leaf("clipindex", i+1), leaf("groupindex", 1)))
			}
			track.kids = append(track.kids, item)
		}
	}
	format := el("format", el("samplecharacteristics", speed, leaf("width", 1920), leaf("height", 1080), leaf("pixelaspectratio", "square")))
	if m := first.main.kid("media"); m != nil && m.kid("video") != nil && m.kid("video").kid("format") != nil {
		format = m.kid("video").kid("format")
	}
	s := el("sequence", leaf("name", name), leaf("duration", length), speed,
		el("timecode", speed, leaf("string", "00:00:00:00"), leaf("frame", 0), leaf("displayformat", "NDF")),
		el("media", el("video", format, tracks[0]),
			el("audio", leaf("numOutputChannels", 2), el("format", el("samplecharacteristics", leaf("depth", 16), leaf("samplerate", 48000))), tracks[1], tracks[2]))).with("id", "video-sequence")
	s.kids = append(s.kids, marks...)
	return s
}
