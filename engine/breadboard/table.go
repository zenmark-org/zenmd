package breadboard

import (
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

var railNames = map[string]string{"T+": "top + rail", "T-": "top − rail", "B+": "bottom + rail", "B-": "bottom − rail"}

var cellEscaper = func() *strings.Replacer {
	var pairs []string
	for _, c := range "\\`*_[]<>|&~#$!{}^=" {
		pairs = append(pairs, string(c), `\`+string(c))
	}
	return strings.NewReplacer(pairs...)
}()

// cell is a text of the file as one cell of a markdown table: never markup.
func cell(s string) string {
	return cellEscaper.Replace(strings.Join(strings.Fields(s), " "))
}

// describe is a wire end as the table names it.
func (l Layout) describe(ref string) string {
	if j, ok := jack(ref); ok {
		return "Meter **" + cell(j) + "**"
	}
	row, col, ok := l.hole(ref)
	switch {
	case !ok:
		return cell(ref)
	case rail(row):
		return railNames[row] + ", column " + itoa(col)
	}
	if pin := l.PinAt(ref); pin != "" {
		return "**" + ref + "** (" + cell(pin) + ")"
	}
	return "**" + ref + "**"
}

// value is what the parts table says a part is.
func (p Part) value() string {
	switch {
	case p.Value != "":
		return p.Value
	case p.Kind == "led":
		return p.colour() + " LED"
	case p.Kind == "button":
		return "push button"
	case p.Kind == "ic":
		return itoa(p.Pins) + "-pin IC"
	case p.Kind == "module" && p.Label != "":
		return p.Label
	}
	return p.Kind
}

func (p Part) colour() string {
	for _, c := range ledColours {
		if p.Colour == c {
			return c
		}
	}
	return "red"
}

// WiringMarkdown is the two tables: the wires, then the parts.
func (l Layout) WiringMarkdown() string {
	var rows []string
	if len(l.Wires) > 0 {
		rows = append(rows, "| # | From | To | Wire | What it does |", "|---|---|---|---|---|")
		for _, id := range l.wireOrder() {
			w := l.Wires[id]
			colour := w.Colour
			if c, probe := strings.CutPrefix(colour, "~"); probe {
				colour = "probe, " + c
			}
			rows = append(rows, "| "+strings.Join([]string{cell(id), l.describe(w.From), l.describe(w.To), cell(colour), cell(w.Does)}, " | ")+" |")
		}
	}
	if len(l.Parts) > 0 {
		if len(rows) > 0 {
			rows = append(rows, "")
		}
		rows = append(rows, "| Part | Value | Holes |", "|---|---|---|")
		for _, id := range l.partOrder() {
			p := l.Parts[id]
			holes, ok := l.holes(p)
			if !ok {
				holes = p.Holes
			}
			rows = append(rows, "| "+cell(id)+" | "+cell(p.value())+" | "+cell(strings.Join(holes, ", "))+" |")
		}
	}
	return strings.Join(rows, "\n")
}
