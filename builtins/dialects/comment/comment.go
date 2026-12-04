// Package comment is the HTML comment dialect: any plugin block can be written
// as a comment, `<!-- name words -->` or a multi-line `<!-- name` … `-->`, so
// it draws in Zenmark and stays hidden in every other markdown viewer. It only
// finds the syntax; engine/render turns spans into the same plugin blocks as
// a `:::` container (specs/engine/comment-dialect).
package comment

import (
	"bytes"
	"io/fs"
	"regexp"

	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

type dialect struct{}

var _ dialects.KnownScanner = dialect{}

// New returns the comment dialect.
func New() dialects.Dialect { return dialect{} }

func (dialect) ID() string   { return "comment" }
func (dialect) Name() string { return "HTML comments" }
func (dialect) Summary() string {
	return "Write plugin blocks as HTML comments (<!-- note Title -->), hidden in other viewers."
}

// Scan returns nil: the dialect needs the block names, see ScanKnown.
func (dialect) Scan([]byte) []dialects.Span { return nil }

// Detect is false: no file tells a folder was written for this dialect.
func (dialect) Detect(fs.FS) bool { return false }

var keyRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

const notAlone = "comment: a block must end with --> on its own line"

// cutLine returns the line at pos without its line ending, and the next start.
func cutLine(src []byte, pos int) (text []byte, next int) {
	next = len(src)
	if nl := bytes.IndexByte(src[pos:], '\n'); nl >= 0 {
		next = pos + nl + 1
	}
	return bytes.TrimRight(src[pos:next], "\r\n"), next
}

// fence reports a code fence opening line: its character and length.
func fence(line []byte) (c byte, n int, rest []byte) {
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

// ScanKnown finds the comment blocks of src whose name known reports, outside
// code fences and indented code. It makes one pass over the lines.
func (dialect) ScanKnown(src []byte, known func(string) bool) []dialects.Span {
	var out []dialects.Span
	var fenceChar byte
	fenceLen := 0
	for pos := 0; pos < len(src); {
		ls := pos
		text, next := cutLine(src, pos)
		pos = next
		trimmed := bytes.TrimRight(text, " \t")
		if c, n, rest := fence(trimmed); n > 0 {
			if fenceChar == 0 {
				if c != '`' || bytes.IndexByte(rest, '`') < 0 {
					fenceChar, fenceLen = c, n
					continue
				}
			} else if c == fenceChar && n >= fenceLen && len(rest) == 0 {
				fenceChar = 0
				continue
			}
		}
		if fenceChar != 0 {
			continue
		}
		ind := 0
		for ind < len(text) && ind < 3 && text[ind] == ' ' {
			ind++
		}
		line := text[ind:]
		if !bytes.HasPrefix(line, []byte("<!--")) {
			continue
		}
		content := line[4:]
		if len(content) == 0 || (content[0] != ' ' && content[0] != '\t') {
			continue
		}
		if end := bytes.Index(content, []byte("-->")); end >= 0 {
			// one line: the comment must end the line
			if len(bytes.TrimRight(content[end+3:], " \t")) != 0 {
				continue
			}
			name, rest, ok := split(content[:end], known)
			if !ok {
				continue
			}
			if sp, ok := build(ls, ls+len(text), name, rest, nil); ok {
				out = append(out, sp)
			}
			continue
		}
		name, rest, ok := split(content, known)
		if !ok {
			continue
		}
		// several lines: to the first line holding -->
		bodyStart := next
		closed := false
		for j := next; j < len(src); {
			cs := j
			t, nx := cutLine(src, j)
			j = nx
			if bytes.Contains(t, []byte("-->")) {
				pos = nx
				if len(bytes.TrimSpace(t)) == 3 {
					end := cs + len(bytes.TrimRight(t, " \t"))
					if sp, ok := build(ls, end, name, rest, src[bodyStart:cs]); ok {
						out = append(out, sp)
					}
				} else {
					out = append(out, dialects.Span{
						Span:     plugins.Span{Start: ls, End: ls},
						Warnings: []string{notAlone},
					})
				}
				closed = true
				break
			}
		}
		if !closed {
			break // never closed: the rest is one comment, as CommonMark reads it
		}
	}
	return out
}

// split takes the name off the text after `<!--` (which starts with a space)
// and reports whether a plugin owns it.
func split(content []byte, known func(string) bool) (name string, rest []byte, ok bool) {
	b := bytes.TrimSpace(content)
	n := 0
	for n < len(b) && (b[n] >= 'a' && b[n] <= 'z' || n > 0 && (b[n] >= '0' && b[n] <= '9' || b[n] == '-')) {
		n++
	}
	if n == 0 || (n < len(b) && b[n] != ' ' && b[n] != '\t') {
		return "", nil, false
	}
	name = string(b[:n])
	if !known(name) {
		return "", nil, false
	}
	return name, bytes.TrimSpace(b[n:]), true
}

// build makes the span: braces are attributes, words the argument, and the
// body's leading `:key: value` lines are options (as MyST does).
func build(start, end int, name string, rest, body []byte) (dialects.Span, bool) {
	attrs := map[string]string{}
	arg := ""
	if len(rest) > 0 {
		if rest[0] == '{' {
			parsed, err := plugins.ParseAttrs(string(rest))
			if err != nil {
				return dialects.Span{}, false
			}
			attrs = parsed
		} else {
			arg = string(rest)
		}
	}
	var warns []string
	for len(body) > 0 {
		text, nx := cutLine(body, 0)
		key, val, isOpt := option(text)
		if !isOpt {
			break
		}
		if keyRE.MatchString(key) {
			if val == "" {
				val = "true"
			}
			attrs[key] = val
		} else {
			warns = append(warns, "comment: option :"+key+": is not a valid attribute name and was dropped")
		}
		body = body[nx:]
	}
	if arg != "" {
		if _, set := attrs["title"]; !set {
			attrs["title"] = arg
		}
		attrs["arg"] = arg
	}
	return dialects.Span{
		Span:     plugins.Span{Start: start, End: end, Name: name, Body: string(body), Attrs: attrs},
		Warnings: warns,
	}, true
}

// option parses a `:key: value` line.
func option(line []byte) (key, val string, ok bool) {
	if len(line) < 3 || line[0] != ':' {
		return "", "", false
	}
	k := bytes.IndexByte(line[1:], ':')
	if k < 1 {
		return "", "", false
	}
	k++
	if bytes.ContainsAny(line[1:k], " \t") {
		return "", "", false
	}
	if k+1 < len(line) && line[k+1] != ' ' && line[k+1] != '\t' {
		return "", "", false
	}
	return string(line[1:k]), string(bytes.TrimSpace(line[k+1:])), true
}
