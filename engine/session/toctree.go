package session

import (
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// filePages lists files (workspace paths, .md pages only) matching a glob, in
// path order, with empty titles and frontmatter; at most plugins.MaxPages.
// The session gives it to Renderer.Links while it builds the index, when
// Context.Pages (which needs the finished index) does not exist yet.
func filePages(files []string) func(glob string) []plugins.PageInfo {
	var pages []string
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f), ".md") {
			pages = append(pages, f)
		}
	}
	sort.Strings(pages)
	return func(glob string) []plugins.PageInfo {
		if !plugins.ValidGlob(glob) {
			return nil
		}
		var out []plugins.PageInfo
		for _, p := range pages {
			if plugins.MatchGlob(glob, p) {
				out = append(out, plugins.PageInfo{Path: p})
				if len(out) >= plugins.MaxPages {
					break
				}
			}
		}
		return out
	}
}
