// Package recipes reads recipes: the amounts ingredient lines start with, scaling them, the names
// items merge by, their units, and merging lines into a shopping list. The ingredients plugin and
// `zenmd recipes` both use it.
package recipes

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	sp     = `[\s\x{00a0}\x{202f}]`
	number = `(?:\d+` + sp + `+\d+` + sp + `*[/⁄]` + sp + `*\d+|\d+` + sp + `*[/⁄]` + sp + `*\d+|\d+` + sp + `?[½⅓⅔¼¾⅛⅜⅝⅞]|[½⅓⅔¼¾⅛⅜⅝⅞]|\d+(?:[.,]\d+)?)`
	metric = `(?:kilograms?|kg|grams?|grame?|gr|g|mg|millilit(?:er|re)s?|ml|cl|dl|lit(?:er|re)s?|litri|litru|l)`
	other  = `(?:tablespoons?|tbsps?|teaspoons?|tsps?|cups?|ounces?|fl` + sp + `*oz|oz|pounds?|lbs?|pints?|quarts?)`
)

var (
	// What may stand between <li> and the amount: a paragraph, bold or italic, a task's box.
	itemRE = regexp.MustCompile(`<li[^>]*>(?:\s*(?:</?(?:p|strong|em|input|span)\b[^>]*>))*\s*`)
	tagRE  = regexp.MustCompile(`<[^>]*>`)

	amountRE = regexp.MustCompile(`^(` + number + `)(?:(?:` + sp + `*[-–]` + sp + `*|` + sp + `+to` + sp + `+)(` + number + `))?`)
	unitRE   = regexp.MustCompile(`(?i)^` + sp + `*(?:(` + metric + `)|(` + other + `))\b\.?`)
	// What may stand between two measures of one ingredient: 200 g (7 oz), 7 oz / 200 g, 1 cup plus 2 tbsp.
	joinRE = regexp.MustCompile(`(?i)^` + sp + `*(?:\(|[/+–-]|(?:to|or|plus|and)` + sp + `)` + sp + `*(?:about` + sp + `+|~)?`)
	// 1.500 and 1,500 are 1500 in one country and 1.5 in the next.
	unclearRE = regexp.MustCompile(`^[1-9]\d{0,2}[.,]\d{3}$`)
	timesRE   = regexp.MustCompile(`^x\d`)
)

var fractions = map[rune]float64{'½': 1. / 2, '⅓': 1. / 3, '⅔': 2. / 3, '¼': 1. / 4, '¾': 3. / 4, '⅛': 1. / 8, '⅜': 3. / 8, '⅝': 5. / 8, '⅞': 7. / 8}

// MarkAmounts wraps the amounts the list items of src (HTML) start with, each with its value for the
// script. n is how many items have one, and unclear the amounts that can't be read one way.
func MarkAmounts(src string) (out string, n int, unclear []string) {
	var b strings.Builder
	last := 0
	for _, m := range itemRE.FindAllStringIndex(src, -1) {
		start := m[1]
		end := len(src)
		if i := strings.IndexByte(src[start:], '<'); i >= 0 {
			end = start + i
		}
		// The unit may stand after the end of a bold amount.
		after := tagRE.ReplaceAllString(src[end:min(len(src), end+80)], "")
		marked, bad := markText(src[start:end], after)
		if bad != "" {
			unclear = append(unclear, bad)
		}
		if marked == "" {
			continue
		}
		n++
		b.WriteString(src[last:start])
		b.WriteString(marked)
		last = end
	}
	b.WriteString(src[last:])
	return b.String(), n, unclear
}

// found is one amount text starts with: the bytes of text[start:end] after what joins it to the one
// before (text[joinStart:start]), and the unit that follows (text[end:unitEnd], empty for a count).
type found struct {
	joinStart, start, end, unitEnd int
	lo, hi                         float64 // hi is 0 without a range
	metric, comma                  bool
	unit                           string // canonical ("g", "tbsp"), "" for a count or a unit after text
}

