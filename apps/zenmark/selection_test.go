package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Security: the selected text is never logged, whether the call works or fails; only sizes and outcomes are.
func TestSelectionNotLogged(t *testing.T) {
	const secret = "xyzzyplugh"
	logs := captureLogs(t)
	dir := tree(t, map[string]string{"README.md": "# Home\n\n" + secret + "\n", "g/index.md": "---\nlayout: glossary\n---\nWords.\n"})
	z, ev, _, _ := newTestZen(t, dir, "", "read")

	if _, err := z.SelectionInfo("README.md", secret); err != nil {
		t.Fatal(err)
	}
	if _, err := z.SelectionInfo("missing.md", secret); err != nil {
		t.Logf("SelectionInfo on a missing page: %v", err)
	}
	if err := z.AddWord(secret, false); err != nil {
		t.Fatal(err)
	}
	if err := z.AddWord(secret, true); err == nil {
		t.Log("global word added") // the test's own settings folder
	}
	if err := z.RemoveWord(secret, false); err != nil {
		t.Fatal(err)
	}
	// failures: not a word, and a settings file that is not YAML
	if err := z.AddWord(secret+" two", false); err == nil {
		t.Error("two words were added")
	}
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("a: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := z.AddWord(secret, false); err == nil {
		t.Error("a broken file was edited")
	}
	_ = z.RemoveWord(secret, false)

	if got := logs.all(); strings.Contains(got, secret) {
		t.Errorf("the selected text is in the log:\n%s", got)
	}
	for _, e := range ev.all() {
		if e.Name == "dictionary:changed" && strings.Contains(fmt.Sprint(e.Data), secret) {
			t.Errorf("the event carries the text: %v", e)
		}
	}
}
