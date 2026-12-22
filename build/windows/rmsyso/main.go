// Command rmsyso removes the wails_windows_*.syso files a Windows build leaves in the repository root, so a later
// build for another system or architecture does not link them (no rm on a Windows shell).
package main

import (
	"os"
	"path/filepath"
)

func main() {
	files, _ := filepath.Glob("wails_windows_*.syso")
	for _, f := range files {
		_ = os.Remove(f)
	}
}
