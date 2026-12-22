package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreatePageFromTemplate(t *testing.T) {
	z, dir := releaseZen(t, map[string]string{"README.md": "# Home\n"})
	rel, err := z.CreatePageFrom("notes/meeting-1", "meeting", "Kickoff")
	if err != nil || rel != "notes/meeting-1.md" {
		t.Fatalf("%q, %v", rel, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if got := string(b); !strings.Contains(got, "# Kickoff\n") || !strings.Contains(got, "## Actions") || !strings.Contains(got, "- [ ] ") {
		t.Errorf("meeting notes:\n%s", got)
	}
	if _, err := z.CreatePageFrom("notes/meeting-1", "meeting", ""); err == nil {
		t.Error("an existing page is never replaced")
	}
	if _, err := z.CreatePageFrom("x", "nope", ""); err == nil {
		t.Error("an unknown template")
	}
	// No template id: the path rule decides.
	rel, err = z.CreatePageFrom("releases/v0.2.0", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); !strings.Contains(string(b), "version: \"0.2.0\"") {
		t.Errorf("rule not applied:\n%s", b)
	}
}

func TestPageTemplateFor(t *testing.T) {
	z, _ := releaseZen(t, map[string]string{"README.md": "# Home\n"})
	for name, want := range map[string]string{"releases/v0.2.0": "release-notes", "releases/index": "", "releases/README.md": "", "notes/a": "", "": "", "../x": ""} {
		if got := z.PageTemplateFor(name); got != want {
			t.Errorf("PageTemplateFor(%q) = %q, want %q", name, got, want)
		}
	}
}
