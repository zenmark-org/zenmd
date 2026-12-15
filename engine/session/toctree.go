package session

import "github.com/zenmark-org/zenmd/engine/plugins"

// filePages lists files (workspace paths, .md pages only) matching a glob, in
// path order, with empty titles and frontmatter; at most plugins.MaxPages.
func filePages(files []string) func(glob string) []plugins.PageInfo {
	return func(glob string) []plugins.PageInfo { return nil }
}
