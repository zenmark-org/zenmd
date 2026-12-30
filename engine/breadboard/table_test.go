package breadboard

import (
	"os"
	"strings"
	"testing"
)

// The tables are the ones the hardware template's make_breadboards.py writes into its test-parts pages.
func TestTemplateTables(t *testing.T) {
	for _, name := range []string{"board", "led", "button", "together"} {
		src, err := os.ReadFile("testdata/" + name + ".breadboard.yml")
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("testdata/" + name + ".md")
		if err != nil {
			t.Fatal(err)
		}
		l, probs := Parse(src)
		if probs = append(probs, l.Check()...); len(probs) != 0 {
			t.Errorf("%s: %+v", name, probs)
		}
		if got := l.WiringMarkdown(); got != strings.TrimRight(string(want), "\n") {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	// A bar in a text never breaks the table.
	l, _ := Parse([]byte("wires:\n  1: {from: a1, to: a9, colour: red, does: \"a | <b>\\nc\"}\n"))
	if got := l.WiringMarkdown(); !strings.Contains(got, `a \| \<b\> c |`) {
		t.Errorf("not escaped: %s", got)
	}
}
