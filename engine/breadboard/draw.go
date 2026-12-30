package breadboard

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// The geometry, in px: hole pitch, x of column 1, y of each row under the board's top.
const (
	pitch = 16.0
	x0    = 70.0
)

var rowOrder = []string{"T-", "T+", "j", "i", "h", "g", "f", "e", "d", "c", "b", "a", "B-", "B+"}

var rowY = map[string]float64{"T-": 0, "T+": 1, "j": 2.6, "i": 3.6, "h": 4.6, "g": 5.6, "f": 6.6,
	"e": 9.6, "d": 10.6, "c": 11.6, "b": 12.6, "a": 13.6, "B-": 15.2, "B+": 16.2}

// The multimeter's box, above the board.
const (
	meterW, meterH, meterY = 150.0, 130.0, 16.0
	meterX                 = 520.0
)

// Paint. The board, rails and parts are drawn with currentColor at some opacity, so they follow the text
// colour; data-paper marks what is filled with the page's background (breadboard.css; white in a file).
const (
	paper = `fill="white" data-paper="1"`
	ink   = `fill="currentColor"`
	edge  = `stroke="currentColor" stroke-width="1"`
)

func tint(opacity float64) string {
	return fmt.Sprintf(`fill="currentColor" fill-opacity="%g"`, opacity)
}

type drawing struct {
	l      Layout
	b      strings.Builder
	cols   int
	width  float64
	height float64
	top    float64 // y of the board's first row
	meterX float64
}

// SVG draws the layout with one <g class="step"> per step, each with its caption as <title>, and inside it
// one <g data-id> per part, wire, "board" and "meter". It follows the colour of the text around it.
func (l Layout) SVG() string { return l.svg(false) }

// File is SVG as a file of its own: black on a white paper.
func (l Layout) File() string { return l.svg(true) }

func (l Layout) svg(file bool) string {
	d := &drawing{l: l, cols: l.usedColumns(), top: 40}
	if l.Meter != nil {
		d.top = meterY + meterH + 60
	}
	d.width = x0*2 + float64(d.cols-1)*pitch
	d.height = d.top + 18*pitch
	d.meterX = math.Min(meterX, d.width-meterW-10)

	root := ""
	if file {
		root = ` color="black"`
	}
	d.add(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %.0f" width="%g" height="%.0f" font-family="Helvetica, Arial, sans-serif" role="img" aria-label="Breadboard layout" data-breadboard="1"%s>`,
		d.width, d.height, d.width, d.height, root)
	if file {
		d.add(`<rect width="%g" height="%.0f" fill="white"/>`, d.width, d.height)
	}
	d.board()
	drawn := map[string]bool{}
	for i, s := range l.Steps {
		caption := s.Caption
		if caption == "" {
			caption = "Step " + itoa(i+1)
		}
		d.add(`<g class="step"><title>%s</title>`, esc(caption))
		for _, id := range s.Show {
			if !drawn[id] {
				drawn[id] = true
				d.item(id)
			}
		}
		d.add(`</g>`)
	}
	d.add(`</svg>`)
	return d.b.String()
}

// usedColumns is only as many columns as the parts need plus 8, at least 40 with a meter, so the drawing
// stays large on a page; never fewer than the controller's pins.
func (l Layout) usedColumns() int {
	used, pins := 0, 0
	see := func(ref string) {
		if _, col, ok := l.hole(ref); ok {
			used = max(used, col)
		}
	}
	for _, w := range l.Wires {
		see(w.From)
		see(w.To)
	}
	for _, p := range l.Parts {
		holes, ok := l.holes(p)
		if !ok {
			holes = p.Holes
		}
		for _, h := range holes {
			see(h)
		}
	}
	if l.Controller != nil {
		for _, row := range l.Controller.Pins {
			for col := range row {
				pins = max(pins, col)
			}
		}
	}
	cols := max(used+8, pins+3)
	if l.Meter != nil {
		cols = max(cols, 40)
	}
	return min(cols, l.Columns())
}

func (d *drawing) add(format string, args ...any) { fmt.Fprintf(&d.b, format, args...) }

