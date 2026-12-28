// Package moving takes a project's folder to another place without breaking what points into it. Timelines, Premiere
// projects and the apps' own notes hold the whole path of each clip, so a folder that is only moved loses its footage in
// the editor. This copies the folder, changes every mention of the old place in the copy to the new one, however it is
// spelt, and then checks that each one points at a file that is there. The folder it copied from is never changed.
package moving

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind is how a file writes its text, which decides how a path in it is spelt.
type Kind int

const (
	Plain Kind = iota
	XML        // & is written &amp;
	JSON       // \ is written \\, and other letters may be \u00e9
)

// how is what was seen of the way one mention was spelt, so that the new one is spelt the same way.
type how struct {
	url      bool // it is in a file: address, with %20 for a space
	colon    bool // and its colon was %3A
	back     bool // its folders are parted with \
	doubled  bool // written \\
	uescaped bool // other letters written \u00e9
}

// ends are the characters that can't be in the name of a file, so a path stops at one.
const ends = "\"<>|?*\r\n\t\x00"

func isSep(b byte) bool { return b == '/' || b == '\\' }

func fold(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + 'a' - 'A'
	}
	return b
}

// same is whether two bytes of a path are the same: either slash for the other, and letters of either case, as
// Windows and a Mac take them.
func same(a, b byte) bool { return a == b || isSep(a) && isSep(b) || fold(a) == fold(b) }

var entities = map[string]string{"amp": "&", "lt": "<", "gt": ">", "quot": `"`, "apos": "'"}

// unit reads one written character at data[i:], giving the bytes it stands for and how many it took.
func unit(data []byte, i int, kind Kind, h *how) ([]byte, int) {
	c := data[i]
	switch {
	case c == '&' && kind == XML:
		if end := bytes.IndexByte(data[i:min(len(data), i+12)], ';'); end > 1 {
			name := string(data[i+1 : i+end])
			if s, ok := entities[name]; ok {
				return []byte(s), end + 1
			}
			if name[0] == '#' {
				base, digits := 10, name[1:]
				if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
					base, digits = 16, digits[1:]
				}
				if n, err := strconv.ParseInt(digits, base, 32); err == nil && n > 0 {
					return utf8.AppendRune(nil, rune(n)), end + 1
				}
			}
		}
	case c == '%' && h.url && i+2 < len(data):
		if b, err := hex.DecodeString(string(data[i+1 : i+3])); err == nil {
			if b[0] == ':' {
				h.colon = true
			}
			return b, 3
		}
	case c == '\\' && i+1 < len(data):
		switch next := data[i+1]; {
		case next == '\\':
			h.doubled, h.back = true, true
			return []byte{'\\'}, 2
		case next == '/' && kind == JSON:
			return []byte{'/'}, 2
		case next == 'u' && kind == JSON && i+5 < len(data):
			if n, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 16); err == nil {
				r, took := rune(n), 6
				if 0xD800 <= r && r < 0xDC00 && i+11 < len(data) && data[i+6] == '\\' && data[i+7] == 'u' {
					if low, err := strconv.ParseUint(string(data[i+8:i+12]), 16, 16); err == nil && 0xDC00 <= low && low < 0xE000 {
						r, took = 0x10000+(r-0xD800)<<10+(rune(low)-0xDC00), 12
					}
				}
				h.uescaped = true
				return utf8.AppendRune(nil, r), took
			}
		}
		h.back = true
	}
	return data[i : i+1], 1
}

// inAddress is whether the path that begins at data[i] is in a file: address.
func inAddress(data []byte, i int) bool {
	before := bytes.TrimRight(data[max(0, i-20):i], "/")
	before = bytes.ToLower(before)
	return bytes.HasSuffix(before, []byte("file:")) || bytes.HasSuffix(before, []byte("file://localhost"))
}

// match reads the folder root at data[i:], however it is spelt there. It gives where the mention of it ends, or -1 if
// that isn't it, or is only the beginning of another folder's name.
func match(data []byte, i int, root []byte, kind Kind) (int, how) {
	h := how{url: inAddress(data, i)}
	j := i
	for k := 0; k < len(root); {
		if j >= len(data) {
			return -1, h
		}
		got, n := unit(data, j, kind, &h)
		if k+len(got) > len(root) {
			return -1, h
		}
		for x, b := range got {
			if !same(b, root[k+x]) {
				return -1, h
			}
		}
		k, j = k+len(got), j+n
	}
	if j < len(data) {
		var peek how = h
		if next, _ := unit(data, j, kind, &peek); !isSep(next[0]) && !strings.ContainsRune(ends, rune(next[0])) {
			return -1, h
		}
	}
	return j, h
}

