package rescue

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"slices"
)

// Just enough of MP4 to know where each frame of a video is, and to write a new index for the frames that are left. An index
// (moov) has a trak for the picture, one for the sound, and with some cameras one for each other thing they note.

const mostIndex = 512 << 20 // no real index is near this. A damaged size could be anything

var (
	errNoIndex = errors.New("no index")
	errIndex   = errors.New("the index is damaged")
)

type box struct {
	kind       string
	at         int64 // of the box itself
	head, size int64 // its own first bytes, and all of it. Size 0 in the file means up to the end, and is given as that
}

func (b box) body() int64 { return b.at + b.head }
func (b box) end() int64  { return b.at + b.size }

// boxAt reads the start of a box. End is where the file, or the box around it, ends.
func boxAt(r io.ReaderAt, at, end int64) (box, bool) {
	var h [16]byte
	if at < 0 || at+8 > end {
		return box{}, false
	}
	if n, _ := r.ReadAt(h[:min(16, end-at)], at); n < 8 {
		return box{}, false
	}
	b := box{string(h[4:8]), at, 8, int64(binary.BigEndian.Uint32(h[:]))}
	for _, c := range h[4:8] {
		if (c < ' ' || c > '~') && c != 0xA9 {
			return box{}, false
		}
	}
	switch b.size {
	case 0:
		b.size = end - at
	case 1:
		b.head, b.size = 16, int64(binary.BigEndian.Uint64(h[8:]))
	}
	return b, b.size >= b.head
}

// inner goes through the boxes in data and gives the body of each.
func inner(data []byte, each func(kind string, body []byte)) {
	for len(data) >= 8 {
		size, head := uint64(binary.BigEndian.Uint32(data)), uint64(8)
		if size == 1 && len(data) >= 16 {
			size, head = binary.BigEndian.Uint64(data[8:]), 16
		} else if size == 0 {
			size = uint64(len(data))
		}
		if size < head || size > uint64(len(data)) {
			return
		}
		each(string(data[4:8]), data[head:size])
		data = data[size:]
	}
}

func child(data []byte, path ...string) []byte {
	for _, want := range path {
		var got []byte
		inner(data, func(kind string, body []byte) {
			if kind == want && got == nil {
				got = body
			}
		})
		if got == nil {
			return nil
		}
		data = got
	}
	return data
}

type sample struct {
	at    int64 // in the file
	size  int64
	lasts uint32
	run   uint32 // more than 1: this many of the same size in a row. A second of sound as Sony writes it is 48,000 samples
	later int32  // how much later it is shown than its turn
	key   bool   // it can be shown without the ones before it
}

func (s sample) many() int64 { return max(1, int64(s.run)) }

// some is part of a run: from one of its samples up to another.
func (s sample) some(from, to int64) sample {
	n := s.many()
	size, lasts := s.size/n, int64(s.lasts)/n
	s.at, s.size, s.lasts, s.run = s.at+from*size, (to-from)*size, uint32((to-from)*lasts), uint32(to-from)
	return s
}

type track struct {
	kind    string // "vide", "soun" or another
	codec   string
	scale   uint32
	samples []sample
	chunks  []chunk
	raw     []byte // its trak, without the head
}

type chunk struct {
	at   int64
	n    int // samples
	size int64
}

type movie struct {
	raw    []byte // the moov, without the head
	tracks []*track
	wide   int
	high   int
}

func (m *movie) video() *track {
	for _, t := range m.tracks {
		if t.kind == "vide" && len(t.samples) > 0 {
			return t
		}
	}
	return nil
}

func (t *track) lasts() uint64 {
	var n uint64
	for _, s := range t.samples {
		n += uint64(s.lasts)
	}
	return n
}

func (t *track) seconds() float64 { return float64(t.lasts()) / float64(max(1, t.scale)) }

func be32(b []byte, at int) uint32 {
	if at+4 > len(b) {
		return 0
	}
	return binary.BigEndian.Uint32(b[at:])
}

// readMovie reads an index, without its own head.
func readMovie(raw []byte) (*movie, error) {
	m := &movie{raw: raw}
	var bad error
	inner(raw, func(kind string, body []byte) {
		if kind != "trak" {
			return
		}
		t, err := readTrack(body)
		if err != nil {
			bad = err
			return
		}
		if t.kind == "vide" && m.wide == 0 {
			if d := child(body, "mdia", "minf", "stbl", "stsd"); len(d) >= 8+36 {
				m.wide, m.high = int(binary.BigEndian.Uint16(d[8+32:])), int(binary.BigEndian.Uint16(d[8+34:]))
			}
		}
		m.tracks = append(m.tracks, t)
	})
	if m.video() == nil {
		if bad != nil {
			return nil, bad
		}
		return nil, errIndex
	}
	return m, nil
}

