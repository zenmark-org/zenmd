package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportKeepOriginal(t *testing.T) {
	root := t.TempDir()
	if Load("", root).ImportKeepOriginal() {
		t.Fatal("off by default")
	}
	out, err := SetImportKeepOriginal([]byte("# mine\nversion: 1\n"), true)
	if err != nil || !strings.HasPrefix(string(out), "# mine\nversion: 1\n") {
		t.Fatalf("%q %v", out, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".zenmd.yml"), out, 0o644); err != nil {
		t.Fatal(err)
	}
	c := Load("", root)
	if !c.ImportKeepOriginal() || len(c.Warnings()) != 0 {
		t.Fatalf("%v %v", c.ImportKeepOriginal(), c.Warnings())
	}
	off, err := SetImportKeepOriginal(out, false)
	if err != nil || !strings.Contains(string(off), "keep-original: false") {
		t.Fatalf("%q %v", off, err)
	}
}
