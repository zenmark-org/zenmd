package session

import (
	"fmt"
	"reflect"
	"sort"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// pagesView is the folder's pages as Context.Pages gives them to built-in plugins: the paths, titles and
// frontmatter the index was built from. It is made once per index and never changes, so a render may keep
// using it after the session has moved on, and it reads nothing from the folder.
type pagesView struct {
	root    string
	entries []pageEntry // in path order
}

type pageEntry struct {
	path, title string
	fm          map[string]any
}

func newPagesView(root string, files []string, fms map[string]map[string]any, title func(string) string) *pagesView {
	paths := append([]string(nil), files...)
	sort.Strings(paths)
	v := &pagesView{root: root, entries: make([]pageEntry, 0, len(paths))}
	for _, p := range paths {
		fm := fms[p]
		if fm == nil {
			fm = map[string]any{}
		}
		v.entries = append(v.entries, pageEntry{path: p, title: title(p), fm: fm})
	}
	return v
}

// list is Context.Pages: the pages whose path matches glob, in path order, at most plugins.MaxPages, each with
// a copy of its frontmatter that no one else holds.
func (v *pagesView) list(glob string) []plugins.PageInfo {
	var out []plugins.PageInfo
	for _, e := range v.entries {
		if len(out) >= plugins.MaxPages {
			break
		}
		if plugins.MatchGlob(glob, e.path) {
			out = append(out, plugins.PageInfo{Path: e.path, Title: e.title, Frontmatter: cloneMap(e.fm)})
		}
	}
	return out
}

func (v *pagesView) has(path string) bool {
	i := sort.Search(len(v.entries), func(i int) bool { return v.entries[i].path >= path })
	return i < len(v.entries) && v.entries[i].path == path
}

// same reports whether o lists the same pages with the same frontmatter and titles.
func (v *pagesView) same(o *pagesView) bool {
	if len(v.entries) != len(o.entries) {
		return false
	}
	for i, e := range v.entries {
		f := o.entries[i]
		if e.path != f.path || e.title != f.title || !reflect.DeepEqual(e.fm, f.fm) {
			return false
		}
	}
	return true
}

func cloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneMap(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = cloneValue(e)
		}
		return out
	}
	return v
}

// pagesUsed is told by the renderer which page called Context.Pages, so that page is shown again when the
// folder's pages change.
func (s *Session) pagesUsed(page string) {
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	if s.pageUsers == nil {
		s.pageUsers = map[string]bool{}
	}
	s.pageUsers[page] = true
}

// forgetPagesUser clears what is known about page before it renders again: it is a user of Context.Pages
// only if this render calls it.
func (s *Session) forgetPagesUser(page string) {
	s.usersMu.Lock()
	delete(s.pageUsers, page)
	s.usersMu.Unlock()
}

// pagesUsersLocked is the pages that used Context.Pages and still exist, in path order.
func (s *Session) pagesUsersLocked() []string {
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	var out []string
	for p := range s.pageUsers {
		if s.pview != nil && s.pview.has(p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// setPagesLocked makes view the folder's pages. When they differ from the last view of the same folder (a
// page was added or removed, or a frontmatter or title changed) the pages that used Context.Pages are due to
// be shown again (pagesStale); another folder starts afresh.
func (s *Session) setPagesLocked(view *pagesView) {
	if s.pview != nil && s.pview.root == view.root {
		if !s.pview.same(view) {
			s.pagesStale = true
		}
	} else {
		s.pagesStale = false
		s.usersMu.Lock()
		s.pageUsers = nil
		s.usersMu.Unlock()
	}
	s.pview = view
}

// pluginProblems runs the CheckPage hook of the built-in plugins enabled for the page and returns what they
// found as structure problems, `plugin "<id>": <message>`. Nothing runs when check.structure is off or the
// environment has no renderer (a site build).
func (e structEnv) pluginProblems(path string, src []byte) []StructureProblem {
	if e.r == nil || !e.cfg.Check("structure") {
		return nil
	}
	var out []StructureProblem
	for _, p := range e.r.CheckPage(path, src) {
		out = append(out, StructureProblem{
			Rule: "plugin", Message: fmt.Sprintf("plugin %q: %s", p.Plugin, p.Message), Severity: p.Severity,
			Line: p.Line, Source: "plugin " + p.Plugin, Plugin: p.Plugin,
		})
	}
	return out
}
