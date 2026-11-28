package search

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxQuery is the longest query, in characters.
const MaxQuery = 200

// Options are the two ways to narrow a match: Case matches letter case, Word matches whole words only.
type Options struct{ Case, Word bool }

// Hit is one match: byte offsets in the searched text, End exclusive.
type Hit struct{ Start, End int }

// diacritics lists, for each Latin letter, the letters with a diacritic that fold to it. This stands in for NFD with the combining marks
// dropped: golang.org/x/text is not a dependency, so the decomposition of the Latin-1 and Latin Extended-A
// letters is written out. Text already in decomposed form (a base letter and a combining mark) is folded by
// dropping the marks (U+0300-U+036F).
var diacritics = map[rune]string{
	'A': "ÀÁÂÃÄÅĀĂĄ", 'a': "àáâãäåāăą", 'C': "ÇĆĈĊČ", 'c': "çćĉċč", 'D': "Ď", 'd': "ď",
	'E': "ÈÉÊËĒĔĖĘĚ", 'e': "èéêëēĕėęě", 'G': "ĜĞĠĢ", 'g': "ĝğġģ", 'H': "Ĥ", 'h': "ĥ",
	'I': "ÌÍÎÏĨĪĬĮİ", 'i': "ìíîïĩīĭį", 'J': "Ĵ", 'j': "ĵ", 'K': "Ķ", 'k': "ķ",
	'L': "ĹĻĽ", 'l': "ĺļľ", 'N': "ÑŃŅŇ", 'n': "ñńņň", 'O': "ÒÓÔÕÖŌŎŐ", 'o': "òóôõöōŏő",
	'R': "ŔŖŘ", 'r': "ŕŗř", 'S': "ŚŜŞŠ", 's': "śŝşš", 'T': "ŢŤ", 't': "ţť",
	'U': "ÙÚÛÜŨŪŬŮŰŲ", 'u': "ùúûüũūŭůűų", 'W': "Ŵ", 'w': "ŵ", 'Y': "ÝŶŸ", 'y': "ýÿŷ",
	'Z': "ŹŻŽ", 'z': "źżž",
}

var base = func() map[rune]rune {
	m := map[rune]rune{}
	for b, accented := range diacritics {
		for _, r := range accented {
			m[r] = b
		}
	}
	return m
}()

// folded is a text as the matcher sees it: one rune per kept character, and where each came from.
type folded struct {
	r   []rune
	pos []int // byte offset in the original of each rune; one more entry at the end for len(text)
}

// foldRune is what a rune is compared as: its letter without the diacritic, and lower case unless matchCase.
// ok is false for a combining mark, which is dropped.
func foldRune(r rune, matchCase bool) (rune, bool) {
	if r >= 0x300 && r <= 0x36f {
		return 0, false
	}
	if b, found := base[r]; found {
		r = b
	}
	if !matchCase {
		r = unicode.ToLower(r)
	}
	return r, true
}

func fold(s string, matchCase bool) folded {
	f := folded{r: make([]rune, 0, len(s)), pos: make([]int, 0, len(s)+1)}
	for i, r := range s {
		if c, ok := foldRune(r, matchCase); ok {
			f.r = append(f.r, c)
			f.pos = append(f.pos, i)
		}
	}
	f.pos = append(f.pos, len(s))
	return f
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

// Match returns the non-overlapping occurrences of query in text, in order. The query is plain text, never a
// pattern. It ignores case and diacritics unless o.Case (diacritics are then still ignored: cafe finds café),
// and with o.Word an occurrence counts only between non-word characters. A blank query, one over MaxQuery
// characters and one holding a line break find nothing: a match never spans lines.
func Match(text, query string, o Options) []Hit {
	if strings.TrimSpace(query) == "" || utf8.RuneCountInString(query) > MaxQuery || strings.ContainsAny(query, "\r\n") {
		return nil
	}
	q := fold(query, o.Case).r
	if len(q) == 0 {
		return nil
	}
	t := fold(text, o.Case)
	var hits []Hit
	first := q[0]
	for i := 0; i+len(q) <= len(t.r); i++ {
		if t.r[i] != first {
			continue
		}
		ok := true
		for j := 1; j < len(q); j++ {
			if t.r[i+j] != q[j] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		end := i + len(q)
		if o.Word && ((i > 0 && isWordRune(t.r[i-1])) || (end < len(t.r) && isWordRune(t.r[end]))) {
			continue
		}
		hits = append(hits, Hit{Start: t.pos[i], End: t.pos[end]})
		i = end - 1
	}
	return hits
}

// StripFrontmatter drops a leading frontmatter block (--- on the first line, up to the next --- or ... line).
// It returns the rest and how many bytes were dropped, so a caller can keep line numbers of the whole file.
func StripFrontmatter(src []byte) (body []byte, offset int) {
	s := string(src)
	first, rest, ok := strings.Cut(s, "\n")
	if !ok || strings.TrimRight(first, " \t\r") != "---" {
		return src, 0
	}
	off := len(first) + 1
	for len(rest) > 0 {
		line, tail, _ := strings.Cut(rest, "\n")
		consumed := len(line)
		if len(tail) > 0 || len(rest) > len(line) {
			consumed++
		}
		off += consumed
		if t := strings.TrimRight(line, " \t\r"); t == "---" || t == "..." {
			return src[off:], off
		}
		rest = tail
	}
	return src, 0
}
