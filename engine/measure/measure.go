// Package measure reads the values and expectations of a test log ("3.31 V",
// "4k7", "3.2 to 3.4 V", "330 Ω ±5%") and judges a measured value against
// what was expected. It knows nothing about markdown.
package measure

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Value is a measured or expected quantity, scaled by its SI prefix.
type Value struct {
	Num  float64
	Unit string // V, A, Ω, F, H, Hz, W, s, °C, B, or "" for none
	Open bool   // Open for "OL"
}

// Expect is what an Expected cell asks for.
type Expect struct {
	Kind   string  // "range", "min", "max", "equal", "open", "text"
	Lo, Hi float64 // inclusive; for min or max one side is ±Inf
	Unit   string
	Text   string // the cell as written, without outer spaces
}

// Verdict is the result of one row.
type Verdict string

// The three results.
const (
	Pass Verdict = "pass"
	Fail Verdict = "fail"
	Open Verdict = "open"
)

// maxCell is the longest text read as a value or an expectation.
const maxCell = 100

var multipliers = map[rune]float64{'p': 1e-12, 'n': 1e-9, 'u': 1e-6, 'm': 1e-3, 'k': 1e3, 'M': 1e6, 'G': 1e9}

var folds = strings.NewReplacer("\u2212", "-", "µ", "u", "μ", "u", "\u2126", "Ω", "℃", "°C")

// normalise makes the many ways of typing a value one: single spaces, the
// ASCII minus, "u" for micro, one Ω and one °C.
func normalise(s string) string { return folds.Replace(strings.Join(strings.Fields(s), " ")) }

// quantity is a parsed value with what is needed to share a unit and prefix
// with its neighbour ("3 to 5 mA").
type quantity struct {
	raw, mult float64
	unit      string
	open      bool
}

func (q quantity) num() float64 {
	if q.mult < 1 {
		return q.raw / math.Round(1/q.mult) // exact for 3300 mV = 3.3 V
	}
	return q.raw * q.mult
}

func (q quantity) bare() bool { return q.unit == "" && q.mult == 1 }

var (
	numberRE   = regexp.MustCompile(`^([+-]?) ?(\d[\d.,]*|[.,]\d+) ?(.*)$`)
	infixRE    = regexp.MustCompile(`^([+-]?) ?(\d+)([pnumkMG])(\d+) ?(.*)$`) // 4k7
	thousandRE = regexp.MustCompile(`^[1-9]\d{0,2}(,\d{3})+(\.\d+)?$`)
	commaRE    = regexp.MustCompile(`^\d*,\d+$`)
	plainRE    = regexp.MustCompile(`^(\d+|\d*\.\d+)$`)
)

func unitOf(s string) (string, bool) {
	switch s {
	case "V", "A", "Ω", "F", "H", "Hz", "W", "s", "°C", "B":
		return s, true
	}
	if strings.EqualFold(s, "ohm") || strings.EqualFold(s, "ohms") {
		return "Ω", true
	}
	return "", false
}

// suffix reads what follows a number: nothing, a unit, a prefix, or both.
func suffix(s string) (mult float64, unit string, ok bool) {
	if s == "" {
		return 1, "", true
	}
	if u, ok := unitOf(s); ok {
		return 1, u, true
	}
	r, n := utf8.DecodeRuneInString(s)
	m, ok := multipliers[r]
	if !ok {
		return 0, "", false
	}
	if s[n:] == "" {
		return m, "", true
	}
	u, ok := unitOf(s[n:])
	return m, u, ok
}

