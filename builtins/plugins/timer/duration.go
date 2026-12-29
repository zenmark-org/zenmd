package timer

// Durations as a cook writes them. assets/timer.js mirrors find; testdata/durations.json holds the cases
// both are tested with.

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// maxDuration is the longest timer.
const maxDuration = 24 * time.Hour

var (
	errNotDuration = errors.New("is not a duration")
	errTooLong     = errors.New("is longer than 24 hours")
)

// Span is a duration found in a text: text[Start:End], and for a range its low end.
type Span struct {
	Start, End int
	Duration   time.Duration
	Range      bool
}

const (
	sp     = `[\s\x{a0}]`
	number = `(?:\d+` + sp + `+and` + sp + `+a` + sp + `+half|\d+` + sp + `+\d/\d|\d/\d|\d+(?:[.,]\d+)?(?:[ \x{a0}]?[¼½¾⅓⅔⅛])?|[¼½¾⅓⅔⅛])`
	unit   = `(?:hours?|hrs?|h|minutes?|mins?|m|seconds?|secs?|s)`
	join   = `(?:-|–|—|to|or)`
)

var (
	// A part is a number and its unit, or a duration in words.
	partRE    = regexp.MustCompile(`(?i)(half` + sp + `+(?:an?` + sp + `+)?hour|(?:a` + sp + `+)?quarter` + sp + `+(?:of` + sp + `+an` + sp + `+)?hour|an` + sp + `+hour|a` + sp + `+minute)|(` + number + `)` + sp + `*(` + unit + `)`)
	halfRE    = regexp.MustCompile(`(?i)^` + sp + `+and` + sp + `+a` + sp + `+half`)
	gapRE     = regexp.MustCompile(`(?i)^` + sp + `*,?` + sp + `*(?:and` + sp + `+)?$`)
	joinRE    = regexp.MustCompile(`(?i)^` + sp + `*` + join + sp + `*$`)
	lowRE     = regexp.MustCompile(`(?i)(` + number + `)` + sp + `*` + join + sp + `*$`)
	betweenRE = regexp.MustCompile(`(?i)between` + sp + `+(` + number + `)` + sp + `+and` + sp + `+$`)
)

var fractions = map[rune]float64{'¼': 0.25, '½': 0.5, '¾': 0.75, '⅓': 1.0 / 3, '⅔': 2.0 / 3, '⅛': 0.125}

type part struct {
	start, end int
	seconds    float64
	size       float64 // the unit's seconds
	head       float64 // the size of the first unit of a compound
	bare       bool    // "m" or "s": a duration only after a larger unit, unless strict
	ranged     bool
}

// numberOf reads a number of the grammar; "1,500" and "1.500" are unclear and give false.
func numberOf(s string) (float64, bool) {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	add := 0.0
	if r, n := utf8.DecodeLastRuneInString(s); fractions[r] > 0 {
		add, s = fractions[r], strings.TrimSpace(s[:len(s)-n])
		if s == "" {
			return add, true
		}
	}
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, false
	}
	if last := f[len(f)-1]; strings.EqualFold(last, "half") {
		add, f = 0.5, f[:1]
	} else if a, b, ok := strings.Cut(last, "/"); ok {
		x, _ := strconv.ParseFloat(a, 64)
		y, _ := strconv.ParseFloat(b, 64)
		if y == 0 {
			return 0, false
		}
		add, f = x/y, f[:len(f)-1]
	}
	if len(f) == 0 {
		return add, true
	}
	whole := strings.Replace(f[0], ",", ".", 1)
	if i := strings.IndexByte(whole, '.'); i >= 0 && len(whole)-i-1 == 3 {
		return 0, false
	}
	n, err := strconv.ParseFloat(whole, 64)
	return n + add, err == nil
}

// startsWord reports whether a number or word may start at i: not inside a word or a number.
func startsWord(text string, i int) bool {
	r, n := utf8.DecodeLastRuneInString(text[:i])
	return n == 0 || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == ',' || r == '/' || r == '-')
}

