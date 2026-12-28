package shoots

import (
	"strings"
	"unicode"
)

// PiPrompter knows two things of a line that was read: the script's words, and what its recogniser made out, with the times.
// The recogniser misspells names and has no punctuation, so the script's spelling goes on the times that were heard, wherever
// the two are the same thing said.

const (
	alike   = 0.5 // of two words, from 0 to 1
	fewer   = 0.4 // of the script's words that have to be heard, or what was said is something else
	slack   = 2   // words: a recogniser misses or makes up this many. More were really left out, or put in
	missing = 0.6 // what a word with no partner costs
)

func bare(s string) []rune {
	return []rune(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s))
}

// near is how alike two words are, by the letters that have to change.
func near(a, b []rune) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		last := row[0]
		row[0] = i + 1
		for j, y := range b {
			was := row[j+1]
			if x != y {
				last++
			}
			row[j+1] = min(last, row[j]+1, was+1)
			last = was
		}
	}
	return 1 - float64(row[len(b)])/float64(max(len(a), len(b)))
}

// spelt puts the script's spelling on the words that were heard. If the line broke off, nothing is added that wasn't heard.
func spelt(script string, heard []Word, brokeOff bool) []Word {
	want := []string{}
	for _, w := range strings.Fields(script) {
		if len(bare(w)) == 0 && len(want) > 0 { // a dash on its own
			want[len(want)-1] += " " + w
		} else if len(bare(w)) > 0 {
			want = append(want, w)
		}
	}
	n, m := len(want), len(heard)
	if n == 0 || m == 0 || n*m > 4_000_000 {
		return heard
	}
	ws, hs := make([][]rune, n), make([][]rune, m)
	for i, w := range want {
		ws[i] = bare(w)
	}
	for j, w := range heard {
		hs[j] = bare(w.Text)
	}
	cost := make([][]float64, n+1)
	for i := range cost {
		cost[i] = make([]float64, m+1)
	}
	for i := n; i >= 0; i-- {
		for j := m; j >= 0; j-- {
			if i == n || j == m {
				cost[i][j] = missing * float64(n-i+m-j)
				continue
			}
			cost[i][j] = min(cost[i+1][j+1]+1-near(ws[i], hs[j]), cost[i+1][j]+missing, cost[i][j+1]+missing)
		}
	}
	// Words that are surely the same split the line up. What is between two of them is settled together
	out, sure := []Word{}, 0
	from, at := 0, 0
	settle := func(i, j int) {
		said, there := want[from:i], heard[at:j]
		switch {
		case len(said) == 0 && len(there) <= slack: // made up by the recogniser, most likely
		case len(there) == 0 && (brokeOff || len(said) > slack): // never said
		case len(there) == 0:
			out = append(out, Word{Text: strings.Join(said, " "), Start: -1})
		case len(said) == 0 || len(there)-len(said) > slack || len(said)-len(there) > slack:
			out = append(out, there...)
		case len(said) == len(there):
			for k, w := range there {
				out = append(out, Word{said[k], w.Start, w.End})
			}
		default:
			start, long := there[0].Start, there[len(there)-1].End-there[0].Start
			for k, w := range said {
				out = append(out, Word{w, start + long*float64(k)/float64(len(said)), start + long*float64(k+1)/float64(len(said))})
			}
		}
	}
	for i, j := 0, 0; i < n || j < m; {
		switch {
		case i < n && j < m && cost[i][j] == cost[i+1][j+1]+1-near(ws[i], hs[j]):
			if near(ws[i], hs[j]) >= alike {
				settle(i, j)
				out = append(out, Word{want[i], heard[j].Start, heard[j].End})
				from, at = i+1, j+1
				sure++
			}
			i, j = i+1, j+1
		case i < n && cost[i][j] == cost[i+1][j]+missing:
			i++
		default:
			j++
		}
	}
	settle(n, m)
	if need := fewer * float64(n); !brokeOff && float64(sure) < need || sure == 0 && n > 1 {
		return heard
	}
	// A word that was said and not heard goes with the one before it, or else the one after
	joined := []Word{}
	first := ""
	for _, w := range out {
		switch {
		case w.Start >= 0:
			w.Text, first = strings.TrimSpace(first+" "+w.Text), ""
			joined = append(joined, w)
		case len(joined) > 0:
			joined[len(joined)-1].Text += " " + w.Text
		default:
			first = w.Text
		}
	}
	if len(joined) == 0 {
		return heard
	}
	return joined
}
