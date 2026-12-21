package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/mcp"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// shareZen is a service with its own settings folder, where the share is kept.
func shareZen(t *testing.T) (*Zen, string, string) {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "zenmark", "config.yml")
	folder := tree(t, map[string]string{"README.md": "# Home\n\nWords.\n"})
	z, err := newZen(zenOptions{Registry: plugins.NewRegistry(), Dir: folder, Mode: "read", Events: &sink{}, Dialogs: &fakeDialogs{}, GlobalPath: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	return z, folder, cfg
}

// Behaviours 35 and 36, the app's half: sharing writes one file that only the user can read, sharing again replaces
// it, "" stops it, and quitting removes it.
func TestShareSelection(t *testing.T) {
	z, folder, cfg := shareZen(t)
	if _, ok := mcp.ReadShare(cfg); ok {
		t.Fatal("a share before any")
	}
	if err := z.ShareSelection("README.md", "Home", "first words"); err != nil {
		t.Fatal(err)
	}
	p := mcp.SharePath(cfg)
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	if dir, _ := os.ReadDir(filepath.Dir(p)); len(dir) != 1 {
		t.Errorf("the state folder has %d files, want the one share", len(dir))
	}
	sh, ok := mcp.ReadShare(cfg)
	real, _ := filepath.EvalSymlinks(folder)
	if !ok || sh.Text != "first words" || sh.Path != "README.md" || sh.Title != "Home" || sh.Root != real {
		t.Errorf("share %+v (folder %s)", sh, real)
	}
	if time.Since(sh.At) > time.Minute || time.Since(sh.At) < -time.Minute {
		t.Errorf("at %v", sh.At)
	}

	// sharing again replaces it
	if err := z.ShareSelection("README.md", "Home", "second words"); err != nil {
		t.Fatal(err)
	}
	if sh, _ := mcp.ReadShare(cfg); sh.Text != "second words" {
		t.Errorf("replace: %+v", sh)
	}

	// "" stops sharing, and stopping twice is fine
	for i := 0; i < 2; i++ {
		if err := z.ShareSelection("", "", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("still shared: %v", err)
		}
	}

	// quitting removes it
	if err := z.ShareSelection("README.md", "Home", "third words"); err != nil {
		t.Fatal(err)
	}
	z.close()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("the share outlived the app: %v", err)
	}
}

func TestShareSelectionRefuses(t *testing.T) {
	z, _, cfg := shareZen(t)
	for _, c := range []struct{ path, text string }{
		{"../x.md", "words"},                      // a page outside the folder
		{"README.md", strings.Repeat("a", 2<<20)}, // too long
	} {
		if err := z.ShareSelection(c.path, "T", c.text); err == nil {
			t.Errorf("%q was shared", c.path)
		}
	}
	if _, ok := mcp.ReadShare(cfg); ok {
		t.Error("a refused share was written")
	}
}

// Security: what is shared is never logged, only that it was.
func TestShareNotLogged(t *testing.T) {
	const secret = "xyzzyplugh-shared"
	logs := captureLogs(t)
	z, _, _ := shareZen(t)
	if err := z.ShareSelection("README.md", "Home", secret); err != nil {
		t.Fatal(err)
	}
	if err := z.ShareSelection("../"+secret+".md", "Home", secret); err == nil {
		t.Error("a page outside the folder was shared")
	}
	if err := z.ShareSelection("", "", ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), secret) {
		t.Errorf("the share is in the log:\n%s", logs.String())
	}
}
