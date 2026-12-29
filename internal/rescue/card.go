// Package rescue gets videos back: those that were on a card before it was formatted or damaged, and files that won't play
// because the recording or the copy stopped. It only ever reads what it is given, and writes what it finds somewhere else.
package rescue

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// How the A7 IV writes a clip was measured on a real card on 28 Dec 2026, and checked by putting 15 clips that were still there
// back together with their small copies: all 30 files came out the same, byte for byte. It writes 64 MB of the clip, and 16 MB
// of its small copy whenever there is that much of it. After those come one file's index and then its start, and the same for
// the other. So the start of a file comes last on the card, and the order of the pieces has to be worked out.
const (
	clipPiece = 64 << 20
	copyPiece = 16 << 20
	nearby    = 10 << 20 // how far apart the starts of a clip and its small copy can be
	mostClip  = 4 << 40
	readers   = 6
)

// extent is a part of a file that lies in one place on the card.
type extent struct {
	file, card, size int64
}

// Clip is a video that was found on a card.
type Clip struct {
	Name    string // on the card, if it still says
	Camera  string
	Started time.Time // zero if nothing says
	Local   bool      // Started is by the camera's clock, with no time zone
	Seconds float64
	From    float64 // seconds: what is left begins here, if the start was written over
	Wide    int
	High    int
	Bytes   int64 // of what can be saved, with the small copy
	Whole   bool
	Copy    *Clip // the small copy the camera made for editing

	size    int64
	parts   []extent
	film    *movie
	first   int64 // where the video itself begins and ends in the file
	last    int64
	index   int64
	card    io.ReaderAt
	lost    int64 // up to here in the file, it was written over
	atStart int64 // where on the card its start is
}

// Found is what a look at a card gave.
type Found struct {
	Clips   []*Clip
	Unknown int // starts of videos whose pieces couldn't be put in order
	Bad     int // places on the card that couldn't be read
}

// Progress is told how far it is, in bytes, and how many clips there are so far.
type Progress func(done, all int64, clips int)

type look struct {
	card    io.ReaderAt
	size    int64
	block   int64
	indexes []int64 // where an index begins at the start of a block
	bad     atomic.Int64
}

// Look finds the videos on a card that its own list of files doesn't have.
func Look(ctx context.Context, from io.ReaderAt, size int64, tell Progress) (Found, error) {
	l := &look{card: lined{from, size}, size: size}
	v := readVolume(l.card, size)
	l.block = v.block
	there := v.there(l.card)
	var found Found
	var starts []int64
	batch := int64(4096)
	for at := int64(0); at < v.count; at += batch {
		heads, indexes, err := l.sweep(ctx, v, at, min(at+batch, v.count))
		if err != nil {
			return found, err
		}
		l.indexes = append(l.indexes, indexes...)
		for _, h := range heads {
			if _, ok := there[h]; !ok {
				starts = append(starts, h)
			}
		}
		tell(min(v.heap+(at+batch)*v.block, size), size, len(starts))
	}
	if l.bad.Load() == v.count && v.count > 0 {
		return found, ErrUnreadable
	}
	for i := 0; i < len(starts); i++ {
		if err := ctx.Err(); err != nil {
			return found, err
		}
		if i+1 < len(starts) && starts[i+1]-starts[i] <= nearby {
			if c := l.both(starts[i], starts[i+1]); c != nil {
				found.Clips = append(found.Clips, c)
				i++
				continue
			}
		}
		if c := l.one(starts[i]); c != nil {
			found.Clips = append(found.Clips, c)
		} else {
			found.Unknown++
		}
	}
	found.Bad = int(l.bad.Load())
	slices.SortStableFunc(found.Clips, func(a, b *Clip) int { return a.Started.Compare(b.Started) })
	return found, ctx.Err()
}

// ErrUnreadable is a card that gives nothing back at all.
var ErrUnreadable = errors.New("nothing on it can be read")

// sweep looks at the start of each block.
func (l *look) sweep(ctx context.Context, v volume, from, to int64) (heads, indexes []int64, err error) {
	kinds := make([]byte, to-from)
	var next atomic.Int64
	next.Store(from)
	var wg sync.WaitGroup
	for range readers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b := make([]byte, sector)
			for ctx.Err() == nil {
				i := next.Add(1) - 1
				if i >= to {
					return
				}
				if _, err := l.card.ReadAt(b, v.heap+i*v.block); err != nil && !errors.Is(err, io.EOF) {
					l.bad.Add(1)
					continue
				}
				switch string(b[4:8]) {
				case "ftyp":
					kinds[i-from] = 1
				case "moov":
					kinds[i-from] = 2
				}
			}
		}()
	}
	wg.Wait()
	for i, k := range kinds {
		at := v.heap + (from+int64(i))*v.block
		if k == 1 {
			heads = append(heads, at)
		} else if k == 2 {
			indexes = append(indexes, at)
		}
	}
	return heads, indexes, ctx.Err()
}

