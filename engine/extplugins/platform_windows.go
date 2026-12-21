//go:build windows

package extplugins

import (
	"os"
	"path/filepath"
	"strings"
)

var programExts = []string{".exe", ".cmd", ".bat", ".com"}

// isExecutable reports whether fi (of the file at path) is a program that can
// be started: Windows has no execute bit, so a regular file with an extension
// that runs.
func isExecutable(fi os.FileInfo, path string) bool {
	if !fi.Mode().IsRegular() {
		return false
	}
	ext := strings.ToLower(filepath.Ext(path))
	for _, e := range programExts {
		if ext == e {
			return true
		}
	}
	return false
}

// programNames are the file names tried for a program name on PATH: the name
// itself when it has an extension that runs, else with each of them.
func programNames(prog string) []string {
	ext := strings.ToLower(filepath.Ext(prog))
	for _, e := range programExts {
		if ext == e {
			return []string{prog}
		}
	}
	out := make([]string, 0, len(programExts))
	for _, e := range programExts {
		out = append(out, prog+e)
	}
	return out
}

// systemToolDirs: Windows has no fixed places beyond PATH.
func systemToolDirs() []string { return nil }

// passEnv is what else a backend gets of the environment on Windows: without
// SystemRoot and a temp folder, many programs cannot even start.
func passEnv() []string {
	var env []string
	for _, k := range []string{"SystemRoot", "SystemDrive", "windir", "ComSpec", "PATHEXT", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// openNoBlock opens a file for reading. Windows has no O_NONBLOCK; a named
// pipe can't be opened as a plain file path here, and the caller checks the
// opened file is regular.
func openNoBlock(path string) (*os.File, error) { return os.Open(path) }
