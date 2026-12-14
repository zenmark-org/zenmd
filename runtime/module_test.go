package runtime_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestModuleDownloadBuilds: a program that fetches this module gets only the
// files git tracks, with no npm build. engine/session must compile from them,
// so runtime/dist has to be committed.
func TestModuleDownloadBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles the engine in a copy of the repository")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Skip("not a git checkout")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	copied := t.TempDir()
	run := func(dir, name string, args ...string) {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
	}
	// The index, not HEAD: a change is checked before it is committed.
	run(root, "git", "checkout-index", "--all", "--prefix="+copied+string(filepath.Separator))
	// -trimpath keeps the folder's name out of the build cache keys, so later runs are quick.
	run(copied, "go", "build", "-trimpath", "./engine/session")
}
