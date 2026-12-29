package index

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// fb builds with folder grouping on: home README.md, the page title "T:<path>".
func fb(files []string, links map[string][]string, meta map[string]Meta) *Index {
	return BuildWithOptions(files, "README.md", graph(links), title, metas(meta), Options{Folders: true})
}

func gnode(name, path string, children ...Node) Node {
	return Node{Title: name, Path: path, Kind: "group", Children: children}
}

func paths(ns []Node) []string {
	var out []string
	for _, n := range ns {
		if n.Kind == "group" {
			out = append(out, "["+n.Path+"]")
		} else {
			out = append(out, n.Path)
		}
	}
	return out
}

func eq(t *testing.T, got, want []Node) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestFoldersGroupLinkedPages(t *testing.T) {
	files := []string{"README.md", "guides/install.md", "guides/setup.md", "guides/advanced/tuning.md", "api/users.md", "api/orders.md"}
	links := map[string][]string{"README.md": {"guides/install.md", "guides/setup.md", "guides/advanced/tuning.md", "api/users.md", "api/orders.md"}}
	got := fb(files, links, nil).Tree()
	want := []Node{page("README.md",
		gnode("Guides", "guides", page("guides/install.md"), page("guides/setup.md"), page("guides/advanced/tuning.md")),
		gnode("Api", "api", page("api/users.md"), page("api/orders.md")),
	)}
	eq(t, got, want)
}

func TestFoldersLoneAndSameFolderStayFlat(t *testing.T) {
	files := []string{"README.md", "a.md", "b.md", "lone/x.md", "pair/p.md", "pair/q.md", "docs/x.md", "docs/y.md", "docs/sub/z.md"}
	links := map[string][]string{
		"README.md":     {"a.md", "lone/x.md", "b.md", "pair/p.md", "pair/q.md"},
		"docs/x.md":     {"docs/y.md", "docs/sub/z.md", "README.md"},
		"docs/sub/z.md": {},
	}
	// docs/x.md is linked from nowhere; link it from b.md
	links["b.md"] = []string{"docs/x.md"}
	got := fb(files, links, nil).Tree()
	want := []Node{page("README.md",
		page("a.md"), page("lone/x.md"),
		page("b.md", page("docs/x.md", page("docs/y.md"), page("docs/sub/z.md"))),
		gnode("Pair", "pair", page("pair/p.md"), page("pair/q.md")),
	)}
	eq(t, got, want)

	// children outside the page's folder are never grouped
	files = []string{"README.md", "a/x.md", "other/p.md", "other/q.md"}
	links = map[string][]string{"README.md": {"a/x.md"}, "a/x.md": {"other/p.md", "other/q.md"}}
	got = fb(files, links, nil).Tree()
	want = []Node{page("README.md", page("a/x.md", page("other/p.md"), page("other/q.md")))}
	eq(t, got, want)
}

func TestFoldersPlacementAndOrder(t *testing.T) {
	files := []string{"README.md", "a.md", "g/z.md", "b.md", "g/m.md", "g/a.md", "c.md"}
	links := map[string][]string{"README.md": {"a.md", "g/z.md", "b.md", "g/m.md", "g/a.md", "c.md"}}
	// the group sits at its first member's place
	got := fb(files, links, nil)
	if p := paths(got.Tree()[0].Children); !reflect.DeepEqual(p, []string{"a.md", "[g]", "b.md", "c.md"}) {
		t.Fatalf("placement: %v", p)
	}
	if p := paths(got.Tree()[0].Children[1].Children); !reflect.DeepEqual(p, []string{"g/z.md", "g/m.md", "g/a.md"}) {
		t.Fatalf("members keep their order: %v", p)
	}
	// nav.order orders inside the group
	ix := fb(files, links, map[string]Meta{"g/a.md": {Order: ip(1)}, "g/m.md": {Order: ip(2)}})
	if p := paths(ix.Tree()[0].Children[1].Children); !reflect.DeepEqual(p, []string{"g/a.md", "g/m.md", "g/z.md"}) {
		t.Fatalf("nav.order: %v", p)
	}
	if p := paths(ix.Tree()[0].Children); !reflect.DeepEqual(p, []string{"a.md", "[g]", "b.md", "c.md"}) {
		t.Fatalf("group stays put when its members get an order: %v", p)
	}
	// nav.sort: title sorts inside the group (and the group goes where its first sorted member is)
	ix = fb(files, links, map[string]Meta{"README.md": {Sort: "title"}})
	if p := paths(ix.Tree()[0].Children); !reflect.DeepEqual(p, []string{"a.md", "b.md", "c.md", "[g]"}) {
		t.Fatalf("sorted: %v", p)
	}
	for _, c := range ix.Tree()[0].Children {
		if c.Kind == "group" {
			if p := paths(c.Children); !reflect.DeepEqual(p, []string{"g/a.md", "g/m.md", "g/z.md"}) {
				t.Fatalf("nav.sort inside: %v", p)
			}
		}
	}
}

