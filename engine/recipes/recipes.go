package recipes

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// MaxServings is the most a recipe can serve.
const MaxServings = 999

// Amount is how much of an ingredient a line asks for.
type Amount struct {
	Lo    float64 `json:"lo"`
	Hi    float64 `json:"hi,omitempty"` // 0 without a range
	Unit  string  `json:"unit,omitempty"`
	Comma bool    `json:"comma,omitempty"` // written with a decimal comma
}

// Line is one ingredient line.
type Line struct {
	Text   string   `json:"text"`             // as written, as plain text
	Amount *Amount  `json:"amount,omitempty"` // nil when it has none
	Item   string   `json:"item"`             // the name used to merge
	From   []string `json:"from,omitempty"`   // recipe titles

	name  string // the item as written, without amount and brackets
	whole bool   // never merged: its amount can't be added to another
}

// Data is what the browser needs of a line to merge it (assets/ingredients.js, mergeLines).
type Data struct {
	I  string  `json:"i"` // Item
	N  string  `json:"n"` // the name shown
	U  string  `json:"u,omitempty"`
	Lo float64 `json:"lo,omitempty"`
	Hi float64 `json:"hi,omitempty"`
	C  bool    `json:"c,omitempty"`
	W  bool    `json:"w,omitempty"` // never merged
}

// Data returns l as the browser reads it, numbers cut to eight digits.
func (l Line) Data() Data {
	d := Data{I: l.Item, N: l.name, W: l.whole}
	if a := l.Amount; a != nil {
		round := func(f float64) float64 { f, _ = strconv.ParseFloat(num(f), 64); return f }
		d.U, d.Lo, d.Hi, d.C = a.Unit, round(a.Lo), round(a.Hi), a.Comma
	}
	return d
}

// ServingsOf reads a whole number from 1 to 999, or a text of one.
func ServingsOf(v any) (int, bool) {
	n := 0
	switch t := v.(type) {
	case int:
		n = t
	case string:
		n, _ = strconv.Atoi(strings.TrimSpace(t))
	}
	return n, n >= 1 && n <= MaxServings
}

// unit describes a canonical unit: the family it adds up in and its size in the family's base unit.
type unit struct {
	family string
	size   float64
}

var units = map[string]unit{
	"mg": {"mass", 0.001}, "g": {"mass", 1}, "kg": {"mass", 1000},
	"ml": {"volume", 1}, "cl": {"volume", 10}, "dl": {"volume", 100}, "l": {"volume", 1000},
	"tsp": {"spoon", 1}, "tbsp": {"spoon", 3},
	"oz": {"pound", 1}, "lb": {"pound", 16},
	"cup": {"cup", 1}, "pint": {"pint", 1}, "quart": {"quart", 1}, "fl oz": {"fl oz", 1},
	"": {"count", 1},
}

var unitAliases = []struct {
	re   *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`^(kg|kilograms?)$`), "kg"},
	{regexp.MustCompile(`^(g|gr|grams?|grame)$`), "g"},
	{regexp.MustCompile(`^millilit(er|re)s?$`), "ml"},
	{regexp.MustCompile(`^(lit(er|re)s?|litri|litru)$`), "l"},
	{regexp.MustCompile(`^(tablespoons?|tbsps?)$`), "tbsp"},
	{regexp.MustCompile(`^(teaspoons?|tsps?)$`), "tsp"},
	{regexp.MustCompile(`^cups?$`), "cup"},
	{regexp.MustCompile(`^(ounces?|oz)$`), "oz"},
	{regexp.MustCompile(`^(pounds?|lbs?)$`), "lb"},
	{regexp.MustCompile(`^pints?$`), "pint"},
	{regexp.MustCompile(`^quarts?$`), "quart"},
	{regexp.MustCompile(`^fl\s*oz$`), "fl oz"},
}

// unitName is the canonical name of a unit as written.
func unitName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, a := range unitAliases {
		if a.re.MatchString(s) {
			return a.name
		}
	}
	return s // mg, ml, cl, dl, l
}

var (
	bracketRE = regexp.MustCompile(`\([^()]*\)`)
	taskRE    = regexp.MustCompile(`^\[[ xX]\]\s+`)
	ofRE      = regexp.MustCompile(`(?i)^of\s+`)
	dashRE    = regexp.MustCompile(`(?i)^\s*(?:[–-]|to\s)`)
	otherRE   = regexp.MustCompile(`(?i)^\s*(?:/|or\s|\()`) // the same quantity said another way
)

