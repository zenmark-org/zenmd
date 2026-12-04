package installcli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeApp(t *testing.T, root string) string {
	t.Helper()
	app := filepath.Join(root, "Zenmark.app")
	macos := filepath.Join(app, "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(macos, "zenmd"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(macos, "zenmd")
}

func TestInstallReport(t *testing.T) {
	root := t.TempDir()
	target := fakeApp(t, root)
	l := Linker{Dir: filepath.Join(root, "bin"), Target: target}
	if got := l.State(); got != Absent {
		t.Fatalf("state before = %v", got)
	}
	r := l.Install()
	if r.Err != nil || len(r.Warnings) != 0 {
		t.Fatalf("report %+v", r)
	}
	if len(r.Linked) == 0 || !strings.HasSuffix(r.Linked[0], "zenmd") {
		t.Errorf("linked %v", r.Linked)
	}
	if got := l.State(); got != Ours {
		t.Fatalf("state after = %v", got)
	}
	r = l.Uninstall()
	if r.Err != nil || len(r.Removed) == 0 {
		t.Fatalf("uninstall %+v", r)
	}
	if got := l.State(); got != Absent {
		t.Fatalf("state after uninstall = %v", got)
	}
}

func TestForeignIsNeverOverwritten(t *testing.T) {
	root := t.TempDir()
	target := fakeApp(t, root)
	dir := filepath.Join(root, "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(dir, "zenmd")
	if err := os.WriteFile(mine, []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	l := Linker{Dir: dir, Target: target}
	if got := l.State(); got != Foreign {
		t.Fatalf("state = %v", got)
	}
	r := l.Install()
	if len(r.Warnings) == 0 {
		t.Errorf("no warning: %+v", r)
	}
	for _, s := range r.Linked {
		if strings.Contains(s, "zenmd ->") {
			t.Errorf("linked over a foreign file: %s", s)
		}
	}
	if b, _ := os.ReadFile(mine); string(b) != "mine" {
		t.Errorf("file replaced: %q", b)
	}
	l.Uninstall()
	if b, _ := os.ReadFile(mine); string(b) != "mine" {
		t.Errorf("uninstall removed a foreign file: %q", b)
	}
}

func TestInstallMissingTarget(t *testing.T) {
	root := t.TempDir()
	r := Linker{Dir: filepath.Join(root, "bin"), Target: filepath.Join(root, "Zenmark.app", "Contents", "MacOS", "zenmd")}.Install()
	if r.Err == nil || !errors.Is(r.Err, ErrNoApp) {
		t.Fatalf("err = %v", r.Err)
	}
}

func TestOnPath(t *testing.T) {
	sep := string(os.PathListSeparator)
	path := "/usr/bin" + sep + "/opt/x/bin/" + sep + "/home/u/.local/bin"
	for dir, want := range map[string]bool{
		"/home/u/.local/bin": true, "/opt/x/bin": true, "/usr/bin": true, "/usr/local/bin": false, "": false,
	} {
		if got := OnPath(dir, path); got != want {
			t.Errorf("OnPath(%q) = %v", dir, got)
		}
	}
}

func TestProfileLine(t *testing.T) {
	home := "/Users/u"
	if got, want := ProfileLine(home+"/.local/bin", home), `export PATH="$HOME/.local/bin:$PATH"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := ProfileLine("/opt/my tools", home), `export PATH="/opt/my tools:$PATH"`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBundleTarget(t *testing.T) {
	root := t.TempDir()
	target := fakeApp(t, root)
	// The running executable may be named differently from zenmd; the link goes to zenmd beside it.
	exe := filepath.Join(filepath.Dir(target), "Zenmark")
	got, ok := BundleTarget(exe)
	if !ok || got != target {
		t.Errorf("BundleTarget = %q, %v", got, ok)
	}
	if _, ok := BundleTarget(filepath.Join(root, "bin", "zenmd")); ok {
		t.Error("a binary outside a .app is not a bundle target")
	}
}