// stream is a file whose start was found.
type stream struct {
	at     int64 // on the card
	first  int64 // where in the file the video itself begins
	length int64 // of that
	film   *movie
	index  int64 // where the index is on the card
	tail   int64 // how much there is from there to the end of the file
	extra  []byte
}

// head reads the start of a file, up to the video itself.
func (l *look) head(at int64) (s stream, ok bool) {
	s.at = at
	for p, n := at, 0; n < 16; n++ {
		b, good := boxAt(l.card, p, l.size)
		if !good || b.size > mostClip {
			return s, false
		}
		if b.kind == "mdat" {
			s.first, s.length = b.body()-at, b.size-b.head
			return s, s.length > 0
		}
		p = b.end()
	}
	return s, false
}

// tailAt reads an index, and what a camera puts behind it, that begin here on the card.
func (l *look) tailAt(s *stream, at, limit int64) bool {
	b, ok := boxAt(l.card, at, l.size)
	if !ok || b.kind != "moov" || b.size > min(mostIndex, l.size-at) {
		return false
	}
	raw := make([]byte, b.size-b.head)
	if _, err := l.card.ReadAt(raw, b.body()); err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	film, err := readMovie(raw)
	if err != nil {
		return false
	}
	end := b.end()
	for {
		more, ok := boxAt(l.card, end, limit)
		if !ok || more.end() > limit || !slices.Contains([]string{"meta", "uuid", "free", "udta", "skip"}, more.kind) {
			break
		}
		end = more.end()
	}
	s.extra = make([]byte, end-b.end())
	if _, err := l.card.ReadAt(s.extra, b.end()); len(s.extra) > 0 && err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	s.film, s.index, s.tail = film, at, end-at
	return true
}

// check is a few frames of each piece of a file: if they are all right, the piece is.
type check struct {
	r     io.ReaderAt
	piece int64
	of    map[int64][]sample
}

func checks(card io.ReaderAt, s stream, piece int64) check {
	c := check{card, piece, map[int64][]sample{}}
	v := s.film.video()
	if !known(v.codec) {
		return c
	}
	in := map[int64][]sample{}
	for _, x := range v.samples {
		at := x.at - s.first
		if k := at / piece; at >= 0 && (at+x.size-1)/piece == k {
			x.at = at % piece
			in[k] = append(in[k], x)
		}
	}
	smallest := func(l []sample) sample {
		return slices.MinFunc(l, func(a, b sample) int { return cmp.Compare(a.size, b.size) })
	}
	for k, l := range in {
		c.of[k] = []sample{smallest(l[:min(12, len(l))]), smallest(l[max(0, len(l)-12):]), l[len(l)/2]}
	}
	return c
}

// fits says whether a piece is at a place: yes, no, or that there is nothing to tell it by.
func (c check) fits(piece, at int64) (yes, sure bool) {
	few := c.of[piece]
	for _, x := range few {
		if !adds(c.r, at+x.at, x.size) {
			return false, true
		}
	}
	return true, len(few) > 0
}

// both puts a clip and the small copy that was written with it back together.
func (l *look) both(a, b int64) *Clip {
	x, ok := l.head(a)
	y, ok2 := l.head(b)
	if !ok || !ok2 || !l.before(&x) || !l.before(&y) || x.index == y.index {
		return nil
	}
	if x.length < y.length {
		x, y = y, x
	}
	if x.length%clipPiece != 0 || y.length%copyPiece != 0 {
		return nil
	}
	big, small := l.inTurns(x, y)
	if big == nil {
		return l.leftOf(x, y)
	}
	c := l.clip(x, big)
	c.Copy = l.clip(y, small)
	c.Bytes += c.Copy.Bytes
	return c
}

// before finds the index that was written just before the start of its file.
func (l *look) before(s *stream) bool {
	i, _ := slices.BinarySearch(l.indexes, s.at)
	for i--; i >= 0 && s.at-l.indexes[i] <= nearby; i-- {
		if l.tailAt(s, l.indexes[i], s.at) && s.film.fits(*s) {
			return true
		}
	}
	return false
}

// fits says whether an index is of this file: its frames all lie in it, up to near its end.
func (m *movie) fits(s stream) bool {
	v := m.video().samples
	end := v[len(v)-1].at + v[len(v)-1].size
	return v[0].at >= s.first && end <= s.first+s.length && s.first+s.length-end < 2*clipPiece
}

