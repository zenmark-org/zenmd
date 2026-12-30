package bom

import (
	"fmt"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// block is a parts list of a page: the line it starts on and its options.
type block struct {
	line  int
	attrs map[string]string
}

// CheckPage reports what is wrong with the parts files the page's blocks show,
// each file once, on the line of its first block.
func (plugin) CheckPage(ctx plugins.Context, _ map[string]any, src []byte) []plugins.Problem {
	var out []plugins.Problem
	seen := map[string]bool{}
	for _, b := range blocks(src) {
		add := func(sev, format string, args ...any) {
			out = append(out, plugins.Problem{Line: b.line, Severity: sev, Message: fmt.Sprintf(format, args...)})
		}
		s, err := load(ctx, b.attrs)
		key := s.rel + "\x00" + b.attrs["images"] + "\x00" + b.attrs["pages"]
		if err != nil {
			key += err.Error()
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		switch {
		case err != nil:
			add("error", "%s", err)
			continue
		case s.missing:
			add("error", "the parts file %s is missing", s.rel)
			continue
		}
		for _, p := range s.problems {
			add(p.Severity, "%s:%d: %s", s.rel, p.Line, p.Message)
		}
		f := newFinder(ctx, b.attrs, s.rel)
		if f.root == "" {
			continue
		}
		for _, p := range s.list.Parts {
			if _, broken := f.picture(p); broken {
				add("warning", "%s:%d: the image of %q is not a picture in the folder", s.rel, p.Line, p.ID)
			}
			if _, broken := f.page(p); broken {
				add("warning", "%s:%d: the page of %q is not in the folder", s.rel, p.Line, p.ID)
			}
		}
	}
	return out
}

// blocks finds the :::bom blocks of a page, in the zen and MyST forms, outside
// other code.
func blocks(src []byte) []block {
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	var out []block
	for i := 0; i < len(lines); i++ {
		ch, n, info, ok := opener(lines[i])
		if !ok {
			continue
		}
		attrs, is := bomAttrs(info)
		if ch == ':' && !is {
			continue // another container: it may hold a list
		}
		b := block{line: i + 1, attrs: attrs}
		options := true // MyST's :key: value lines come first
		for i++; i < len(lines) && !closes(lines[i], ch, n); i++ {
			key, val, found := strings.Cut(strings.TrimPrefix(strings.TrimSpace(lines[i]), ":"), ":")
			options = options && found && strings.HasPrefix(strings.TrimSpace(lines[i]), ":")
			if options && is {
				b.attrs[key] = strings.TrimSpace(val)
			}
		}
		if is {
			out = append(out, b)
		}
	}
	return out
}

// opener reads a fence or container opening line: its character (` ~ or :),
// length and info string.
func opener(line string) (ch byte, n int, info string, ok bool) {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || s == "" || !strings.ContainsRune("`~:", rune(s[0])) {
		return
	}
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return s[0], n, strings.TrimSpace(s[n:]), n >= 3
}

func closes(line string, ch byte, n int) bool {
	s := strings.TrimSpace(line)
	return len(s) >= n && strings.Trim(s, string(ch)) == ""
}

// bomAttrs reports whether info names the bom block, "bom" or "{bom}", and
// gives its attributes.
func bomAttrs(info string) (map[string]string, bool) {
	rest, ok := strings.CutPrefix(info, "{bom}")
	if !ok {
		rest, ok = strings.CutPrefix(info, "bom")
		if !ok || rest != "" && !strings.ContainsRune(" \t{", rune(rest[0])) {
			return nil, false
		}
	}
	attrs := map[string]string{}
	if a, err := plugins.ParseAttrs(strings.TrimSpace(rest)); err == nil {
		attrs = a
	}
	return attrs, true
}
