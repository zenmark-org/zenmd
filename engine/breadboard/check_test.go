package breadboard

import (
	"strings"
	"testing"
)

func problems(src string) []Problem {
	l, p := Parse([]byte(src))
	return append(p, l.Check()...)
}

func TestCheck(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"column off the board", "parts:\n  R1: {kind: resistor, holes: [a1, a64]}\n", "a64"},
		{"half board", "board: half\nparts:\n  R1: {kind: resistor, holes: [a1, a40]}\n", "a40"},
		{"no such row", "wires:\n  1: {from: k1, to: a2, colour: red}\n", "k1"},
		{"pin off the board", "controller: {name: x, pins: {c: {99: A}}}\n", "99"},
		{"two parts in one hole", "parts:\n  R1: {kind: resistor, holes: [a1, a3]}\n  R2: {kind: resistor, holes: [a3, a5]}\n", "one hole"},
		{"part in a pin hole", "controller: {name: x, pins: {c: {3: A}}}\nparts:\n  R1: {kind: resistor, holes: [c3, c5]}\n", "pin A"},
		{"wire does nothing", "parts:\n  R1: {kind: resistor, holes: [b1, b3]}\nwires:\n  1: {from: a1, to: b1, colour: red}\n", "does nothing"},
		{"same rail", "wires:\n  1: {from: \"T+:1\", to: \"T+:9\", colour: red}\n", "does nothing"},
		{"id in two steps", "wires:\n  1: {from: a1, to: a2, colour: red}\nsteps:\n  - {show: [1]}\n  - {show: [1]}\n", "two steps"},
		{"unknown id", "steps:\n  - {show: [R9]}\n", "R9"},
		{"unknown kind", "parts:\n  R1: {kind: coil, holes: [a1, a3]}\n", "coil"},
		{"unknown wire colour", "wires:\n  1: {from: a1, to: a2, colour: mauve}\n", "mauve"},
		{"unknown LED colour", "parts:\n  D1: {kind: led, colour: url(x), holes: [a1, a2]}\n", "colour"},
		{"shorted LED", "parts:\n  D1: {kind: led, holes: [a1, c1]}\n", "shorted"},
		{"shorted diode", "parts:\n  D1: {kind: diode, holes: [f1, j1]}\n", "shorted"},
		{"button turned", "parts:\n  S1: {kind: button, holes: [d4, e4, f4, g4]}\n", "turned 90°"},
		{"button on one side", "parts:\n  S1: {kind: button, holes: [a4, a6]}\n", "turned 90°"},
		{"holes per kind", "parts:\n  R1: {kind: resistor, holes: [a1]}\n", "2 holes"},
		{"ic without pins", "parts:\n  U1: {kind: ic, holes: [e1]}\n", "pins"},
		{"ic off the gap", "parts:\n  U1: {kind: ic, pins: 8, holes: [a1]}\n", "row e or f"},
		{"ic off the board", "parts:\n  U1: {kind: ic, pins: 8, holes: [e62]}\n", "not on the board"},
		{"module without holes", "parts:\n  M1: {kind: module}\n", "holes"},
		{"same id twice", "parts:\n  r1: {kind: resistor, holes: [a1, a3]}\n  R1: {kind: resistor, holes: [a5, a7]}\n", "used twice"},
		{"reserved id", "parts:\n  board: {kind: resistor, holes: [a1, a3]}\n", "board"},
		{"bad id", "parts:\n  \"a,b\": {kind: resistor, holes: [a1, a3]}\n", "id"},
		{"no meter", "wires:\n  1: {from: meter.COM, to: a2, colour: \"~red\"}\n", "no meter"},
		{"no such jack", "meter: {dial: x}\nwires:\n  1: {from: meter.A, to: a2, colour: \"~red\"}\n", "meter.A"},
		{"huge", "# " + strings.Repeat("x", MaxFile), "256 KB"},
	} {
		got := problems(c.src)
		found := false
		for _, p := range got {
			if p.Severity == "error" && strings.Contains(p.Message, c.want) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no error with %q in %+v", c.name, c.want, got)
		}
	}
	// Fine: a rail to another rail, a button across the gap, an ic, a module, a probe on a leg, no controller.
	ok := "meter: {dial: x}\nparts:\n  S1: {kind: button, holes: [e4, e6, f4, f6]}\n  U1: {kind: ic, pins: 8, holes: [e10]}\n" +
		"  M1: {kind: module, label: Sensor, holes: [a20, a21, a22]}\n  R1: {kind: resistor, holes: [b30, b34]}\n" +
		"wires:\n  1: {from: \"T+:1\", to: \"B+:1\", colour: red}\n  2: {from: meter.COM, to: b30, colour: \"~black\"}\n" +
		"steps:\n  - {show: [S1, U1, M1, R1, 1, 2, meter]}\n  - {caption: Nothing here}\n"
	if got := problems(ok); len(got) != 0 {
		t.Errorf("problems in a good layout: %+v", got)
	}
}