// startsNumber is startsWord that also lets a number follow the dash of a range.
func startsNumber(text string, i int) bool {
	if startsWord(text, i) {
		return true
	}
	return strings.HasSuffix(text[:i], "-")
}

func parts(text string, strict bool) []part {
	var all []part
	for _, m := range partRE.FindAllStringSubmatchIndex(text, -1) {
		p := part{start: m[0], end: m[1]}
		glued := len(all) > 0 && all[len(all)-1].end == p.start // the 30 of 1h30m
		if !glued && !startsNumber(text, p.start) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(text[p.end:])
		if unicode.IsLetter(next) {
			continue
		}
		var n float64
		if m[2] >= 0 {
			w := strings.ToLower(text[m[2]:m[3]])
			p.size = 3600
			switch {
			case strings.HasSuffix(w, "minute"):
				p.size, n = 60, 1
			case strings.HasPrefix(w, "half"):
				n = 0.5
			case strings.Contains(w, "quarter"):
				n = 0.25
			default:
				n = 1
			}
		} else {
			var ok bool
			if n, ok = numberOf(text[m[4]:m[5]]); !ok {
				continue
			}
			u := strings.ToLower(text[m[6]:m[7]])
			p.size = map[byte]float64{'h': 3600, 'm': 60, 's': 1}[u[0]]
			p.bare = u == "m" || u == "s"
		}
		if h := halfRE.FindString(text[p.end:]); h != "" {
			p.end += len(h)
			n += 0.5
		}
		p.seconds, p.head = n*p.size, p.size
		all = append(all, p)
	}
	// Compounds: 1 hour and 30 minutes.
	var out []part
	for i := 0; i < len(all); i++ {
		p := all[i]
		for i+1 < len(all) {
			q := all[i+1]
			if q.size >= p.size || !gapRE.MatchString(text[p.end:q.start]) {
				break
			}
			p.end, p.seconds, p.size = q.end, p.seconds+q.seconds, q.size
			p.bare = false
			i++
		}
		if next, _ := utf8.DecodeRuneInString(text[p.end:]); unicode.IsDigit(next) {
			continue // "1h30"
		}
		if p.bare && !strict {
			continue
		}
		out = append(out, p)
	}
	return out
}

// find is every duration of text, whatever its length. strict reads "5m" and "45s" too.
func find(text string, strict bool) []part {
	var out []part
	for _, p := range parts(text, strict) {
		// A range that ends here: "30 minutes to 1 hour", "30 to 40 minutes".
		if n := len(out); n > 0 && !out[n-1].ranged && out[n-1].seconds < p.seconds && joinRE.MatchString(text[out[n-1].end:p.start]) {
			out[n-1].end, out[n-1].ranged = p.end, true
			continue
		}
		m := betweenRE.FindStringSubmatchIndex(text[:p.start])
		if m == nil {
			m = lowRE.FindStringSubmatchIndex(text[:p.start])
		}
		if m != nil && startsWord(text, m[2]) {
			if low, ok := numberOf(text[m[2]:m[3]]); ok && low > 0 && low*p.head < p.seconds {
				p.start, p.seconds, p.ranged = m[2], low*p.head, true
			}
		}
		out = append(out, p)
	}
	return out
}

func (p part) duration() time.Duration {
	return time.Duration(math.Round(math.Min(p.seconds, 1e9))) * time.Second
}

// FindDurations is every duration of 1 second to 24 hours in text, a range at its low end.
func FindDurations(text string) []Span {
	var out []Span
	for _, p := range find(text, false) {
		if d := p.duration(); d > 0 && d <= maxDuration {
			out = append(out, Span{Start: p.start, End: p.end, Duration: d, Range: p.ranged})
		}
	}
	return out
}

// ParseDuration reads a text that is one duration: 45s, 10 min, 1 h 30 min, 1½ hours; a range gives the
// low end.
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	f := find(s, true)
	if len(f) != 1 || f[0].start != 0 || f[0].end != len(s) || f[0].duration() <= 0 {
		return 0, errNotDuration
	}
	if f[0].duration() > maxDuration {
		return 0, errTooLong
	}
	return f[0].duration(), nil
}