// text writes a text. attrs holds the paint and anything else; anchor is "start", "middle" or "end".
func (d *drawing) text(x, y float64, s string, size int, anchor, attrs string) {
	if !strings.Contains(attrs, "font-weight") {
		attrs += ` font-weight="bold"`
	}
	d.add(`<text x="%.1f" y="%.1f" font-size="%d" text-anchor="%s" %s>%s</text>`, x, y, size, anchor, attrs, esc(s))
}

func (d *drawing) rect(x, y, w, h, rx float64, paint string) {
	d.add(`<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="%g" %s/>`, x, y, w, h, rx, paint)
}

// body is an opaque shape: paper, then a shade of the text colour with an edge.
func (d *drawing) body(x, y, w, h, rx, shade float64) {
	d.rect(x, y, w, h, rx, paper)
	d.rect(x, y, w, h, rx, tint(shade)+" "+edge)
}

func (d *drawing) circle(x, y, r float64, paint string) {
	d.add(`<circle cx="%.1f" cy="%.1f" r="%g" %s/>`, x, y, r, paint)
}

func (d *drawing) line(x1, y1, x2, y2 float64, paint string) {
	d.add(`<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" %s/>`, x1, y1, x2, y2, paint)
}

// xy is where a hole or a meter jack is; ok is false for what is neither.
func (d *drawing) xy(ref string) (float64, float64, bool) {
	if j, ok := jack(ref); ok {
		i := slices.Index(jacks, j)
		if i < 0 || d.l.Meter == nil {
			return 0, 0, false
		}
		return d.meterX + 45 + float64(i)*60, meterY + meterH - 16, true
	}
	row, col, ok := d.l.hole(ref)
	if !ok {
		return 0, 0, false
	}
	return x0 + float64(col-1)*pitch, d.top + rowY[row]*pitch, true
}

func (d *drawing) board() {
	left, w := x0-1.6*pitch, (float64(d.cols)+2.2)*pitch
	d.rect(left, d.top-pitch, w, 18.1*pitch, 8, tint(0.04)+` stroke="currentColor" stroke-opacity="0.4"`)
	d.rect(left, d.top+7.6*pitch, w, pitch, 0, tint(0.1))
	for _, r := range []string{"T+", "T-", "B+", "B-"} {
		y, side, sign := d.top+rowY[r]*pitch, 0.55, "+"
		if r[1] == '-' {
			side, sign = -0.55, "−"
		}
		d.line(x0-pitch, y+side*pitch, x0+float64(d.cols)*pitch, y+side*pitch, `stroke="currentColor" stroke-opacity="0.5" stroke-width="1.5"`)
		d.text(x0-1.2*pitch, y+4, sign, 12, "middle", ink)
	}
	var dots strings.Builder
	for _, r := range rowOrder {
		for c := range d.cols {
			fmt.Fprintf(&dots, "M%.1f,%.1fh5v5h-5z", x0+float64(c)*pitch-2.5, d.top+rowY[r]*pitch-2.5)
		}
	}
	d.add(`<path d="%s" %s/>`, dots.String(), tint(0.35))
	grey := ink + ` fill-opacity="0.6"`
	for _, r := range "abcdefghij" {
		d.text(x0-1.1*pitch, d.top+rowY[string(r)]*pitch+3, string(r), 9, "middle", grey)
	}
	for c := 1; c <= d.cols; c++ {
		if c == 1 || c%5 == 0 {
			d.text(x0+float64(c-1)*pitch, d.top+14.4*pitch, itoa(c), 8, "middle", grey)
		}
	}
}

func (d *drawing) item(id string) {
	part, isPart := d.l.Parts[id]
	wire, isWire := d.l.Wires[id]
	switch {
	case id == "board" && d.l.Controller != nil:
		d.group(id, d.controller)
	case id == "meter" && d.l.Meter != nil:
		d.group(id, d.meter)
	case isPart:
		d.group(id, func() { d.part(id, part) })
	case isWire:
		d.group(id, func() { d.wire(id, wire) })
	}
}

func (d *drawing) group(id string, draw func()) {
	d.add(`<g data-id="%s">`, esc(id))
	draw()
	d.add(`</g>`)
}

