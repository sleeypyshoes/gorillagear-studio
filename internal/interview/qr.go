package interview

import (
	"errors"
	"fmt"
	"strings"
)

// A QR code of a link, so that a phone in the room can open it by its camera.
// Only what a link here needs: up to 106 letters, versions 3 to 5 at the
// lowest level of repair, which have a single block.

var qrSizes = []struct{ version, data, repair int }{{3, 55, 15}, {4, 80, 20}, {5, 108, 26}}

var qrExp, qrLog = func() (exp [512]byte, log [256]int) {
	x := 1
	for i := range 255 {
		exp[i], exp[i+255], log[x] = byte(x), byte(x), i
		if x <<= 1; x > 255 {
			x ^= 0x11d
		}
	}
	return
}()

func qrTimes(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return qrExp[qrLog[a]+qrLog[b]]
}

func qrRepair(data []byte, n int) []byte {
	by := []byte{1} // the polynomial everything is divided by, highest power first
	for i := range n {
		next := make([]byte, len(by)+1)
		for j, c := range by {
			next[j] ^= c
			next[j+1] ^= qrTimes(c, qrExp[i])
		}
		by = next
	}
	left := append(append([]byte{}, data...), make([]byte, n)...)
	for i := range data {
		if c := left[i]; c != 0 {
			for j, b := range by {
				left[i+j] ^= qrTimes(b, c)
			}
		}
	}
	return left[len(data):]
}

type qrGrid struct {
	size       int
	dark, kept [][]bool // kept: part of the pattern, not of what it says
}

func (g *qrGrid) set(x, y int, dark bool) { g.dark[y][x], g.kept[y][x] = dark, true }

func qrPlain(version int) *qrGrid {
	size := 17 + 4*version
	g := &qrGrid{size: size}
	for range size {
		g.dark, g.kept = append(g.dark, make([]bool, size)), append(g.kept, make([]bool, size))
	}
	for i := range size { // the dotted lines
		g.set(i, 6, i%2 == 0)
		g.set(6, i, i%2 == 0)
	}
	for _, c := range [][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} { // the three big squares
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				if x, y := c[0]+dx, c[1]+dy; x >= 0 && y >= 0 && x < size && y < size {
					far := max(dx, -dx, dy, -dy)
					g.set(x, y, far != 2 && far != 4)
				}
			}
		}
	}
	at := size - 7 // the small one
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			g.set(at+dx, at+dy, max(dx, -dx, dy, -dy) != 1)
		}
	}
	g.format(0)
	return g
}

// format writes which mask is used, twice.
func (g *qrGrid) format(mask int) {
	data := 1<<3 | mask // 01: the lowest level of repair
	rest := data
	for range 10 {
		rest = rest<<1 ^ (rest>>9)*0x537
	}
	bits := (data<<10 | rest) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		g.set(8, i, bit(i))
	}
	g.set(8, 7, bit(6))
	g.set(8, 8, bit(7))
	g.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		g.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		g.set(g.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		g.set(8, g.size-15+i, bit(i))
	}
	g.set(8, g.size-8, true)
}

func (g *qrGrid) fill(words []byte) {
	i := 0
	for right := g.size - 1; right > 0; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := range g.size {
			y := step
			if (right+1)&2 == 0 {
				y = g.size - 1 - step
			}
			for _, x := range []int{right, right - 1} {
				if !g.kept[y][x] && i < len(words)*8 {
					g.dark[y][x] = words[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func qrMasks(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (x/3+y/2)%2 == 0
	case 5:
		return x*y%2+x*y%3 == 0
	case 6:
		return (x*y%2+x*y%3)%2 == 0
	}
	return ((x+y)%2+x*y%3)%2 == 0
}

// trouble is how hard a grid would be to read: long runs, blocks of one colour, and too much of one.
func (g *qrGrid) trouble() int {
	sum, dark := 0, 0
	for a := range g.size {
		for _, at := range []func(int) bool{func(b int) bool { return g.dark[a][b] }, func(b int) bool { return g.dark[b][a] }} {
			run, line := 0, make([]byte, g.size)
			for b := range g.size {
				line[b] = '0'
				if at(b) {
					line[b] = '1'
				}
				if b > 0 && at(b) == at(b-1) {
					run++
				} else {
					run = 1
				}
				if run == 5 {
					sum += 3
				} else if run > 5 {
					sum++
				}
			}
			sum += 40 * (strings.Count(string(line), "10111010000") + strings.Count(string(line), "00001011101"))
		}
		for b := range g.size {
			if g.dark[a][b] {
				dark++
			}
			if a > 0 && b > 0 && g.dark[a][b] == g.dark[a-1][b] && g.dark[a][b] == g.dark[a][b-1] && g.dark[a][b] == g.dark[a-1][b-1] {
				sum += 3
			}
		}
	}
	off := dark*20/(g.size*g.size) - 10
	return sum + 10*max(off, -off)
}

func qrOf(text string) (*qrGrid, error) {
	for _, s := range qrSizes {
		if len(text) > s.data-2 {
			continue
		}
		// 4 bits for "bytes", 8 for how many, the bytes, 4 to end.
		words := []byte{0x40 | byte(len(text)>>4), byte(len(text) << 4)}
		for i := range len(text) {
			words[len(words)-1] |= text[i] >> 4
			words = append(words, text[i]<<4)
		}
		for pad := byte(0xec); len(words) < s.data; pad ^= 0xec ^ 0x11 {
			words = append(words, pad)
		}
		words = append(words, qrRepair(words, s.repair)...)
		var best *qrGrid
		for mask := range 8 {
			g := qrPlain(s.version)
			g.fill(words)
			for y := range g.size {
				for x := range g.size {
					if !g.kept[y][x] && qrMasks(mask, x, y) {
						g.dark[y][x] = !g.dark[y][x]
					}
				}
			}
			g.format(mask)
			if best == nil || g.trouble() < best.trouble() {
				best = g
			}
		}
		return best, nil
	}
	return nil, errors.New("too long for a QR code")
}

// QR draws it as the inside of an SVG path, one unit for each square, with
// how wide it is. The white edge round it is for the page to leave.
func QR(text string) (path string, size int, err error) {
	g, err := qrOf(text)
	if err != nil {
		return "", 0, err
	}
	var b strings.Builder
	for y := range g.size {
		for x := range g.size {
			if g.dark[y][x] {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	return b.String(), g.size, nil
}
