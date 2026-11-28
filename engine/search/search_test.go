package search

import (
	"strings"
	"testing"
)

func spans(text string, hits []Hit) []string {
	var out []string
	for _, h := range hits {
		out = append(out, text[h.Start:h.End])
	}
	return out
}

func TestMatchFolding(t *testing.T) {
	cases := []struct {
		text, query string
		want        []string
	}{
		{"Un café, un CAFE, un Café", "cafe", []string{"café", "CAFE", "Café"}},
		{"cafe", "café", []string{"cafe"}},
		{"ÉCOLE école Ecole", "école", []string{"ÉCOLE", "école", "Ecole"}},
		{"café (decomposed)", "café", []string{"café"}},
		{"Ünï", "uni", []string{"Ünï"}},
		{"aaaa", "aa", []string{"aa", "aa"}}, // non-overlapping
		{"abc", "x", nil},
	}
	for _, c := range cases {
		got := spans(c.text, Match(c.text, c.query, Options{}))
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("Match(%q, %q) = %q, want %q", c.text, c.query, got, c.want)
		}
	}
}

func TestMatchCase(t *testing.T) {
	text := "Go go GO gO"
	got := spans(text, Match(text, "Go", Options{Case: true}))
	if len(got) != 1 || got[0] != "Go" {
		t.Errorf("got %q", got)
	}
	if got := spans("É é", Match("É é", "é", Options{Case: true})); len(got) != 1 {
		t.Errorf("case on: only the lower-case é, got %q", got)
	}
}

func TestMatchWord(t *testing.T) {
	text := "cat concat cat. cats _cat cat_ cat9 (cat) café"
	got := Match(text, "cat", Options{Word: true})
	if len(got) != 3 {
		t.Fatalf("whole words: got %q", spans(text, got))
	}
	if got[0].Start != 0 || got[1].Start != strings.Index(text, "cat.") || got[2].Start != strings.Index(text, "(cat)")+1 {
		t.Errorf("hits %v", got)
	}
	if h := Match("cafés", "café", Options{Word: true}); len(h) != 0 {
		t.Errorf("a letter after the match is not a boundary: %v", h)
	}
	if h := Match("un café.", "cafe", Options{Word: true}); len(h) != 1 {
		t.Errorf("accent-folded whole word: %v", h)
	}
}

func TestMatchLiteral(t *testing.T) {
	text := "a.*b a+b (x) [y] \\d <script> ^$"
	for _, q := range []string{".*", "a+b", "(x)", "[y]", "\\d", "<script>", "^$"} {
		got := Match(text, q, Options{})
		if len(got) != 1 || text[got[0].Start:got[0].End] != q {
			t.Errorf("%q is text, got %v", q, got)
		}
	}
	if h := Match("ab", ".*", Options{}); len(h) != 0 {
		t.Errorf(".* is not a pattern: %v", h)
	}
}

func TestMatchEmpty(t *testing.T) {
	for _, q := range []string{"", " ", "\t\n", "   "} {
		if h := Match("some text here", q, Options{}); h != nil {
			t.Errorf("blank query %q finds nothing, got %v", q, h)
		}
	}
	if h := Match("a b", "a b", Options{}); len(h) != 1 {
		t.Errorf("inner spaces count: %v", h)
	}
	long := strings.Repeat("a", MaxQuery+1)
	if h := Match(long, long, Options{}); h != nil {
		t.Errorf("a query over %d characters finds nothing", MaxQuery)
	}
	ok := strings.Repeat("a", MaxQuery)
	if h := Match(ok, ok, Options{}); len(h) != 1 {
		t.Errorf("exactly %d characters is allowed: %v", MaxQuery, h)
	}
	if h := Match("a\nb", "a\nb", Options{}); h != nil {
		t.Errorf("a query with a line break finds nothing (matches are per line): %v", h)
	}
	if h := Match("a\nb", "a b", Options{}); h != nil {
		t.Errorf("a line break is not a space: %v", h)
	}
}

func TestStripFrontmatter(t *testing.T) {
	cases := []struct {
		src, body string
	}{
		{"---\ntitle: x\n---\n# H\n", "# H\n"},
		{"---\r\ntitle: x\r\n---\r\nbody\r\n", "body\r\n"},
		{"---\ntitle: x\n...\nbody", "body"},
		{"no frontmatter\n---\nx\n---\n", "no frontmatter\n---\nx\n---\n"},
		{"---\nnever closed\n", "---\nnever closed\n"},
		{"---\n---\nx", "x"},
		{"", ""},
	}
	for _, c := range cases {
		body, off := StripFrontmatter([]byte(c.src))
		if string(body) != c.body || c.src[off:] != c.body {
			t.Errorf("%q: body %q offset %d, want %q", c.src, body, off, c.body)
		}
	}
}

func TestLines(t *testing.T) {
	text := "one\ntwo é three\r\nfour\n\nsix"
	idx := NewLines(text)
	cases := []struct {
		off, line, col int
		text           string
	}{
		{0, 1, 1, "one"},
		{2, 1, 3, "one"},
		{strings.Index(text, "two"), 2, 1, "two é three"},   // CRLF: no \r in the line
		{strings.Index(text, "three"), 2, 7, "two é three"}, // columns count characters, not bytes
		{strings.Index(text, "four"), 3, 1, "four"},
		{strings.Index(text, "six"), 5, 1, "six"},
		{len(text), 5, 4, "six"},
	}
	for _, c := range cases {
		line, col, s := idx.At(c.off)
		if line != c.line || col != c.col || s != c.text {
			t.Errorf("At(%d) = %d,%d,%q want %d,%d,%q", c.off, line, col, s, c.line, c.col, c.text)
		}
	}
	if line, col, s := NewLines("").At(0); line != 1 || col != 1 || s != "" {
		t.Errorf("empty text: %d,%d,%q", line, col, s)
	}
}

func TestCutLine(t *testing.T) {
	// short lines stay whole, offsets in UTF-16 units
	text, from, to := CutLine("a é 😀 needle", 10, 16, 200)
	if text != "a é 😀 needle" || from != 7 || to != 13 {
		t.Errorf("short: %q %d %d", text, from, to) // 😀 is two UTF-16 units
	}
	long := strings.Repeat("x", 500)
	// match near the start
	text, from, to = CutLine("needle"+long, 0, 6, 200)
	if len([]rune(text)) != 200 || from != 0 || to != 6 || text[:6] != "needle" {
		t.Errorf("start: len %d %d %d", len([]rune(text)), from, to)
	}
	// match near the end
	text, from, to = CutLine(long+"needle", 500, 506, 200)
	if len([]rune(text)) != 200 || to != 200 || from != 194 || text[from:to] != "needle" {
		t.Errorf("end: len %d %d %d", len([]rune(text)), from, to)
	}
	// match in the middle, UTF-8 around it
	mid := strings.Repeat("é", 300) + "needle" + strings.Repeat("ü", 300)
	start := len(strings.Repeat("é", 300))
	text, from, to = CutLine(mid, start, start+6, 200)
	r := []rune(text)
	if len(r) != 200 || string(r[from:to]) != "needle" {
		t.Errorf("middle: len %d %d %d %q", len(r), from, to, text)
	}
	if !strings.HasPrefix(text, "é") || !strings.HasSuffix(text, "ü") {
		t.Errorf("both sides kept: %q", text)
	}
}
