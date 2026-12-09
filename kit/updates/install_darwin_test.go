//go:build darwin

package updates

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type installRig struct {
	dir, target, staged string
	runner              *fakeRunner
	opened              []string
}

func newInstallRig(t *testing.T) *installRig {
	t.Helper()
	r := &installRig{dir: t.TempDir()}
	r.target = filepath.Join(r.dir, "My Apps", "Zenmark.app") // a path with a space
	r.staged = filepath.Join(r.dir, "cache", "0.9.1", "Zenmark.app")
	for p, v := range map[string]string{r.target: "old", r.staged: "new"} {
		os.MkdirAll(filepath.Join(p, "Contents"), 0o755)
		os.WriteFile(filepath.Join(p, "Contents", "marker"), []byte(v), 0o644)
	}
	r.runner = &fakeRunner{script: func(name string, args ...string) ([]byte, error, bool) {
		if name == "open" {
			r.opened = append(r.opened, strings.Join(args, " "))
			return nil, nil, true
		}
		return nil, nil, false
	}}
	useRunner(t, r.runner)
	old := NotePath
	NotePath = func() string { return filepath.Join(r.dir, "note.txt") }
	t.Cleanup(func() { NotePath = old })
	return r
}

func (r *installRig) marker(t *testing.T, app string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(app, "Contents", "marker"))
	if err != nil {
		return "<" + err.Error() + ">"
	}
	return string(b)
}

func (r *installRig) leftovers() []string {
	var out []string
	ents, _ := os.ReadDir(filepath.Dir(r.target))
	for _, e := range ents {
		if e.Name() != "Zenmark.app" {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestInstallSwap(t *testing.T) {
	r := newInstallRig(t)
	// The old app is "running" as a child that exits after a moment: the helper must wait.
	cmd := exec.Command("sleep", "0.4")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go cmd.Wait()
	start := time.Now()
	if err := Install(cmd.Process.Pid, r.staged, r.target); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 300*time.Millisecond {
		t.Errorf("did not wait for the app to quit (%v)", time.Since(start))
	}
	if got := r.marker(t, r.target); got != "new" {
		t.Errorf("target holds %q", got)
	}
	if l := r.leftovers(); len(l) != 0 {
		t.Errorf("left over: %v", l)
	}
	if _, err := os.Stat(r.staged); err != nil {
		t.Error("the staged copy must stay until the new app removes the cache")
	}
	if len(r.opened) != 1 || r.opened[0] != r.target {
		t.Errorf("open calls: %v", r.opened)
	}
	if ReadNote() != "" {
		t.Errorf("note after success: %q", ReadNote())
	}
}

func TestInstallRestoresOld(t *testing.T) {
	r := newInstallRig(t)
	oldRename := rename
	rename = func(from, to string) error {
		if to == r.target && strings.Contains(from, ".new") {
			return errors.New("disk full")
		}
		return oldRename(from, to)
	}
	t.Cleanup(func() { rename = oldRename })

	err := Install(0, r.staged, r.target)
	if err == nil {
		t.Fatal("a failed rename was not reported")
	}
	if got := r.marker(t, r.target); got != "old" {
		t.Errorf("the old app was not put back: %q", got)
	}
	if l := r.leftovers(); len(l) != 0 {
		t.Errorf("left over: %v", l)
	}
	if len(r.opened) != 1 || r.opened[0] != r.target {
		t.Errorf("the old app must be started again: %v", r.opened)
	}
	if !strings.Contains(ReadNote(), "could not be installed") {
		t.Errorf("note: %q", ReadNote())
	}
}

func TestInstallCopyFails(t *testing.T) {
	r := newInstallRig(t)
	r.runner.script = func(name string, args ...string) ([]byte, error, bool) {
		if name == "ditto" {
			return []byte("no space"), errors.New("exit 1"), true
		}
		if name == "open" {
			r.opened = append(r.opened, strings.Join(args, " "))
			return nil, nil, true
		}
		return nil, nil, false
	}
	if err := Install(0, r.staged, r.target); err == nil {
		t.Fatal("no error")
	}
	if got := r.marker(t, r.target); got != "old" {
		t.Errorf("target: %q", got)
	}
	if l := r.leftovers(); len(l) != 0 {
		t.Errorf("left over: %v", l)
	}
	if ReadNote() == "" {
		t.Error("no note")
	}
}

func TestInstallWaitTimesOut(t *testing.T) {
	r := newInstallRig(t)
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	old := WaitTimeout
	WaitTimeout = 200 * time.Millisecond
	t.Cleanup(func() { WaitTimeout = old })
	if err := Install(cmd.Process.Pid, r.staged, r.target); err == nil {
		t.Fatal("did not time out")
	}
	if got := r.marker(t, r.target); got != "old" {
		t.Errorf("target changed: %q", got)
	}
	if len(r.opened) != 0 {
		// The old app is still running; it is not started a second time.
		t.Errorf("open calls: %v", r.opened)
	}
}

func TestInstallRefusesBadPaths(t *testing.T) {
	r := newInstallRig(t)
	for _, c := range [][2]string{
		{"relative/Zenmark.app", r.target},
		{r.staged, "relative/Zenmark.app"},
		{r.staged, r.dir}, // not an .app
		{filepath.Join(r.dir, "missing.app"), r.target},
		{r.staged, r.staged}, // the same folder
	} {
		if err := Install(0, c[0], c[1]); err == nil {
			t.Errorf("Install(%q, %q) accepted", c[0], c[1])
		}
	}
	if got := r.marker(t, r.target); got != "old" {
		t.Errorf("target changed: %q", got)
	}
}
