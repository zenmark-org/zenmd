//go:build windows

package catalog

import "testing"

// mkfifo skips: Windows has no FIFO files in a folder.
func mkfifo(t testing.TB, _ string) {
	t.Helper()
	t.Skip("no FIFO files on Windows")
}
