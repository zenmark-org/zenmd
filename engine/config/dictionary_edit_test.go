package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func wordsOf(t *testing.T, src string) []string {
	t.Helper()
	w, err := DictionaryWords([]byte(src))
	if err != nil {
		t.Fatalf("not readable: %v\n%s", err, src)
	}
	return w
}

func writeCfg(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Behaviours 9 and 11: both lists are joined, a lower-case word covers its capitalised form, a word with a capital covers
// that spelling only, letters are compared after normalisation, and a bad value warns and is ignored.
func TestDictionary(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, "version: 1\ndictionary: [zeta, Alpha]\n")
	writeCfg(t, filepath.Join(root, ".zenmd.yml"), "dictionary:\n  - widget\n  - GitHub\n  - alpha\n")
	c := Load(global, root)
	if got, want := c.Dictionary(), []string{"Alpha", "alpha", "GitHub", "widget", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Dictionary() = %v, want %v", got, want)
	}
	if w := c.Warnings(); len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}

	cases := []struct {
		word string
		in   bool
	}{
		{"widget", true}, {"Widget", true}, {"WIDGET", false}, {"widgets", false},
		{"GitHub", true}, {"Github", false}, {"github", false},
		{"zeta", true}, {"Zeta", true}, {"Alpha", true}, {"alpha", true},
	}
	for _, tc := range cases {
		if got := c.InDictionary(tc.word); got != tc.in {
			t.Errorf("InDictionary(%q) = %v, want %v", tc.word, got, tc.in)
		}
	}

	// the same letters written as one character or as a letter and its accent
	writeCfg(t, global, "dictionary: [\"café\", \"Zoë\"]\n")
	c = Load(global, "")
	for _, w := range []string{"café", "café", "Café", "Zoë", "Zoë"} {
		if !c.InDictionary(w) {
			t.Errorf("%q should be in the dictionary", w)
		}
	}
	if c.InDictionary("cafe") || c.InDictionary("zoe") {
		t.Error("an accent is part of the letter: cafe is not café")
	}
	// apostrophes: the straight and the curly one are the same
	writeCfg(t, global, "dictionary: [\"don't\"]\n")
	if c = Load(global, ""); !c.InDictionary("don’t") || !c.InDictionary("don't") {
		t.Error("don't, written either way")
	}
}

func TestDictionaryBadValuesWarn(t *testing.T) {
	for name, body := range map[string]string{
		"a word":          "dictionary: widget\n",
		"a mapping":       "dictionary: {a: b}\n",
		"a number":        "dictionary: [alpha, 1.0]\n",
		"a null":          "dictionary: [alpha, ~]\n",
		"a nested list":   "dictionary: [[alpha]]\n",
		"white space":     "dictionary: [\"two words\"]\n",
		"an empty string": "dictionary: [\"\"]\n",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, ".zenmd.yml")
		writeCfg(t, path, body)
		c := Load("", dir)
		if len(c.Dictionary()) != 0 {
			t.Errorf("%s: not ignored: %v", name, c.Dictionary())
		}
		w := strings.Join(c.Warnings(), "\n")
		if !strings.Contains(w, ".zenmd.yml") || !strings.Contains(w, "dictionary") {
			t.Errorf("%s: warning %q does not name the key and the file", name, w)
		}
	}
	// an empty key is fine
	dir := t.TempDir()
	writeCfg(t, filepath.Join(dir, ".zenmd.yml"), "dictionary:\n")
	if c := Load("", dir); len(c.Warnings()) != 0 || len(c.Dictionary()) != 0 {
		t.Errorf("empty key: %v %v", c.Warnings(), c.Dictionary())
	}
}

