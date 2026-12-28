package rescue

import (
	"encoding/binary"
	"errors"
	"io"
	"unicode/utf16"
)

// What a card says of itself, if it still says anything: where its files begin and which are there now. Cameras use exFAT, and
// FAT32 on small cards. Both begin a file only at the start of a block.

const (
	sector   = 512
	anyBlock = 32 << 10 // where nothing says how large they are, this finds the start of all of them
	deepest  = 12       // folders in folders
	mostDir  = 64 << 20
)

// lined reads whole sectors only, as a card must be read. Every error it had is counted, and what couldn't be read is zeros.
type lined struct {
	from io.ReaderAt
	size int64
}

func (l lined) ReadAt(b []byte, at int64) (int, error) {
	if at < 0 || at >= l.size {
		return 0, io.EOF
	}
	want := min(int64(len(b)), l.size-at)
	first, last := at/sector*sector, (at+want+sector-1)/sector*sector
	if first == at && last == at+want {
		n, err := l.from.ReadAt(b[:want], at)
		if err == nil && want < int64(len(b)) {
			err = io.EOF
		}
		return n, err
	}
	whole := make([]byte, last-first)
	n, err := l.from.ReadAt(whole, first)
	n = copy(b[:want], whole[min(int64(n), at-first):n])
	if int64(n) == want {
		err = nil
		if want < int64(len(b)) {
			err = io.EOF
		}
	} else if err == nil {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

type volume struct {
	kind  string // "exfat", "fat32", or "" if the card doesn't say
	heap  int64  // where the first block is
	block int64
	count int64
	fat   int64
	root  uint32
}

func (v volume) at(cluster uint32) int64 { return v.heap + int64(cluster-2)*v.block }

// readVolume looks at the start of a card, and at the copy cards keep of that.
func readVolume(r io.ReaderAt, size int64) volume {
	b := make([]byte, sector)
	for _, at := range []int64{0, 12 * sector, 6 * sector} {
		if _, err := r.ReadAt(b, at); err != nil && !errors.Is(err, io.EOF) {
			continue
		}
		if v, ok := bootOf(b); ok && v.heap < size {
			v.count = min(v.count, (size-v.heap)/v.block)
			return v
		}
	}
	// or it is all of a card, with a list of the parts of it at the start
	if _, err := r.ReadAt(b, 0); err == nil && b[510] == 0x55 && b[511] == 0xAA {
		for e := b[446:510]; len(e) > 0; e = e[16:] {
			part := make([]byte, sector)
			at := int64(binary.LittleEndian.Uint32(e[8:])) * sector
			if _, err := r.ReadAt(part, at); at == 0 || err != nil {
				continue
			}
			if v, ok := bootOf(part); ok && at+v.heap < size {
				v.heap, v.fat = v.heap+at, v.fat+at
				v.count = min(v.count, (size-v.heap)/v.block)
				return v
			}
		}
	}
	return volume{heap: 0, block: anyBlock, count: size / anyBlock}
}

func bootOf(b []byte) (volume, bool) {
	le16, le32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if b[510] != 0x55 || b[511] != 0xAA {
		return volume{}, false
	}
	if string(b[3:11]) == "EXFAT   " {
		if b[108] < 9 || b[108] > 12 || b[109] > 25-b[108] {
			return volume{}, false
		}
		sec := int64(1) << b[108]
		v := volume{"exfat", int64(le32(b[88:])) * sec, sec << b[109], int64(le32(b[92:])), int64(le32(b[80:])) * sec, le32(b[96:])}
		return v, v.heap > 0 && v.count > 0 && v.root >= 2
	}
	if string(b[82:87]) == "FAT32" {
		sec, per, kept := int64(le16(b[11:])), int64(b[13]), int64(le16(b[14:]))
		fats, each, all := int64(b[16]), int64(le32(b[36:])), int64(le32(b[32:]))
		if sec < sector || sec > 4096 || per == 0 || fats == 0 || each == 0 {
			return volume{}, false
		}
		heap := (kept + fats*each) * sec
		return volume{"fat32", heap, per * sec, (all*sec - heap) / (per * sec), kept * sec, le32(b[44:])}, all*sec > heap
	}
	return volume{}, false
}

// after is the block that follows one in a folder that is in several places.
func (v volume) after(r io.ReaderAt, cluster uint32) (uint32, bool) {
	var b [4]byte
	if _, err := r.ReadAt(b[:], v.fat+4*int64(cluster)); err != nil {
		return 0, false
	}
	n := binary.LittleEndian.Uint32(b[:])
	if v.kind == "fat32" {
		n &= 0x0FFFFFFF
	}
	return n, n >= 2 && int64(n) < v.count+2
}

func (v volume) folder(r io.ReaderAt, cluster uint32, size int64, inOne bool) []byte {
	var out []byte
	for seen := map[uint32]bool{}; cluster >= 2 && int64(cluster) < v.count+2 && !seen[cluster] && len(out) < mostDir; {
		seen[cluster] = true
		b := make([]byte, v.block)
		if _, err := r.ReadAt(b, v.at(cluster)); err != nil {
			break
		}
		out = append(out, b...)
		if size > 0 && int64(len(out)) >= size {
			break
		}
		if inOne && size > 0 {
			cluster++
			continue
		}
		next, ok := v.after(r, cluster)
		if !ok {
			break
		}
		cluster = next
	}
	return out
}

// there gives where each file that is on the card now begins, with its name.
func (v volume) there(r io.ReaderAt) map[int64]string {
	found := map[int64]string{}
	if v.kind == "" {
		return found
	}
	seen := map[uint32]bool{}
	var walk func(data []byte, deep int)
	each := func(name string, cluster uint32, size int64, isFolder, inOne bool, deep int) {
		if cluster < 2 || int64(cluster) >= v.count+2 {
			return
		}
		if !isFolder {
			found[v.at(cluster)] = name
		} else if deep < deepest && !seen[cluster] {
			seen[cluster] = true
			walk(v.folder(r, cluster, size, inOne), deep+1)
		}
	}
	walk = func(data []byte, deep int) {
		if v.kind == "exfat" {
			exfatList(data, func(name string, c uint32, size int64, f, one bool) { each(name, c, size, f, one, deep) })
		} else {
			fatList(data, func(name string, c uint32, f bool) { each(name, c, 0, f, false, deep) })
		}
	}
	walk(v.folder(r, v.root, 0, false), 0)
	return found
}

func exfatList(data []byte, each func(name string, cluster uint32, size int64, folder, inOne bool)) {
	for i := 0; i+32 <= len(data) && data[i] != 0; i += 32 {
		more := int(data[i+1])
		if data[i] != 0x85 || more < 2 || i+32*(more+1) > len(data) || data[i+32] != 0xC0 {
			continue
		}
		s := data[i+32:]
		var name []uint16
		for k := 2; k <= more; k++ {
			if part := data[i+32*k:]; part[0] == 0xC1 {
				for j := 2; j < 32; j += 2 {
					name = append(name, binary.LittleEndian.Uint16(part[j:]))
				}
			}
		}
		each(string(utf16.Decode(name[:min(len(name), int(s[3]))])), binary.LittleEndian.Uint32(s[20:]), int64(binary.LittleEndian.Uint64(s[24:])), data[i+4]&0x10 != 0, s[1]&2 != 0)
		i += 32 * more
	}
}

func fatList(data []byte, each func(name string, cluster uint32, folder bool)) {
	for i := 0; i+32 <= len(data) && data[i] != 0; i += 32 {
		e := data[i:]
		if e[0] == 0xE5 || e[0] == '.' || e[11]&0x08 != 0 { // deleted, this folder or the one it is in, or a part of a long name
			continue
		}
		each(string(e[:11]), uint32(binary.LittleEndian.Uint16(e[20:]))<<16|uint32(binary.LittleEndian.Uint16(e[26:])), e[11]&0x10 != 0)
	}
}
