package session

import (
	"os"
	"path/filepath"
	"testing"
)

// The global config is edited with no folder open (Settings › Configuration on the welcome screen).
func TestGlobalConfigWithoutFolder(t *testing.T) {
	global := filepath.Join(t.TempDir(), "zen", "config.yml")
	s := New(Options{GlobalPath: global})
	t.Cleanup(s.Close)
	if _, err := s.EnsureConfig("global"); err != nil {
		t.Fatal(err)
	}
	src, err := s.Source("zen:config/global")
	if err != nil || src == "" {
		t.Fatalf("source: %q %v", src, err)
	}
	if err := s.Save("zen:config/global", "limits:\n  files: 7\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(global); string(b) != "limits:\n  files: 7\n" {
		t.Fatalf("saved: %q", b)
	}
	if src, err = s.Source("zen:config/global"); err != nil || src != "limits:\n  files: 7\n" {
		t.Fatalf("reread: %q %v", src, err)
	}
	if _, err := s.Source("zen:config/workspace"); err == nil {
		t.Fatal("workspace config without a folder")
	}
}
