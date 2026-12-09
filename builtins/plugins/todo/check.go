package todo

import (
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

const maxMessage = 80

// CheckPage reports one suggestion for each todo block of the page: the zen
// and MyST forms, in a fence or in colons, outside other code.
func (plugin) CheckPage(_ plugins.Context, _ map[string]any, src []byte) []plugins.Problem {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	var out []plugins.Problem
	for i := 0; i < len(lines); i++ {
		ch, n, info, ok := opener(lines[i])
		if !ok {
			continue
		}
		todo := isTodo(info)
		if ch == ':' && !todo {
			continue // another container: its body may hold a todo, so keep scanning
		}
		start := i
		var body []string
		i++
		for ; i < len(lines); i++ {
			if closes(lines[i], ch, n) {
				break
			}
			body = append(body, lines[i])
		}
		if !todo {
			continue
		}
		out = append(out, plugins.Problem{Line: start + 1, Severity: "suggestion", Message: message(body)})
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
	if c == '`' && strings.Contains(info, "`") {
		return
	}
	return c, n, info, true
}

func closes(line string, ch byte, n int) bool {
	s := strings.TrimSpace(line)
	if len(s) < n {
		return false
	}
	return strings.Trim(s, string(ch)) == "" && len(s) >= n
}

// isTodo says whether the info string names the todo block: "todo" or "{todo}".
func isTodo(info string) bool {
	f := strings.Fields(info)
	if len(f) == 0 {
		return false
	}
	name := f[0]
	if i := strings.IndexByte(name, '{'); i >= 0 && !strings.HasPrefix(name, "{") {
		name = name[:i] // todo{...}: attributes
	}
	return name == "todo" || name == "{todo}"
}

// message is "todo: " and the first line of text, not counting MyST option lines.
func message(body []string) string {
	for _, l := range body {
		t := strings.TrimSpace(l)
		if t == "" || isOption(t) {
			continue
		}
		r := []rune(t)
		if len(r) > maxMessage {
			t = strings.TrimSpace(string(r[:maxMessage-3])) + "..."
		}
		return "todo: " + t
	}
	return "todo"
}

func isOption(t string) bool {
	if len(t) < 3 || t[0] != ':' {
		return false
	}
	i := strings.IndexByte(t[1:], ':')
	return i > 0 && !strings.ContainsAny(t[1:i+1], " \t")
}