func TestAddWords(t *testing.T) {
	add := func(src string, words ...string) string {
		t.Helper()
		out, err := AddWords([]byte(src), words)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		return string(out)
	}
	// a missing or empty file gets the key
	if got := add("", "Zenmark"); got != "dictionary:\n  - Zenmark\n" {
		t.Errorf("empty: %q", got)
	}
	// comments, other keys and their order stay; the key is added at the end; sorted
	src := "# my folder\nversion: 1\n\nplugins:\n  lint: false   # no Vale here\n# trailing comment\n"
	got := add(src, "zeta", "alpha")
	if !strings.HasPrefix(got, src) || !strings.HasSuffix(got, "dictionary:\n  - alpha\n  - zeta\n") {
		t.Errorf("appended:\n%s", got)
	}
	if got := add("version: 1", "x"); got != "version: 1\ndictionary:\n  - x\n" {
		t.Errorf("no final newline: %q", got)
	}
	// only the key changes: what comes before and after stays byte for byte; the list stays sorted
	src = "version: 1\n# words\ndictionary:\n  - alpha   # first\n  - gamma\ncheck:\n  links: false # no links\n"
	got = add(src, "beta")
	if got != "version: 1\n# words\ndictionary:\n  - alpha   # first\n  - beta\n  - gamma\ncheck:\n  links: false # no links\n" {
		t.Errorf("inserted:\n%s", got)
	}
	// a word that is there is not added twice, and the file is returned as it is
	if got := add(src, "gamma", "alpha"); got != src {
		t.Errorf("already there:\n%s", got)
	}
	if got := add(src, "beta", "beta"); strings.Count(got, "beta") != 1 {
		t.Errorf("twice in one call:\n%s", got)
	}
	// a flow list stays a flow list, with its comment
	if got := add("dictionary: [b, a]  # mine\nversion: 1\n", "c"); got != "dictionary: [a, b, c]  # mine\nversion: 1\n" {
		t.Errorf("flow: %q", got)
	}
	// an empty key becomes a block
	if got := add("dictionary:\nversion: 1\n", "a"); got != "dictionary:\n  - a\nversion: 1\n" {
		t.Errorf("null: %q", got)
	}
	if got := add("dictionary: []\n", "a"); got != "dictionary: [a]\n" {
		t.Errorf("empty flow: %q", got)
	}
	// a list at the key's own indent
	if got := add("dictionary:\n- b\nx: 1\n", "a"); got != "dictionary:\n- a\n- b\nx: 1\n" {
		t.Errorf("same indent: %q", got)
	}
	// CRLF and a BOM stay
	crlf := "\xEF\xBB\xBFversion: 1\r\ndictionary:\r\n  - b\r\n"
	if got := add(crlf, "a"); got != "\xEF\xBB\xBFversion: 1\r\ndictionary:\r\n  - a\r\n  - b\r\n" {
		t.Errorf("crlf: %q", got)
	}
	// words YAML would read as something else are quoted and come back as words
	words := []string{"no", "null", "1.0", "yes", "true", "~", "-", "a:b", "#x", "{x}", "it's", "e.g.", "Zoë", "😀"}
	out := add("", words...)
	got2 := wordsOf(t, out)
	if len(got2) != len(words) {
		t.Fatalf("read back %v from\n%s", got2, out)
	}
	for _, w := range words {
		found := false
		for _, g := range got2 {
			if g == w {
				found = true
			}
		}
		if !found {
			t.Errorf("%q did not come back as a word:\n%s", w, out)
		}
	}
	// the result is always read back as the same words plus the new ones
	if got := wordsOf(t, add("dictionary: [x]\n", "no")); !reflect.DeepEqual(got, []string{"no", "x"}) {
		t.Errorf("%v", got)
	}
}

func TestRemoveWords(t *testing.T) {
	rm := func(src string, words ...string) string {
		t.Helper()
		out, err := RemoveWords([]byte(src), words)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		return string(out)
	}
	src := "version: 1\ndictionary:\n  - alpha\n  - beta # keep me?\n  - gamma\ncheck:\n  links: false\n"
	if got := rm(src, "beta"); got != "version: 1\ndictionary:\n  - alpha\n  - gamma\ncheck:\n  links: false\n" {
		t.Errorf("one word:\n%s", got)
	}
	// the last word takes the key with it
	if got := rm("version: 1\ndictionary:\n  - alpha\ncheck:\n  links: false\n", "alpha"); got != "version: 1\ncheck:\n  links: false\n" {
		t.Errorf("last word:\n%s", got)
	}
	if got := rm("dictionary: [a, b]\n", "a", "b"); got != "" {
		t.Errorf("flow, all: %q", got)
	}
	if got := rm("dictionary: [a, b]  # c\n", "a"); got != "dictionary: [b]  # c\n" {
		t.Errorf("flow: %q", got)
	}
	// a word that is not there, a missing key and an empty file change nothing
	for _, s := range []string{src, "version: 1\n", ""} {
		if got := rm(s, "zzz"); got != s {
			t.Errorf("not there: %q -> %q", s, got)
		}
	}
	// quoted words are found by their value
	if got := rm("dictionary:\n  - \"no\"\n  - x\n", "no"); got != "dictionary:\n  - x\n" {
		t.Errorf("quoted: %q", got)
	}
}

func TestAddWordsRefuses(t *testing.T) {
	bad := map[string]string{
		"invalid YAML":         "dictionary: [a\nx: : :\n",
		"not a mapping":        "- a\n- b\n",
		"a scalar":             "dictionary: widget\n",
		"a mapping":            "dictionary:\n  a: b\n",
		"an alias":             "base: &w [a]\ndictionary: *w\n",
		"a comment in a list":  "dictionary:\n  - a\n  # why\n  - b\n",
		"a blank in a list":    "dictionary:\n  - a\n\n  - b\n",
		"a flow over lines":    "dictionary: [a,\n  b]\n",
		"a number in the list": "dictionary: [a, 2]\n",
	}
	for name, src := range bad {
		// the word is not in the list for add and is for remove, so the edit has something to do
		for op, f := range map[string]func([]byte, []string) ([]byte, error){"add": AddWords, "remove": RemoveWords} {
			word := "zzz"
			if op == "remove" {
				word = "a"
			}
			out, err := f([]byte(src), []string{word})
			if err == nil {
				t.Errorf("%s %s: no error, got %q", op, name, out)
			}
			if out != nil {
				t.Errorf("%s %s: returned text with an error", op, name)
			}
		}
	}
	if _, err := AddWords([]byte("x: 1\n"), []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddWords([]byte("dictionary: [a\n"), []string{"b"}); err == nil || !strings.Contains(err.Error(), "YAML") {
		t.Errorf("the error says the file is not YAML: %v", err)
	}
	for _, w := range []string{"", " ", "two words", "a\nb", "ta\tb", strings.Repeat("x", 200)} {
		if out, err := AddWords([]byte("x: 1\n"), []string{w}); err == nil || out != nil {
			t.Errorf("%q is not a word: %q %v", w, out, err)
		}
	}
	if err := func() error { _, e := AddWords(nil, nil); return e }(); err != nil {
		t.Errorf("no words is not an error: %v", err)
	}
}
