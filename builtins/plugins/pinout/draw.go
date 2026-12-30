package pinout

import (
	"html"
	"math"
	"strconv"
	"strings"
)

// The drawing's measures, in px. The text is monospace, so its width is known.
const (
	pitch    = 22.0 // between pins
	square   = 12.0 // a pin's mark
	charW    = 7.3  // one character at 12px
	numW     = 6.1  // one character at 10px
	gapText  = 10.0 // from the module's edge to a label
	gapUse   = 8.0  // from a name to its use
	margin   = 8.0
	minWidth = 240.0

	maxName  = 18 // characters of a label in the drawing
	maxUse   = 28
	maxNum   = 6
	maxTitle = 40
)

// Draw returns the SVG of the module with its pins, in the order given on each
// side. usedOnly leaves out the pins without a use.
func Draw(title string, pins []Pin, usedOnly bool) string { return draw(title, "", pins, usedOnly) }

// width is the width of s in characters; East Asian and emoji characters take two.
func width(s string) float64 {
	n := 0
	for _, r := range s {
		n++
		if r >= 0x1100 {
			n++
		}
	}
	return float64(n)
}

func num(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }

// tag writes an element's start tag from name and value pairs, escaping the values.
func tag(sb *strings.Builder, name string, attrs ...string) {
	sb.WriteString("<" + name)
	for i := 0; i+1 < len(attrs); i += 2 {
		sb.WriteString(" " + attrs[i] + `="` + html.EscapeString(attrs[i+1]) + `"`)
	}
	sb.WriteString(">")
}

func element(sb *strings.Builder, name, text string, attrs ...string) {
	tag(sb, name, attrs...)
	sb.WriteString(html.EscapeString(text) + "</" + name + ">")
}

// mark draws a pin's square for a kind: a pattern, never a colour. No kind uses
// an id (the sanitiser allows none), so stripes are lines.
func mark(kind string, cx, cy float64) string {
	var sb strings.Builder
	x, y := cx-square/2, cy-square/2
	rect := func(x, y, w float64, attrs ...string) {
		element(&sb, "rect", "", append([]string{"x", num(x), "y", num(y), "width", num(w), "height", num(w)}, attrs...)...)
	}
	line := func(x1, y1, x2, y2 float64) {
		element(&sb, "line", "", "x1", num(x+x1), "y1", num(y+y1), "x2", num(x+x2), "y2", num(y+y2), "stroke", "currentColor", "stroke-width", "1.5")
	}
	base := func(extra ...string) {
		rect(x, y, square, append([]string{"data-base", "", "fill", "none", "stroke", "currentColor"}, extra...)...)
	}
	switch kind {
	case "power": // filled
		rect(x, y, square, "fill", "currentColor", "stroke", "currentColor")
	case "ground": // horizontal stripes
		base()
		for _, d := range []float64{3, 6, 9} {
			line(0, d, square, d)
		}
	case "gpio": // outlined twice
		base("stroke-width", "2")
		rect(x+3.5, y+3.5, 5, "fill", "none", "stroke", "currentColor")
	case "analog": // diagonal stripes
		base()
		line(0, 6, 6, 0)
		line(0, 12, 12, 0)
		line(6, 12, 12, 6)
	case "bus": // vertical stripes
		base()
		for _, d := range []float64{3, 6, 9} {
			line(d, 0, d, square)
		}
	case "control": // a dot
		base()
		element(&sb, "circle", "", "cx", num(cx), "cy", num(cy), "r", "3", "fill", "currentColor")
	case "nc": // hollow, dashed
		base("stroke-dasharray", "2 2")
	default:
		base()
	}
	return sb.String()
}

// sideSize is what one side of the module needs.
type sideSize struct {
	n              int
	name, use, num float64 // the widest of each, in px
}

// reach is how far the labels go from the module's edge.
func (s sideSize) reach() float64 {
	if s.n == 0 {
		return 0
	}
	r := gapText + s.name
	if s.use > 0 {
		r += gapUse + s.use
	}
	return r
}