func readTrack(raw []byte) (*track, error) {
	t := &track{raw: raw}
	if h := child(raw, "mdia", "hdlr"); len(h) >= 12 {
		t.kind = string(h[8:12])
	}
	h := child(raw, "mdia", "mdhd")
	if len(h) < 20 {
		return nil, errIndex
	}
	t.scale = be32(h, 12)
	if h[0] == 1 {
		t.scale = be32(h, 20)
	}
	stbl := child(raw, "mdia", "minf", "stbl")
	if d := child(stbl, "stsd"); len(d) >= 16 {
		t.codec = string(d[12:16])
	}
	sizes := child(stbl, "stsz")
	if len(sizes) < 12 {
		return nil, errIndex
	}
	same, n := be32(sizes, 4), int(be32(sizes, 8))
	times := child(stbl, "stts")
	if n > 0 && same != 0 && be32(times, 4) == 1 && child(stbl, "ctts") == nil && child(stbl, "stss") == nil {
		return t, t.place(stbl, sample{size: int64(same), lasts: be32(times, 12), key: true}, int64(n))
	}
	if n > 1<<24 || same == 0 && len(sizes) < 12+4*n {
		return nil, errIndex
	}
	t.samples = make([]sample, n)
	for i := range t.samples {
		t.samples[i].size = int64(same)
		if same == 0 {
			t.samples[i].size = int64(be32(sizes, 12+4*i))
		}
	}
	if err := t.place(stbl, sample{}, 0); err != nil {
		return nil, err
	}
	runs := func(name string, set func(s *sample, v uint32)) {
		d := child(stbl, name)
		at := 0
		for i := 0; i < int(be32(d, 4)) && 16+8*i <= len(d); i++ {
			for k := be32(d, 8+8*i); k > 0 && at < n; k-- {
				set(&t.samples[at], be32(d, 12+8*i))
				at++
			}
		}
	}
	runs("stts", func(s *sample, v uint32) { s.lasts = v })
	runs("ctts", func(s *sample, v uint32) { s.later = int32(v) })
	keys := child(stbl, "stss")
	for i := range t.samples {
		t.samples[i].key = keys == nil
	}
	for i := 0; i < int(be32(keys, 4)) && 12+4*i <= len(keys); i++ {
		if k := int(be32(keys, 8+4*i)); k >= 1 && k <= n {
			t.samples[k-1].key = true
		}
	}
	return t, nil
}

// place works out where in the file each sample is. If all of them are alike, each run of them is made here as one.
func (t *track) place(stbl []byte, alike sample, left int64) error {
	var where []int64
	if d := child(stbl, "co64"); d != nil {
		for i := 0; i < int(be32(d, 4)) && 16+8*i <= len(d); i++ {
			where = append(where, int64(binary.BigEndian.Uint64(d[8+8*i:])))
		}
	} else {
		d := child(stbl, "stco")
		for i := 0; i < int(be32(d, 4)) && 12+4*i <= len(d); i++ {
			where = append(where, int64(be32(d, 8+4*i)))
		}
	}
	runs, run, next := child(stbl, "stsc"), 0, 0
	for i, at := range where {
		for 8+12*(run+2) <= len(runs) && run+1 < int(be32(runs, 4)) && int(be32(runs, 8+12*(run+1))) <= i+1 {
			run++
		}
		c := chunk{at: at}
		if k := min(left, int64(be32(runs, 12+12*run))); k > 0 {
			if k*int64(alike.lasts) > math.MaxUint32 {
				return errIndex
			}
			c.n, c.size = int(k), k*alike.size
			t.samples = append(t.samples, sample{at: at, size: c.size, lasts: uint32(k) * alike.lasts, run: uint32(k), key: true})
			t.chunks = append(t.chunks, c)
			left -= k
			continue
		}
		if alike.size > 0 {
			break
		}
		for k := be32(runs, 12+12*run); k > 0 && next < len(t.samples); k-- {
			t.samples[next].at = at + c.size
			c.size += t.samples[next].size
			c.n++
			next++
		}
		if c.n > 0 {
			t.chunks = append(t.chunks, c)
		}
	}
	if left > 0 || alike.size == 0 && next < len(t.samples) {
		return errIndex
	}
	return nil
}

// ---- Writing one

func boxOf(kind string, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	b := make([]byte, 8, n)
	binary.BigEndian.PutUint32(b, uint32(n))
	copy(b[4:], kind)
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

func words(v ...uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, x)
	}
	return b
}

// runsOf writes a table of how many samples in a row have the same value.
func runsOf(kind string, version uint32, s []sample, of func(sample) uint32) []byte {
	var rows []uint32
	for _, x := range s {
		if v := of(x); len(rows) > 0 && rows[len(rows)-1] == v {
			rows[len(rows)-2] += uint32(x.many())
		} else {
			rows = append(rows, uint32(x.many()), v)
		}
	}
	return boxOf(kind, words(version<<24, uint32(len(rows)/2)), words(rows...))
}