// inTurns finds the order in which the pieces of two files were written.
func (l *look) inTurns(x, y stream) (big, small []extent) {
	bigs, smalls := x.length/clipPiece, y.length/copyPiece
	base := min(x.index, y.index) - x.length - y.length
	if base < 0 {
		return nil, nil
	}
	of := [2]check{checks(l.card, x, clipPiece), checks(l.card, y, copyPiece)}
	type step struct{ big, small int64 }
	at := func(s step) int64 { return base + s.big*clipPiece + s.small*copyPiece }
	came := map[step]byte{} // which kind of piece came just before
	todo := []step{{}}
	came[step{}] = 0
	for len(todo) > 0 {
		s := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if s.big == bigs && s.small == smalls {
			big, small = make([]extent, bigs), make([]extent, smalls)
			for s != (step{}) {
				if came[s] == 'b' {
					s.big--
					big[s.big] = extent{x.first + s.big*clipPiece, at(s), clipPiece}
				} else {
					s.small--
					small[s.small] = extent{y.first + s.small*copyPiece, at(s), copyPiece}
				}
			}
			return big, small
		}
		// what is certain is tried first, so it is put on the list last
		var unsure, sure []step
		try := func(c check, piece int64, next step, kind byte) {
			if _, been := came[next]; been {
				return
			}
			if yes, certain := c.fits(piece, at(s)); yes {
				came[next] = kind
				if certain {
					sure = append(sure, next)
				} else {
					unsure = append(unsure, next)
				}
			}
		}
		if s.big < bigs {
			try(of[0], s.big, step{s.big + 1, s.small}, 'b')
		}
		if s.small < smalls {
			try(of[1], s.small, step{s.big, s.small + 1}, 's')
		}
		todo = append(append(todo, unsure...), sure...)
	}
	return nil, nil
}

// leftOf finds the end of a clip whose start was written over: from its last piece backwards, for as long as they are there.
func (l *look) leftOf(x, y stream) *Clip {
	of := checks(l.card, x, clipPiece)
	end := min(x.index, y.index)
	var parts []extent
	for k := x.length/clipPiece - 1; k >= 0; k-- {
		found := false
		for between := int64(0); between <= y.length/copyPiece && between < 24 && !found; between++ {
			at := end - clipPiece - between*copyPiece
			if at < 0 {
				break
			}
			if yes, sure := of.fits(k, at); yes && sure {
				parts = append(parts, extent{x.first + k*clipPiece, at, clipPiece})
				end, found = at, true
			}
		}
		if !found {
			break
		}
	}
	slices.Reverse(parts)
	return l.partly(x, parts)
}

// one puts a file back together that was written by itself.
func (l *look) one(at int64) *Clip {
	s, ok := l.head(at)
	if !ok {
		return nil
	}
	// all in one place, the way round it is in the file
	if l.tailAt(&s, at+s.first+s.length, l.size) && s.film.fits(s) {
		return l.pieces(s, at+s.first)
	}
	// or the index before the video, as in a file made for the web
	if b, ok := boxAt(l.card, at, l.size); ok {
		for ; ok && b.end() < at+s.first; b, ok = boxAt(l.card, b.end(), l.size) {
			if b.kind == "moov" && l.tailAt(&s, b.at, b.end()) && s.film.fits(s) {
				s.index, s.tail, s.extra = 0, 0, nil
				return l.pieces(s, at+s.first)
			}
		}
	}
	// or with its start last, as the A7 IV does it, and no small copy
	if l.before(&s) && s.index >= s.length {
		for _, from := range []int64{s.index - s.length, (s.index - s.length) / l.block * l.block} {
			if c := l.pieces(s, from); c != nil {
				return c
			}
		}
	}
	return nil
}

// pieces checks a file whose video is all in one place, a piece at a time.
func (l *look) pieces(s stream, from int64) *Clip {
	of := checks(l.card, s, copyPiece)
	var parts, best []extent
	for k := int64(0); k*copyPiece < s.length; k++ {
		size := min(copyPiece, s.length-k*copyPiece)
		if yes, _ := of.fits(k, from+k*copyPiece); !yes || from+k*copyPiece+size > l.size {
			parts = nil
			continue
		}
		if parts = append(parts, extent{s.first + k*copyPiece, from + k*copyPiece, size}); len(parts) > len(best) {
			best = parts
		}
	}
	if int64(len(best)) == (s.length+copyPiece-1)/copyPiece {
		return l.clip(s, best)
	}
	return l.partly(s, best)
}

func (l *look) clip(s stream, parts []extent) *Clip {
	c := &Clip{Whole: true, film: s.film, card: l.card, first: s.first, last: s.first + s.length, atStart: s.at, size: s.first + s.length + s.tail, index: s.first + s.length}
	c.parts = append([]extent{{0, s.at, s.first}}, parts...)
	if s.tail > 0 {
		c.parts = append(c.parts, extent{c.index, s.index, s.tail})
	}
	c.Bytes = c.size
	c.say(s.extra)
	return c
}

