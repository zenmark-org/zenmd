package desktop

import (
	"path/filepath"
	"strings"
)

// secondLaunchPaths is what a second launch of the app asks the running one to open (packaging/windows: Windows
// starts a new process for "Open with" and for the Jump List, and single-instance hands its arguments over).
// Flags and the program itself are left out; a relative path is made absolute against the launch's working folder.
// handleDrop then picks the folder or markdown file among them, as it does for files dropped on the window.
func secondLaunchPaths(args []string, workingDir string) []string {
	var out []string
	for i, a := range args {
		if i == 0 && strings.HasSuffix(strings.ToLower(a), ".exe") {
			continue // the program
		}
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		if !filepath.IsAbs(a) && workingDir != "" {
			a = filepath.Join(workingDir, a)
		}
		out = append(out, filepath.Clean(a))
	}
	return out
}
