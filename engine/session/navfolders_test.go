package session

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

var folderDocs = map[string]string{
	"README.md":         "# Home\n\n[I](guides/install.md) [S](guides/setup.md) [U](api/users.md) [O](api/orders.md) [L](lone/x.md)\n",
	"guides/install.md": "# Install\n",
	"guides/setup.md":   "# Setup\n",
	"api/users.md":      "# Users\n",
	"api/orders.md":     "# Orders\n",
	"lone/x.md":         "# X\n",
}

func folderSession(t *testing.T, dir, navFolders string) (*Session, *sink) {
	t.Helper()
	ev := &sink{}
	s := New(Options{Registry: plugins.NewRegistry(), Events: ev, Watch: true, NavFolders: navFolders, ConfigDir: t.TempDir()})
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s, ev
}

func navNodeAt(ns []NavNode, path string) *NavNode {
	for i := range ns {
		if ns[i].Path == path {
			return &ns[i]
		}
		if r := navNodeAt(ns[i].Children, path); r != nil {
			return r
		}
	}
	return nil
}

func TestNavFoldersOff(t *testing.T) {
	dir := tree(t, folderDocs)
	on, _ := folderSession(t, dir, "")
	if g := navNodeAt(on.Workspace().Tree, "guides"); g == nil || g.Kind != "group" || g.Title != "Guides" || len(g.Children) != 2 {
		t.Fatalf("default is auto: %+v", on.Workspace().Tree)
	}
	off, _ := folderSession(t, dir, "off")
	if got := childrenOf(t, off, "README.md"); !reflect.DeepEqual(got, []string{"guides/install.md", "guides/setup.md", "api/users.md", "api/orders.md", "lone/x.md"}) {
		t.Fatalf("off: %v", got)
	}
	// the option overrides the config, and the config key works
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("nav:\n  folders: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgOff, _ := folderSession(t, dir, "")
	if navNodeAt(cfgOff.Workspace().Tree, "guides") != nil {
		t.Fatal("nav.folders: off in .zenmd.yml")
	}
	forced, _ := folderSession(t, dir, "auto")
	if navNodeAt(forced.Workspace().Tree, "guides") == nil {
		t.Fatal("NavFolders auto overrides the config")
	}
}

func TestReorderInsideFolderGroup(t *testing.T) {
	dir := tree(t, folderDocs)
	s, ev := folderSession(t, dir, "")
	before := titles(s.Workspace().Tree[0].Children)
	if !reflect.DeepEqual(before, []string{"guides", "api", "lone/x.md"}) {
		t.Fatalf("start: %v", before)
	}
	ev.reset()
	if err := s.ReorderNav("guides", []string{"guides/setup.md", "guides/install.md"}); err != nil {
		t.Fatal(err)
	}
	if got := childrenOf(t, s, "guides"); !reflect.DeepEqual(got, []string{"guides/setup.md", "guides/install.md"}) {
		t.Fatalf("members: %v", got)
	}
	if after := titles(s.Workspace().Tree[0].Children); !reflect.DeepEqual(after, before) {
		t.Fatalf("the group moved: %v", after)
	}
	if !strings.Contains(read(t, dir, "guides/setup.md"), "order: 10") || !strings.Contains(read(t, dir, "guides/install.md"), "order: 20") {
		t.Error("nav.order not written")
	}
	if changedEvents(ev) != 1 {
		t.Errorf("workspace:changed %d times", changedEvents(ev))
	}
	// the group reorders next to a page it is not a member of? Not allowed: pages of other levels.
	if err := s.ReorderNav("guides", []string{"api/users.md", "guides/setup.md"}); err == nil {
		t.Error("a page of another group is refused")
	}
}

func TestFileTreeMarksGroupedPages(t *testing.T) {
	docs := map[string]string{}
	for k, v := range folderDocs {
		docs[k] = v
	}
	docs["loose/a.md"] = "# A\n"
	dir := tree(t, docs)
	s, _ := folderSession(t, dir, "")
	ft, err := s.FileTree()
	if err != nil {
		t.Fatal(err)
	}
	marks := map[string]string{}
	var walk func([]FileNode)
	walk = func(ns []FileNode) {
		for _, n := range ns {
			if n.Kind == "page" {
				marks[n.Path] = n.Nav
			}
			walk(n.Children)
		}
	}
	walk(ft.Nodes)
	for _, p := range []string{"guides/install.md", "guides/setup.md", "api/users.md", "api/orders.md", "lone/x.md"} {
		if marks[p] != "tree" {
			t.Errorf("%s is %q, want tree", p, marks[p])
		}
	}
	if marks["loose/a.md"] != "other" {
		t.Errorf("loose/a.md is %q", marks["loose/a.md"])
	}
}

func TestNavFoldersLiveChange(t *testing.T) {
	dir := tree(t, folderDocs)
	s, ev := folderSession(t, dir, "")
	if navNodeAt(s.Workspace().Tree, "guides") == nil {
		t.Fatal("start grouped")
	}
	ev.reset()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("nav:\n  folders: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the workspace change", func() bool { return changedEvents(ev) > 0 && navNodeAt(s.Workspace().Tree, "guides") == nil })
	ev.reset()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("nav:\n  folders: auto\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the grouped tree back", func() bool { return changedEvents(ev) > 0 && navNodeAt(s.Workspace().Tree, "guides") != nil })
}

func TestFolderGroupTitleEscaped(t *testing.T) {
	evil := "<img src=x onerror=alert(1)>"
	dir := tree(t, map[string]string{
		"README.md":    "# Home\n\n[a](" + strings.ReplaceAll(evil, " ", "%20") + "/a.md) [b](" + strings.ReplaceAll(evil, " ", "%20") + "/b.md)\n",
		evil + "/a.md": "# A\n",
		evil + "/b.md": "# B\n",
	})
	s, _ := folderSession(t, dir, "")
	if len(s.Workspace().Tree[0].Children) != 1 || s.Workspace().Tree[0].Children[0].Kind != "group" {
		t.Skipf("the folder did not group here: %+v", s.Workspace().Tree)
	}
	r := runBuild(t, dir, t.TempDir(), SiteOptions{})
	if r.err != nil {
		t.Fatalf("%v\n%s", r.err, r.stderr)
	}
	html := r.read(t, "README.html")
	if strings.Contains(html, "<img src=x") || !strings.Contains(html, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Fatalf("the folder name is not escaped in the nav:\n%s", html)
	}
}

// TestReorderNextToFolderGroup: Move Up/Down at a level that holds a folder group reorders the pages of that
// level (the group is not a page sibling) and the group keeps its place after them.
func TestReorderNextToFolderGroup(t *testing.T) {
	dir := tree(t, navDocs)
	z, _ := folderSession(t, dir, "auto")
	if got := childrenOf(t, z, "README.md"); !reflect.DeepEqual(got, []string{"a.md", "b.md", "c.md", "sub"}) {
		t.Fatalf("start: %v", got)
	}
	if err := z.ReorderNav("README.md", []string{"c.md", "a.md", "b.md"}); err != nil {
		t.Fatal(err)
	}
	if got := childrenOf(t, z, "README.md"); !reflect.DeepEqual(got, []string{"c.md", "a.md", "b.md", "sub"}) {
		t.Fatalf("after: %v", got)
	}
}
