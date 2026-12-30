package breadboard

import (
	"encoding/xml"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
)

func layout(t *testing.T, src string) Layout {
	t.Helper()
	l, _ := Parse([]byte(src))
	return l
}

func wellFormed(t *testing.T, svg string) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(svg))
	for {
		if _, err := d.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Fatalf("not XML: %v\n%s", err, svg)
		}
	}
}

// width is 2*70 px of margin and 16 px for each column after the first.
func widthOf(cols int) string { return ` width="` + strconv.Itoa(140+(cols-1)*16) + `"` }

func TestWidth(t *testing.T) {
	for _, c := range []struct {
		name, src string
		cols      int
	}{
		{"parts plus 8", "parts:\n  R1: {kind: resistor, holes: [b26, b30]}\n", 38},
		{"wire end", "wires:\n  1: {from: a31, to: \"B-:31\", colour: red}\n", 39},
		{"meter minimum", "meter: {dial: x}\nwires:\n  1: {from: meter.COM, to: a2, colour: \"~red\"}\n", 40},
		{"never past the board", "parts:\n  R1: {kind: resistor, holes: [b60, b62]}\n", 63},
		{"half board", "board: half\nmeter: {dial: x}\nwires:\n  1: {from: meter.COM, to: a2, colour: \"~red\"}\n", 30},
		{"controller pins show", "controller: {name: x, pins: {c: {18: A}}}\n", 21},
	} {
		svg := layout(t, c.src).SVG()
		wellFormed(t, svg)
		head := svg[:strings.Index(svg, ">")]
		if !strings.Contains(head, widthOf(c.cols)) {
			t.Errorf("%s: want %d columns: %s", c.name, c.cols, head)
		}
	}
}

func TestSteps(t *testing.T) {
	src, err := os.ReadFile("testdata/led.breadboard.yml")
	if err != nil {
		t.Fatal(err)
	}
	l := layout(t, string(src))
	svg := l.SVG()
	wellFormed(t, svg)
	if n := strings.Count(svg, `<g class="step"><title>`); n != 4 {
		t.Errorf("%d step groups", n)
	}
	for _, id := range []string{"board", "1", "R1", "2", "D1", "3"} {
		if strings.Count(svg, `data-id="`+id+`"`) != 1 {
			t.Errorf("part %s is not one group", id)
		}
	}
	// Each wire has its number at both ends.
	for _, n := range []string{"1", "2", "3"} {
		if c := strings.Count(svg, ">"+n+"</text>"); c < 2 {
			t.Errorf("wire %s numbered %d times", n, c)
		}
	}
	for _, want := range []string{"currentColor", `stroke="green"`, `fill="red"`, ">FeatherS3[D]<", ">R1 330 Ω<"} {
		if !strings.Contains(svg, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(svg, `="#`) || strings.Contains(svg, "rgb(") {
		t.Error("the drawing has its own colours")
	}
	// The file on disk has a paper of its own; the inline one follows the page.
	file := l.File()
	wellFormed(t, file)
	if !strings.Contains(file, `color="black"`) || strings.Contains(svg, `color="black"`) {
		t.Error("only the file sets its colour")
	}

	// Text of the file never becomes markup.
	evil := layout(t, "controller: {name: \"</text><script>x</script>\", pins: {c: {3: \"<a&\"}}}\n"+
		"meter: {dial: \"<d>\", reads: \"\\\"><r\"}\n"+
		"parts:\n  M1: {kind: module, label: \"<img onerror=x>\", value: \"<v>\", holes: [a9, a10]}\n  R1: {kind: resistor, value: \"<b>&\", holes: [b20, b24]}\n"+
		"steps:\n  - {caption: \"<i> & <script>\\u0001\", show: [M1, R1]}\n")
	out := evil.SVG()
	wellFormed(t, out)
	for _, bad := range []string{"<script", "<img", "<b>", "<v>", "<d>", "<a&", "<i>", "\x01"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q got into the drawing", bad)
		}
	}
	// Every kind draws, and bad items are left out without a panic.
	all := layout(t, "parts:\n  C1: {kind: capacitor, holes: [a1, a2]}\n  D1: {kind: diode, holes: [a4, a7]}\n"+
		"  J1: {kind: jumper, holes: [a9, a12]}\n  U1: {kind: ic, pins: 8, holes: [e14]}\n  S1: {kind: button, holes: [e20, f22]}\n"+
		"  X1: {kind: coil, holes: [a30]}\n  R1: {kind: resistor, holes: [zz]}\nwires:\n  1: {from: nowhere, to: a1, colour: red}\n  2: {from: a1, to: a40, colour: red}\n").SVG()
	wellFormed(t, all)
	for _, id := range []string{"C1", "D1", "J1", "U1", "S1", "2"} {
		if !strings.Contains(all, `data-id="`+id+`"`) {
			t.Errorf("%s is not drawn", id)
		}
	}
}
