package specs

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

func css(t *testing.T) string {
	t.Helper()
	b, err := fs.ReadFile(New().(interface{ Assets() fs.FS }).Assets(), "specs.css")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestPrintCSS(t *testing.T) {
	c := css(t)
	i := strings.Index(c, "@media print")
	if i < 0 {
		t.Fatal("no print rules")
	}
	if !strings.Contains(c[i:], "grid-template-columns: 1fr") {
		t.Fatalf("print should stack the columns:\n%s", c[i:])
	}
	// every status class, and no colours but the tokens
	for _, cl := range []string{".zen-status", ".zen-status-draft", ".zen-status-specified", ".zen-status-in-progress", ".zen-status-done", ".zen-status-other"} {
		if !strings.Contains(c, cl) {
			t.Errorf("missing %s", cl)
		}
	}
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(`).MatchString(c) {
		t.Error("plugin CSS must use tokens, not hex or rgb")
	}
	if !strings.Contains(c, "forced-colors") {
		t.Error("forced colours")
	}
}