// spell writes a folder the way a mention of the old one was spelt.
func spell(to string, h how, kind Kind) []byte {
	sep := byte('/')
	if h.back && !h.url {
		sep = '\\'
	}
	var out []byte
	for i := 0; i < len(to); i++ {
		c := to[i]
		switch {
		case isSep(c):
			out = append(out, sep)
			if sep == '\\' && (h.doubled || kind == JSON) {
				out = append(out, sep)
			}
		case h.url && !unreserved(c) && !(c == ':' && !h.colon):
			out = append(out, '%', "0123456789ABCDEF"[c>>4], "0123456789ABCDEF"[c&15])
		case kind == XML && strings.IndexByte(`&<>"`, c) >= 0:
			out = append(out, map[byte]string{'&': "&amp;", '<': "&lt;", '>': "&gt;", '"': "&quot;"}[c]...)
		case kind == JSON && (c == '"' || c < 0x20):
			out = append(out, []byte(`\u00`)...)
			out = append(out, "0123456789abcdef"[c>>4], "0123456789abcdef"[c&15])
		case kind == JSON && h.uescaped && c >= utf8.RuneSelf:
			r, size := utf8.DecodeRuneInString(to[i:])
			for _, u := range utf16.Encode([]rune{r}) {
				out = append(out, []byte(`\u`)...)
				out = append(out, []byte(strconv.FormatUint(uint64(u)+0x10000, 16)[1:])...)
			}
			i += size - 1
		default:
			out = append(out, c)
		}
	}
	return out
}

func unreserved(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0
}

func tidy(folder string) []byte {
	return []byte(strings.TrimRight(folder, `/\`))
}

// Swap changes every mention of the folder from in a file's text to the folder to, spelt as the mention was. It gives
// the new text and how many mentions it changed. What comes after the folder in each path is left exactly as it was.
func Swap(data []byte, from, to string, kind Kind) ([]byte, int) {
	root := tidy(from)
	if len(root) == 0 {
		return data, 0
	}
	var out []byte
	done, n := 0, 0
	for i := 0; i < len(data); i++ {
		if !starts(data, i, root[0]) {
			continue
		}
		end, h := match(data, i, root, kind)
		if end < 0 {
			continue
		}
		out = append(append(out, data[done:i]...), spell(string(tidy(to)), h, kind)...)
		done, i, n = end, end-1, n+1
	}
	if n == 0 {
		return data, 0
	}
	return append(out, data[done:]...), n
}

// starts is a quick look at whether a mention of the folder could begin here.
func starts(data []byte, i int, first byte) bool {
	c := data[i]
	return same(c, first) || c == '%' || c == '&' || c == '\\'
}

// Mentions lists what a file's text points at inside a folder: each path under it, as it would be typed, with / between
// its folders. A mention of the folder itself is "".
func Mentions(data []byte, folder string, kind Kind) []string {
	root := tidy(folder)
	if len(root) == 0 {
		return nil
	}
	var list []string
	for i := 0; i < len(data); i++ {
		if !starts(data, i, root[0]) {
			continue
		}
		end, h := match(data, i, root, kind)
		if end < 0 {
			continue
		}
		var rest []byte
		j := end
		for j < len(data) {
			got, took := unit(data, j, kind, &h)
			if strings.ContainsRune(ends, rune(got[0])) {
				break
			}
			for _, b := range got {
				if b == '\\' {
					b = '/'
				}
				rest = append(rest, b)
			}
			j += took
		}
		list = append(list, strings.Trim(string(rest), "/ "))
		i = j - 1
	}
	return list
}

// Under gives a path as it is once the folder from has become the folder to: changed if it is that folder or in it,
// and as it was, with false, if it is somewhere else.
func Under(path, from, to string) (string, bool) {
	root := tidy(from)
	if len(root) == 0 || len(path) < len(root) {
		return path, false
	}
	for i := range root {
		if !same(path[i], root[i]) {
			return path, false
		}
	}
	rest := path[len(root):]
	if rest != "" && !isSep(rest[0]) {
		return path, false
	}
	return string(tidy(to)) + rest, true
}