// plain is s on one line, without control characters.
func plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// ParseLine reads one ingredient line, given as plain text.
func ParseLine(s string) Line {
	text := taskRE.ReplaceAllString(plain(s), "")
	l := Line{Text: text}
	rest := text
	for bracketRE.MatchString(rest) {
		rest = bracketRE.ReplaceAllString(rest, " ")
	}
	rest = plain(rest)
	ms, bad := scan(rest, "")
	if bad != "" {
		l.name, l.whole = rest, true
		l.Item = itemKey(rest)
		return l
	}
	end := 0
	if len(ms) > 0 {
		first := ms[0]
		a := &Amount{Lo: first.lo, Hi: first.hi, Unit: first.unit, Comma: first.comma}
		for _, f := range ms[1:] {
			join := rest[f.joinStart:f.start]
			switch {
			case otherRE.MatchString(join):
			case dashRE.MatchString(join) && f.unit == a.Unit:
				a.Hi = max(f.lo, f.hi)
			case units[f.unit].family == units[a.Unit].family: // 1 lb 4 oz
				sum := a.Lo*units[a.Unit].size + f.lo*units[f.unit].size
				base := a.Unit
				if units[f.unit].size < units[a.Unit].size {
					base = f.unit
				}
				a.Lo, a.Hi, a.Unit = sum/units[base].size, 0, base
			default:
				l.whole = true
			}
		}
		l.Amount = a
		end = ms[len(ms)-1].unitEnd
	}
	name := strings.TrimSpace(rest[end:])
	name = strings.TrimRight(ofRE.ReplaceAllString(name, ""), " ,;:.")
	l.name, l.Item = name, itemKey(name)
	if name == "" {
		l.name, l.Item, l.whole = text, itemKey(text), true
	}
	if l.whole {
		l.Amount = nil
	}
	return l
}

// singular is a word without its plural ending, as far as merging needs it.
func singular(w string) string {
	if len(w) <= 2 || strings.HasSuffix(w, "ss") {
		return w
	}
	for _, end := range []string{"ches", "shes", "sses", "xes", "oes"} {
		if strings.HasSuffix(w, end) {
			return w[:len(w)-2]
		}
	}
	w = strings.TrimSuffix(w, "s")
	if len(w) > 3 && strings.HasSuffix(w, "ie") { // berries and berry, cookies and cookie
		w = w[:len(w)-2] + "y"
	}
	return w
}

// itemKey is the name items merge by: no case, brackets or plural s.
func itemKey(name string) string {
	words := strings.Fields(strings.ToLower(name))
	for i, w := range words {
		core := strings.TrimRight(w, ",;:.")
		words[i] = singular(core) + w[len(core):]
	}
	return strings.Join(words, " ")
}

func isPlural(name string) bool {
	for _, w := range strings.Fields(strings.ToLower(name)) {
		w = strings.TrimRight(w, ",;:.")
		if len(w) > 2 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && !strings.HasSuffix(w, "us") {
			return true
		}
	}
	return false
}

var glyphs = []struct {
	v float64
	s string
}{{0, ""}, {1. / 8, "⅛"}, {1. / 4, "¼"}, {1. / 3, "⅓"}, {1. / 2, "½"}, {2. / 3, "⅔"}, {3. / 4, "¾"}, {1, ""}}

// FormatAmount writes an amount as a cook does, the same way as formatAmount in ingredients.js:
// decimals for metric units, the nearest common fraction for the rest.
func FormatAmount(n float64, metric, comma bool) string {
	if metric {
		digits := 2
		if n >= 100 {
			digits = 0
		} else if n >= 10 {
			digits = 1
		}
		s := strconv.FormatFloat(math.Max(n, 0.01), 'f', digits, 64)
		if strings.Contains(s, ".") {
			s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		}
		if comma {
			s = strings.Replace(s, ".", ",", 1)
		}
		return s
	}
	if n >= 10 {
		half := math.Round(n*2) / 2
		s := strconv.Itoa(int(half))
		if half != math.Floor(half) {
			s += "½"
		}
		return s
	}
	whole := math.Floor(n)
	best := glyphs[0]
	for _, g := range glyphs {
		if math.Abs(n-whole-g.v) < math.Abs(n-whole-best.v) {
			best = g
		}
	}
	if best.v == 1 {
		whole++
	}
	if whole == 0 && best.s == "" {
		return "⅛"
	}
	if whole == 0 {
		return best.s
	}
	return strconv.Itoa(int(whole)) + best.s
}

