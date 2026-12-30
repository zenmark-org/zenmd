package breadboard

import (
	"fmt"
	"strings"
	"testing"
)

const sample = `board: half
controller: { name: "FeatherS3[D]", pins: { c: { 6: GND, 9: IO14 }, i: { 9: 5V } } }
meter: { dial: V⎓, reads: 3.30 V }
parts:
  R1: { kind: resistor, value: 330 Ω, holes: [b26, b30] }
  D1: { kind: led, holes: [c30, c29] }
wires:
  "2": { from: b9, to: a26, colour: green, does: IO14 to the resistor }
  "1": { from: meter.COM, to: "B-:6", colour: "~black" }
steps:
  - { caption: One, show: [board, "2", R1] }
`

func TestParse(t *testing.T) {
	l, probs := Parse([]byte(sample))
	if l.Board != "half" || l.Columns() != 30 {
		t.Errorf("board %q %d", l.Board, l.Columns())
	}
	if c := l.Controller; c == nil || c.Name != "FeatherS3[D]" || c.From != 1 || c.Pins["c"][9] != "IO14" || c.Pins["i"][9] != "5V" {
		t.Errorf("controller %+v", l.Controller)
	}
	if p := l.Parts["R1"]; p.Kind != "resistor" || p.Value != "330 Ω" || strings.Join(p.Holes, ",") != "b26,b30" || p.Line != 5 {
		t.Errorf("R1 %+v", p)
	}
	if w := l.Wires["1"]; w.From != "meter.COM" || w.Colour != "~black" {
		t.Errorf("wire 1 %+v", w)
	}
	if l.Meter == nil || l.Meter.Dial != "V⎓" || l.Meter.Reads != "3.30 V" {
		t.Errorf("meter %+v", l.Meter)
	}
	// What no step names goes to a last step, with a warning.
	if len(l.Steps) != 2 || l.Steps[1].Caption != "The rest" || strings.Join(l.Steps[1].Show, ",") != "meter,D1,1" {
		t.Errorf("steps %+v", l.Steps)
	}
	if len(probs) != 1 || probs[0].Severity != "warning" || !strings.Contains(probs[0].Message, "The rest") {
		t.Errorf("problems %+v", probs)
	}
	// Strips: the controller's pins name the holes of their half column.
	for hole, want := range map[string]string{"b9": "IO14", "e9": "IO14", "f9": "5V", "j9": "5V", "a10": "", "B-:9": ""} {
		if got := l.PinAt(hole); got != want {
			t.Errorf("PinAt(%s) = %q, want %q", hole, got, want)
		}
	}
	// No board is full.
	if l, _ := Parse([]byte("parts: {}\n")); l.Board != "full" || l.Columns() != 63 || l.Controller != nil || len(l.Steps) != 0 {
		t.Errorf("default %+v", l)
	}
	for _, bad := range []string{"a: [", "- a list\n", "board: huge\n", "parts: 3\n", "parts:\n  R1: &a { kind: resistor }\n  R2: *a\n"} {
		if _, probs := Parse([]byte(bad)); !hasError(probs) {
			t.Errorf("%q: no error: %+v", bad, probs)
		}
	}
	if _, probs := Parse([]byte("bord: full\n")); len(probs) != 1 || probs[0].Severity != "warning" || probs[0].Line != 1 {
		t.Errorf("unknown key: %+v", probs)
	}
	if _, probs := Parse([]byte("# " + strings.Repeat("x", MaxFile) + "\n")); !hasError(probs) {
		t.Error("a file over MaxFile is read")
	}
	var b strings.Builder
	b.WriteString("wires:\n")
	for i := range MaxItems + 1 {
		fmt.Fprintf(&b, "  w%d: { from: a1, to: a2, colour: red }\n", i)
	}
	if l, probs := Parse([]byte(b.String())); !hasError(probs) || len(l.Wires) != 0 {
		t.Errorf("too many items: %d %+v", len(l.Wires), probs)
	}
}

func hasError(ps []Problem) bool {
	for _, p := range ps {
		if p.Severity == "error" {
			return true
		}
	}
	return false
}
