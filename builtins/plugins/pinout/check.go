package pinout

import (
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// CheckPage reports what is wrong with the pinouts of a page: a duplicate pin
// number, an unknown side or kind, a table without a Pin or Name column and a
// src that cannot be read.
func (plugin) CheckPage(ctx plugins.Context, _ map[string]any, src []byte) []plugins.Problem {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	var out []plugins.Problem
	for i := 0; i < len(lines); i++ {
		ch, n, info, ok := opener(lines[i])
		if !ok {
			continue
		}
		attrs, ours := pinoutInfo(info)
		if ch == ':' && !ours {
			continue // another container: a pinout may be inside it
		}
		start := i
		var body []string
		for i++; i < len(lines) && !closes(lines[i], ch, n); i++ {
			body = append(body, lines[i])
		}
		if !ours {
			continue // other code
		}
		skip := 0 // MyST's :key: value lines
		for ; skip < len(body); skip++ {
			t := strings.TrimSpace(body[skip])
			k, v, found := strings.Cut(strings.TrimPrefix(t, ":"), ":")
			if !strings.HasPrefix(t, ":") || !found || k == "" || strings.ContainsAny(k, " \t|") {
				break
			}
			if attrs[k] = strings.TrimSpace(v); attrs[k] == "" {
				attrs[k] = "true"
			}
		}
		_, probs, err := load(ctx, attrs, strings.Join(body[skip:], "\n"))
		if err != nil {
			out = append(out, warning(start+1, "%v", err))
			continue
		}
		for _, p := range probs {
			if p.Line > 0 {
				p.Line += start + 1 + skip
			} else {
				p.Line = start + 1
			}
			out = append(out, p)
		}
	}
	return out
}

// opener reads a fence or container opening line: its character (` ~ or :),
// length and info string.
func opener(line string) (ch byte, n int, info string, ok bool) {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || s == "" {
		return
	}
	c := s[0]
	if c != '`' && c != '~' && c != ':' {
		return
	}
	for n < len(s) && s[n] == c {
		n++
	}
	if n < 3 {
		return
	}
	info = strings.TrimSpace(s[n:])
	if info == "" && c == ':' || c == '`' && strings.Contains(info, "`") {
		return
	}
	return c, n, info, true
}

func closes(line string, ch byte, n int) bool {
	s := strings.TrimSpace(line)
	return len(s) >= n && strings.Trim(s, string(ch)) == ""
}

// pinoutInfo reports whether an info string names the block (pinout,
// pinout{...} or {pinout}) and returns its attributes.
func pinoutInfo(info string) (map[string]string, bool) {
	if rest, ok := strings.CutPrefix(info, "{pinout}"); ok {
		return map[string]string{"arg": strings.TrimSpace(rest)}, true
	}
	rest, ok := strings.CutPrefix(info, "pinout")
	if !ok || rest != "" && rest[0] != '{' && rest[0] != ' ' {
		return nil, false
	}
	if a, err := plugins.ParseAttrs(strings.TrimSpace(rest)); err == nil {
		return a, true
	}
	return map[string]string{}, true
}
