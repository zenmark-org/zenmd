package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func globalConfig(t *testing.T) string {
	t.Helper()
	d, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "zenmark", "config.yml")
}

// Behaviour 14: add, remove and list, for this folder and with --global; the exit codes are 0, 1 for a failure, 2 for a
// wrong command line.
func TestDictionaryCommand(t *testing.T) {
	home(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("# mine\nversion: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := run(t, dir, nil, "dictionary", "add", "Zenmark", "widget", "no")
	if r.code != 0 {
		t.Fatalf("add: %d %q", r.code, r.stderr)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml"))
	if !strings.HasPrefix(string(b), "# mine\nversion: 1\ndictionary:\n") || !strings.Contains(string(b), "- Zenmark") || !strings.Contains(string(b), `"no"`) {
		t.Errorf(".zenmd.yml:\n%s", b)
	}
	if r.launched {
		t.Error("the app was opened")
	}

	// the global list is another file
	r = run(t, dir, nil, "dictionary", "add", "--global", "global-only")
	if r.code != 0 {
		t.Fatalf("add --global: %d %q", r.code, r.stderr)
	}
	if g, err := os.ReadFile(globalConfig(t)); err != nil || !strings.Contains(string(g), "global-only") || strings.Contains(string(g), "Zenmark") {
		t.Errorf("config.yml: %v\n%s", err, g)
	}

	r = run(t, dir, nil, "dictionary", "list")
	if r.code != 0 || r.stdout != "global-only\nno\nwidget\nZenmark\n" {
		t.Errorf("list: %d %q %q", r.code, r.stdout, r.stderr)
	}
	r = run(t, dir, nil, "dictionary", "list", "--global")
	if r.code != 0 || r.stdout != "global-only\n" {
		t.Errorf("list --global: %d %q", r.code, r.stdout)
	}
	r = run(t, dir, nil, "dictionary", "list", "--json")
	var words []string
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &words) != nil || len(words) != 4 || words[3] != "Zenmark" {
		t.Errorf("list --json: %d %q", r.code, r.stdout)
	}

	// remove
	r = run(t, dir, nil, "dictionary", "remove", "widget", "no")
	if r.code != 0 {
		t.Fatalf("remove: %d %q", r.code, r.stderr)
	}
	if r = run(t, dir, nil, "dictionary", "list"); r.stdout != "global-only\nZenmark\n" {
		t.Errorf("after remove: %q", r.stdout)
	}
	// a word that is not there is a failure and nothing is written
	before, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml"))
	r = run(t, dir, nil, "dictionary", "remove", "nothere")
	if r.code != 1 || !strings.Contains(r.stderr, "not in") {
		t.Errorf("remove absent: %d %q", r.code, r.stderr)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml")); string(after) != string(before) {
		t.Error("the file changed")
	}
	r = run(t, dir, nil, "dictionary", "remove", "--global", "global-only")
	if r.code != 0 {
		t.Errorf("remove --global: %d %q", r.code, r.stderr)
	}

	// a folder without a settings file gets one
	fresh := t.TempDir()
	if r = run(t, fresh, nil, "dictionary", "add", "x"); r.code != 0 {
		t.Fatalf("fresh: %d %q", r.code, r.stderr)
	}
	if b, _ := os.ReadFile(filepath.Join(fresh, ".zenmd.yml")); string(b) != "dictionary:\n  - x\n" {
		t.Errorf("created file: %q", b)
	}

	// a file that is not YAML is left as it is, exit 1
	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, ".zenmd.yml"), []byte("a: [\n"), 0o644)
	r = run(t, bad, nil, "dictionary", "add", "x")
	if r.code != 1 || !strings.Contains(r.stderr, "YAML") {
		t.Errorf("bad yaml: %d %q", r.code, r.stderr)
	}
	if b, _ := os.ReadFile(filepath.Join(bad, ".zenmd.yml")); string(b) != "a: [\n" {
		t.Errorf("the file was changed: %q", b)
	}

	// usage: exit 2
	for _, args := range [][]string{
		{"dictionary"}, {"dictionary", "add"}, {"dictionary", "remove"}, {"dictionary", "frob"},
		{"dictionary", "add", "x", "--nope"}, {"dictionary", "list", "extra"}, {"dictionary", "add", "two words"}, {"dictionary", "add", "--json", "x"},
	} {
		if r := run(t, dir, nil, args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2 (%q)", args, r.code, r.stderr)
		}
	}
	// help lists it
	if r := run(t, dir, nil, "help"); !strings.Contains(r.stdout, "zenmd dictionary add") {
		t.Error("help lacks the command")
	}
}

// remove compares words as the engine does: a typographic apostrophe is the same word as the plain one.
func TestDictionaryRemoveNormalised(t *testing.T) {
	home(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("dictionary:\n  - don’t\n  - keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, dir, nil, "dictionary", "remove", "don't")
	if r.code != 0 {
		t.Fatalf("remove: %d %q", r.code, r.stderr)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml"))
	if strings.Contains(string(b), "don") || !strings.Contains(string(b), "keep") {
		t.Errorf(".zenmd.yml:\n%s", b)
	}
	if r := run(t, dir, nil, "dictionary", "remove", "don’t"); r.code != 1 {
		t.Errorf("a word that is gone: %d %q", r.code, r.stderr)
	}
}
