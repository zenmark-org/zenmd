package plugins

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxPages is the most pages Context.Pages returns.
const MaxPages = 5000

// MaxGlob is the longest glob, in characters, that Context.Pages accepts.
const MaxGlob = 200

// ValidGlob reports whether glob may be given to Context.Pages: at most MaxGlob
// characters, valid UTF-8 and no control characters.
func ValidGlob(glob string) bool {
	if !utf8.ValidString(glob) || utf8.RuneCountInString(glob) > MaxGlob {
		return false
	}
	return strings.IndexFunc(glob, unicode.IsControl) < 0
}

// IsBuiltin reports whether p is a plugin of the build itself. External and
// script plugins are not: they declare their hooks (HasHook) or say they run a
// program (External), and Context.Pages is never given to them.
func IsBuiltin(p Plugin) bool {
	if e, ok := p.(interface{ External() bool }); ok && e.External() {
		return false
	}
	_, declared := p.(hasHook)
	return !declared
}

// MatchGlob reports whether the workspace path matches glob. "*" and "?" match
// within one folder, a whole segment "**" matches any number of folders
// (none included), and "" matches every path. A leading "/" is stripped, a ".."
// segment matches nothing, and case counts. It matches segment by segment
// and takes time proportional to the segments of both, so no pattern is slow.
func MatchGlob(glob, path string) bool {
	glob = strings.TrimLeft(glob, "/")
	if glob == "" {
		return true
	}
	if path == "" {
		return false
	}
	var gs []string
	for _, g := range strings.Split(glob, "/") {
		switch g {
		case "":
		case "..":
			return false
		default:
			gs = append(gs, g)
		}
	}
	if len(gs) == 0 {
		return true
	}
	ps := strings.Split(path, "/")
	// m[i][j]: gs[i:] matches ps[j:]
	m := make([][]bool, len(gs)+1)
	for i := range m {
		m[i] = make([]bool, len(ps)+1)
	}
	m[len(gs)][len(ps)] = true
	for i := len(gs) - 1; i >= 0; i-- {
		for j := len(ps); j >= 0; j-- {
			if gs[i] == "**" {
				m[i][j] = m[i+1][j] || (j < len(ps) && m[i][j+1])
			} else {
				m[i][j] = j < len(ps) && m[i+1][j+1] && matchSegment([]rune(gs[i]), []rune(ps[j]))
			}
		}
	}
	return m[0][0]
}

// matchSegment matches one path segment against a pattern with "*" (any run of
// characters) and "?" (one character).
func matchSegment(pat, s []rune) bool {
	p, i, star, mark := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case p < len(pat) && pat[p] == '*':
			star, mark = p, i
			p++
		case p < len(pat) && (pat[p] == '?' || pat[p] == s[i]):
			p++
			i++
		case star >= 0:
			p = star + 1
			mark++
			i = mark
		default:
			return false
		}
	}
	for p < len(pat) && pat[p] == '*' {
		p++
	}
	return p == len(pat)
}