// scan finds the amount text starts with and the other measures of the same ingredient that follow
// it. after is the text behind a bold amount, for its unit. bad is an amount that is unclear.
func scan(text, after string) (out []found, bad string) {
	pos := 0
	for first := true; ; first = false {
		rest := text[pos:]
		join := ""
		if !first {
			join = joinRE.FindString(rest)
			if join == "" { // 1 lb 4 oz
				if trimmed := strings.TrimLeftFunc(rest, unicode.IsSpace); trimmed != rest {
					if m := amountRE.FindString(trimmed); m != "" && unitRE.MatchString(trimmed[len(m):]) {
						join = rest[:len(rest)-len(trimmed)]
					}
				}
				if join == "" {
					break
				}
			}
		}
		m := amountRE.FindStringSubmatch(rest[len(join):])
		if m == nil {
			break
		}
		next := rest[len(join)+len(m[0]):]
		unit := unitRE.FindStringSubmatch(next + after)
		if !endsAmount(next) && unit == nil {
			break
		}
		lo, ok := value(m[1])
		hi := 0.0
		if ok && m[2] != "" {
			hi, ok = value(m[2])
		}
		if !ok {
			return nil, m[0]
		}
		if lo == 0 {
			break
		}
		f := found{joinStart: pos, start: pos + len(join), lo: lo, hi: hi, comma: strings.Contains(m[0], ",")}
		f.end = f.start + len(m[0])
		f.unitEnd = f.end
		if unit != nil {
			f.metric = unit[1] != ""
			f.unit = unitName(unit[1] + unit[2])
			if len(unit[0]) <= len(next) {
				f.unitEnd += len(unit[0])
			}
		}
		out = append(out, f)
		if f.unitEnd == f.end {
			break // a count (2 tins), or the unit is past the end of this text
		}
		pos = f.unitEnd
	}
	return out, ""
}

// markText marks the amounts of text. It gives "" when there is none; bad is an amount that is unclear.
func markText(text, after string) (out, bad string) {
	ms, bad := scan(text, after)
	if len(ms) == 0 {
		return "", bad
	}
	var b strings.Builder
	last := 0
	for _, f := range ms {
		b.WriteString(text[last:f.start])
		b.WriteString(`<span class="zi-amount" data-amount="` + num(f.lo) + `"`)
		if f.hi != 0 {
			b.WriteString(` data-to="` + num(f.hi) + `"`)
		}
		if f.metric {
			b.WriteString(` data-kind="metric"`)
		}
		if f.comma {
			b.WriteString(` data-sep="comma"`)
		}
		b.WriteString(`>` + text[f.start:f.end] + `</span>`)
		last = f.end
	}
	b.WriteString(text[last:])
	return b.String(), ""
}

// endsAmount reports whether an amount can end before next: not in 1-inch, 70% or 7up.
func endsAmount(next string) bool {
	if next == "" || timesRE.MatchString(next) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(next)
	return unicode.IsSpace(r) || r == ')' || r == '('
}

// value reads one number; false when it can't be read one way.
func value(s string) (float64, bool) {
	if unclearRE.MatchString(s) {
		return 0, false
	}
	total := 0.0
	for r, f := range fractions {
		if i := strings.IndexRune(s, r); i >= 0 {
			total, s = f, s[:i]
			break
		}
	}
	s = strings.TrimFunc(strings.ReplaceAll(s, "⁄", "/"), unicode.IsSpace)
	if a, b, ok := strings.Cut(s, "/"); ok {
		den, err := strconv.ParseFloat(strings.TrimSpace(b), 64)
		parts := strings.Fields(a)
		if err != nil || den == 0 || len(parts) == 0 {
			return 0, false
		}
		top, err := strconv.ParseFloat(parts[len(parts)-1], 64)
		if err != nil {
			return 0, false
		}
		total = top / den
		s = strings.Join(parts[:len(parts)-1], "")
	}
	if s != "" {
		f, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
		if err != nil {
			return 0, false
		}
		total += f
	}
	return total, true
}

func num(f float64) string { return strconv.FormatFloat(f, 'g', 8, 64) }

// UnclearMessage is the page warning for an amount that can't be read one way.
func UnclearMessage(s string) string {
	return fmt.Sprintf("the amount %q is not clear, so it does not scale; write 1500 or 1.5, for example", html.UnescapeString(s))
}
