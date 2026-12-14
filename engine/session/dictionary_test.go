package session

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/lint"
)

func spell(match string) lint.Alert {
	return lint.Alert{Line: 3, Col: 1, EndCol: len([]rune(match)), Severity: "error", Check: "Vale.Spelling", Message: "Did you really mean '" + match + "'?", Match: match}
}

// Behaviour 10: spelling alerts whose match is in the dictionary are dropped; other alerts on the word stay.
func TestLintDictionary(t *testing.T) {
	f := &fakeLinter{alerts: []lint.Alert{
		spell("widget"), spell("Widget"), spell("WIDGET"), spell("Teh"),
		{Line: 3, Col: 1, EndCol: 6, Severity: "warning", Check: "Vale.Terms", Match: "widget", Message: "Use 'gadget'."},
		{Line: 3, Col: 1, EndCol: 6, Severity: "error", Check: "Acme.Spelling", Match: "widget", Message: "typo"},
		{Line: 3, Col: 1, EndCol: 6, Severity: "error", Check: "Acme.SpellingOld", Match: "widget", Message: "other check"},
	}}
	withLinter(t, f)
	dir := tree(t, map[string]string{"README.md": "# Home\n\nTeh widget Widget.\n", ".zenmd.yml": "dictionary: [widget]\n"})
	s, _, _ := checkSession(t, dir, "dictionary: [Teh]\n", false)
	r, err := s.Lint("README.md", "")
	if err != nil || !r.Available {
		t.Fatalf("%+v %v", r, err)
	}
	var got []string
	for _, a := range r.Alerts {
		got = append(got, a.Check+":"+a.Match)
	}
	want := "Vale.Spelling:WIDGET Vale.Terms:widget Acme.SpellingOld:widget"
	if strings.Join(got, " ") != want {
		t.Errorf("alerts %v\nwant   %s", got, want)
	}
}

// Behaviours 12, 13: adding a word writes only the dictionary key, tells every window, and the marks are gone at the
// next lint; Remove takes it back.
func TestAddWordEvent(t *testing.T) {
	f := &fakeLinter{alerts: []lint.Alert{spell("Teh")}}
	withLinter(t, f)
	dir := tree(t, map[string]string{"README.md": "# Home\n\nTeh.\n", ".zenmd.yml": "# mine\nversion: 1\n"})
	s, ev, global := checkSession(t, dir, "# global\n", false)
	if r, _ := s.Lint("README.md", ""); len(r.Alerts) != 1 {
		t.Fatalf("before: %+v", r)
	}
	ev.reset()
	if err := s.AddWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml")); string(b) != "# mine\nversion: 1\ndictionary:\n  - Teh\n" {
		t.Errorf(".zenmd.yml:\n%s", b)
	}
	if n := countEvents(ev, "dictionary:changed"); n != 1 {
		t.Errorf("dictionary:changed sent %d times", n)
	}
	if r, _ := s.Lint("README.md", ""); len(r.Alerts) != 0 {
		t.Errorf("after: %+v", r)
	}
	// the global list
	if err := s.AddWord("zeta", true); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(global); string(b) != "# global\ndictionary:\n  - zeta\n" {
		t.Errorf("config.yml:\n%s", b)
	}
	// the same word again changes nothing and says nothing
	ev.reset()
	if err := s.AddWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	if countEvents(ev, "dictionary:changed") != 0 {
		t.Error("an event for a word that was there")
	}
	// a word that YAML would read as something else
	for _, w := range []string{"no", "null", "1.0"} {
		if err := s.AddWord(w, false); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.cfg.Dictionary(); len(got) != 5 {
		t.Errorf("dictionary %v", got)
	}
	if err := s.RemoveWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml")); strings.Contains(string(b), "Teh") {
		t.Errorf("not removed:\n%s", b)
	}
	if r, _ := s.Lint("README.md", ""); len(r.Alerts) != 1 {
		t.Errorf("after remove: %+v", r)
	}
	// not a word; the message does not carry the text
	for _, w := range []string{"", "two words", "a\nb"} {
		err := s.AddWord(w, false)
		if err == nil {
			t.Errorf("%q was added", w)
		} else if w != "" && strings.Contains(err.Error(), strings.TrimSpace(w)) {
			t.Errorf("the error carries the text: %v", err)
		}
	}
	// broken YAML is left alone, and the error says so
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("a: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.AddWord("x", false); err == nil || !strings.Contains(err.Error(), "YAML") {
		t.Errorf("broken file: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml")); string(b) != "a: [\n" {
		t.Errorf("the file was changed: %q", b)
	}
}

func TestAddWordReadOnly(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n"})
	s, _, global := checkSession(t, dir, "", true)
	for _, g := range []bool{false, true} {
		if err := s.AddWord("x", g); !errors.Is(err, ErrReadOnly) {
			t.Errorf("AddWord global=%v: %v", g, err)
		}
		if err := s.RemoveWord("x", g); !errors.Is(err, ErrReadOnly) {
			t.Errorf("RemoveWord global=%v: %v", g, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".zenmd.yml")); err == nil {
		t.Error(".zenmd.yml was created")
	}
	if _, err := os.Stat(global); err == nil {
		t.Error("config.yml was created")
	}
	// reading is allowed
	if _, err := s.SelectionInfo("README.md", "x"); err != nil {
		t.Errorf("SelectionInfo: %v", err)
	}
}

// Behaviour 15: a folder's .vale.ini and its vocabularies keep working and are never written.
func TestValeFilesUntouched(t *testing.T) {
	withLinter(t, &fakeLinter{alerts: []lint.Alert{spell("Teh")}})
	files := map[string]string{
		"README.md": "# Home\n\nTeh.\n",
		".vale.ini": "StylesPath = styles\nVocab = Zen\n[*.md]\nBasedOnStyles = Vale\n",
		"styles/config/vocabularies/Zen/accept.txt": "Zenmark\n",
		"styles/config/vocabularies/Zen/reject.txt": "teh\n",
		".zenmd.yml": "version: 1\n",
	}
	dir := tree(t, files)
	s, _, _ := checkSession(t, dir, "", false)
	before := snapshot(t, dir)
	if err := s.AddWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveWord("Teh", false); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	for _, name := range []string{".vale.ini", "styles/config/vocabularies/Zen/accept.txt", "styles/config/vocabularies/Zen/reject.txt"} {
		if before[name] != after[name] {
			t.Errorf("%s was written", name)
		}
	}
}
