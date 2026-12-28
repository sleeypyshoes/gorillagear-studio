package rescue

import (
	"encoding/binary"
	"errors"
	"io"
	"math/rand/v2"
	"slices"
	"testing"
	"unicode/utf16"
)

// Made-up cards and videos for the tests. A card is mostly empty, so only what was written to it is kept.

type page struct {
	at int64
	b  []byte
}

type fakeCard struct {
	size  int64
	pages []page // in order; a later write to the same place is laid over the earlier one
	bad   func(at int64) bool
}

func (c *fakeCard) put(at int64, b []byte) { c.pages = append(c.pages, page{at, slices.Clone(b)}) }

func (c *fakeCard) ReadAt(b []byte, at int64) (int, error) {
	if c.bad != nil && c.bad(at) {
		return 0, errors.New("the card gave an error")
	}
	if at%sector != 0 || len(b)%sector != 0 {
		return 0, errors.New("a card gives whole sectors only")
	}
	if at >= c.size {
		return 0, io.EOF
	}
	n := int(min(int64(len(b)), c.size-at))
	clear(b[:n])
	for _, p := range c.pages {
		from, to := max(at, p.at), min(at+int64(n), p.at+int64(len(p.b)))
		if from < to {
			copy(b[from-at:to-at], p.b[from-p.at:])
		}
	}
	if n < len(b) {
		return n, io.EOF
	}
	return n, nil
}

// madeFile is a video whose frames are given only by their heads: the rest of each is empty.
type madeFile struct {
	head  []byte
	video int64 // how long the video itself is
	marks []page
	tail  []byte
}

func (m madeFile) size() int64 { return int64(len(m.head)) + m.video + int64(len(m.tail)) }

// bytes is the whole file, for small ones.
func (m madeFile) bytes() []byte {
	out := make([]byte, m.size())
	copy(out, m.head)
	for _, p := range m.marks {
		copy(out[int64(len(m.head))+p.at:], p.b)
	}
	copy(out[int64(len(m.head))+m.video:], m.tail)
	return out
}

// onto puts a part of the video itself on a card.
func (m madeFile) onto(c *fakeCard, from, size, at int64) {
	for _, p := range m.marks {
		a, z := max(p.at, from), min(p.at+int64(len(p.b)), from+size)
		if a < z {
			c.put(at+a-from, p.b[a-p.at:z-p.at])
		}
	}
}

func full(kind string, rest ...[]byte) []byte {
	return boxOf(kind, append([][]byte{words(0)}, rest...)...)
}

func made(kind string, scale uint32, entry []byte, s []sample) []byte {
	t := &track{kind: kind, scale: scale, samples: s}
	lasts := uint32(t.lasts())
	return boxOf("trak",
		full("tkhd", words(0, 0, 1, 0, lasts), make([]byte, 60)),
		boxOf("mdia",
			full("mdhd", words(0, 0, scale, lasts, 0)),
			full("hdlr", words(0), []byte(kind), make([]byte, 13)),
			boxOf("minf", boxOf("stbl", full("stsd", words(1), entry), t.tables()))))
}

const madeRate = 50

