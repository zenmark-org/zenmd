//go:build unix

package extplugins

import (
	"os"
	"syscall"
)

// isExecutable reports whether fi (of the file at path) is a program that can
// be started: a regular file with an execute bit.
func isExecutable(fi os.FileInfo, _ string) bool {
	return fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// programNames are the file names tried for a program name on PATH.
func programNames(prog string) []string { return []string{prog} }

// systemToolDirs are the usual places of command line tools, after PATH (an
// app started from the Finder has a short PATH).
func systemToolDirs() []string {
	return []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin", "/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
}

// passEnv is what else a backend gets of the environment on this OS.
func passEnv() []string { return nil }

// openNoBlock opens a file for reading without blocking, so a pipe swapped in
// after a check cannot hang it.
func openNoBlock(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