func (d *drawing) controller() {
	c := d.l.Controller
	last := c.From
	topRow, bottomRow := "i", "c"
	for row, pins := range c.Pins {
		if len(pins) == 0 {
			continue
		}
		if upper(row) {
			topRow = row
		} else {
			bottomRow = row
		}
		for col := range pins {
			if col <= d.cols {
				last = max(last, col)
			}
		}
	}
	used := map[string]bool{}
	for _, w := range d.l.Wires {
		used[d.l.PinAt(w.From)] = true
		used[d.l.PinAt(w.To)] = true
	}
	x := x0 + (float64(c.From)-2.2)*pitch
	y := d.top + (rowY[topRow]-0.55)*pitch
	w := (float64(last-c.From) + 4) * pitch
	h := (rowY[bottomRow] - rowY[topRow] + 1.1) * pitch
	d.body(x, y, w, h, 8, 0.85)
	d.body(x-6, y+h/2-18, 30, 36, 5, 0.3)
	d.text(x+40, y+h/2+4, "USB", 10, "start", paper)
	d.text(x+w/2+14, y+h/2+5, c.Name, 14, "middle", paper)
	for _, row := range rowOrder {
		dy, anchor := 1.0, "end"
		if !upper(row) {
			dy, anchor = -1, "start"
		}
		for col := 1; col <= d.cols; col++ {
			pin := c.Pins[row][col]
			if pin == "" {
				continue
			}
			px, py, ok := d.xy(row + itoa(col))
			if !ok {
				continue
			}
			weight, r := `font-weight="normal"`, 3.0
			if used[pin] {
				weight, r = `font-weight="bold"`, 4.5
			}
			d.circle(px, py, r, paper)
			ty := py + dy*8
			d.text(px+3, ty, pin, 8, anchor, fmt.Sprintf(`%s %s transform="rotate(-90 %.1f %.1f)"`, paper, weight, px+3, ty))
		}
	}
}

func (d *drawing) meter() {
	m := d.l.Meter
	x := d.meterX
	d.body(x, meterY, meterW, meterH, 14, 0.12)
	d.body(x+16, meterY+14, meterW-32, 34, 3, 0.05)
	d.text(x+meterW/2, meterY+38, m.Reads, 20, "middle", ink)
	d.text(x+meterW/2, meterY+70, "dial: "+m.Dial, 12, "middle", ink)
	for i, j := range jacks {
		jx := x + 45 + float64(i)*60
		d.text(jx, meterY+meterH-30, j, 10, "middle", ink)
		d.circle(jx, meterY+meterH-16, 7, tint([]float64{0.85, 0.45}[i])+" "+edge)
	}
}

func (d *drawing) part(id string, p Part) {
	holes, ok := d.l.holes(p)
	if !ok {
		return
	}
	xs, ys := make([]float64, len(holes)), make([]float64, len(holes))
	for i, h := range holes {
		xs[i], ys[i], _ = d.xy(h)
	}
	x1, y1, x2, y2 := xs[0], ys[0], xs[len(xs)-1], ys[len(ys)-1]
	mx, my := (x1+x2)/2, (y1+y2)/2
	left, right, top, bottom := slices.Min(xs), slices.Max(xs), slices.Min(ys), slices.Max(ys)
	name := id + " " + p.value()
	lead := `stroke="currentColor" stroke-opacity="0.55" stroke-width="2.5"`
	dots := func() {
		for i := range xs {
			d.circle(xs[i], ys[i], 2.6, ink)
		}
	}
	switch p.Kind {
	case "button":
		d.body(left-7, top-4, right-left+14, bottom-top+8, 4, 0.7)
		d.circle((left+right)/2, (top+bottom)/2, 12, paper+" "+edge)
		for i := range xs {
			d.circle(xs[i], ys[i], 3, paper+" "+edge)
		}
		d.text(right+14, (top+bottom)/2+4, name, 10, "start", ink)
		return
	case "ic":
		d.body(left-7, top+4, right-left+14, bottom-top-8, 3, 0.8)
		dy := -12.0
		if strings.HasPrefix(holes[0], "f") {
			dy = 12
		}
		d.circle(x1, y1+dy, 2.5, paper) // pin 1
		d.text((left+right)/2, (top+bottom)/2+4, name, 10, "middle", paper)
		dots()
		return
	case "module":
		d.body(left-8, top-12, right-left+16, bottom-top+24, 4, 0.18)
		label := p.Label
		if label == "" {
			label = p.value()
		}
		d.text((left+right)/2, (top+bottom)/2-2, id, 10, "middle", ink)
		d.text((left+right)/2, (top+bottom)/2+10, label, 10, "middle", ink)
		dots()
		return
	}
	d.line(x1, y1, x2, y2, lead)
	switch p.Kind {
	case "resistor":
		d.body(mx-15, my-5, 30, 10, 4, 0.2)
		d.text(mx, my-9, name, 10, "middle", ink)
	case "capacitor":
		d.add(`<ellipse cx="%.1f" cy="%.1f" rx="8" ry="6" %s/>`, mx, my, paper)
		d.add(`<ellipse cx="%.1f" cy="%.1f" rx="8" ry="6" %s %s/>`, mx, my, tint(0.35), edge)
		d.text(mx, my-10, name, 10, "middle", ink)
	case "diode":
		d.body(mx-11, my-5, 22, 10, 2, 0.75)
		band := 5.0 // towards the cathode, the second hole
		if x2 < x1 {
			band = -9
		}
		d.rect(mx+band, my-5, 4, 10, 0, paper)
		d.text(mx, my-9, name, 10, "middle", ink)
	case "jumper":
		d.line(x1, y1, x2, y2, `stroke="currentColor" stroke-width="4" stroke-linecap="round"`)
		d.text(mx, my-9, name, 10, "middle", ink)
	case "led": // the first hole is the long leg (+)
		dome := fmt.Sprintf("M%.1f,%.1f v-14 a11,11 0 0 1 22,0 v14 z", x1-3, y1-5)
		d.add(`<path d="%s" fill="%s" %s/>`, dome, p.colour(), edge)
		d.text(x1-9, y1-8, "+", 13, "middle", ink)
		d.text(math.Max(x1, x2)+12, y1-16, name, 10, "start", ink)
	}
	dots()
}