func TestFoldersNested(t *testing.T) {
	files := []string{"README.md", "guides/a.md", "guides/adv/x.md", "guides/adv/y.md", "guides/solo/s.md", "ref/p.md", "ref/deep/q.md"}
	links := map[string][]string{"README.md": {"guides/a.md", "guides/adv/x.md", "guides/adv/y.md", "guides/solo/s.md", "ref/p.md", "ref/deep/q.md"}}
	got := fb(files, links, nil).Tree()
	want := []Node{page("README.md",
		gnode("Guides", "guides", page("guides/a.md"),
			gnode("Adv", "guides/adv", page("guides/adv/x.md"), page("guides/adv/y.md")),
			page("guides/solo/s.md")),
		gnode("Ref", "ref", page("ref/p.md"), page("ref/deep/q.md")),
	)}
	eq(t, got, want)
}

func TestFoldersIndexHeadsGroup(t *testing.T) {
	files := []string{"README.md", "guides/index.md", "guides/own.md", "guides/a.md", "guides/b.md", "guides/adv/x.md", "guides/adv/y.md"}
	links := map[string][]string{
		"README.md":       {"guides/a.md", "guides/index.md", "guides/b.md", "guides/adv/x.md", "guides/adv/y.md"},
		"guides/index.md": {"guides/own.md"},
	}
	ix := fb(files, links, nil)
	want := []Node{page("README.md",
		page("guides/index.md",
			page("guides/own.md"), page("guides/a.md"), page("guides/b.md"),
			gnode("Adv", "guides/adv", page("guides/adv/x.md"), page("guides/adv/y.md"))),
	)}
	eq(t, ix.Tree(), want)
	bc := ix.Breadcrumb("guides/a.md")
	if len(bc) != 3 || bc[1].Path != "guides/index.md" {
		t.Fatalf("breadcrumb: %+v", bc)
	}
	if bc := ix.Breadcrumb("guides/adv/x.md"); len(bc) != 3 || bc[1].Path != "guides/index.md" {
		t.Fatalf("nested breadcrumb has no crumb for the group: %+v", bc)
	}
}

func TestFoldersReadmeWhenNoIndex(t *testing.T) {
	files := []string{"README.md", "g/README.md", "g/a.md", "g/b.md", "h/index.md", "h/README.md", "h/a.md"}
	links := map[string][]string{"README.md": {"g/a.md", "g/README.md", "g/b.md", "h/a.md", "h/README.md", "h/index.md"}}
	got := fb(files, links, nil).Tree()
	want := []Node{page("README.md",
		page("g/README.md", page("g/a.md"), page("g/b.md")),
		page("h/index.md", page("h/a.md"), page("h/README.md")),
	)}
	eq(t, got, want)
}

func TestFoldersBreadcrumbs(t *testing.T) {
	files := []string{"README.md", "g/a.md", "g/b.md"}
	ix := fb(files, map[string][]string{"README.md": {"g/a.md", "g/b.md"}}, nil)
	bc := ix.Breadcrumb("g/b.md")
	if len(bc) != 2 || bc[0].Path != "README.md" || bc[1].Path != "g/b.md" {
		t.Fatalf("a plain group adds no crumb: %+v", bc)
	}
}

func TestFoldersHiddenDoNotCount(t *testing.T) {
	files := []string{"README.md", "g/a.md", "g/b.md", "h/a.md", "h/b.md", "h/c.md"}
	links := map[string][]string{"README.md": {"g/a.md", "g/b.md", "h/a.md", "h/b.md", "h/c.md"}}
	got := fb(files, links, map[string]Meta{"g/b.md": {Hidden: true}, "h/a.md": {Hidden: true}}).Tree()
	want := []Node{page("README.md", page("g/a.md"), gnode("H", "h", page("h/b.md"), page("h/c.md")))}
	eq(t, got, want)

	// a hidden index does not head the group
	files = []string{"README.md", "g/index.md", "g/a.md", "g/b.md"}
	links = map[string][]string{"README.md": {"g/index.md", "g/a.md", "g/b.md"}}
	got = fb(files, links, map[string]Meta{"g/index.md": {Hidden: true}}).Tree()
	eq(t, got, []Node{page("README.md", gnode("G", "g", page("g/a.md"), page("g/b.md")))})
}

