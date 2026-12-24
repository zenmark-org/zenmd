package pageimport

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Behaviour 18: Zenmark builds the page, not the agent. In the body, raw HTML is removed, links and pictures become
// plain text, and a block of a plugin the template does not list is shown as code. The rewriting is checked at the end
// with the parser that renders pages: a body that still has any of these is shown as code as a whole.

// allowed is what the template's plugins add.
type allowed struct{ blocks, inlines []string }

var (
	commentRE = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
	scriptRE  = regexp.MustCompile(`(?is)<(script|style|iframe|object|svg)\b[^>]*>.*?(</(script|style|iframe|object|svg)\s*>|$)`)
	tagRE     = regexp.MustCompile(`^(</?[A-Za-z][A-Za-z0-9-]*(\s+[^\s"'=<>` + "`" + `/]+(\s*=\s*("[^"]*"|'[^']*'|[^\s"'=<>` + "`" + `]+))?|\s*/)*\s*>|<![^>]*>|<\?[^>]*>)`)
	autoRE    = regexp.MustCompile(`^<([A-Za-z][A-Za-z0-9+.-]{1,31}:[^\s<>]*|[^\s<>@]+@[^\s<>@]+)>`)
	fenceRE   = regexp.MustCompile("^((?:[ \t]*(?:>[ \t]*|[-*+][ \t]+|[0-9]{1,9}[.)][ \t]+))*[ \t]*)(`{3,}|~{3,})(.*)$")
	boxRE     = regexp.MustCompile(`^((?:[ \t]*(?:>[ \t]*|[-*+][ \t]+|[0-9]{1,9}[.)][ \t]+))*[ \t]*)(:{3,})[ \t]*(\{?[A-Za-z][A-Za-z0-9_-]*\}?)?(.*)$`)
	refDefRE  = regexp.MustCompile(`^[ \t>]*(?:[-*+][ \t]+)?\[[^\]^][^\]]*\]:`)
	taskRE    = regexp.MustCompile(`^[ \t>]*(?:[-*+]|[0-9]{1,9}[.)])[ \t]+\[[ xX]\](?:[ \t]|$)`)
	roleRE    = regexp.MustCompile("^\\{[A-Za-z][A-Za-z0-9_:-]*\\}`")
	inlineRE  = regexp.MustCompile(`^:[a-z][a-z0-9-]*\[`)
	urlRE     = regexp.MustCompile(`(?i)^(https?|ftp|mailto|xmpp|file|javascript|data):`)
)

func sanitise(body string, a allowed) string {
	out := rewrite(body, a)
	if clean(out, a) {
		return out
	}
	// Something that spans lines: escape what is left that could start it.
	if strict := openRE.ReplaceAllString(out, `$1\$2`); clean(strict, a) {
		return strict
	}
	return codeBlock(body)
}

var openRE = regexp.MustCompile(`(^|[^\\])([\[<])`)

// codeBlock is s as a fenced block, long enough that nothing in it closes it.
func codeBlock(s string) string {
	fence := strings.Repeat("`", max(3, longestRun(s, '`')+1))
	return fence + "\n" + strings.TrimRight(s, "\n") + "\n" + fence + "\n"
}

func longestRun(s string, c byte) int {
	best, n := 0, 0
	for i := range len(s) {
		if s[i] == c {
			n++
			best = max(best, n)
		} else {
			n = 0
		}
	}
	return best
}