func (d *drawing) wire(id string, w Wire) {
	from, to := w.From, w.To
	if _, ok := jack(to); ok {
		from, to = to, from
	}
	x1, y1, ok1 := d.xy(from)
	x2, y2, ok2 := d.xy(to)
	colour, probe := strings.CutPrefix(w.Colour, "~")
	if !slices.Contains(wireColours, colour) {
		colour = "grey"
	}
	if !ok1 || !ok2 {
		return
	}
	var path string
	_, meter := jack(from)
	switch {
	case meter:
		path = fmt.Sprintf("M%.1f,%.1f C%.1f,%.1f %.1f,%.1f %.1f,%.1f", x1, y1, x1, y1+90, x2, y2-120, x2, y2)
	case math.Abs(x2-x1) < 3*pitch:
		path = fmt.Sprintf("M%.1f,%.1f L%.1f,%.1f", x1, y1, x2, y2)
	default: // sag below the holes, clear of the parts
		low := math.Max(y1, y2) + math.Min(70, 0.2*math.Hypot(x2-x1, y2-y1))
		path = fmt.Sprintf("M%.1f,%.1f C%.1f,%.1f %.1f,%.1f %.1f,%.1f", x1, y1, x1, low, x2, low, x2, y2)
	}
	dash := ""
	if probe {
		dash = ` stroke-dasharray="8 5"`
	}
	// A halo keeps a black wire readable on a dark page and a white one on a light page.
	d.add(`<path d="%s" fill="none" stroke="currentColor" stroke-opacity="0.3" stroke-width="6" stroke-linecap="round"%s/>`, path, dash)
	d.add(`<path d="%s" fill="none" stroke="%s" stroke-width="3.6" stroke-linecap="round"%s/>`, path, colour, dash)
	// The number at both ends; under the meter's jack so the jack stays visible.
	for i, end := range [][2]float64{{x1, y1}, {x2, y2}} {
		x, y := end[0], end[1]
		if i == 0 && meter {
			y += 22
		}
		d.circle(x, y, 6.5, fmt.Sprintf(`%s stroke="%s" stroke-width="2"`, paper, colour))
		d.text(x, y+3, id, 8, "middle", ink)
	}
}

// esc makes a text safe in an element or an attribute. What XML cannot hold is dropped, and the characters
// markdown extensions read ($ and braces) are written as references, for the page the drawing is put on.
func esc(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0xFFFE || r == 0xFFFF {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return xmlEscaper.Replace(s)
}

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;", "$", "&#36;", "{", "&#123;", "}", "&#125;")
