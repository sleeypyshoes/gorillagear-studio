package library

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// How long a sound is and how many samples a second it has, read from the
// file's own headers, so that nothing else has to be installed.

// kinds are the files that count as sounds: what editing apps can open.
var kinds = map[string]func(io.ReadSeeker, int64) (float64, int, error){
	".wav": wav, ".aif": aiff, ".aiff": aiff, ".mp3": mp3, ".flac": flac, ".m4a": m4a,
}

var errNotSound = errors.New("not a sound that can be read")

// IsSound says whether a file's name is that of a sound.
func IsSound(name string) bool { return kinds[strings.ToLower(filepath.Ext(name))] != nil }

func measure(path string) (seconds float64, rate int, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	return measureFrom(f, st.Size(), path)
}

func measureFrom(f io.ReadSeeker, size int64, name string) (float64, int, error) {
	read := kinds[strings.ToLower(filepath.Ext(name))]
	if read == nil {
		return 0, 0, errNotSound
	}
	seconds, rate, err := read(f, size)
	if err == nil && (rate <= 0 || seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0)) {
		err = errNotSound
	}
	if err != nil {
		return 0, 0, err
	}
	return math.Round(seconds*1000) / 1000, rate, nil
}

func at(f io.ReadSeeker, where int64, n int) ([]byte, error) {
	if _, err := f.Seek(where, io.SeekStart); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	_, err := io.ReadFull(f, b)
	return b, err
}

const mostParts = 10_000 // of one file, so a broken one can't be read for ever

func wav(f io.ReadSeeker, size int64) (float64, int, error) {
	head, err := at(f, 0, 12)
	if err != nil || string(head[8:]) != "WAVE" || string(head[:4]) != "RIFF" && string(head[:4]) != "RF64" {
		return 0, 0, errNotSound
	}
	var perSecond, rate, long int64
	for where, n := int64(12), 0; where+8 <= size && n < mostParts; n++ {
		part, err := at(f, where, 8)
		if err != nil {
			return 0, 0, err
		}
		length := int64(binary.LittleEndian.Uint32(part[4:]))
		switch string(part[:4]) {
		case "ds64":
			b, err := at(f, where+8, 16)
			if err != nil {
				return 0, 0, err
			}
			long = int64(binary.LittleEndian.Uint64(b[8:]))
		case "fmt ":
			b, err := at(f, where+8, 12)
			if err != nil {
				return 0, 0, err
			}
			rate, perSecond = int64(binary.LittleEndian.Uint32(b[4:])), int64(binary.LittleEndian.Uint32(b[8:]))
		case "data":
			if length != math.MaxUint32 || long <= 0 {
				long = length
			}
			long = min(long, size-where-8) // one that was cut off while it was written
			if perSecond <= 0 {
				return 0, 0, errNotSound
			}
			return float64(long) / float64(perSecond), int(rate), nil
		}
		where += 8 + length + length%2
	}
	return 0, 0, errNotSound
}

func aiff(f io.ReadSeeker, size int64) (float64, int, error) {
	head, err := at(f, 0, 12)
	if err != nil || string(head[:4]) != "FORM" || string(head[8:]) != "AIFF" && string(head[8:]) != "AIFC" {
		return 0, 0, errNotSound
	}
	for where, n := int64(12), 0; where+8 <= size && n < mostParts; n++ {
		part, err := at(f, where, 8)
		if err != nil {
			return 0, 0, err
		}
		length := int64(binary.BigEndian.Uint32(part[4:]))
		if string(part[:4]) == "COMM" {
			b, err := at(f, where+8, 18)
			if err != nil {
				return 0, 0, err
			}
			// The rate is an 80 bit number: a power of two, then the digits.
			rate := math.Ldexp(float64(binary.BigEndian.Uint64(b[10:])), int(binary.BigEndian.Uint16(b[8:])&0x7fff)-16383-63)
			return float64(binary.BigEndian.Uint32(b[2:])) / rate, int(rate), nil
		}
		where += 8 + length + length%2
	}
	return 0, 0, errNotSound
}

func flac(f io.ReadSeeker, _ int64) (float64, int, error) {
	start := pastID3(f)
	b, err := at(f, start, 26)
	if err != nil || string(b[:4]) != "fLaC" || b[4]&0x7f != 0 {
		return 0, 0, errNotSound
	}
	v := binary.BigEndian.Uint64(b[18:]) // 20 bits of rate, 8 of others, 36 of samples
	rate := int(v >> 44)
	return float64(v&(1<<36-1)) / float64(rate), rate, nil
}

// pastID3 is where a file goes on after the words that some have in front.
func pastID3(f io.ReadSeeker) int64 {
	b, err := at(f, 0, 10)
	if err != nil || string(b[:3]) != "ID3" {
		return 0
	}
	return 10 + int64(b[6]&0x7f)<<21 + int64(b[7]&0x7f)<<14 + int64(b[8]&0x7f)<<7 + int64(b[9]&0x7f)
}

var (
	mp3Rates = [4]int{44100, 48000, 32000, 0}
	mp3Bits  = [2][16]int{ // thousands a second: MPEG 1, then 2 and 2.5
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
	}
)