func written(lo, hi float64, metric, comma bool) string {
	s := FormatAmount(lo, metric, comma)
	if hi > 0 {
		s += "–" + FormatAmount(hi, metric, comma)
	}
	return s
}

// Scale returns l, written for from servings, for to servings. Every amount of the line follows, as
// on the page. With from or to not known, or equal, l is returned as it is.
func Scale(l Line, from, to int) Line {
	if from <= 0 || to <= 0 || from == to {
		return l
	}
	ms, bad := scan(l.Text, "")
	if bad != "" || len(ms) == 0 {
		return l
	}
	k := float64(to) / float64(from)
	var b strings.Builder
	last := 0
	for _, f := range ms {
		b.WriteString(l.Text[last:f.start])
		b.WriteString(written(f.lo*k, f.hi*k, f.metric, f.comma))
		last = f.end
	}
	b.WriteString(l.Text[last:])
	l.Text = b.String()
	if l.Amount != nil {
		a := *l.Amount
		a.Lo, a.Hi = a.Lo*k, a.Hi*k
		l.Amount = &a
	}
	return l
}

// Merge adds up the lines of the same item in the same family of units, in the order the items first
// appear. A line that nothing is added to is kept as written.
func Merge(lines []Line) []Line {
	var groups [][]Line
	at := map[string]int{}
	for _, l := range lines {
		family := "-"
		if l.Amount != nil {
			family = units[l.Amount.Unit].family
		}
		key := l.Item + "|" + family
		i, ok := at[key]
		if !ok || l.whole {
			i = len(groups)
			groups = append(groups, nil)
			if !l.whole {
				at[key] = i
			}
		}
		groups[i] = append(groups[i], l)
	}
	out := make([]Line, 0, len(groups))
	for _, g := range groups {
		out = append(out, sum(g))
	}
	return out
}

// sum is one line for the lines of a group.
func sum(g []Line) Line {
	l := g[0]
	var from []string
	for _, x := range g {
		for _, f := range x.From {
			if !slices.Contains(from, f) {
				from = append(from, f)
			}
		}
	}
	l.From = from
	if len(g) == 1 || l.Amount == nil {
		return l
	}
	var lo, hi float64
	name, same, ranged, comma := l.Amount.Unit, true, false, false
	for _, x := range g {
		a := *x.Amount
		size := units[a.Unit].size
		lo += a.Lo * size
		hi += max(a.Lo, a.Hi) * size
		same = same && a.Unit == name
		ranged = ranged || a.Hi > 0
		comma = comma || a.Comma
	}
	if !same {
		switch units[name].family {
		case "mass":
			name = "g"
			if hi < 1 {
				name = "mg"
			}
		case "volume":
			name = "ml"
		case "spoon":
			name = "tsp"
			if math.Abs(math.Remainder(lo, 3)) < 1e-6 {
				name = "tbsp"
			}
		case "pound":
			name = "oz"
			if math.Abs(math.Remainder(lo, 16)) < 1e-6 {
				name = "lb"
			}
		}
	}
	size := units[name].size
	lo, hi = lo/size, hi/size
	switch {
	case name == "g" && lo >= 1000:
		name, lo, hi = "kg", lo/1000, hi/1000
	case name == "ml" && lo >= 1000:
		name, lo, hi = "l", lo/1000, hi/1000
	}
	if !ranged {
		hi = 0
	}
	f := units[name].family
	metric := f == "mass" || f == "volume"

	// The name in the number the total asks for, when one of the lines has it.
	many := max(lo, hi) > 1+1e-6
	shown := l.name
	for _, x := range g {
		if isPlural(x.name) == many {
			shown = x.name
			break
		}
	}
	word := name
	if many && (name == "cup" || name == "pint" || name == "quart") {
		word += "s"
	}
	text := written(lo, hi, metric, comma)
	if word != "" {
		text += " " + word
	}
	l.Text = text + " " + shown
	l.name = shown
	l.Amount = &Amount{Lo: lo, Hi: hi, Unit: name, Comma: comma}
	return l
}
