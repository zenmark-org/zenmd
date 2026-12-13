package plugins

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Span is one directive found in markdown source. Start and End are byte
// offsets (End exclusive) into the scanned input.
//
// For a container, the span runs from the start of the opening `:::name` line
// to the end of the closing `:::` line (line terminator excluded) and Body is
// the raw markdown between those two lines. For an inline directive the span
// covers `:name[text]{attrs}` and Body is the text. Attrs is never nil.
type Span struct {
	Start, End int
	Name, Body string
	Attrs      map[string]string
}

// ParseAttrs parses an attribute list including its braces:
// `{key=value key2="two words" flag}`. A bare flag is "true". Keys match
// [A-Za-z][A-Za-z0-9_-]*; unquoted values run to the next whitespace and may
// not contain quotes or braces; quoted values support \" and \\. A repeated
// key keeps its last value. Malformed input returns an error and callers
// treat the text as literal.
func ParseAttrs(s string) (map[string]string, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, errors.New("plugins: attributes must be enclosed in { }")
	}
	s = s[1 : len(s)-1]
	out := map[string]string{}
	i := 0
	for {
		for i < len(s) && isSpace(s[i]) {
			i++
		}
		if i == len(s) {
			return out, nil
		}
		start := i
		for i < len(s) && isKeyByte(s[i], i == start) {
			i++
		}
		key := s[start:i]
		if key == "" {
			return nil, fmt.Errorf("plugins: invalid attribute name at %q", s[start:])
		}
		if i == len(s) || isSpace(s[i]) {
			out[key] = "true"
			continue
		}
		if s[i] != '=' {
			return nil, fmt.Errorf("plugins: invalid attribute name at %q", s[start:])
		}
		i++
		if i < len(s) && s[i] == '"' {
			i++
			var b strings.Builder
			closed := false
			for i < len(s) {
				c := s[i]
				if c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\') {
					b.WriteByte(s[i+1])
					i += 2
					continue
				}
				i++
				if c == '"' {
					closed = true
					break
				}
				b.WriteByte(c)
			}
			if !closed {
				return nil, fmt.Errorf("plugins: unterminated quote in attribute %q", key)
			}
			if i < len(s) && !isSpace(s[i]) {
				return nil, fmt.Errorf("plugins: unexpected text after attribute %q", key)
			}
			out[key] = b.String()
			continue
		}
		start = i
		for i < len(s) && !isSpace(s[i]) {
			if c := s[i]; c == '"' || c == '{' || c == '}' {
				return nil, fmt.Errorf("plugins: invalid character %q in attribute %q", c, key)
			}
			i++
		}
		if i == start {
			return nil, fmt.Errorf("plugins: attribute %q has no value", key)
		}
		out[key] = s[start:i]
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func isKeyByte(c byte, first bool) bool {
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
		return true
	}
	return !first && (c >= '0' && c <= '9' || c == '_' || c == '-')
}

// scanName returns the end of the directive name ([a-z][a-z0-9-]*) starting
// at b[i], or i when there is none.
func scanName(b []byte, i int) int {
	if i >= len(b) || b[i] < 'a' || b[i] > 'z' {
		return i
	}
	j := i + 1
	for j < len(b) && (b[j] >= 'a' && b[j] <= 'z' || b[j] >= '0' && b[j] <= '9' || b[j] == '-') {
		j++
	}
	return j
}

// attrsEnd returns the index just past the `}` closing the attribute list
// that opens at b[i] == '{', honouring quoted values, or -1.
func attrsEnd(b []byte, i int) int {
	quoted := false
	for j := i + 1; j < len(b); j++ {
		switch c := b[j]; {
		case quoted && c == '\\':
			j++
		case c == '"':
			quoted = !quoted
		case !quoted && c == '}':
			return j + 1
		case c == '\n':
			return -1
		}
	}
	return -1
}