type mp3Head struct{ rate, bits, samples, length, side int }

func mp3Frame(b []byte) (h mp3Head, ok bool) {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 || b[1]>>1&3 != 1 { // layer 3 only
		return h, false
	}
	version := b[1] >> 3 & 3 // 0: 2.5, 2: 2, 3: 1
	h.rate = mp3Rates[b[2]>>2&3]
	older, mono := 1, b[3]>>6 == 3
	switch version {
	case 1:
		return h, false
	case 3:
		older = 0
	case 2:
		h.rate /= 2
	case 0:
		h.rate /= 4
	}
	h.bits = mp3Bits[older][b[2]>>4] * 1000
	if h.rate == 0 || h.bits == 0 {
		return h, false
	}
	h.samples = 1152 >> older
	h.length = h.samples/8*h.bits/h.rate + int(b[2]>>1&1)
	h.side = [2][2]int{{32, 17}, {17, 9}}[older][map[bool]int{false: 0, true: 1}[mono]]
	return h, true
}

func mp3(f io.ReadSeeker, size int64) (float64, int, error) {
	start := pastID3(f)
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return 0, 0, err
	}
	b, err := io.ReadAll(io.LimitReader(f, 128<<10))
	if err != nil {
		return 0, 0, err
	}
	for i := 0; i+4 <= len(b); i++ {
		h, ok := mp3Frame(b[i:])
		if !ok {
			continue
		}
		// The next one follows at once, or this only looked like the start.
		if next := i + h.length; next+4 <= len(b) {
			if _, ok := mp3Frame(b[next:]); !ok {
				continue
			}
		} else if start+int64(next) < size-128 {
			continue
		}
		frame := b[i:min(len(b), i+h.length)]
		if tag := 4 + h.side; len(frame) >= tag+12 && (string(frame[tag:tag+4]) == "Xing" || string(frame[tag:tag+4]) == "Info") && frame[tag+7]&1 == 1 {
			samples := float64(binary.BigEndian.Uint32(frame[tag+8:])) * float64(h.samples)
			// LAME says how much silence it put around the sound.
			lame := tag + 12
			for bit, n := range map[byte]int{2: 4, 4: 100, 8: 4} {
				if frame[tag+7]&bit != 0 {
					lame += n
				}
			}
			if len(frame) >= lame+24 && bytes.HasPrefix(frame[lame:], []byte("La")) {
				samples -= float64(int(frame[lame+21])<<4 | int(frame[lame+22])>>4)
				samples -= float64(int(frame[lame+22]&15)<<8 | int(frame[lame+23]))
			}
			return samples / float64(h.rate), h.rate, nil
		}
		if len(frame) >= 54 && string(frame[36:40]) == "VBRI" {
			return float64(binary.BigEndian.Uint32(frame[50:])) * float64(h.samples) / float64(h.rate), h.rate, nil
		}
		return float64(size-start-int64(i)) * 8 / float64(h.bits), h.rate, nil
	}
	return 0, 0, errNotSound
}

// m4a looks for the sound's own track, as a file can have a cover picture too.
func m4a(f io.ReadSeeker, size int64) (seconds float64, rate int, err error) {
	parts := 0
	var clock func(b []byte) (float64, int)
	clock = func(b []byte) (float64, int) {
		if len(b) >= 32 && b[0] == 1 {
			r := binary.BigEndian.Uint32(b[20:])
			return float64(binary.BigEndian.Uint64(b[24:])) / float64(r), int(r)
		}
		if len(b) < 20 {
			return 0, 0
		}
		r := binary.BigEndian.Uint32(b[12:])
		return float64(binary.BigEndian.Uint32(b[16:])) / float64(r), int(r)
	}
	var s float64
	var r int
	var walk func(from, to int64, deep int) error
	walk = func(from, to int64, deep int) error {
		for from+8 <= to {
			if parts++; parts > mostParts {
				return errNotSound
			}
			head, err := at(f, from, 8)
			if err != nil {
				return err
			}
			long, skip := int64(binary.BigEndian.Uint32(head)), int64(8)
			if long == 1 {
				b, err := at(f, from+8, 8)
				if err != nil {
					return err
				}
				long, skip = int64(binary.BigEndian.Uint64(b)), 16
			} else if long == 0 {
				long = to - from
			}
			if long < skip || long > to-from {
				return errNotSound
			}
			switch string(head[4:]) {
			case "moov", "trak", "mdia":
				if deep < 4 {
					if err := walk(from+skip, from+long, deep+1); err != nil {
						return err
					}
				}
			case "mdhd":
				b, err := at(f, from+skip, int(min(long-skip, 32)))
				if err != nil {
					return err
				}
				s, r = clock(b)
			case "hdlr":
				b, err := at(f, from+skip, int(min(long-skip, 12)))
				if err != nil {
					return err
				}
				if len(b) == 12 && string(b[8:]) == "soun" && seconds == 0 {
					seconds, rate = s, r
				}
			}
			from += long
		}
		return nil
	}
	if err := walk(0, size, 0); err != nil && seconds == 0 {
		return 0, 0, err
	}
	return seconds, rate, nil
}
