//go:build !windows

package workspace

import "path/filepath"

// realPath is p with every symlink resolved (the path containment is checked on).
func realPath(p string) (string, error) { return filepath.EvalSymlinks(p) }
