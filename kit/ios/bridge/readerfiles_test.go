package bridge

import (
	"slices"
	"testing"
)

func TestReaderFilesCall(t *testing.T) {
	type answer struct {
		Referenced []string `json:"referenced"`
		Excluded   []string `json:"excluded"`
	}
	dir := t.TempDir()
	write(t, dir, ".zenmd.yml", "version: 1\nexport:\n  exclude: [\"private/**\"]\n")
	// As the iPad first has it: only the settings, so the engine can say what is left out.
	b := openFolder(t, dir)
	paths := `{"paths":[".zenmd.yml","README.md","private/x.md","private/y.png"]}`
	got := call[answer](t, b, "readerFiles", paths)
	if !slices.Equal(got.Excluded, []string{"private/x.md", "private/y.png"}) || len(got.Referenced) != 0 {
		t.Errorf("before the pages: %+v", got)
	}
	// Then the pages, still without the files they refer to.
	write(t, dir, "README.md", "# Home\n\n[x](private/x.md) [code](firmware/main.py)\n")
	write(t, dir, "private/unused.md", "# U\n\n[no](no.py)\n")
	got = call[answer](t, b, "readerFiles", "{}")
	if !slices.Equal(got.Referenced, []string{"firmware/main.py", "private/x.md"}) {
		t.Errorf("referenced %q", got.Referenced)
	}
	if got.Excluded == nil || len(got.Excluded) != 0 {
		t.Errorf("excluded %#v", got.Excluded)
	}
	// A page that was copied because it is referred to is read too.
	write(t, dir, "private/x.md", "# X\n\n[deep](deep.py)\n")
	got = call[answer](t, b, "readerFiles", "{}")
	if !slices.Contains(got.Referenced, "private/deep.py") {
		t.Errorf("referenced %q", got.Referenced)
	}
	if msg := errorOf(b.call("readerFiles", "nonsense")); msg == "" {
		t.Error("a request that is not JSON gave no error")
	}
	if msg := errorOf(New(testConfig()).Call(9, "readerFiles", "{}")); msg == "" {
		t.Error("no folder gave no error")
	}
}
