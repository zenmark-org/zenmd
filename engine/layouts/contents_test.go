package layouts

import (
	"fmt"
	"testing"
)

// treeSite answers Children from a map of page path to the pages under it.
type treeSite struct {
	fakeSite
	tree map[string][]Child
}

func (s *treeSite) Children(path string) []Child { s.calls++; return s.tree[path] }

func count(es []Entry) int {
	n := 0
	for _, e := range es {
		n += 1 + count(e.Children)
	}
	return n
}

func levels(es []Entry) int {
	d := 0
	for _, e := range es {
		d = max(d, 1+levels(e.Children))
	}
	return d
}

func TestContentsDepth(t *testing.T) {
	site := &treeSite{tree: map[string][]Child{
		"README.md": {{Title: "Recipes <b>", Path: "r.md"}, {Title: "About", Path: "a.md"}},
		"r.md":      {{Title: "Soups", Path: "s.md"}},
		"s.md":      {{Title: "Bean soup", Path: "b.md"}},
		"b.md":      {{Title: "Too deep", Path: "d.md"}},
	}}
	d := &Data{Path: "README.md", site: site}
	for _, c := range []struct{ depth, levels int }{{-4, 1}, {0, 1}, {1, 1}, {2, 2}, {3, 3}, {9, 3}} {
		if got := levels(d.Contents(c.depth)); got != c.levels {
			t.Errorf("depth %d gives %d levels, want %d", c.depth, got, c.levels)
		}
	}
	es := d.Contents(3)
	if len(es) != 2 || es[0].Title != "Recipes <b>" || es[0].Path != "r.md" || es[1].Path != "a.md" {
		t.Errorf("top level: %+v", es)
	}
	if es[0].Children[0].Children[0].Path != "b.md" {
		t.Errorf("third level: %+v", es[0].Children)
	}

	// The site is not asked below the depth shown.
	site.calls = 0
	d.Contents(1)
	if site.calls != 1 {
		t.Errorf("depth 1 asked the site %d times", site.calls)
	}
}

func TestContentsEmpty(t *testing.T) {
	if es := (&Data{Path: "a.md"}).Contents(2); len(es) != 0 {
		t.Errorf("no site: %+v", es)
	}
	if es := (&Data{Path: "README.md", site: &treeSite{}}).Contents(2); len(es) != 0 {
		t.Errorf("only the home: %+v", es)
	}
}

func TestContentsCut(t *testing.T) {
	tree := map[string][]Child{}
	for i := range 20 {
		top := fmt.Sprintf("t%d.md", i)
		tree["README.md"] = append(tree["README.md"], Child{Title: top, Path: top})
		for j := range 29 {
			p := fmt.Sprintf("t%d/%d.md", i, j)
			tree[top] = append(tree[top], Child{Title: p, Path: p})
		}
	}
	es := (&Data{Path: "README.md", site: &treeSite{tree: tree}}).Contents(2) // 600 entries
	if n := count(es); n != 500 {
		t.Errorf("%d entries, want 500", n)
	}
	// The order is the sidebar's: the first entries are kept.
	if es[0].Path != "t0.md" || es[0].Children[28].Path != "t0/28.md" || len(es) != 17 {
		t.Errorf("%d top entries", len(es))
	}
}

func TestLongContents(t *testing.T) {
	d := &Data{}
	mk := func(top, under int) []Entry {
		es := make([]Entry, top)
		for i := range es {
			es[i].Children = make([]Entry, under)
		}
		return es
	}
	if d.LongContents(mk(12, 1)) || !d.LongContents(mk(5, 4)) || d.LongContents(nil) {
		t.Error("long is more than 24 entries, all levels counted")
	}
}
