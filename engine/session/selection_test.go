package session

import (
	"reflect"
	"testing"

	"github.com/zenmark-org/zenmd/engine/lint"
)

func selTree(t *testing.T) string {
	return tree(t, map[string]string{
		"README.md":              "# Home\n\nTeh widget.\n",
		"docs/a.md":              "# A\n",
		"docs/glossary/index.md": "---\ntitle: Docs words\nlayout: glossary\n---\nWords.\n",
		"docs/glossary/x.md":     "---\nlayout: term\n---\n# Xylophone\n\nA thing.\n",
		"g/index.md":             "---\ntitle: Glossary\nlayout: glossary\n---\nWords.\n",
		"g/alpha.md":             "---\nlayout: term\n---\n# Alpha\n\nThe first.\n",
		"g/eclair.md":            "---\nlayout: term\n---\n# Éclair\n\nA cake.\n",
		"g/brackets.md":          "---\nlayout: term\n---\n# Array [of] things\n\nList.\n",
		"g/notes.md":             "# Alpha notes\n",
	})
}

// Behaviours 16 to 18: the glossaries nearest the page come first, a term matches when its title is equal ignoring case
// and accents, and a word is misspelt when the last spelling result marks it and the dictionary does not have it.
func TestSelectionInfo(t *testing.T) {
	f := &fakeLinter{alerts: []lint.Alert{spell("Teh"), spell("widget")}}
	withLinter(t, f)
	s, _, _ := checkSession(t, selTree(t), "", false)

	info := func(page, text string) SelectionInfo {
		t.Helper()
		i, err := s.SelectionInfo(page, text)
		if err != nil {
			t.Fatalf("%s %q: %v", page, text, err)
		}
		return i
	}

	// glossaries: those above the page's folder, the deepest first, then the others by path
	if got := info("README.md", "x").Glossaries; !reflect.DeepEqual(got, []string{"docs/glossary", "g"}) {
		t.Errorf("from the top: %v", got)
	}
	if got := info("docs/glossary/x.md", "x").Glossaries; !reflect.DeepEqual(got, []string{"docs/glossary", "g"}) {
		t.Errorf("inside a glossary: %v", got)
	}
	if got := info("g/notes.md", "x").Glossaries; !reflect.DeepEqual(got, []string{"g", "docs/glossary"}) {
		t.Errorf("inside the other glossary: %v", got)
	}
	if got := info("docs/a.md", "x").Glossaries; !reflect.DeepEqual(got, []string{"docs/glossary", "g"}) {
		t.Errorf("beside a glossary: %v", got)
	}

	// terms
	for text, want := range map[string]string{
		"Alpha": "g/alpha.md", "alpha": "g/alpha.md", "  ALPHA\n": "g/alpha.md",
		"eclair": "g/eclair.md", "ÉCLAIR": "g/eclair.md", "Éclair": "g/eclair.md",
		"xylophone": "docs/glossary/x.md", "array  [of]\nthings": "g/brackets.md",
		"alph": "", "Alpha notes": "", "": "",
	} {
		if got := info("README.md", text).Term; got != want {
			t.Errorf("Term(%q) = %q, want %q", text, got, want)
		}
	}

	// spelling: only after the page was checked, only for one word, only while the dictionary lacks it
	if info("README.md", "Teh").Misspelt {
		t.Error("misspelt before the page was checked")
	}
	if _, err := s.Lint("README.md", ""); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]bool{"Teh": true, " Teh ": true, "widget": true, "teh": false, "Teh widget": false, "Home": false, "": false} {
		if got := info("README.md", text).Misspelt; got != want {
			t.Errorf("Misspelt(%q) = %v, want %v", text, got, want)
		}
	}
	if err := s.AddWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	if info("README.md", "Teh").Misspelt {
		t.Error("still misspelt after it was added")
	}
	if !info("README.md", "widget").Misspelt {
		t.Error("another word stopped being misspelt")
	}
}

// A page opened alone has no folder: no glossaries, no terms; the word can still be misspelt.
func TestSelectionInfoNoFolder(t *testing.T) {
	withLinter(t, &fakeLinter{alerts: []lint.Alert{spell("Teh")}})
	dir := selTree(t)
	cfg := t.TempDir()
	s := New(Options{GlobalPath: cfg + "/config.yml", Events: &sink{}, Runtime: stubAssets()})
	t.Cleanup(s.Close)
	if err := s.OpenFile(dir + "/README.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Lint("README.md", ""); err != nil {
		t.Fatal(err)
	}
	i, err := s.SelectionInfo("README.md", "Teh")
	if err != nil || !i.Misspelt || len(i.Glossaries) != 0 || i.Term != "" {
		t.Errorf("%+v %v", i, err)
	}
	if err := s.AddWord("Teh", false); err == nil {
		t.Error("a folder dictionary for a page alone")
	}
}
