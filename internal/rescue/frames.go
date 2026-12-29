package rescue

import (
	"encoding/binary"
	"io"
)

// A frame in an MP4 is one or more pieces, each with its length before it, that fill it exactly. That is how a frame can be told
// from anything else that lies where it should be, with nothing being played: a wrong place doesn't add up.

const pieceHead = 5 // the length, and the byte that says what it is

func hevc(codec string) bool  { return codec == "hvc1" || codec == "hev1" }
func known(codec string) bool { return codec == "avc1" || codec == "avc3" || hevc(codec) }

// kindOf is what a piece says it is.
func kindOf(codec string, b byte) byte {
	if hevc(codec) {
		return b >> 1 & 0x3F
	}
	return b & 0x1F
}

// picture says whether a piece has some of the picture in it.
func picture(codec string, kind byte) bool {
	if hevc(codec) {
		return kind < 32
	}
	return kind >= 1 && kind <= 5
}

// adds says whether the pieces in a frame fill it exactly.
func adds(r io.ReaderAt, at, size int64) bool {
	var h [pieceHead]byte
	end := at + size
	for at < end {
		if n, _ := r.ReadAt(h[:], at); n < pieceHead {
			return false
		}
		n := int64(binary.BigEndian.Uint32(h[:]))
		if n < 1 || h[4]&0x80 != 0 || at+4+n > end {
			return false
		}
		at += 4 + n
	}
	return size > 0
}