func draw(title, part string, pins []Pin, usedOnly bool) string {
	if usedOnly {
		pins = used(pins)
	}
	size := map[string]*sideSize{"left": {}, "right": {}, "top": {}, "bottom": {}}
	present := map[string]bool{}
	for _, p := range pins {
		s := size[p.Side]
		if s == nil {
			s = size["left"]
		}
		s.n++
		s.name = math.Max(s.name, width(clip(p.Name, maxName))*charW)
		if p.Use != "" {
			s.use = math.Max(s.use, width(clip(p.Use, maxUse))*charW)
		}
		s.num = math.Max(s.num, width(clip(p.Number, maxNum))*numW)
		present[p.Kind] = true
	}
	l, r, t, b := *size["left"], *size["right"], *size["top"], *size["bottom"]

	shortTitle := clip(title, maxTitle)
	padX := math.Max(24, math.Max(l.num, r.num)+18)
	padY := 14.0
	if t.n+b.n > 0 {
		padY = 30
	}
	pitchX := math.Max(pitch, math.Max(t.num, b.num)+6)
	w := math.Max(120, math.Max(2*padX+float64(max(t.n, b.n))*pitchX, width(shortTitle)*8+2*padX))
	h := math.Max(80, 2*padY+float64(max(l.n, r.n))*pitch)

	bx, by := margin+math.Max(l.reach(), square), margin+math.Max(t.reach(), square)
	cw := bx + w + math.Max(r.reach(), square) + margin
	if cw < minWidth {
		bx += (minWidth - cw) / 2
		cw = minWidth
	}
	ch := by + h + math.Max(b.reach(), square) + margin

	// the legend, in rows under the drawing
	type item struct {
		kind string
		x, y float64
	}
	var legend []item
	x, y := margin, ch+square/2
	for _, k := range kinds {
		if !present[k] {
			continue
		}
		iw := square + 5 + width(k)*charW
		if x > margin && x+iw > cw-margin {
			x, y = margin, y+20
		}
		legend = append(legend, item{k, x, y})
		x += iw + 14
	}
	if len(legend) > 0 {
		ch = y + square/2 + margin
	}

	var sb strings.Builder
	tag(&sb, "svg", "viewBox", "0 0 "+num(math.Ceil(cw))+" "+num(math.Ceil(ch)), "width", num(math.Ceil(cw)), "height", num(math.Ceil(ch)),
		"font-family", "monospace", "font-size", "12", "data-pinout", "")
	element(&sb, "title", title)
	mod := []string{"x", num(bx), "y", num(by), "width", num(w), "height", num(h), "rx", "10", "fill", "none", "stroke", "currentColor", "stroke-width", "1.5"}
	if part != "" {
		mod = append(mod, "data-part", part)
	}
	element(&sb, "rect", "", mod...)
	element(&sb, "text", shortTitle, "x", num(bx+w/2), "y", num(by+h/2), "text-anchor", "middle", "dominant-baseline", "central",
		"font-size", "13", "font-weight", "700", "fill", "currentColor")

	placed := map[string]int{}
	for i, p := range pins {
		side := p.Side
		if size[side] == nil {
			side = "left"
		}
		at := float64(placed[side])
		placed[side]++
		writePin(&sb, i, p, side, at, *size[side], bx, by, w, h, padX, padY, pitchX)
	}

	for _, it := range legend {
		sb.WriteString(mark(it.kind, it.x+square/2, it.y))
		element(&sb, "text", it.kind, "x", num(it.x+square+5), "y", num(it.y), "dominant-baseline", "central", "fill", "currentColor", "data-muted", "")
	}
	sb.WriteString("</svg>")
	return sb.String()
}

// writePin draws one pin: the group that the script lights and focuses.
func writePin(sb *strings.Builder, i int, p Pin, side string, at float64, s sideSize, bx, by, w, h, padX, padY, pitchX float64) {
	full := strings.TrimSpace(p.Number + " " + p.Name)
	if p.Use != "" {
		full += ": " + p.Use
	}
	state := "data-muted"
	weight := "400"
	if p.Use != "" {
		state, weight = "data-used", "700"
	}
	tag(sb, "g", "data-i", strconv.Itoa(i), "data-pin", p.Number, "data-net", p.Use, state, "")
	element(sb, "title", full)

	// The mark's centre, and where the number, the name and the use go.
	var cx, cy float64
	var nx, ny float64         // number
	var ax, ay, ux, uy float64 // name and use
	numAnchor, anchor, rotated := "middle", "start", false
	switch side {
	case "right":
		cx, cy = bx+w, by+padY+at*pitch+pitch/2
		nx, ny, numAnchor = cx-gapText, cy, "end"
		ax, ay = cx+gapText, cy
		ux, uy = ax+s.name+gapUse, cy
	case "top":
		cx, cy = bx+padX+at*pitchX+pitchX/2, by
		nx, ny = cx, cy+14
		ax, ay, rotated = cx, cy-gapText, true
		ux, uy = cx, ay-s.name-gapUse
	case "bottom":
		cx, cy = bx+padX+at*pitchX+pitchX/2, by+h
		nx, ny = cx, cy-14
		ax, ay, rotated, anchor = cx, cy+gapText, true, "end"
		ux, uy = cx, ay+s.name+gapUse
	default: // left
		cx, cy = bx, by+padY+at*pitch+pitch/2
		nx, ny, numAnchor = cx+gapText, cy, "start"
		ax, ay, anchor = cx-gapText, cy, "end"
		ux, uy = ax-s.name-gapUse, cy
	}

	element(sb, "rect", "", "data-ring", "", "x", num(cx-9), "y", num(cy-9), "width", "18", "height", "18", "rx", "3", "fill", "none", "stroke", "none", "stroke-width", "2")
	sb.WriteString(mark(p.Kind, cx, cy))
	element(sb, "text", clip(p.Number, maxNum), "x", num(nx), "y", num(ny), "text-anchor", numAnchor, "dominant-baseline", "central", "font-size", "10", "fill", "currentColor")
	label := func(text string, x, y float64, extra ...string) {
		attrs := []string{"x", num(x), "y", num(y), "text-anchor", anchor, "dominant-baseline", "central", "fill", "currentColor"}
		if rotated {
			attrs = append(attrs, "transform", "rotate(-90 "+num(x)+" "+num(y)+")")
		}
		element(sb, "text", text, append(attrs, extra...)...)
	}
	label(clip(p.Name, maxName), ax, ay, "font-weight", weight)
	if p.Use != "" {
		label(clip(p.Use, maxUse), ux, uy, "data-muted", "")
	}
	sb.WriteString("</g>")
}