func rewrite(body string, a allowed) string {
	lines := strings.Split(body, "\n")
	var out, plain []string
	flush := func() {
		if len(plain) == 0 {
			return
		}
		s := commentRE.ReplaceAllString(strings.Join(plain, "\n"), "")
		s = scriptRE.ReplaceAllString(s, "")
		for _, l := range strings.Split(s, "\n") {
			if refDefRE.MatchString(l) {
				continue
			}
			out = append(out, inline(l, a, true))
		}
		plain = plain[:0]
	}
	for i := 0; i < len(lines); i++ {
		if m := fenceRE.FindStringSubmatch(lines[i]); m != nil && !(m[2][0] == '`' && strings.Contains(m[3], "`")) {
			flush()
			info := strings.TrimSpace(m[3])
			if f := strings.Fields(info); len(f) == 0 || !slices.Contains(a.blocks, f[0]) {
				info = "" // plain code
			}
			out = append(out, m[1]+m[2]+info)
			for i++; i < len(lines); i++ {
				out = append(out, lines[i])
				t := strings.TrimLeft(lines[i], " \t>")
				if t = strings.TrimRight(t, " \t"); len(t) >= len(m[2]) && strings.Trim(t, m[2][:1]) == "" {
					break
				}
			}
			continue
		}
		if m := boxRE.FindStringSubmatch(lines[i]); m != nil && m[3] != "" && !slices.Contains(a.blocks, m[3]) {
			flush()
			end := closer(lines, i)
			block := lines[i : end+1]
			fence := strings.Repeat("`", max(3, longestRun(strings.Join(block, "\n"), '`')+1))
			prefix := m[1]
			if strings.TrimLeft(prefix, " \t>") != "" { // on a list marker's line
				prefix = ""
			}
			out = append(out, prefix+fence)
			out = append(out, block...)
			out = append(out, prefix+fence)
			i = end
			continue
		}
		plain = append(plain, lines[i])
	}
	flush()
	return strings.Join(out, "\n")
}

// closer is the line that ends the container opened at line i, or the last line.
func closer(lines []string, i int) int {
	depth := 0
	for j := i; j < len(lines); j++ {
		m := boxRE.FindStringSubmatch(lines[j])
		switch {
		case m == nil:
		case m[3] != "":
			depth++
		case strings.TrimSpace(m[4]) == "":
			if depth--; depth <= 0 {
				return j
			}
		}
	}
	return len(lines) - 1
}

