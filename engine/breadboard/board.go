package breadboard

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Columns is the number of columns of the board: 63 on a full one (830 points), 30 on a half (400).
func (l Layout) Columns() int {
	if l.Board == "half" {
		return 30
	}
	return 63
}

var holeRE = regexp.MustCompile(`^(?:([a-j])|([TB][+-]):)([0-9]{1,3})$`)

// hole splits "b8" or "T+:24" into its row ("b", "T+") and column; ok is false off the board.
func (l Layout) hole(ref string) (row string, col int, ok bool) {
	m := holeRE.FindStringSubmatch(ref)
	if m == nil {
		return "", 0, false
	}
	col, _ = strconv.Atoi(m[3])
	return m[1] + m[2], col, col >= 1 && col <= l.Columns()
}

func rail(row string) bool  { return len(row) == 2 }
func upper(row string) bool { return row >= "f" && row <= "j" }

// strip names the metal strip a hole is on: half a column, or a whole rail.
func strip(row string, col int) string {
	switch {
	case rail(row):
		return row
	case upper(row):
		return "top:" + strconv.Itoa(col)
	}
	return "bottom:" + strconv.Itoa(col)
}

// PinAt is the controller pin on the same strip as the hole, or "".
func (l Layout) PinAt(ref string) string {
	row, col, ok := l.hole(ref)
	if !ok || rail(row) || l.Controller == nil {
		return ""
	}
	for _, r := range slices.Sorted(maps.Keys(l.Controller.Pins)) {
		if upper(r) == upper(row) {
			if name := l.Controller.Pins[r][col]; name != "" {
				return name
			}
		}
	}
	return ""
}

// jack is the meter jack a wire end names ("meter.COM"), and whether it names the meter at all.
func jack(ref string) (string, bool) { return strings.CutPrefix(ref, "meter.") }

var jacks = []string{"COM", "VΩ"}

// holes are the holes a part's legs are in. An ic names the hole of pin 1 and takes the rest from its
// pin count, across the gap; ok is false when the part cannot be placed.
func (l Layout) holes(p Part) ([]string, bool) {
	all := p.Holes
	if p.Kind == "ic" {
		if len(p.Holes) != 1 || p.Pins < 4 || p.Pins > maxHoles || p.Pins%2 != 0 {
			return nil, false
		}
		row, col, ok := l.hole(p.Holes[0])
		if !ok || (row != "e" && row != "f") {
			return nil, false
		}
		step, other := 1, "f" // pin 1 bottom left; in row f the chip is turned round
		if row == "f" {
			step, other = -1, "e"
		}
		half := p.Pins / 2
		all = make([]string, 0, p.Pins)
		for i := range half {
			all = append(all, row+strconv.Itoa(col+i*step))
		}
		for i := half - 1; i >= 0; i-- {
			all = append(all, other+strconv.Itoa(col+i*step))
		}
	}
	for _, h := range all {
		if _, _, ok := l.hole(h); !ok {
			return nil, false
		}
	}
	want := map[string]bool{"resistor": len(all) == 2, "led": len(all) == 2, "capacitor": len(all) == 2,
		"diode": len(all) == 2, "jumper": len(all) == 2, "button": len(all) == 2 || len(all) == 4,
		"ic": len(all) > 0, "module": len(all) > 0}
	return all, want[p.Kind]
}

// partOrder and wireOrder are the file's order; a layout made in code has them sorted.
func (l Layout) partOrder() []string { return order(l.partIDs, l.Parts) }
func (l Layout) wireOrder() []string { return order(l.wireIDs, l.Wires) }

func order[T any](ids []string, m map[string]T) []string {
	if len(ids) == len(m) {
		return ids
	}
	return slices.Sorted(maps.Keys(m))
}
