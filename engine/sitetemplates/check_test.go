package sitetemplates

import (
	"os"
	"path/filepath"
	"testing"
)

// BuildTemp builds the blueprint into a temporary folder named after its id, and cleanup removes it.
func TestBuildTemp(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	b := tmpl(t, dir, "docs", sectionsManifest, map[string]string{"CONTRIBUTING.md": "# Contributing\n"})
	b.PageSource = pageTemplates()
	folder, cleanup, err := BuildTemp(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(folder) != "docs" {
		t.Errorf("the temporary folder is named after the blueprint: %s", folder)
	}
	if _, err := os.Stat(filepath.Join(folder, "index.md")); err != nil {
		t.Errorf("no home page: %v", err)
	}
	if _, err := os.Stat(filepath.Join(folder, "getting-started", "index.md")); err != nil {
		t.Errorf("no section: %v", err)
	}
	cleanup()
	if _, err := os.Stat(folder); err == nil {
		t.Error("cleanup left the folder")
	}
	if _, err := os.Stat(filepath.Dir(folder)); err == nil {
		t.Error("cleanup left the temporary parent")
	}
	// an invalid blueprint is not built
	bad := Template{ID: "bad", Err: "broken"}
	if _, _, err := BuildTemp(bad, nil); err == nil {
		t.Error("an invalid blueprint is not built")
	}
}
