package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// A folder's settings never turn on adding pages from an agent: only zenmd mcp --allow-add does. An old mcp: key
// is ignored with a warning that says so.
func TestMCPFolderIgnored(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "folder")
	writeCfg(t, filepath.Join(root, ".zenmd.yml"), "mcp:\n  add: true\n")
	c := Load("", root)
	found := false
	for _, w := range c.Warnings() {
		if strings.Contains(w, "mcp") && strings.Contains(w, "ignored") && strings.Contains(w, "--allow-add") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning that the folder's mcp: is ignored: %v", c.Warnings())
	}
}
