package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLanguages(t *testing.T) {
	load := func(global, folder string) *Config {
		dir, root := t.TempDir(), t.TempDir()
		gp := filepath.Join(dir, "config.yml")
		for p, text := range map[string]string{gp: global, filepath.Join(root, WorkspaceFile): folder} {
			if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return Load(gp, root)
	}
	check := func(name string, c *Config, fm map[string]any, want ...string) {
		t.Helper()
		if got := c.SpellingLanguages(fm); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	check("default", load("", ""), nil, "en")
	check("nil", nil, nil, "en")
	g := load("spelling:\n  languages: [en, ro]\n", "")
	check("global", g, nil, "en", "ro")
	f := load("spelling:\n  languages: [en, ro]\n", "spelling:\n  languages: [fr]\n")
	check("folder replaces global", f, nil, "fr")
	check("page over folder", f, map[string]any{"lang": "ro"}, "ro")
	check("subtag", f, map[string]any{"lang": "ro-RO"}, "ro")
	check("case", g, map[string]any{"lang": "RO_ro"}, "ro")
	check("not a language", g, map[string]any{"lang": 3}, "en", "ro")
	check("empty lang", g, map[string]any{"lang": ""}, "en", "ro")
	off := load("spelling:\n  languages: [en, ro]\n", "spelling:\n  languages: []\n")
	check("empty list: off", off, nil)
	check("off even with lang", off, map[string]any{"lang": "ro"})
	check("cleaned", load("spelling: {languages: [RO, ro-RO, EN]}\n", ""), nil, "ro", "en")
	check("unknown ids stay", load("spelling: {languages: [zz]}\n", ""), nil, "zz")

	bad := load("spelling:\n  languages: ../x\n", "")
	check("bad value", bad, nil, "en")
	if len(bad.Warnings()) == 0 {
		t.Error("no warning")
	}
	if w := g.Warnings(); len(w) != 0 {
		t.Errorf("warnings %q", w)
	}
	if w := load("spelling:\n  nope: 1\n", "").Warnings(); len(w) != 1 {
		t.Errorf("warnings %q", w)
	}
}

func TestSetSpellingLanguages(t *testing.T) {
	cases := []struct {
		name, src string
		ids       []string
		want      string
	}{
		{"new file", "", []string{"en", "ro"}, "spelling:\n  languages: [en, ro]\n"},
		{"appended", "# mine\nversion: 1 # v\n", []string{"en", "ro"}, "# mine\nversion: 1 # v\nspelling:\n  languages: [en, ro]\n"},
		{"flow list", "a: 1\nspelling:\n  # which\n  languages: [en]  # keep\nb: 2\n", []string{"en", "ro"},
			"a: 1\nspelling:\n  # which\n  languages: [en, ro]  # keep\nb: 2\n"},
		{"block list", "spelling:\r\n    languages:\r\n      - en # built in\r\nb: 2\r\n", []string{"en", "ro"},
			"spelling:\r\n    languages:\r\n      - en # built in\r\n      - ro\r\nb: 2\r\n"},
		{"block list, one out", "spelling:\n  languages:\n  - en\n  - ro\n", []string{"ro"}, "spelling:\n  languages:\n  - ro\n"},
		{"empty spelling", "spelling:\nb: 2\n", []string{"ro"}, "spelling:\n  languages: [ro]\nb: 2\n"},
		{"flow map", "spelling: {languages: [en]} # c\n", []string{"en", "ro"}, "spelling: {languages: [en, ro]} # c\n"},
		{"off", "", []string{}, "spelling:\n  languages: []\n"},
		{"remove key", "a: 1\nspelling:\n  languages: [ro]\n", nil, "a: 1\n"},
		{"remove block", "spelling:\n  languages:\n    - ro\na: 1\n", nil, "a: 1\n"},
		{"remove absent", "a: 1\n", nil, "a: 1\n"},
		{"same", "spelling: {languages: [en, ro]}\n", []string{"en", "ro"}, "spelling: {languages: [en, ro]}\n"},
		{"a word YAML reads as false", "", []string{"no"}, "spelling:\n  languages: [\"no\"]\n"},
	}
	for _, c := range cases {
		got, err := SetSpellingLanguages([]byte(c.src), c.ids)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	for _, src := range []string{"a: [", "- a\n", "spelling: 3\n", "x: &a {languages: [en]}\nspelling: *a\n",
		"spelling:\n  languages:\n    - en\n    # why\n    - ro\n"} {
		if out, err := SetSpellingLanguages([]byte(src), []string{"fr"}); err == nil {
			t.Errorf("edited %q into %q", src, out)
		}
	}
	if l, ok := SpellingLanguagesIn([]byte("spelling: {languages: [en, RO]}\n")); !ok || !reflect.DeepEqual(l, []string{"en", "ro"}) {
		t.Errorf("in: %q %v", l, ok)
	}
	if _, ok := SpellingLanguagesIn([]byte("a: 1\n")); ok {
		t.Error("in: no key")
	}
}
