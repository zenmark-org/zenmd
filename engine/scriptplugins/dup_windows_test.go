//go:build windows

package scriptplugins

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// redirectStderr points the process's standard output at its standard error,
// so anything a script prints can't corrupt the protocol pipe. On Windows a
// file handle can't be copied over another one, so it is SetStdHandle plus
// Go's own os.Stdout.
func TestRedirectStderrWindows(t *testing.T) {
	dir := t.TempDir()
	errf, err := os.Create(filepath.Join(dir, "err"))
	if err != nil {
		t.Fatal(err)
	}
	defer errf.Close()
	outf, err := os.Create(filepath.Join(dir, "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer outf.Close()

	oldStd, _ := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	oldOut := os.Stdout
	defer func() {
		_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, oldStd)
		os.Stdout = oldOut
	}()
	os.Stdout = outf

	if err := redirectStderr(errf, os.Stdout); err != nil {
		t.Fatal(err)
	}
	h, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if err != nil || h != windows.Handle(errf.Fd()) {
		t.Errorf("the standard output handle is %v (%v), want the stderr file's %v", h, err, errf.Fd())
	}
	if _, err := os.Stdout.WriteString("hello"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "err"))
	if string(got) != "hello" {
		t.Errorf("stderr file holds %q, want it to hold what was written to stdout", got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "out")); len(b) != 0 {
		t.Errorf("stdout file holds %q, want nothing", b)
	}
}

// dupFile makes a second handle for the same file: the protocol's own copy of
// standard output, which stays after standard output is redirected.
func TestDupFileWindows(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "f"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := dupFile(f)
	if err != nil {
		t.Fatal(err)
	}
	if d.Fd() == f.Fd() {
		t.Error("the copy is the same handle")
	}
	f.Close()
	if _, err := d.WriteString("x"); err != nil {
		t.Errorf("the copy does not outlive the original: %v", err)
	}
	d.Close()
}