func TestOtherPagesFolderTitles(t *testing.T) {
	files := []string{"README.md", "getting-started/a.md", "01-intro/b.md", "api/c.md"}
	got := Build(files, "README.md", graph(nil), title).Tree()
	other := got[1]
	var titles []string
	for _, c := range other.Children {
		titles = append(titles, c.Title)
	}
	if want := []string{"Getting started", "Intro", "Api"}; !reflect.DeepEqual(sorted(titles), sorted(want)) {
		t.Fatalf("titles %v, want %v", titles, want)
	}
}

func sorted(s []string) []string {
	c := append([]string(nil), s...)
	for i := range c {
		for j := i + 1; j < len(c); j++ {
			if c[j] < c[i] {
				c[i], c[j] = c[j], c[i]
			}
		}
	}
	return c
}

func TestFolderTitle(t *testing.T) {
	for in, want := range map[string]string{
		"getting-started": "Getting started",
		"01-intro":        "Intro",
		"snake_case":      "Snake case",
		"API":             "API",
		"api":             "Api",
		"2024":            "2024",
		"--":              "--",
		"élan":            "Élan",
		"a--b":            "A b",
		"3. Setup":        "Setup",
		"  x  ":           "X",
	} {
		if got := FolderTitle(in); got != want {
			t.Errorf("FolderTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFoldersOffIsLinkTree(t *testing.T) {
	files := []string{"README.md", "guides/install.md", "guides/setup.md", "guides/index.md", "api/users.md", "api/orders.md"}
	links := map[string][]string{"README.md": {"guides/install.md", "guides/setup.md", "guides/index.md", "api/users.md", "api/orders.md"}}
	meta := map[string]Meta{"api/orders.md": {Order: ip(1)}}
	a := BuildWithOptions(files, "README.md", graph(links), title, metas(meta), Options{})
	b := BuildWithMeta(files, "README.md", graph(links), title, metas(meta))
	if !reflect.DeepEqual(a.Tree(), b.Tree()) || !a.Equal(b) {
		t.Fatalf("Options{} differs from BuildWithMeta:\n%+v\n%+v", a.Tree(), b.Tree())
	}
	if p := paths(a.Tree()[0].Children); len(p) != 5 {
		t.Fatalf("flat: %v", p)
	}
	for _, f := range files {
		if !reflect.DeepEqual(a.Breadcrumb(f), b.Breadcrumb(f)) {
			t.Fatalf("breadcrumb %s", f)
		}
	}
}

func TestFoldersDeterministic(t *testing.T) {
	files := []string{"README.md", "g/a.md", "g/b.md", "g/index.md", "h/x.md", "h/y.md", "h/z/q.md", "h/z/r.md", "o/p.md", "o/q.md"}
	links := map[string][]string{"README.md": {"g/a.md", "h/x.md", "g/b.md", "h/y.md", "g/index.md", "h/z/q.md", "h/z/r.md"}}
	first := fb(files, links, nil)
	if !first.Equal(fb(files, links, nil)) {
		t.Fatal("two runs differ")
	}
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		sh := append([]string(nil), files...)
		rng.Shuffle(len(sh), func(a, b int) { sh[a], sh[b] = sh[b], sh[a] })
		if !first.Equal(fb(sh, links, nil)) {
			t.Fatalf("shuffled files differ: %v", sh)
		}
	}
	// a group change is seen by Equal
	other := BuildWithOptions(files, "README.md", graph(links), title, nil, Options{})
	if first.Equal(other) {
		t.Fatal("Equal does not see the group nodes")
	}
}

func TestFoldersEdgeCases(t *testing.T) {
	// case-only differences stay two keys
	files := []string{"README.md", "Guides/a.md", "guides/b.md"}
	got := fb(files, map[string][]string{"README.md": {"Guides/a.md", "guides/b.md"}}, nil).Tree()
	eq(t, got, []Node{page("README.md", page("Guides/a.md"), page("guides/b.md"))})

	// nav.parent moves a page into P, and it counts
	files = []string{"README.md", "x.md", "g/a.md", "g/b.md"}
	links := map[string][]string{"README.md": {"x.md", "g/a.md"}}
	got = fb(files, links, map[string]Meta{"g/b.md": {Parent: "README.md"}}).Tree()
	eq(t, got, []Node{page("README.md", page("x.md"), gnode("G", "g", page("g/a.md"), page("g/b.md")))})

	// P's own folder is a subfolder
	files = []string{"README.md", "guides/index.md", "guides/adv/x.md", "guides/adv/y.md"}
	links = map[string][]string{"README.md": {"guides/index.md"}, "guides/index.md": {"guides/adv/x.md", "guides/adv/y.md"}}
	got = fb(files, links, nil).Tree()
	eq(t, got, []Node{page("README.md", page("guides/index.md", gnode("Adv", "guides/adv", page("guides/adv/x.md"), page("guides/adv/y.md"))))})

	// a folder whose name looks like a page
	files = []string{"README.md", "notes.md/a.md", "notes.md/b.md"}
	got = fb(files, map[string][]string{"README.md": {"notes.md/a.md", "notes.md/b.md"}}, nil).Tree()
	eq(t, got, []Node{page("README.md", gnode("Notes.md", "notes.md", page("notes.md/a.md"), page("notes.md/b.md")))})
}

func TestFoldersLargeFolder(t *testing.T) {
	if testing.Short() {
		t.Skip("large")
	}
	files := []string{"README.md"}
	var ls []string
	for d := 0; d < 200; d++ {
		for i := 0; i < 10; i++ {
			p := fmt.Sprintf("d%03d/p%02d.md", d, i)
			files = append(files, p)
			ls = append(ls, p)
		}
	}
	ix := fb(files, map[string][]string{"README.md": ls}, nil)
	if n := len(ix.Tree()[0].Children); n != 200 {
		t.Fatalf("%d groups", n)
	}
	if !strings.HasPrefix(ix.Tree()[0].Children[0].Title, "D") {
		t.Fatal("title")
	}
}

// A folder's index page that no link placed heads its folder's group instead of sitting in Other pages
// (Zespiro: the home links pages under docs/, and nothing links docs/index.md).
func TestFoldersUnlinkedIndexHeadsGroup(t *testing.T) {
	files := []string{"README.md", "docs/index.md", "docs/plan/index.md", "docs/wiki/index.md", "notes.md"}
	links := map[string][]string{"README.md": {"docs/plan/index.md", "docs/wiki/index.md"}, "docs/index.md": {"docs/plan/index.md"}}
	ix := fb(files, links, nil)
	tree := ix.Tree()
	eq(t, tree[:1], []Node{page("README.md", page("docs/index.md", page("docs/plan/index.md"), page("docs/wiki/index.md")))})
	if len(tree) != 2 || !reflect.DeepEqual(paths(tree[1].Children), []string{"notes.md"}) {
		t.Fatalf("Other pages: %+v", tree[1:])
	}
	if bc := ix.Breadcrumb("docs/wiki/index.md"); len(bc) != 3 || bc[1].Path != "docs/index.md" {
		t.Fatalf("breadcrumb: %+v", bc)
	}

	// Its own children (here its folder's, nav.children: folder) stay under it, and the group's pages come after them.
	files = []string{"README.md", "g/index.md", "g/own.md", "g/a.md", "g/b.md"}
	links = map[string][]string{"README.md": {"g/a.md", "g/b.md"}}
	eq(t, fb(files, links, map[string]Meta{"g/index.md": {Children: "folder"}}).Tree(), []Node{page("README.md", page("g/index.md", page("g/own.md"), page("g/a.md"), page("g/b.md")))})

	// A group deeper in the tree takes its index too.
	files = []string{"README.md", "s/x.md", "s/g/index.md", "s/g/a.md", "s/g/b.md"}
	links = map[string][]string{"README.md": {"s/x.md"}, "s/x.md": {"s/g/a.md", "s/g/b.md"}}
	eq(t, fb(files, links, nil).Tree(), []Node{page("README.md", page("s/x.md", page("s/g/index.md", page("s/g/a.md"), page("s/g/b.md"))))})

	// A hidden one stays out; with folders off nothing moves.
	files = []string{"README.md", "g/index.md", "g/a.md", "g/b.md"}
	links = map[string][]string{"README.md": {"g/a.md", "g/b.md"}}
	eq(t, fb(files, links, map[string]Meta{"g/index.md": {Hidden: true}}).Tree(), []Node{page("README.md", gnode("G", "g", page("g/a.md"), page("g/b.md")))})
	off := BuildWithOptions(files, "README.md", graph(links), title, nil, Options{}).Tree()
	if len(off) != 2 || off[1].Title != "Other pages" {
		t.Fatalf("folders off moved the index: %+v", off)
	}
}
