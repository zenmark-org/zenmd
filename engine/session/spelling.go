package session

// Which languages a page is spell checked in (engine/spelling-languages): the page's lang, the folder's and the global
// spelling.languages; and the one Problems row about Romanian written with cedillas.

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/lint"
	"github.com/zenmark-org/zenmd/engine/spelling"
)

// languageLinter is a TextLinter that takes the languages (*lint.Linter does). One without it checks as before.
type languageLinter interface {
	LintLanguages(ctx context.Context, root, path string, content []byte, langs lint.Languages) ([]lint.Alert, error)
}

// pageLanguages is the languages to check a page in. missing is the first of them that is not installed: then nothing
// is to be checked.
func pageLanguages(cfg *config.Config, store spelling.Store, frontmatter map[string]any) (ids []string, missing string) {
	ids = cfg.SpellingLanguages(frontmatter)
	if len(ids) == 0 {
		return ids, ""
	}
	for _, id := range ids {
		if _, ok := store.Installed(id); !ok {
			return nil, id
		}
	}
	// A page that chooses its language keeps the word lists that are on: they count whatever the language.
	if config.PageLanguage(frontmatter) != "" {
		for _, id := range cfg.SpellingLanguages(nil) {
			if l, ok := store.Installed(id); ok && l.WordList && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids, ""
}

// cedillaCheck is the one Problems row of a Romanian page written with ş or ţ. It is not a spelling check: the words
// are not marked.
const cedillaCheck = "Zenmark.Letters"

// cedillaRow is the row for the first cedilla letter of the page, outside its frontmatter and code, or false.
func cedillaRow(src []byte) (lint.Alert, bool) {
	_, body, _ := config.SplitFrontmatter(src)
	n := 1 + bytes.Count(src[:len(src)-len(body)], []byte("\n"))
	fence := "" // the marks that opened the fenced block we are in
	for i, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimLeft(line, " \t>")
		marks := trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, "`~"))]
		switch {
		case fence != "":
			if strings.HasPrefix(marks, fence) && strings.TrimSpace(trimmed[len(marks):]) == "" {
				fence = ""
			}
			continue
		case len(marks) >= 3 && (strings.Count(marks, "`") == len(marks) && !strings.Contains(trimmed[len(marks):], "`") ||
			strings.Count(marks, "~") == len(marks)):
			fence = marks
			continue
		}
		if col := cedillaColumn(line); col > 0 {
			r, _ := utf8.DecodeRuneInString(string([]rune(line)[col-1:]))
			return lint.Alert{Line: n + i, Col: col, EndCol: col, Severity: "suggestion", Check: cedillaCheck, Match: string(r),
				Message: "This page writes ş or ţ with a cedilla. Romanian uses ș and ț, with a comma below."}, true
		}
	}
	return lint.Alert{}, false
}

// cedillaColumn is the 1-based rune column of the first cedilla letter outside inline code, or 0.
func cedillaColumn(line string) int {
	r := []rune(line)
	run := func(i int) int { // how many backticks start at i
		n := 0
		for i+n < len(r) && r[i+n] == '`' {
			n++
		}
		return n
	}
	for i := 0; i < len(r); i++ {
		switch r[i] {
		case 'ş', 'ţ', 'Ş', 'Ţ':
			return i + 1
		case '`':
			open := run(i)
			next := i + open // never closed: the marks are text, not code
			for j := next; j < len(r); j += max(run(j), 1) {
				if run(j) == open {
					next = j + open
					break
				}
			}
			i = next - 1
		}
	}
	return 0
}