// inline rewrites one line. With md the result is markdown: what could still start HTML or a link is escaped. Without
// it the result is plain text, for a frontmatter value.
func inline(line string, a allowed, md bool) string {
	var b strings.Builder
	esc := func(s string) {
		if md {
			b.WriteByte('\\')
		}
		b.WriteString(s)
	}
	task := -1
	if m := taskRE.FindStringIndex(line); md && m != nil {
		task = strings.IndexByte(line, '[')
	}
	for i := 0; i < len(line); {
		c := line[i]
		rest := line[i:]
		switch {
		case c == '\\' && i+1 < len(line):
			b.WriteString(line[i : i+2])
			i += 2
			continue
		case c == '`' && md:
			n := 1
			for i+n < len(line) && line[i+n] == '`' {
				n++
			}
			// A code span stays as it is, but only one that ends on this line and holds no cell border.
			if end := closingRun(line, i+n, n); end >= 0 && !strings.Contains(line[i:end], "|") {
				b.WriteString(line[i:end])
				i = end
				continue
			}
			for range n {
				esc("`")
			}
			i += n
			continue
		case c == '<':
			if m := autoRE.FindStringSubmatch(rest); m != nil {
				b.WriteString(inline(m[1], a, md))
				i += len(m[0])
				continue
			}
			if m := tagRE.FindString(rest); m != "" {
				i += len(m)
				continue
			}
			if i+1 >= len(line) || strings.IndexByte(" =0123456789", line[i+1]) >= 0 {
				b.WriteByte('<')
			} else {
				esc("<")
			}
			i++
			continue
		case c == '!' && strings.HasPrefix(rest, "!["):
			if label, n, ok := link(rest[1:]); ok {
				b.WriteString(inline(label, a, md))
				i += 1 + n
				continue
			}
		case c == '[' && i != task:
			if label, n, ok := link(rest); ok {
				b.WriteString(inline(label, a, md))
				i += n
				continue
			}
			if strings.HasPrefix(rest, "[!") { // an alert: > [!NOTE]
				esc("[")
				i++
				continue
			}
		case c == ':' && inlineRE.MatchString(rest) && (i == 0 || !isWord(line[i-1]) && line[i-1] != ':'):
			name := rest[1:strings.IndexByte(rest, '[')]
			if !slices.Contains(a.inlines, name) {
				open := strings.IndexByte(rest, '[')
				if end := matching(rest, open, '[', ']'); end >= 0 {
					b.WriteString(inline(rest[open+1:end], a, md))
					i += end + 1
					if i < len(line) && line[i] == '{' {
						if j := strings.IndexByte(line[i:], '}'); j >= 0 {
							i += j + 1
						}
					}
					continue
				}
			}
		case c == '{' && roleRE.MatchString(rest):
			i += strings.IndexByte(rest, '}') + 1
			continue
		case md && c == '@' && i > 0 && isWord(line[i-1]):
			esc("@")
			i++
			continue
		case md && urlRE.MatchString(rest) && (i == 0 || !isWord(line[i-1])):
			colon := strings.IndexByte(rest, ':')
			b.WriteString(rest[:colon])
			if colon+1 < len(rest) && rest[colon+1] != ' ' {
				esc(":")
			} else {
				b.WriteByte(':')
			}
			i += colon + 1
			continue
		case md && (strings.HasPrefix(rest, "www.") || strings.HasPrefix(rest, "WWW.")):
			b.WriteString(rest[:3])
			esc(".")
			i += 4
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// closingRun is the index after the run of exactly n backticks that closes a code span opened before from, or -1.
func closingRun(line string, from, n int) int {
	for j := from; j < len(line); {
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
	return -1
}

// matching is the index of the bracket that closes the one at s[open], or -1.
func matching(s string, open int, o, c byte) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case o:
			depth++
		case c:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

// link reads [label](target) or [label][ref] at the start of s: its label and its length.
func link(s string) (label string, n int, ok bool) {
	end := matching(s, 0, '[', ']')
	if end < 0 || end+1 >= len(s) {
		return "", 0, false
	}
	var close int
	switch s[end+1] {
	case '(':
		close = matching(s, end+1, '(', ')')
	case '[':
		close = matching(s, end+1, '[', ']')
	default:
		return "", 0, false
	}
	if close < 0 {
		return "", 0, false
	}
	return s[1:end], close + 1, true
}

// plainText is a value of the agent's as plain text: one line, no HTML, links and pictures as their words.
func plainText(s string) string {
	s = scriptRE.ReplaceAllString(commentRE.ReplaceAllString(s, ""), "")
	return oneLine(inline(oneLine(s, 2000), allowed{}, false), 500)
}

var parserMD = goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))

// clean reports whether body, and each container's content on its own as it is rendered, holds no HTML, link,
// picture or block that is not allowed.
func clean(body string, a allowed) bool {
	parts := []string{body}
	for _, sp := range plugins.ScanContainers([]byte(body)) {
		if !slices.Contains(a.blocks, sp.Name) {
			return false
		}
		parts = append(parts, sp.Body)
	}
	for _, p := range parts {
		src := []byte(p)
		ok := true
		_ = ast.Walk(parserMD.Parser().Parse(text.NewReader(src)), func(n ast.Node, enter bool) (ast.WalkStatus, error) {
			switch v := n.(type) {
			case *ast.RawHTML, *ast.HTMLBlock, *ast.Link, *ast.Image, *ast.AutoLink:
				ok = false
				return ast.WalkStop, nil
			case *ast.FencedCodeBlock:
				if lang := string(v.Language(src)); lang != "" && !slices.Contains(a.blocks, lang) {
					ok = false
					return ast.WalkStop, nil
				}
			}
			return ast.WalkContinue, nil
		})
		if !ok {
			return false
		}
	}
	return true
}
