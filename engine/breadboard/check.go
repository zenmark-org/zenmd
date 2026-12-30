package breadboard

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

var idRE = regexp.MustCompile(`^[\p{L}\p{N}_.+-]{1,32}$`)

// The colours a wire or an LED may have: CSS names, drawn as they are.
var wireColours = []string{"black", "blue", "brown", "green", "grey", "orange", "pink", "purple", "red", "white", "yellow"}
var ledColours = []string{"blue", "green", "red", "white", "yellow"}

var holeCount = map[string]string{"resistor": "2 holes", "led": "2 holes", "capacitor": "2 holes", "diode": "2 holes",
	"jumper": "2 holes", "button": "2 or 4 holes", "ic": "one hole (pin 1)", "module": "its holes"}

// Check finds what is wrong with a layout.
func (l Layout) Check() []Problem {
	var p report
	if len(l.Parts)+len(l.Wires) > MaxItems {
		p.errorf(0, "more than %d parts and wires", MaxItems)
		return p
	}
	used := map[string]string{} // hole -> what is in it
	if c := l.Controller; c != nil {
		for _, row := range slices.Sorted(maps.Keys(c.Pins)) {
			for _, col := range slices.Sorted(maps.Keys(c.Pins[row])) {
				if col > l.Columns() {
					p.errorf(c.Line, "pin %d of row %s is not on the board", col, row)
					continue
				}
				used[row+itoa(col)] = "pin " + c.Pins[row][col]
			}
		}
	}

	names := map[string]bool{}
	name := func(id string, line int) {
		low := strings.ToLower(id)
		switch {
		case !idRE.MatchString(id):
			p.errorf(line, "%q is not an id: letters, digits, _ . + -", clip(id, 40))
		case low == "board" || low == "meter":
			p.errorf(line, "%q is a name of the layout; give it another id", id)
		case names[low]:
			p.errorf(line, "the id %q is used twice", id)
		}
		names[low] = true
	}

	for _, id := range l.partOrder() {
		part := l.Parts[id]
		name(id, part.Line)
		l.checkPart(&p, id, part, used)
	}
	for _, id := range l.wireOrder() {
		w := l.Wires[id]
		name(id, w.Line)
		l.checkWire(&p, id, w)
	}

	in := map[string]bool{}
	for _, s := range l.Steps {
		for _, id := range s.Show {
			_, part := l.Parts[id]
			_, wire := l.Wires[id]
			switch {
			case !part && !wire && id != "board" && (id != "meter" || l.Meter == nil):
				p.errorf(s.Line, "a step shows %q, which is not in the layout", clip(id, 40))
			case in[id]:
				p.errorf(s.Line, "%q is in two steps", clip(id, 40))
			}
			in[id] = true
		}
	}
	return p
}

func (l Layout) checkPart(p *report, id string, part Part, used map[string]string) {
	id = clip(id, 40)
	if holeCount[part.Kind] == "" {
		p.errorf(part.Line, "%s: unknown kind %q", id, clip(part.Kind, 40))
		return
	}
	if part.Kind == "led" && part.Colour != "" && !slices.Contains(ledColours, part.Colour) {
		p.errorf(part.Line, "%s: unknown LED colour %q (%s)", id, clip(part.Colour, 40), strings.Join(ledColours, ", "))
	}
	for _, h := range part.Holes {
		if _, _, ok := l.hole(h); !ok {
			p.errorf(part.Line, "%s: hole %q is not on the board", id, clip(h, 20))
			return
		}
	}
	holes, ok := l.holes(part)
	if !ok {
		switch {
		case part.Kind == "ic" && (part.Pins < 4 || part.Pins > maxHoles || part.Pins%2 != 0):
			p.errorf(part.Line, "%s: an ic needs pins: an even number from 4 to %d", id, maxHoles)
		case part.Kind == "ic" && len(part.Holes) == 1:
			if row, _, _ := l.hole(part.Holes[0]); row != "e" && row != "f" {
				p.errorf(part.Line, "%s: pin 1 of an ic goes in row e or f, across the gap", id)
			} else {
				p.errorf(part.Line, "%s: a pin is not on the board", id)
			}
		default:
			p.errorf(part.Line, "%s: a %s needs %s", id, part.Kind, holeCount[part.Kind])
		}
		return
	}
	strips := map[string]bool{}
	top, bottom := false, false
	for _, h := range holes {
		row, col, _ := l.hole(h)
		strips[strip(row, col)] = true
		top = top || upper(row)
		bottom = bottom || (!rail(row) && !upper(row))
		if what, taken := used[h]; taken {
			p.errorf(part.Line, "%s: %s and %s are in one hole, %s", id, id, clip(what, 40), h)
			continue
		}
		used[h] = id
	}
	switch {
	case (part.Kind == "led" || part.Kind == "diode") && len(strips) == 1:
		p.errorf(part.Line, "%s: both legs are on one strip, so it is shorted", id)
	case part.Kind == "button" && (!top || !bottom || len(strips) != len(holes)):
		p.errorf(part.Line, "%s: the button is not across the gap; is it turned 90°?", id)
	}
}

func (l Layout) checkWire(p *report, id string, w Wire) {
	id = clip(id, 40)
	colour := strings.TrimPrefix(w.Colour, "~")
	if !slices.Contains(wireColours, colour) {
		p.errorf(w.Line, "wire %s: unknown colour %q (%s)", id, clip(colour, 40), strings.Join(wireColours, ", "))
	}
	var strips []string
	meters := 0
	for _, end := range []string{w.From, w.To} {
		if j, ok := jack(end); ok {
			meters++
			switch {
			case l.Meter == nil:
				p.errorf(w.Line, "wire %s: the layout has no meter", id)
			case !slices.Contains(jacks, j):
				p.errorf(w.Line, "wire %s: the meter has the jacks %s, not %q", id, strings.Join(jacks, " and "), clip(end, 20))
			}
			continue
		}
		row, col, ok := l.hole(end)
		if !ok {
			p.errorf(w.Line, "wire %s: hole %q is not on the board", id, clip(end, 20))
			continue
		}
		strips = append(strips, strip(row, col))
	}
	switch {
	case meters == 2:
		p.errorf(w.Line, "wire %s: both ends are on the meter", id)
	case len(strips) == 2 && strips[0] == strips[1]:
		p.errorf(w.Line, "wire %s does nothing: %s and %s are on the same strip", id, w.From, w.To)
	}
}
