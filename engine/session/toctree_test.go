package session

import (
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

func TestFilePages(t *testing.T) {
	pages := filePages([]string{"index.md", "guide/a.md", "guide/b.md", "guide/pic.png", "guide/sub/c.md", "notes.markdown", "z.md"})
	paths := func(glob string) []string {
		var out []string
		for _, p := range pages(glob) {
			if p.Title != "" || p.Frontmatter != nil && len(p.Frontmatter) != 0 {
				t.Errorf("%s: title or frontmatter set: %+v", p.Path, p)
			}
			out = append(out, p.Path)
		}
		return out
	}
	if got, want := paths("guide/*"), []string{"guide/a.md", "guide/b.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("guide/*: %v", got)
	}
	if got, want := paths("guide/**"), []string{"guide/a.md", "guide/b.md", "guide/sub/c.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("guide/**: %v", got)
	}
	if got := paths(""); len(got) != 5 || got[0] != "guide/a.md" {
		t.Errorf("every page, in path order: %v", got)
	}
	if got := paths("../*"); got != nil {
		t.Errorf("outside: %v", got)
	}
	var many []string
	for i := 0; i < plugins.MaxPages+10; i++ {
		many = append(many, "d/"+strconv.Itoa(100000+i)+".md")
	}
	if n := len(filePages(many)("")); n != plugins.MaxPages {
		t.Errorf("capped at %d, got %d", plugins.MaxPages, n)
	}
}

func TestNavFollowsToctree(t *testing.T) {
	dir := tree(t, map[string]string{
		".zenmd.yml": "markdown:\n  dialects: [myst]\n",
		"index.md":   "# Home\n\n```{toctree}\nMy page name <page1>\npage2\n```\n",
		"page1.md":   "# Page One\n",
		"page2.md":   "# Page Two\n",
		"lonely.md":  "# Lonely\n",
	})
	s := New(Options{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Registry: builtins.Plugins(), Dialects: builtins.Dialects(), Events: &sink{}, Runtime: stubAssets()})
	t.Cleanup(s.Close)
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	if got := childrenOf(t, s, "index.md"); !reflect.DeepEqual(got, []string{"page1.md", "page2.md"}) {
		t.Fatalf("under Home: %v", got)
	}
	p1 := navNodeAt(s.Workspace().Tree, "page1.md")
	p2 := navNodeAt(s.Workspace().Tree, "page2.md")
	if p1 == nil || p1.Title != "Page One" || p2 == nil || p2.Title != "Page Two" {
		t.Errorf("titles: %+v %+v", p1, p2)
	}
	other := navNodeAt(s.Workspace().Tree, "lonely.md")
	if other == nil {
		t.Fatal("lonely.md is missing")
	}
	for _, n := range s.Workspace().Tree {
		if n.Path == "page1.md" || n.Path == "page2.md" {
			t.Errorf("%s is at the top, not under Home", n.Path)
		}
	}
}
