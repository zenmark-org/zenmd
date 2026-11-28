package search

import (
	"sort"
	"unicode/utf8"
)

// Lines maps byte offsets of a text to lines.
type Lines struct {
	text   string
	starts []int // byte offset of the start of each line
}

// NewLines indexes the line starts of text; lines end at \n, and a \r before it is not part of the line.
func NewLines(text string) *Lines {
	l := &Lines{text: text, starts: []int{0}}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			l.starts = append(l.starts, i+1)
		}
	}
	return l
}

// At gives the 1-based line and column (in characters) of a byte offset, and the line's text.
func (l *Lines) At(off int) (line, col int, text string) {
	if off < 0 {
		off = 0
	}
	if off > len(l.text) {
		off = len(l.text)
	}
	i := sort.Search(len(l.starts), func(i int) bool { return l.starts[i] > off }) - 1
	start := l.starts[i]
	end := len(l.text)
	if i+1 < len(l.starts) {
		end = l.starts[i+1] - 1 // before the \n
	}
	if end > start && l.text[end-1] == '\r' {
		end--
	}
	text = l.text[start:end]
	if off > end {
		off = end
	}
	return i + 1, utf8.RuneCountInString(l.text[start:off]) + 1, text
}

// CutLine cuts a line to at most max characters around the match [start, end) (byte offsets in line) and gives
// the match's span in the cut text in UTF-16 units, as the frontend counts. A line that fits stays whole; the
// room beyond the match is shared on both sides, and a side that is short gives the rest to the other.
func CutLine(line string, start, end, max int) (text string, from, to int) {
	runes := []rune(line)
	rs := utf8.RuneCountInString(line[:start])
	re := rs + utf8.RuneCountInString(line[start:end])
	lo, hi := 0, len(runes)
	if len(runes) > max {
		if re-rs >= max {
			lo, hi = rs, rs+max
			re = hi
		} else {
			budget := max - (re - rs)
			before := budget / 2
			lo = rs - before
			hi = re + (budget - before)
			if lo < 0 {
				hi -= lo
				lo = 0
			}
			if hi > len(runes) {
				lo -= hi - len(runes)
				hi = len(runes)
				if lo < 0 {
					lo = 0
				}
			}
		}
	}
	u16 := func(rs []rune) int {
		n := 0
		for _, r := range rs {
			if r >= 0x10000 {
				n += 2
			} else {
				n++
			}
		}
		return n
	}
	return string(runes[lo:hi]), u16(runes[lo:rs]), u16(runes[lo:re])
}
