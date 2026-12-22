package desktop

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSecondLaunchPaths(t *testing.T) {
	wd := t.TempDir()
	abs := filepath.Join(wd, "notes")
	got := secondLaunchPaths([]string{`C:\Program Files\Zenmark\Zenmark.exe`, "--flag", "", "a.md", abs}, wd)
	want := []string{filepath.Join(wd, "a.md"), abs}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := secondLaunchPaths(nil, wd); len(got) != 0 {
		t.Errorf("no arguments: got %q", got)
	}
}
