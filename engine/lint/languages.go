package lint

// Languages besides English (engine/spelling). Vale's own Vale.Spelling is switched off and one rule of ours,
// Zenmark.Spelling, checks against the word lists of the store, with English added when it is on. The setup is
// written to a private temporary folder, never to the workspace.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Languages is what a page is checked in: the ids (which may hold "en") and the folder of the store that has the
// files of the others. No ids: spelling is off, Vale's other checks stay.
type Languages struct {
	Dir string
	IDs []string
}

// spellingCheck is the rule of ours; its name ends in .Spelling, so the dictionary works on it.
const spellingCheck = "Zenmark.Spelling"

// languageFilters are the words the rule leaves alone. Vale's standard filter skips every word with a letter that
// is not ASCII, so these replace it: words with a digit or punctuation, words ending in capitals and CamelCase.
var languageFilters = []string{`[^\p{L}\p{M}'’_-]`, `\p{Lu}+$`, `\p{Lu}\p{Ll}+\p{Lu}+\w+`}

// HasOwnConfig reports whether the folder has its own .vale.ini; the languages do not apply to it.
func HasOwnConfig(root string) bool {
	fi, err := os.Stat(filepath.Join(root, ".vale.ini"))
	return err == nil && fi.Mode().IsRegular()
}

// LintLanguages is Lint with the spelling languages of the page. With only English, or with the folder's own
// .vale.ini, it is exactly Lint.
func (l *Linter) LintLanguages(ctx context.Context, root, path string, content []byte, langs Languages) ([]Alert, error) {
	return l.lint(ctx, root, path, content, func() (string, error) {
		if HasOwnConfig(root) || (len(langs.IDs) == 1 && langs.IDs[0] == "en") {
			return configFor(root)
		}
		return languagesConfigPath(langs)
	})
}

var languageCfgs struct {
	sync.Mutex
	paths map[string]string // setup text -> .vale.ini
}

// languagesConfigPath writes the setup for the languages once (again if something removed or changed it) and returns
// the path of its .vale.ini. StylesPath is relative to it, so the path needs no quoting.
func languagesConfigPath(langs Languages) (string, error) {
	ini := "MinAlertLevel = suggestion\n\n[*.{md,markdown}]\nBasedOnStyles = Vale\nVale.Spelling = NO\n"
	rule := ""
	if len(langs.IDs) > 0 {
		ini = "StylesPath = styles\n" + strings.Replace(ini, "BasedOnStyles = Vale\n", "BasedOnStyles = Vale, Zenmark\n", 1)
		var err error
		if rule, err = spellingRule(langs); err != nil {
			return "", err
		}
	}

	languageCfgs.Lock()
	defer languageCfgs.Unlock()
	key := ini + rule
	if p := languageCfgs.paths[key]; p != "" && same(p, ini) && (rule == "" || same(rulePath(p), rule)) {
		return p, nil
	}
	dir, err := os.MkdirTemp("", "zen-vale-")
	if err != nil {
		return "", fmt.Errorf("lint: %w", err)
	}
	p := filepath.Join(dir, ".vale.ini")
	files := map[string]string{p: ini}
	if rule != "" {
		files[rulePath(p)] = rule
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return "", fmt.Errorf("lint: %w", err)
		}
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			return "", fmt.Errorf("lint: %w", err)
		}
	}
	if languageCfgs.paths == nil {
		languageCfgs.paths = map[string]string{}
	}
	languageCfgs.paths[key] = p
	return p, nil
}

func rulePath(ini string) string {
	return filepath.Join(filepath.Dir(ini), "styles", "Zenmark", "Spelling.yml")
}

func same(path, text string) bool {
	b, err := os.ReadFile(path)
	return err == nil && string(b) == text
}

// quote writes a string as YAML: a JSON string is one, whatever it holds.
func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func spellingRule(langs Languages) (string, error) {
	var sb strings.Builder
	sb.WriteString("extends: spelling\nmessage: \"Did you really mean '%s'?\"\nlevel: error\ncustom: true\n")
	var ids []string
	for _, id := range langs.IDs {
		if id != "en" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", errors.New("lint: no dictionary to check against")
	}
	if slices.Contains(langs.IDs, "en") {
		sb.WriteString("append: true\n")
	}
	dir, err := filepath.Abs(langs.Dir)
	if err != nil {
		return "", fmt.Errorf("lint: %w", err)
	}
	sb.WriteString("dicpath: " + quote(dir) + "\ndictionaries:\n")
	for _, id := range ids {
		sb.WriteString("  - " + quote(id) + "\n")
	}
	sb.WriteString("filters:\n")
	for _, f := range languageFilters {
		sb.WriteString("  - " + quote(f) + "\n")
	}
	return sb.String(), nil
}

// Try loads the language id from dir (dir/<id>.dic and .aff) and checks one line with it. It is the trial run of an
// install (spelling.Try). The error is one line.
func (l *Linter) Try(ctx context.Context, dir, id string) error {
	root, err := os.MkdirTemp("", "zen-vale-try-")
	if err != nil {
		return fmt.Errorf("lint: %w", err)
	}
	defer os.RemoveAll(root)
	cfg, err := languagesConfigPath(Languages{Dir: dir, IDs: []string{id}})
	if err != nil {
		return err
	}
	// The setup is for a folder that is about to go.
	defer os.RemoveAll(filepath.Dir(cfg))
	_, err = l.lint(ctx, root, "try.md", []byte("Zenmark tries this language.\n"), func() (string, error) { return cfg, nil })
	if err != nil {
		return errors.New(shortError(err.Error()))
	}
	return nil
}

// shortError is one line of what vale said: the Text of its JSON error, else its panic or first line.
func shortError(msg string) string {
	if i := strings.Index(msg, "{"); i >= 0 {
		var v struct{ Text string }
		if json.NewDecoder(strings.NewReader(msg[i:])).Decode(&v) == nil && v.Text != "" {
			msg = v.Text
		}
	}
	if i := strings.Index(msg, "panic:"); i >= 0 {
		msg = msg[i:]
	}
	msg, _, _ = strings.Cut(strings.TrimSpace(msg), "\n")
	msg = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, msg)
	if r := []rune(msg); len(r) > 200 {
		msg = string(r[:200]) + "…"
	}
	return msg
}

// folds is what the conversions of a dictionary (ICONV) commonly change, one rune for one: cedilla letters and
// curly apostrophes.
var folds = map[rune]rune{'ş': 'ș', 'ţ': 'ț', 'Ş': 'Ș', 'Ţ': 'Ț', '’': '\'', '‘': '\''}

func fold(r []rune) string {
	out := make([]rune, len(r))
	for i, c := range r {
		if f, ok := folds[c]; ok {
			c = f
		}
		out[i] = c
	}
	return string(out)
}

// wholeWord reports whether runes[from:to] is a word: letters do not continue on either side.
func wholeWord(runes []rune, from, to int) bool {
	letter := func(i int) bool {
		return i >= 0 && i < len(runes) && (unicode.IsLetter(runes[i]) || unicode.IsMark(runes[i]))
	}
	return from >= 0 && from < to && to <= len(runes) && !letter(from-1) && !letter(to)
}