// ScanContainers finds `:::name{attrs}` … `:::` container blocks in src.
//
// The opening fence is alone on its line with the optional attributes; the
// closing fence is `:::` alone on a line (trailing spaces allowed). Both may be
// indented as any markdown block: up to three spaces, counted from the text of
// the list item or the container they are in, so deeper lines stay indented
// code. Body loses the opening fence's indent. Containers nest by matching
// depth and every closed container is returned, nested ones included, ordered
// by Start (an outer container comes before the containers in its Body).
// Unclosed containers (a list item's end ends the search), openers with
// malformed attributes or on the line of a list marker, and anything inside a
// fenced code block are not containers.
func ScanContainers(src []byte) []Span {
	type open struct {
		start, bodyStart int
		indent           int  // columns before the opening fence
		items            int  // list items around it
		text             bool // opened on a list marker's line: pairs with its closer, stays text
		name             string
		attrs            map[string]string
	}
	var (
		out       []Span
		stack     []open
		items     []int // the text column of each open list item
		fenceChar byte  // non-zero while inside a fenced code block
		fenceLen  int
		fenceBase int
	)
	// base is the column that a block's indent is counted from.
	base := func() int {
		b := 0
		if len(items) > 0 {
			b = items[len(items)-1]
		}
		if len(stack) > 0 {
			b = max(b, stack[len(stack)-1].indent)
		}
		return b
	}
	for pos := 0; pos < len(src); {
		lineStart := pos
		next := len(src)
		if nl := bytes.IndexByte(src[pos:], '\n'); nl >= 0 {
			next = pos + nl + 1
		}
		pos = next
		line := bytes.TrimRight(src[lineStart:next], " \t\r\n")
		lineEnd := lineStart + len(bytes.TrimRight(src[lineStart:next], "\r\n"))
		if len(line) == 0 {
			continue
		}
		col, n := indentOf(line, 0)
		line = line[n:]

		if fenceChar != 0 {
			if c, n, rest := codeFence(line); col-fenceBase <= 3 && c == fenceChar && n >= fenceLen && len(rest) == 0 {
				fenceChar = 0
			}
			continue
		}

		// A line left of an item's text ends the item and what is open in it.
		for len(items) > 0 && col < items[len(items)-1] {
			items = items[:len(items)-1]
		}
		for len(stack) > 0 && stack[len(stack)-1].items > len(items) {
			stack = stack[:len(stack)-1]
		}
		if col-base() > 3 {
			continue // indented code, or the rest of a paragraph
		}
		marked := false
		for !isRule(line) {
			w := listMarker(line)
			if w == 0 {
				break
			}
			marked = true
			rest := line[w:]
			spaces, n := indentOf(rest, col+w)
			if len(rest) == 0 || spaces > 4 { // an empty item, or one that starts with indented code
				items = append(items, col+w+1)
				line = nil
				break
			}
			col += w + spaces
			items = append(items, col)
			line = rest[n:]
		}

		if c, n, rest := codeFence(line); n > 0 {
			// a backtick fence may not have backticks in its info string
			if c != '`' || bytes.IndexByte(rest, '`') < 0 {
				fenceChar, fenceLen, fenceBase = c, n, base()
			}
			continue
		}
		if !bytes.HasPrefix(line, []byte(":::")) {
			continue
		}

		if len(line) == 3 {
			if len(stack) == 0 || marked {
				continue // stray closer
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			items = items[:min(len(items), o.items)]
			if !o.text {
				out = append(out, Span{
					Start: o.start, End: lineEnd,
					Name: o.name, Body: Dedent(string(src[o.bodyStart:lineStart]), o.indent),
					Attrs: o.attrs,
				})
			}
			continue
		}

		nameEnd := scanName(line, 3)
		if nameEnd == 3 {
			continue
		}
		attrs := map[string]string{}
		if rest := bytes.TrimLeft(line[nameEnd:], " \t"); len(rest) > 0 {
			if rest[0] != '{' || attrsEnd(rest, 0) != len(rest) {
				continue
			}
			parsed, err := ParseAttrs(string(rest))
			if err != nil {
				continue
			}
			attrs = parsed
		}
		stack = append(stack, open{
			start: lineStart, bodyStart: next, indent: col, items: len(items), text: marked,
			name: string(line[3:nameEnd]), attrs: attrs,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// indentOf returns the columns and the bytes of the spaces and tabs b starts
// with, for text that starts at column col (a tab goes to the next multiple of 4).
func indentOf(b []byte, col int) (cols, n int) {
	at := col
	for n < len(b) && (b[n] == ' ' || b[n] == '\t') {
		if b[n] == '\t' {
			at += 4 - at%4
		} else {
			at++
		}
		n++
	}
	return at - col, n
}

// listMarker returns the length of the list marker line starts with (`-`,
// `*`, `+`, `1.` or `1)`, then a space, a tab or nothing), or 0.
func listMarker(line []byte) int {
	i := 0
	for i < len(line) && i < 9 && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i >= len(line) {
		return 0
	}
	switch c := line[i]; {
	case i == 0 && (c == '-' || c == '*' || c == '+'), i > 0 && (c == '.' || c == ')'):
		i++
	default:
		return 0
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return 0
	}
	return i
}

// isRule reports whether line is a thematic break such as `- - -`, which
// starts like a list item.
func isRule(line []byte) bool {
	if len(line) == 0 || (line[0] != '-' && line[0] != '*') {
		return false
	}
	n := 0
	for _, c := range line {
		switch c {
		case line[0]:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

// Dedent removes up to cols columns of indentation from each line of s.
func Dedent(s string, cols int) string {
	if cols <= 0 || s == "" {
		return s
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(s, "\n") {
		at, i := 0, 0
		for i < len(line) && at < cols && (line[i] == ' ' || line[i] == '\t') {
			if line[i] == '\t' {
				at += 4 - at%4
			} else {
				at++
			}
			i++
		}
		if at > cols { // a tab reaches past the indent
			b.WriteString(strings.Repeat(" ", at-cols))
		}
		b.WriteString(line[i:])
	}
	return b.String()
}

// LineIndent returns the spaces and tabs that start the line of src at off, and
// how many columns they take.
func LineIndent(src []byte, off int) (indent string, cols int) {
	start := bytes.LastIndexByte(src[:off], '\n') + 1
	cols, n := indentOf(src[start:], 0)
	return string(src[start : start+n]), cols
}

// codeFence reports whether line (right-trimmed) starts a code fence: up to
// three spaces, then at least three backticks or tildes. It returns the fence
// character, its length and the text after it; n is 0 when it is no fence.
func codeFence(line []byte) (c byte, n int, rest []byte) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, nil
	}
	c = line[i]
	j := i
	for j < len(line) && line[j] == c {
		j++
	}
	if j-i < 3 {
		return 0, 0, nil
	}
	return c, j - i, bytes.TrimSpace(line[j:])
}

// ScanInlines finds inline directives `:name[text]{attrs}` (attrs optional)
// in one line of markdown. A directive is reported only when known(name) is
// true, it is not inside a code span, and its colon is not escaped (`\:`) or
// preceded by a letter, digit or another colon — so prose such as
// `note: text` or `10:30[am]` is never affected. Text may contain balanced
// brackets, or `\[` / `\]`. A directive with malformed attributes is left as
// literal text.
func ScanInlines(line []byte, known func(string) bool) []Span {
	var out []Span
	if known == nil {
		return out
	}
	for i := 0; i < len(line); {
		switch line[i] {
		case '\\':
			i += 2
			continue
		case '`':
			n := 1
			for i+n < len(line) && line[i+n] == '`' {
				n++
			}
			i = codeSpanEnd(line, i, n)
			continue
		case ':':
			if i > 0 && (isAlnum(line[i-1]) || line[i-1] == ':') {
				break
			}
			if sp, ok := inlineAt(line, i, known); ok {
				out = append(out, sp)
				i = sp.End
				continue
			}
		}
		i++
	}
	return out
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// codeSpanEnd returns the index after the code span opened by the run of n
// backticks at line[i], or after the run itself when no equal run closes it.
func codeSpanEnd(line []byte, i, n int) int {
	for j := i + n; j < len(line); {
		if line[j] != '`' {
			j++
			continue
		}
		m := 1
		for j+m < len(line) && line[j+m] == '`' {
			m++
		}
		if m == n {
			return j + m
		}
		j += m
	}
	return i + n
}

// inlineAt parses a directive whose colon is at line[i].
func inlineAt(line []byte, i int, known func(string) bool) (Span, bool) {
	nameEnd := scanName(line, i+1)
	if nameEnd == i+1 || nameEnd >= len(line) || line[nameEnd] != '[' {
		return Span{}, false
	}
	name := string(line[i+1 : nameEnd])
	if !known(name) {
		return Span{}, false
	}
	var text []byte
	end := -1
	depth := 1
scan:
	for j := nameEnd + 1; j < len(line); j++ {
		c := line[j]
		switch {
		case c == '\\' && j+1 < len(line) && (line[j+1] == '[' || line[j+1] == ']'):
			j++
			c = line[j]
		case c == '[':
			depth++
		case c == ']':
			depth--
			if depth == 0 {
				end = j + 1
				break scan
			}
		}
		text = append(text, c)
	}
	if end < 0 {
		return Span{}, false
	}
	attrs := map[string]string{}
	if end < len(line) && line[end] == '{' {
		ae := attrsEnd(line, end)
		if ae < 0 {
			return Span{}, false
		}
		parsed, err := ParseAttrs(string(line[end:ae]))
		if err != nil {
			return Span{}, false
		}
		attrs, end = parsed, ae
	}
	return Span{Start: i, End: end, Name: name, Body: string(text), Attrs: attrs}, true
}