// partly is a clip that has only some of its video left, if any of that can be shown.
func (l *look) partly(s stream, parts []extent) *Clip {
	if len(parts) == 0 {
		return nil
	}
	c := l.clip(s, parts)
	c.Whole, c.lost = false, parts[0].file
	c.last = parts[len(parts)-1].file + parts[len(parts)-1].size
	c.film = cut(s.film, c.lost, c.last)
	if c.film == nil {
		return nil
	}
	first := c.film.video().samples[0].at
	i := slices.IndexFunc(s.film.video().samples, func(x sample) bool { return x.at == first })
	c.From = (&track{scale: s.film.video().scale, samples: s.film.video().samples[:i]}).seconds()
	c.Bytes = c.last - c.lost
	return c
}

// cut keeps what lies between two places in the file, from the first frame that can be shown by itself and still has its
// sound. Nil if there is none.
func cut(m *movie, from, to int64) *movie {
	v := m.video()
	in := func(s sample) bool { return s.at >= from && s.at+s.size <= to }
	var silent *movie
	for first, s := range v.samples {
		if !s.key || !in(s) {
			continue
		}
		last := first
		for last < len(v.samples) && in(v.samples[last]) {
			last++
		}
		begin := float64((&track{samples: v.samples[:first]}).lasts()) / float64(max(1, v.scale))
		end := float64((&track{samples: v.samples[:last]}).lasts()) / float64(max(1, v.scale))
		out, late := &movie{raw: m.raw, wide: m.wide, high: m.high}, false
		for _, t := range m.tracks {
			n := *t
			n.chunks = nil
			if t == v {
				n.samples = v.samples[first:last]
			} else {
				var missed bool
				n.samples, missed = t.between(begin, end, from, to)
				late = late || missed && t.kind == "soun"
			}
			out.tracks = append(out.tracks, &n)
		}
		if !late {
			return out
		}
		if silent == nil {
			silent = out
		}
	}
	if silent != nil { // no sound that begins with the picture: better none than out of step
		for _, t := range silent.tracks {
			if t.kind == "soun" {
				t.samples = nil
			}
		}
	}
	return silent
}

// between is what a track has from one second to another and between two places in the file. Missed says that it should have
// begun sooner than it does.
func (t *track) between(begin, end float64, from, to int64) (out []sample, missed bool) {
	scale, ticks := float64(max(1, t.scale)), int64(0)
	a, z := int64(math.Ceil(begin*scale)), int64(math.Ceil(end*scale))
	for _, s := range t.samples {
		n := s.many()
		size, lasts := max(1, s.size/n), max(1, int64(s.lasts)/n)
		first, last := max(0, (a-ticks+lasts-1)/lasts), min(n, (z-ticks+lasts-1)/lasts)
		ticks += int64(s.lasts)
		if first >= last {
			continue
		}
		there, gone := max(first, (from-s.at+size-1)/size), min(last, (to-s.at)/size)
		if there > first && len(out) == 0 || there >= gone {
			if len(out) == 0 {
				return nil, true
			}
			return out, false // what comes after a hole would be heard too soon
		}
		if n > 1 {
			s = s.some(there, gone)
		}
		if out = append(out, s); gone < last {
			break
		}
	}
	return out, false
}

var (
	saysWhen   = regexp.MustCompile(`CreationDate value="(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)`)
	saysCamera = regexp.MustCompile(`modelName="([^"]{1,60})"`)
	cameras    = map[string]string{"ILCE-7M4": "Sony A7 IV", "ILCE-7M3": "Sony A7 III"}
)

const from1904 = 2082844800 // seconds: what MP4 counts from, to what everyone else does

// say reads what a clip says of itself. Sony puts the time by the camera's own clock behind the index.
func (c *Clip) say(extra []byte) {
	v := c.film.video()
	c.Seconds, c.Wide, c.High = v.seconds(), c.film.wide, c.film.high
	if m := saysCamera.FindSubmatch(extra); m != nil {
		c.Camera = cmp.Or(cameras[string(m[1])], strings.TrimSpace(string(m[1])))
	}
	if m := saysWhen.FindSubmatch(extra); m != nil {
		if t, err := time.Parse("2006-01-02T15:04:05", string(m[1])); err == nil {
			c.Started, c.Local = t, true
			return
		}
	}
	h := child(c.film.raw, "mvhd")
	made := uint64(be32(h, 4))
	if len(h) >= 12 && h[0] == 1 {
		made = binary.BigEndian.Uint64(h[4:])
	}
	if made > from1904+86400*365*25 && made < from1904+86400*365*200 {
		c.Started = time.Unix(int64(made)-from1904, 0)
	}
}
