package agents

import (
	"bytes"
	"strings"
	"testing"
)

const hexMark = "ZENMARK-DATA-0123456789abcdef01234567"

// Behaviour 84: a line that holds a marker is removed, and nothing else changes.
func TestStripMarkers(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"a\n" + hexMark + "\nb\n", "a\nb\n"},
		{"a\n**" + hexMark + "**\nb", "a\nb"},
		{"a\nthe page is between " + hexMark + " and more\nb\n", "a\nb\n"},
		{hexMark, ""},
		{"a\n\n\nb\n", "a\n\n\nb\n"}, // blank lines are the answer's own
		{"a\r\n" + hexMark + "\r\nb\r\n", "a\r\nb\r\n"},
		{"ZENMARK-DATA- is the prefix\nZENMARK-DATA-xyz\n", "ZENMARK-DATA- is the prefix\nZENMARK-DATA-xyz\n"}, // not a marker: no hex
		{"", ""},
	} {
		if got := StripMarkers(c.in); got != c.want {
			t.Errorf("StripMarkers(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// Copy, Replace and Insert give the cleaned text.
	if got := CleanReplacement("New text\n" + hexMark + "\n"); got != "New text\n" {
		t.Errorf("CleanReplacement = %q", got)
	}
}

// Behaviour 84: while it streams, a line that may still be a marker line is held back until it can be told, so a marker split
// across pieces never shows; any other text goes on at once.
func TestMarkerFilterStreaming(t *testing.T) {
	var out bytes.Buffer
	f := newMarkerFilter(&out)
	w := func(s string) {
		if _, err := f.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}
	w("first line\nZENMARK-DA")
	if out.String() != "first line\n" {
		t.Errorf("a line that may be a marker was shown: %q", out.String())
	}
	w("TA-0123456789abcdef")
	w("01234567 more\nthird")
	if out.String() != "first line\nthird" {
		t.Errorf("the line with a marker was shown, or the next held: %q", out.String())
	}
	w(" line\n")
	if out.String() != "first line\nthird line\n" {
		t.Errorf("after the marker line: %q", out.String())
	}
	w("no newline at the end")
	if out.String() != "first line\nthird line\nno newline at the end" {
		t.Errorf("ordinary text is held back: %q", out.String())
	}
	if err := f.Flush(); err != nil {
		t.Fatal(err)
	}
	// Quoting in front of a marker does not hide it, in pieces of any size.
	out.Reset()
	f = newMarkerFilter(&out)
	w("**ZENMARK-DATA-")
	w("0123456789abcdef01234567**\nreal text\n")
	if out.String() != "real text\n" {
		t.Errorf("a quoted marker: %q", out.String())
	}
	// A marker after other words in a line: the line is cut at the marker, and a start of one is held until it is known.
	out.Reset()
	f = newMarkerFilter(&out)
	w("see ZENMARK-DA")
	if out.String() != "see " {
		t.Errorf("text before a marker's start: %q", out.String())
	}
	w("TA-0123456789abcdef01234567 and more\nnext\n")
	if out.String() != "see \nnext\n" {
		t.Errorf("a marker in a line: %q", out.String())
	}
	// A word that only starts like a marker is passed on once it is known to be one.
	out.Reset()
	f = newMarkerFilter(&out)
	w("ZENMARK-DAY is a word\n")
	if out.String() != "ZENMARK-DAY is a word\n" {
		t.Errorf("a word that starts like a marker: %q", out.String())
	}
	// A marker alone on a line, in pieces of one byte, and a multi-byte character cut in two.
	out.Reset()
	f = newMarkerFilter(&out)
	for _, b := range []byte("é1\n" + hexMark + "\né2\n") {
		w(string([]byte{b}))
	}
	_ = f.Flush()
	if out.String() != "é1\né2\n" {
		t.Errorf("byte by byte: %q", out.String())
	}
	// A long line is not held.
	out.Reset()
	f = newMarkerFilter(&out)
	w(strings.Repeat("word ", 400))
	if out.Len() == 0 {
		t.Error("a long line is held back until its end")
	}
	_ = f.Flush()
	if out.String() != strings.Repeat("word ", 400) {
		t.Errorf("a long line changed: %d", out.Len())
	}
}