// makeVideo makes a video of about this many bytes, with frames of about this many, a sound run after each group, and all that
// a Sony says of itself. fill says how long the video itself is made, if it is to end on a whole piece.
func makeVideo(seed uint64, frames int, about, fill int64, when string, model string) madeFile {
	r := rand.New(rand.NewPCG(seed, 7))
	head := boxOf("ftyp", []byte("XAVC"), words(0), []byte("XAVCmp42"))
	head = append(head, make([]byte, 0)...)
	head = append(head, words(1)...)
	head = append(head, "mdat"...)
	head = append(head, make([]byte, 8)...)
	first := int64(len(head))
	var pics, sound []sample
	m := madeFile{}
	at := int64(0)
	for i := range frames {
		n := about/2 + r.Int64N(about)
		var h []byte
		kind := byte(0x41)
		if i%10 == 0 {
			kind = 0x65
		}
		h = append(h, 0, 0, 0, 2, 0x09, 0x10) // the mark that begins a frame
		h = binary.BigEndian.AppendUint32(h, uint32(n-10))
		h = append(h, kind, 0x88)
		h = binary.BigEndian.AppendUint64(h, r.Uint64())
		m.marks = append(m.marks, page{at, h})
		pics = append(pics, sample{at: first + at, size: n, lasts: 1, key: i%10 == 0})
		at += n
		if i%10 == 9 {
			const each, many = 4, 48000 / madeRate * 10
			b := make([]byte, each*many)
			for k := range b {
				b[k] = byte(r.Uint32()) | 0x80 // nothing in it can be taken for a frame
			}
			m.marks = append(m.marks, page{at, b})
			for k := range int64(many) {
				sound = append(sound, sample{at: first + at + k*each, size: each, lasts: 1, key: true})
			}
			at += each * many
		}
	}
	m.video = at
	if fill > 0 {
		m.video = (at + fill - 1) / fill * fill
	}
	binary.BigEndian.PutUint64(head[len(head)-8:], uint64(m.video+16))
	m.head = head
	picture := boxOf("avc1", make([]byte, 24), []byte{0x07, 0x80, 0x04, 0x38}, make([]byte, 50))
	m.tail = boxOf("moov", full("mvhd", words(0, 0, madeRate, uint32(frames)), make([]byte, 80)),
		made("vide", madeRate, picture, pics), made("soun", 48000, boxOf("twos", make([]byte, 28)), sound))
	if when != "" {
		m.tail = append(m.tail, full("meta", []byte(`<CreationDate value="`+when+`+00:00"/><Device manufacturer="Sony" modelName="`+model+`"/>`))...)
	}
	return m
}

// exfat makes an empty card, and says which files are on it.
const (
	madeBlock = 256 << 10
	madeHeap  = 32 << 20
)

type there struct {
	name string
	at   int64
	size int64
}

func exfat(size int64, files ...there) *fakeCard {
	c := &fakeCard{size: size}
	b := make([]byte, sector)
	copy(b[3:], "EXFAT   ")
	le := binary.LittleEndian
	le.PutUint32(b[80:], 1<<20/sector) // the table
	le.PutUint32(b[88:], madeHeap/sector)
	le.PutUint32(b[92:], uint32((size-madeHeap)/madeBlock))
	le.PutUint32(b[96:], 2)
	b[108], b[109] = 9, 9
	b[510], b[511] = 0x55, 0xAA
	c.put(0, b)
	c.put(12*sector, b)
	fat := make([]byte, 16)
	le.PutUint32(fat[8:], 0xFFFFFFFF)
	c.put(1<<20, fat)
	var dir []byte
	for _, f := range files {
		name := utf16.Encode([]rune(f.name))
		e := make([]byte, 96)
		e[0], e[1] = 0x85, 2
		e[32], e[33], e[35] = 0xC0, 3, byte(len(name))
		le.PutUint32(e[32+20:], uint32((f.at-madeHeap)/madeBlock)+2)
		le.PutUint64(e[32+24:], uint64(f.size))
		e[64] = 0xC1
		for i, u := range name {
			le.PutUint16(e[66+2*i:], u)
		}
		dir = append(dir, e...)
	}
	c.put(madeHeap, append(dir, make([]byte, 32)...))
	return c
}

func same(t *testing.T, name string, got io.ReaderAt, size int64, want madeFile) {
	t.Helper()
	if size != want.size() {
		t.Fatalf("%s is %d long, not %d", name, size, want.size())
	}
	first := int64(len(want.head))
	see := func(at int64, b []byte) {
		g := make([]byte, len(b))
		if _, err := got.ReadAt(g, at); err != nil && !errors.Is(err, io.EOF) || !slices.Equal(g, b) {
			t.Fatalf("%s differs at %d (%v)", name, at, err)
		}
	}
	see(0, want.head)
	for _, p := range want.marks {
		see(first+p.at, p.b)
	}
	see(first+want.video, want.tail)
}