// tables are a track's own, for the samples it has now.
func (t *track) tables() []byte {
	s := t.samples
	var out []byte
	out = append(out, runsOf("stts", 0, s, func(x sample) uint32 { return x.lasts / uint32(x.many()) })...)
	if slices.ContainsFunc(s, func(x sample) bool { return x.later != 0 }) {
		version := uint32(0)
		if slices.ContainsFunc(s, func(x sample) bool { return x.later < 0 }) {
			version = 1
		}
		out = append(out, runsOf("ctts", version, s, func(x sample) uint32 { return uint32(x.later) })...)
	}
	if slices.ContainsFunc(s, func(x sample) bool { return !x.key }) {
		keys := []uint32{0, 0}
		for i, x := range s {
			if x.key {
				keys = append(keys, uint32(i+1))
			}
		}
		keys[1] = uint32(len(keys) - 2)
		out = append(out, boxOf("stss", words(keys...))...)
	}
	same := len(s) > 0 && !slices.ContainsFunc(s, func(x sample) bool { return x.size/x.many() != s[0].size/s[0].many() })
	all := int64(0)
	for _, x := range s {
		all += x.many()
	}
	if same {
		out = append(out, boxOf("stsz", words(0, uint32(s[0].size/s[0].many()), uint32(all)))...)
	} else {
		sizes := []uint32{0, 0, uint32(len(s))}
		for _, x := range s {
			sizes = append(sizes, uint32(x.size))
		}
		out = append(out, boxOf("stsz", words(sizes...))...)
	}
	// a chunk is the samples that lie one after another
	var in []uint32
	var where []byte
	chunks, first, n := uint32(0), 0, uint32(0)
	for i := 1; i <= len(s); i++ {
		n += uint32(s[i-1].many())
		if i < len(s) && s[i].at == s[i-1].at+s[i-1].size {
			continue
		}
		chunks++
		where = binary.BigEndian.AppendUint64(where, uint64(s[first].at))
		if len(in) == 0 || in[len(in)-2] != n {
			in = append(in, chunks, n, 1)
		}
		first, n = i, 0
	}
	out = append(out, boxOf("stsc", words(0, uint32(len(in)/3)), words(in...))...)
	return append(out, boxOf("co64", words(0, chunks), where)...)
}

// index writes the movie's index again, for the samples its tracks have now. A track with none is left out.
func (m *movie) index() []byte {
	head := child(m.raw, "mvhd")
	scale := be32(head, 12)
	if len(head) > 0 && head[0] == 1 {
		scale = be32(head, 20)
	}
	var longest uint64
	lasts := func(t *track) uint64 { return uint64(math.Round(t.seconds() * float64(scale))) }
	for _, t := range m.tracks {
		longest = max(longest, lasts(t))
	}
	var out []byte
	next := 0
	inner(m.raw, func(kind string, body []byte) {
		switch kind {
		case "mvhd":
			out = append(out, boxOf(kind, withLength(body, 16, 24, longest))...)
		case "trak":
			var t *track
			if next < len(m.tracks) && len(m.tracks[next].raw) == len(body) && &m.tracks[next].raw[0] == &body[0] {
				t = m.tracks[next]
				next++
			}
			if t != nil && len(t.samples) > 0 {
				out = append(out, boxOf(kind, t.rewrite(body, lasts(t)))...)
			}
		case "free", "skip", "mvex":
		default:
			out = append(out, boxOf(kind, body)...)
		}
	})
	return boxOf("moov", out)
}

// withLength puts a length in a head box, which has it in one of two places.
func withLength(body []byte, short, long int, lasts uint64) []byte {
	b := slices.Clone(body)
	if len(b) > 0 && b[0] == 1 && len(b) >= long+8 {
		binary.BigEndian.PutUint64(b[long:], lasts)
	} else if len(b) >= short+4 {
		binary.BigEndian.PutUint32(b[short:], uint32(min(lasts, math.MaxUint32)))
	}
	return b
}

func (t *track) rewrite(raw []byte, lasts uint64) []byte {
	var out []byte
	inner(raw, func(kind string, body []byte) {
		switch kind {
		case "tkhd":
			body = withLength(body, 20, 28, lasts)
		case "edts":
			// where in the track it begins to play stays, and it plays to the end
			e := child(body, "elst")
			if len(e) < 20 || be32(e, 4) != 1 {
				return
			}
			body = boxOf("elst", withLength(e, 8, 8, lasts))
		case "tref": // it can speak of a track that is left out
			return
		case "mdia", "minf":
			body = t.rewrite(body, lasts)
		case "mdhd":
			body = withLength(body, 16, 24, t.lasts())
		case "stbl":
			var kept []byte
			inner(body, func(k string, b []byte) {
				if k == "stsd" || k == "cslg" {
					kept = append(kept, boxOf(k, b)...)
				}
			})
			body = append(kept, t.tables()...)
		}
		out = append(out, boxOf(kind, body)...)
	})
	return out
}
