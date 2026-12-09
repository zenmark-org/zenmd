package updates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunningAndReady(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if AppRunning(dir) {
		t.Error("running without a marker")
	}
	if err := MarkRunning(dir, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if !AppRunning(dir) {
		t.Error("not running with this process' marker")
	}
	ClearRunning(dir)
	if AppRunning(dir) {
		t.Error("running after the marker was removed")
	}
	// A marker of a process that is gone (a crash) does not count.
	MarkRunning(dir, 1<<22+12345)
	if AppRunning(dir) {
		t.Error("a stale marker counts as running")
	}

	if _, ok := ReadReady(dir); ok {
		t.Error("ready from nowhere")
	}
	want := Ready{Version: "0.9.1", Notes: "n", Date: "2026-12-20", DMG: "/c/0.9.1/a.dmg", App: "/c/0.9.1/Zenmark.app"}
	if err := WriteReady(dir, want); err != nil {
		t.Fatal(err)
	}
	if got, ok := ReadReady(dir); !ok || got != want {
		t.Errorf("ready: %+v %v", got, ok)
	}
	ClearReady(dir)
	if _, ok := ReadReady(dir); ok {
		t.Error("ready after clear")
	}
}
