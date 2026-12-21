//go:build unix

package extplugins

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// H3: a FIFO as plugin.yml or inside the folder never blocks and rejects the plugin.
func TestH3FIFOIsRejectedNotOpened(t *testing.T) {
	root := t.TempDir()
	pdir := filepath.Join(root, "x")
	os.MkdirAll(pdir, 0o755)
	fifo := filepath.Join(pdir, "plugin.yml")
	if err := syscall.Mkfifo(fifo, 0o644); err != nil {
		t.Fatal(err)
	}
	unblock := func() { f, _ := os.OpenFile(fifo, os.O_WRONLY, 0); f.Close() }
	var inv []Invalid
	within(t, 2*time.Second, unblock, func() { _, inv = Scan(root) })
	if len(inv) != 1 || inv[0].Problem == "" {
		t.Fatalf("want one rejected folder, got %v", inv)
	}

	pdir2 := writePlugin(t, root, "y", strings.Replace(blockYML, "id: x", "id: y", 1), nil)
	fifo2 := filepath.Join(pdir2, "pipe")
	syscall.Mkfifo(fifo2, 0o644)
	unblock2 := func() { f, _ := os.OpenFile(fifo2, os.O_WRONLY, 0); f.Close() }
	var err error
	within(t, 2*time.Second, unblock2, func() { _, err = Load(pdir2) })
	if err == nil || !strings.Contains(err.Error(), "special file") {
		t.Fatalf("a FIFO in the folder: %v", err)
	}
}