// number reads digits with a decimal point or comma. A comma is a thousands
// separator where it can be one ("1,000"), else a decimal comma ("3,3").
func number(s string) (float64, bool) {
	switch {
	case thousandRE.MatchString(s):
		s = strings.ReplaceAll(s, ",", "")
	case commaRE.MatchString(s):
		s = strings.Replace(s, ",", ".", 1)
	case !plainRE.MatchString(s):
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsInf(f, 0)
}

// parse reads an already normalised value.
func parse(s string) (quantity, bool) {
	s = strings.TrimSpace(s)
	if len(s) > maxCell {
		return quantity{}, false
	}
	if strings.EqualFold(s, "OL") {
		return quantity{mult: 1, open: true}, true
	}
	var q quantity
	var sign string
	if m := infixRE.FindStringSubmatch(s); m != nil {
		f, ok := number(m[2] + "." + m[4])
		unit, known := "", m[5] == ""
		if !known {
			unit, known = unitOf(m[5])
		}
		if !ok || !known {
			return quantity{}, false
		}
		sign, q = m[1], quantity{raw: f, mult: multipliers[rune(m[3][0])], unit: unit}
	} else if m := numberRE.FindStringSubmatch(s); m != nil {
		f, ok := number(m[2])
		mult, unit, known := suffix(m[3])
		if !ok || !known {
			return quantity{}, false
		}
		sign, q = m[1], quantity{raw: f, mult: mult, unit: unit}
	} else {
		return quantity{}, false
	}
	if sign == "-" {
		q.raw = -q.raw
	}
	return q, !math.IsInf(q.num(), 0)
}

// ParseValue reads one value with an optional SI prefix and unit, or "OL".
func ParseValue(s string) (Value, bool) {
	q, ok := parse(normalise(s))
	if !ok {
		return Value{}, false
	}
	return Value{Num: q.num(), Unit: q.unit, Open: q.open}, true
}

// share gives to the prefix and unit of from where to has none of its own.
// With guard, a number of 100 or more that is larger than its neighbour keeps
// its own scale: "500 to 2 kΩ" is 500 Ω to 2000 Ω.
func share(to *quantity, from quantity, guard bool) {
	if to.bare() && !(guard && math.Abs(to.raw) >= 100 && to.raw > from.raw) {
		to.mult = from.mult
	}
	if to.unit == "" {
		to.unit = from.unit
	}
}

var (
	boundRE = regexp.MustCompile(`^(≥|>=|≤|<=|>|<|(?i:min|max)(?:\.| |\b))\s*(.*)$`)
	wordRE  = regexp.MustCompile(`^(?i)(min|max)\.?\s*([+-]?[.,]?\d.*)$`)
	rangeRE = regexp.MustCompile(` (?i:to) | ?(?:–|—|…|\.\.\.?) ?`)
	valueRE = regexp.MustCompile(`^(?:[+-]? ?[.,]?\d|≥|≤|<|>|±|(?i:min|max)\.? ?[+-]?\d)`)
)

// LooksLikeValue says whether an Expected cell starts like a value or a bound,
// so that one ParseExpect reads as text is worth a note.
func LooksLikeValue(s string) bool { return valueRE.MatchString(normalise(s)) }

// ParseExpect reads an Expected cell. What it cannot read is Kind "text".
func ParseExpect(s string) Expect {
	text := strings.TrimSpace(s)
	e := Expect{Kind: "text", Text: text}
	n := normalise(s)
	if n == "" || len(n) > maxCell {
		return e
	}
	set := func(kind string, lo, hi float64, unit string) Expect {
		return Expect{Kind: kind, Lo: lo, Hi: hi, Unit: unit, Text: text}
	}
	if strings.EqualFold(n, "OL") {
		return set("open", 0, 0, "")
	}
	op, rest := "", ""
	if m := wordRE.FindStringSubmatch(n); m != nil {
		op, rest = strings.ToLower(m[1]), m[2]
	} else if m := boundRE.FindStringSubmatch(n); m != nil && strings.ContainsAny(m[1], "≥≤<>") {
		op, rest = m[1], m[2]
	}
	if op != "" {
		q, ok := parse(rest)
		if !ok || q.open {
			return e
		}
		v := q.num()
		// a strict bound is moved by more than Judge's rounding allowance
		step := math.Max(math.Abs(v)*1e-8, 1e-15)
		switch op {
		case ">":
			return set("min", v+step, math.Inf(1), q.unit)
		case "≥", ">=", "min":
			return set("min", v, math.Inf(1), q.unit)
		case "<":
			return set("max", math.Inf(-1), v-step, q.unit)
		}
		return set("max", math.Inf(-1), v, q.unit)
	}
	if t := strings.Replace(n, "+/-", "±", 1); strings.Contains(t, "±") {
		left, right, _ := strings.Cut(t, "±")
		c, ok := parse(left)
		if !ok || c.open {
			return e
		}
		right = strings.TrimSpace(right)
		if pc, found := strings.CutSuffix(right, "%"); found {
			p, ok := parse(pc)
			if !ok || p.open || !p.bare() || p.raw < 0 {
				return e
			}
			v := c.num()
			d := math.Abs(v) * p.raw / 100
			return set("range", v-d, v+d, c.unit)
		}
		d, ok := parse(right)
		if !ok || d.open {
			return e
		}
		share(&c, d, false)
		share(&d, c, true)
		if c.unit != d.unit {
			return e
		}
		v, w := c.num(), math.Abs(d.num())
		return set("range", v-w, v+w, c.unit)
	}
	both := func(left, right string) (Expect, bool) {
		a, ok := parse(left)
		b, ok2 := parse(right)
		if !ok || !ok2 || a.open || b.open {
			return e, false
		}
		share(&a, b, true)
		if b.unit == "" {
			b.unit = a.unit
		}
		if a.unit != b.unit {
			return e, false
		}
		lo, hi := a.num(), b.num()
		if lo > hi {
			lo, hi = hi, lo
		}
		return set("range", lo, hi, a.unit), true
	}
	if parts := rangeRE.Split(n, -1); len(parts) == 2 {
		r, _ := both(parts[0], parts[1])
		return r
	}
	if q, ok := parse(n); ok {
		return set("equal", q.num(), q.num(), q.unit)
	}
	for i := 1; i < len(n); i++ { // a plain hyphen, not the sign of a number
		if n[i] == '-' {
			if r, ok := both(n[:i], n[i+1:]); ok {
				return r
			}
		}
	}
	return e
}

// slack is the rounding allowed at a bound.
func slack(x float64) float64 { return math.Max(math.Abs(x)*1e-9, 1e-18) }

// Judge compares a Measured cell with what was expected. The reason is set
// for a fail, and for units that do not match (the verdict is then open); it
// is "" otherwise. A number without a unit takes the expected one.
func Judge(e Expect, measured string) (Verdict, string) {
	m := strings.TrimSpace(measured)
	if e.Kind == "text" || e.Kind == "" {
		return Open, ""
	}
	v, ok := ParseValue(m)
	if !ok {
		return Open, ""
	}
	said := "measured " + m + ", expected " + e.Text
	var pass bool
	switch {
	case e.Kind == "open":
		pass = v.Open
	case v.Open:
		pass = e.Kind == "min" // over range is above any lower bound
	case e.Unit != "" && v.Unit != "" && e.Unit != v.Unit:
		return Open, "units do not match: " + said
	default:
		pass = (math.IsInf(e.Lo, -1) || v.Num >= e.Lo-slack(e.Lo)) && (math.IsInf(e.Hi, 1) || v.Num <= e.Hi+slack(e.Hi))
	}
	if pass {
		return Pass, ""
	}
	return Fail, said
}

// ParseResult reads a Result cell the author wrote.
func ParseResult(s string) (Verdict, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "pass", "ok", "✓", "✔":
		return Pass, true
	case "fail", "✗", "✘":
		return Fail, true
	case "open":
		return Open, true
	}
	return "", false
}
