package rescue

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A camera writes a video's index when the recording ends. If the battery dies first, or a copy stops part way, the picture and
// the sound are there with nothing to say where each frame is. A good video from the same camera at the same settings shows how it
// writes them, so the frames of the broken one can be found one after another and given an index again.

// What is the matter with a file.
const (
	Fine    = "fine"
	Broken  = "broken"  // it has no index, or not all that its index speaks of
	Empty   = "empty"   // it is the right size, with nothing in it
	Unknown = "unknown" // it isn't a video this can do anything for
)

// Look at a file: what is the matter with it?
func State(path string) (string, error) {
	f, size, err := open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	x, err := opened(f, size)
	if err != nil && !errors.Is(err, errNoIndex) && !errors.Is(err, errIndex) {
		return "", err
	}
	if blank(f, x.first, size) {
		return Empty, nil
	}
	if !x.head {
		return Unknown, nil
	}
	if x.film == nil {
		if x.first == 0 {
			return Unknown, nil
		}
		return Broken, nil
	}
	if v := x.film.video().samples; v[len(v)-1].at+v[len(v)-1].size > size {
		return Broken, nil
	}
	return Fine, nil
}

func open(path string) (*os.File, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	st, err := f.Stat()
	if err == nil && !st.Mode().IsRegular() {
		err = os.ErrInvalid
	}
	if err != nil {
		f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

// blank looks in a hundred places.
func blank(r io.ReaderAt, from, size int64) bool {
	const places = 100
	b, nothing := make([]byte, 4096), make([]byte, 4096)
	for i := range int64(places) {
		n, _ := r.ReadAt(b, from+(size-from)/places*i)
		if !bytes.Equal(b[:n], nothing[:n]) {
			return false
		}
	}
	return true
}

// ErrNeedsGood is a broken video for which none of the good ones will do.
var ErrNeedsGood = errors.New("no good video that this one is like")

// Repaired is what came of a repair.
type Repaired struct {
	File    string
	Seconds float64
	Frames  int
	Sound   bool    // it has sound too
	Apart   float64 // seconds: how much longer or shorter the sound is than the picture
	Used    string  // the good video it learned from, or ""
	Left    int64   // bytes at the end that no frame was found in
	HadOne  bool    // there is sound in it that couldn't be put back
}

// Repair writes a new copy of a broken video beside it, and never changes the broken one. The good ones are tried in turn.
func Repair(ctx context.Context, path string, good []string, tell func(done, all int64)) (Repaired, error) {
	f, size, err := open(path)
	if err != nil {
		return Repaired{}, err
	}
	defer f.Close()
	x, err := opened(f, size)
	if err != nil && !errors.Is(err, errNoIndex) && !errors.Is(err, errIndex) {
		return Repaired{}, err
	}
	if x.first == 0 || !x.head {
		return Repaired{}, ErrNeedsGood
	}
	var out Repaired
	film := x.film
	if film != nil {
		film = cut(film, 0, size) // it knows where all of its frames are, and some aren't there
	} else {
		for _, g := range good {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			if film = learn(ctx, f, x.first, size, g, tell); film != nil {
				out.Used = g
				break
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if film == nil {
		return out, ErrNeedsGood
	}
	v := film.video()
	end := int64(0)
	for _, t := range film.tracks {
		if n := len(t.samples); n > 0 {
			end = max(end, t.samples[n-1].at+t.samples[n-1].size)
			if t.kind == "soun" {
				out.Sound, out.Apart = true, t.seconds()-v.seconds()
			}
		} else if t.kind == "soun" {
			out.HadOne = true
		}
	}
	out.Seconds, out.Frames, out.Left = v.seconds(), len(v.samples), size-end
	ext := filepath.Ext(path)
	done := int64(0)
	out.File, err = write(filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ext)+" repaired", ext, func(w io.Writer) error {
		return remake(ctx, w, f, x.first, film, x.first, end, func(n int64) { done += n; tell(size+done, size+end-x.first) })
	})
	if err != nil {
		return out, err
	}
	wrong, _, err := Check(ctx, out.File)
	if err == nil && wrong > 0 {
		err = errIndex
	}
	if err != nil {
		os.Remove(out.File)
	}
	return out, err
}

// ---- How a camera writes

// way is how one camera writes a video, from a good one.
type way struct {
	codec    string
	starts   map[string]bool // what a frame begins with: beginning() says how
	kinds    map[byte]bool   // what the pieces of a frame begin with
	parts    int             // how many pieces have the picture in them, if every frame has the same number
	smallest int64           // frames
	largest  int64
	between  []*track // the other tracks, in the order they come after some picture
	counts   map[*track]int
	keys     map[byte]bool // the kinds of piece that every frame that can be shown by itself has, and no other
	group    int           // frames from one that can be shown by itself to the next
	video    *track
	film     *movie
	widest   int64  // the most there is between two runs of the picture
	settings []byte // how its picture is packed, if that is said among the frames too
	gapEvery int64  // chunks begin at a multiple of this
}

const fewFrames = 24 // that must be found in a row before a good video is believed to be like the broken one

func learnWay(g io.ReaderAt, m *movie) *way {
	v := m.video()
	if !known(v.codec) || len(v.samples) < fewFrames {
		return nil
	}
	w := &way{codec: v.codec, starts: map[string]bool{}, kinds: map[byte]bool{}, counts: map[*track]int{}, video: v, film: m, parts: -1, smallest: v.samples[0].size}
	inKeys, inOthers, keys := map[byte]int{}, map[byte]bool{}, 0
	for i, s := range v.samples {
		w.smallest, w.largest = min(w.smallest, s.size), max(w.largest, s.size)
		if i >= 1200 {
			continue
		}
		if !adds(g, s.at, s.size) {
			return nil
		}
		parts, has := 0, map[byte]bool{}
		pieces(g, s.at, s.at+s.size, func(at, n int64, head []byte) bool {
			if at == s.at {
				w.starts[w.beginning(n, head[0])] = true
			}
			kind := kindOf(w.codec, head[0])
			w.kinds[kind], has[kind] = true, true
			if picture(w.codec, kind) {
				parts++
			}
			return true
		})
		for k := range has {
			if s.key {
				inKeys[k]++
			} else {
				inOthers[k] = true
			}
		}
		if s.key {
			keys++
		}
		if w.parts == -1 {
			w.parts = parts
		} else if w.parts != parts {
			w.parts = 0
		}
		if i > 0 && s.key && w.group == 0 {
			w.group = i
		}
	}
	w.group = max(w.group, 1)
	w.keys = map[byte]bool{}
	for k, n := range inKeys {
		if n == keys && !inOthers[k] && len(inOthers) > 0 {
			w.keys[k] = true
		}
	}
	w.settings = settingsIn(g, w.codec, v.samples[0])
	w.order()
	return w
}

// settingsIn reads how the picture is packed from a frame that says so. Cameras do in each that can be shown by itself.
func settingsIn(r io.ReaderAt, codec string, s sample) (out []byte) {
	pieces(r, s.at, s.at+s.size, func(at, n int64, head []byte) bool {
		if kind := kindOf(codec, head[0]); n > 4096 || kind != 7 && !hevc(codec) || kind != 33 && hevc(codec) {
			return true
		}
		out = make([]byte, n)
		if _, err := r.ReadAt(out, at+4); err != nil {
			out = nil
		}
		return false
	})
	return out
}

// beginning is what tells a frame's start from the middle of one: its kind, and its length if it is only a mark.
func (w *way) beginning(n int64, b byte) string {
	if kind := kindOf(w.codec, b); n <= 8 {
		return string([]byte{kind, byte(n)})
	} else {
		return string([]byte{kind})
	}
}

// pieces goes through the pieces of a frame for as long as they add up.
func pieces(r io.ReaderAt, at, end int64, each func(at, n int64, head []byte) bool) {
	var h [12]byte
	for at+pieceHead <= end {
		got, _ := r.ReadAt(h[:min(12, end-at)], at)
		if got < pieceHead {
			return
		}
		n := int64(binary.BigEndian.Uint32(h[:]))
		if n < 1 || at+4+n > end || !each(at, n, h[4:got]) {
			return
		}
		at += 4 + n
	}
}

// order notes which of the other tracks come between two runs of the picture, and how much of each as a rule.
func (w *way) order() {
	type placed struct {
		chunk
		t *track
	}
	var all []placed
	w.gapEvery = 0
	for _, t := range w.film.tracks {
		for _, c := range t.chunks {
			all = append(all, placed{c, t})
			w.gapEvery = gcd(w.gapEvery, c.at)
		}
	}
	slices.SortFunc(all, func(a, b placed) int { return int(min(1, max(-1, a.at-b.at))) })
	before := int64(-1)
	for _, p := range all {
		if p.t == w.video {
			if before >= 0 {
				w.widest = max(w.widest, p.at-before)
			}
			before = p.at + p.size
		}
	}
	often := map[*track]map[int]int{}
	for _, p := range all {
		if p.t == w.video {
			continue
		}
		if !slices.Contains(w.between, p.t) {
			w.between = append(w.between, p.t)
			often[p.t] = map[int]int{}
		}
		often[p.t][p.n]++
	}
	for t, n := range often {
		most := 0
		for count, times := range n {
			if times > most || times == most && count > w.counts[t] {
				most, w.counts[t] = times, count
			}
		}
	}
	// the first run of the picture may come after some of the others
	if first := slices.IndexFunc(all, func(p placed) bool { return p.t == w.video }); first > 0 {
		order := []*track{}
		for _, p := range all[first+1:] {
			if p.t != w.video && !slices.Contains(order, p.t) {
				order = append(order, p.t)
			}
		}
		for _, t := range w.between {
			if !slices.Contains(order, t) {
				order = append(order, t)
			}
		}
		w.between = order
	}
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// frame finds how long the frame that begins here is, or 0 if none does.
func (w *way) frame(r io.ReaderAt, at, end int64) int64 {
	size, parts := int64(0), 0
	pieces(r, at, min(end, at+w.largest*3), func(p, n int64, head []byte) bool {
		kind := kindOf(w.codec, head[0])
		if !w.kinds[kind] || head[0]&0x80 != 0 || hevc(w.codec) && len(head) > 1 && head[1] != 1 || p == at && !w.starts[w.beginning(n, head[0])] {
			return false
		}
		if p > at && parts > 0 { // is this the next frame's?
			if picture(w.codec, kind) {
				if w.parts > 0 && parts == w.parts || w.parts <= 0 && firstOfFrame(w.codec, head) {
					return false
				}
			} else if !trails(w.codec, kind) {
				return false
			}
		}
		if picture(w.codec, kind) {
			parts++
		}
		size = p + 4 + n - at
		return true
	})
	if parts == 0 || w.parts > 0 && parts != w.parts || size < w.smallest/8 {
		return 0
	}
	return size
}

// firstOfFrame says whether a piece of picture is the first of its frame: its first number is then 0.
func firstOfFrame(codec string, head []byte) bool {
	skip := 1
	if hevc(codec) {
		skip = 2
	}
	return len(head) > skip && head[skip]&0x80 != 0
}

// trails says whether a piece belongs to the frame before it: padding, the end of a run, or what is said after a frame.
func trails(codec string, kind byte) bool {
	if hevc(codec) {
		return kind == 36 || kind == 37 || kind == 38 || kind == 40
	}
	return kind >= 10 && kind <= 12
}

// buffered reads a file a megabyte at a time, as frames are looked for byte by byte.
type buffered struct {
	r    io.ReaderAt
	b    []byte
	at   int64
	have int
}

func (b *buffered) ReadAt(p []byte, at int64) (int, error) {
	if len(p) > len(b.b) {
		return b.r.ReadAt(p, at)
	}
	if at < b.at || at+int64(len(p)) > b.at+int64(b.have) {
		n, err := b.r.ReadAt(b.b, at)
		if n == 0 {
			return 0, err
		}
		b.at, b.have = at, n
	}
	n := copy(p, b.b[at-b.at:b.have])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

// learn finds the frames of a broken video by the way a good one was written. Nil if they aren't alike.
func learn(ctx context.Context, f io.ReaderAt, first, size int64, good string, tell func(done, all int64)) *movie {
	g, n, err := open(good)
	if err != nil {
		return nil
	}
	defer g.Close()
	x, err := opened(g, n)
	if err != nil || x.film.video().samples[len(x.film.video().samples)-1].at > n {
		return nil
	}
	w := learnWay(bufferOf(g), x.film)
	if w == nil {
		return nil
	}
	return w.find(ctx, bufferOf(f), first, size, tell)
}

func bufferOf(r io.ReaderAt) *buffered { return &buffered{r: r, b: make([]byte, 64<<10)} }

func (w *way) find(ctx context.Context, f io.ReaderAt, first, size int64, tell func(done, all int64)) *movie {
	frames := []sample{}
	others := map[*track][]sample{}
	at, ok := w.next(f, first, min(size, first+64<<20))
	if !ok {
		return nil
	}
	w.share(f, first, at, others)
	told := int64(0)
	for ctx.Err() == nil {
		for n := w.frame(f, at, size); n > 0; n = w.frame(f, at, size) {
			frames = append(frames, sample{at: at, size: n})
			at += n
		}
		if len(frames) < fewFrames && at-first > 512<<20 {
			return nil
		}
		if at-told > 64<<20 {
			tell(at, size*2-first)
			told = at
		}
		next, ok := w.next(f, at, size)
		if !ok {
			if !w.cutShort(f, at) {
				w.share(f, at, size, others)
			}
			break
		}
		w.share(f, at, next, others)
		at = next
	}
	if len(frames) < fewFrames || ctx.Err() != nil {
		return nil
	}
	// at other settings the frames can be told apart too, but the picture would be nonsense
	if of := settingsIn(f, w.codec, frames[0]); w.settings != nil && of != nil && !bytes.Equal(of, w.settings) {
		return nil
	}
	return w.film.with(w.video, w.timed(f, frames), others)
}

// next looks for where the picture goes on.
func (w *way) next(f io.ReaderAt, from, end int64) (int64, bool) {
	step := int64(1)
	if w.gapEvery >= 4 {
		step = w.gapEvery
		from = (from + step - 1) / step * step
	}
	for at := from; at+pieceHead <= end; at += step {
		n := w.frame(f, at, end)
		if n == 0 {
			continue
		}
		if w.goesOn(f, at+n, end) {
			return at, true
		}
	}
	return 0, false
}

// goesOn says whether another frame comes where one should after this: straight away, or after as much of the rest as there
// ever is. Something that only looks like a frame isn't followed by one.
func (w *way) goesOn(f io.ReaderAt, at, end int64) bool {
	for p := at; p <= at+w.reach() && p+pieceHead <= end; p++ {
		if w.frame(f, p, end) > 0 {
			return true
		}
	}
	return at+w.reach() >= end
}

// cutShort says whether a frame begins here that the file ends in the middle of.
func (w *way) cutShort(f io.ReaderAt, at int64) bool {
	var h [pieceHead]byte
	if n, _ := f.ReadAt(h[:], at); n < pieceHead {
		return true
	}
	n := int64(binary.BigEndian.Uint32(h[:]))
	return n > 0 && n <= 2*w.largest && w.starts[w.beginning(n, h[4])]
}

// reach is how far on the next run of the picture can be: sound that is packed can take more room than it did in the good video.
func (w *way) reach() int64 { return 2*w.widest + 1024 }

// share gives what lies between two runs of the picture to the other tracks. All but one have as much as they always do, and
// the sound has the rest. A track whose samples differ in size can't be told apart, so it gets nothing.
func (w *way) share(f io.ReaderAt, from, to int64, others map[*track][]sample) {
	if to <= from || len(w.between) == 0 {
		return
	}
	var sound *track
	fixed := int64(0)
	for _, t := range w.between {
		size := t.evenly()
		if size == 0 {
			return
		}
		if t.kind == "soun" && sound == nil {
			sound = t
		} else {
			fixed += size * int64(w.counts[t])
		}
	}
	for _, t := range w.between {
		n, size := int64(w.counts[t]), t.evenly()
		if t == sound {
			if rest := to - from - fixed; rest >= 0 && w.gapEvery < 4 && to-from <= w.reach() {
				n = rest / size // it varies a little from one run to the next
			} else {
				n = min(n, max(0, rest)/size)
			}
		}
		if n = min(n, (to-from)/size); n > 0 {
			one := t.samples[0].some(0, 1)
			others[t] = append(others[t], sample{at: from, size: n * size, lasts: uint32(n) * one.lasts, run: uint32(n), key: true})
			from += n * size
		}
		if w.gapEvery >= 4 {
			from = (from + w.gapEvery - 1) / w.gapEvery * w.gapEvery
		}
	}
}

// evenly is the size of each of a track's samples, if they are all the same.
func (t *track) evenly() int64 {
	if len(t.samples) == 0 || slices.ContainsFunc(t.samples, func(s sample) bool { return s.size/s.many() != t.samples[0].size/t.samples[0].many() }) {
		return 0
	}
	return t.samples[0].size / t.samples[0].many()
}

// timed gives each frame its time, by the same frame in a group of the good video.
func (w *way) timed(f io.ReaderAt, frames []sample) []sample {
	v := w.video.samples
	since := 0
	groups := 0
	for i := range frames {
		s := &frames[i]
		s.key = since == w.group || i == 0
		if len(w.keys) > 0 {
			s.key = i == 0 || w.has(f, *s, w.keys)
		}
		if s.key {
			since = 0
			groups++
		}
		like := since
		if groups > 1 && w.group+since < len(v) {
			like += w.group // the first group can differ from the rest
		}
		like = min(like, len(v)-1)
		s.lasts, s.later = v[0].lasts, v[like].later
		since++
	}
	return frames
}

func (w *way) has(f io.ReaderAt, s sample, kinds map[byte]bool) (yes bool) {
	pieces(f, s.at, s.at+s.size, func(_, _ int64, head []byte) bool {
		yes = kinds[kindOf(w.codec, head[0])]
		return !yes
	})
	return yes
}

// with is the same film with other samples.
func (m *movie) with(v *track, frames []sample, others map[*track][]sample) *movie {
	out := &movie{raw: m.raw, wide: m.wide, high: m.high}
	for _, t := range m.tracks {
		n := *t
		n.chunks, n.samples = nil, others[t]
		if t == v {
			n.samples = frames
		}
		out.tracks = append(out.tracks, &n)
	}
	return out
}
