package sitetemplates

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// layoutNeedsOf is a fake layout registry: the course layout needs the quiz plugin.
func layoutNeedsOf(id string) []string {
	if id == "course" {
		return []string{"quiz"}
	}
	return nil
}

// hierarchyPages is pageTemplates plus a few with plugins and layouts of their own.
func hierarchyPages() fstest.MapFS {
	m := pageTemplates()
	m["lesson.yml"] = &fstest.MapFile{Data: []byte("id: lesson\nname: Lesson\nlayout: course\nplugins: [check, codeblock]\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n")}
	m["code.yml"] = &fstest.MapFile{Data: []byte("id: code\nname: Code\nlayout: docs\nplugins: [codeblock]\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n")}
	return m
}

func parse(t *testing.T, manifest string) Template {
	t.Helper()
	tp, err := ParseManifest([]byte(manifest))
	if err != nil {
		t.Fatal(err)
	}
	tp.PageSource = hierarchyPages()
	return tp
}

const treeHead = "id: x\nname: X\nversion: 1.0.0\nlayout: docs\n"

func find(nodes []Node, role, title string) *Node {
	for i := range nodes {
		if nodes[i].Role == role && nodes[i].Title == title {
			return &nodes[i]
		}
		if n := find(nodes[i].Children, role, title); n != nil {
			return n
		}
	}
	return nil
}

// A template needs its layout, the layout's own requires and its plugins.
func TestTemplateNeeds(t *testing.T) {
	tp := parse(t, treeHead+`sections:
  - { id: lessons, title: Lessons, folder: lessons, template: lesson }
`)
	tree, err := Resolve(tp, layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	n := find(tree.Nodes, "section", "Lessons")
	if n == nil || n.Template != "lesson" || n.Layout != "course" || !slices.Equal(n.Plugins, []string{"check", "codeblock"}) {
		t.Fatalf("lessons node: %+v", n)
	}
	if want := []string{"course", "docs", "landing"}; !slices.Equal(tree.Needs.Layouts, want) {
		t.Errorf("layouts %v, want %v", tree.Needs.Layouts, want)
	}
	if want := []string{"check", "codeblock", "quiz"}; !slices.Equal(tree.Needs.Plugins, want) {
		t.Errorf("plugins %v, want %v (the layout's quiz, then the template's)", tree.Needs.Plugins, want)
	}
}

// A section with no index: gets section-index; the tagline fills in or its line is dropped; the links are added.
func TestDefaultIndex(t *testing.T) {
	m := treeHead + `sections:
  - { id: a, title: Alpha, folder: alpha, template: how-to, index: { tagline: "The first" }, pages: [ { file: one.md, title: One } ] }
  - { id: b, title: Beta, folder: beta, template: how-to, pages: [ { file: two.md, title: Two } ] }
templates: [how-to]
`
	tree, err := Resolve(parse(t, m), layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	idx := find(tree.Nodes, "index", "Alpha")
	if idx == nil || idx.Template != "section-index" || idx.Layout != "landing" || idx.Note != "" {
		t.Errorf("default index node: %+v", idx)
	}
	target, _ := buildSections(t, "id: docs\nname: Docs\nversion: 1.0.0\nlayout: docs\n"+m[strings.Index(m, "sections:"):], nil)
	a := read(t, target, "alpha/index.md")
	if a != "---\nlayout: landing\n---\n# Alpha\n\nThe first\n\n- [One](one.md)\n" {
		t.Errorf("alpha index:\n%q", a)
	}
	b := read(t, target, "beta/index.md")
	if b != "---\nlayout: landing\n---\n# Beta\n\n- [Two](two.md)\n" {
		t.Errorf("beta index (the tagline line is dropped):\n%q", b)
	}
	// no tagline and no pages: just the title
	target, _ = buildSections(t, "id: docs\nname: Docs\nversion: 1.0.0\nsections:\n  - { id: c, title: Gamma, folder: gamma }\n", nil)
	if c := read(t, target, "gamma/index.md"); c != "---\nlayout: landing\n---\n# Gamma\n" {
		t.Errorf("bare index: %q", c)
	}
}

// index.layout: glossary and landing read as the templates; another layout gives the note.
func TestLegacyIndexLayout(t *testing.T) {
	m := treeHead + `sections:
  - { id: g, title: Glossary, folder: glossary, template: how-to, index: { layout: glossary } }
  - { id: l, title: Landing, folder: landing, template: how-to, index: { layout: landing } }
  - { id: w, title: Wide, folder: wide, template: how-to, index: { layout: wide } }
`
	tree, err := Resolve(parse(t, m), layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	for title, want := range map[string]string{"Glossary": "glossary-index", "Landing": "section-index", "Wide": "section-index"} {
		n := find(tree.Nodes, "index", title)
		if n == nil || n.Template != want {
			t.Errorf("%s index: %+v, want template %s", title, n, want)
		}
	}
	if n := find(tree.Nodes, "index", "Glossary"); n.Layout != "glossary" || n.Note != "" {
		t.Errorf("glossary: %+v", n)
	}
	if n := find(tree.Nodes, "index", "Landing"); n.Layout != "landing" || n.Note != "" {
		t.Errorf("landing: %+v", n)
	}
	w := find(tree.Nodes, "index", "Wide")
	if w.Layout != "wide" || !strings.Contains(w.Note, "Use a page template for the index: index: { template: … }") {
		t.Errorf("wide gives the note: %+v", w)
	}
	if len(tree.Notes) != 1 || tree.Notes[0] != w.Note && !strings.Contains(tree.Notes[0], w.Note) {
		t.Errorf("tree notes: %v", tree.Notes)
	}
	// The files: the glossary keeps its nav, no links; the wide index still has layout: wide.
	target, _ := buildSections(t, "id: docs\nname: Docs\nversion: 1.0.0\nlayout: docs\n"+m[strings.Index(m, "sections:"):]+"templates: [how-to]\n", nil)
	if g := read(t, target, "glossary/index.md"); g != "---\nlayout: glossary\nnav: { children: folder, sort: title }\n---\n# Glossary\n\nThe terms of My Docs, from the pages in this folder.\n" {
		t.Errorf("glossary index:\n%q", g)
	}
	if w := read(t, target, "wide/index.md"); !strings.HasPrefix(w, "---\nlayout: wide\n---\n# Wide\n") {
		t.Errorf("wide index:\n%q", w)
	}
}

// The home uses home.template, or home; a page's template: is used; a page layout: gives the note.
func TestHomeAndPageTemplates(t *testing.T) {
	m := treeHead + `home:
  template: overview
  pages:
    - { file: pitch.md, title: Pitch, layout: slides }
    - { file: howto.md, title: Howto, template: how-to }
sections:
  - { id: a, title: Alpha, folder: alpha, template: tutorial, pages: [ { file: x.md, title: X, template: code }, { file: y.md, title: Y } ] }
templates: [overview, how-to, tutorial, code]
`
	tree, err := Resolve(parse(t, m), layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	home := find(tree.Nodes, "home", "")
	if home == nil || home.Template != "overview" || home.Layout != "docs" {
		t.Errorf("home node: %+v", home)
	}
	if n := find(tree.Nodes, "page", "X"); n == nil || n.Template != "code" || !slices.Equal(n.Plugins, []string{"codeblock"}) {
		t.Errorf("page X: %+v", n)
	}
	if n := find(tree.Nodes, "page", "Y"); n != nil {
		t.Errorf("a page that follows its section's template is not repeated: %+v", n)
	}
	if n := find(tree.Nodes, "page", "Howto"); n == nil || n.Template != "how-to" || n.File != "howto.md" {
		t.Errorf("home page Howto: %+v", n)
	}
	p := find(tree.Nodes, "page", "Pitch")
	if p == nil || p.Template != "" || p.Layout != "slides" || !strings.Contains(p.Note, "template:") {
		t.Errorf("a layout-only page has no template and a note: %+v", p)
	}
	if !slices.Contains(tree.Needs.Layouts, "slides") {
		t.Errorf("needs %v lack the page's layout", tree.Needs.Layouts)
	}
	// With no home.template the home is the built-in home.
	tree, err = Resolve(parse(t, treeHead+"sections:\n  - { id: a, title: Alpha, folder: alpha }\n"), layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	if h := find(tree.Nodes, "home", ""); h == nil || h.Template != "home" || h.Layout != "docs" {
		t.Errorf("default home: %+v", h)
	}
	// And the files: a home page made from a template names it in its frontmatter.
	target, _ := buildSections(t, "id: docs\nname: Docs\nversion: 1.0.0\nlayout: docs\n"+m[strings.Index(m, "home:"):], nil)
	if h := read(t, target, "howto.md"); !strings.HasPrefix(h, "---\ntemplate: how-to\n---\n# Howto\n") {
		t.Errorf("home page from a template:\n%q", h)
	}
	if x := read(t, target, "alpha/x.md"); !strings.Contains(x, "template: code") {
		t.Errorf("section page from a template:\n%q", x)
	}
	if i := read(t, target, "index.md"); !strings.Contains(i, "- [Howto](howto.md)") {
		t.Errorf("home links the page:\n%q", i)
	}
	// No home.template: the home is the built-in start page.
	target, _ = buildSections(t, "id: docs\nname: Docs\nversion: 1.0.0\nsections:\n  - { id: a, title: Alpha, folder: alpha }\n", nil)
	if i := read(t, target, "index.md"); i != "# My Docs\n\nStart here. Each section below has its own folder.\n\n- [Alpha](alpha/index.md)\n" {
		t.Errorf("default home:\n%q", i)
	}
}

// Needs are the union over every page template; a written requires that lists less is reported
// missing, one that lists more is silent.
func TestNeedsWorkedOut(t *testing.T) {
	body := treeHead + `sections:
  - { id: a, title: Alpha, folder: alpha, template: code }
  - { id: b, title: Beta, folder: beta, template: code }
  - { id: c, title: Gamma, folder: gamma, template: lesson }
`
	tree, err := Resolve(parse(t, body), layoutNeedsOf)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"codeblock", "check", "quiz"}; len(tree.Needs.Plugins) != 3 || !slices.Contains(tree.Needs.Plugins, "quiz") || !slices.Contains(tree.Needs.Plugins, want[0]) {
		t.Errorf("union of plugins, each once: %v", tree.Needs.Plugins)
	}
	if len(tree.Written.Layouts)+len(tree.Written.Plugins)+len(tree.Missing.Layouts)+len(tree.Missing.Plugins) != 0 {
		t.Errorf("nothing written, so nothing missing: %+v %+v", tree.Written, tree.Missing)
	}
	// Less: missing.
	tree, _ = Resolve(parse(t, "requires: { layouts: [docs], plugins: [codeblock] }\n"+body), layoutNeedsOf)
	if !slices.Equal(tree.Missing.Plugins, []string{"check", "quiz"}) || !slices.Equal(tree.Missing.Layouts, []string{"course", "landing"}) {
		t.Errorf("missing %+v", tree.Missing)
	}
	if len(tree.Notes) == 0 || !strings.Contains(strings.Join(tree.Notes, "\n"), "requires") {
		t.Errorf("a note says what is missing: %v", tree.Notes)
	}
	if !slices.Equal(tree.Written.Plugins, []string{"codeblock"}) {
		t.Errorf("written %+v", tree.Written)
	}
	// More: silent.
	tree, _ = Resolve(parse(t, "requires: { layouts: [docs, course, landing, wide], plugins: [codeblock, check, quiz, diagram] }\n"+body), layoutNeedsOf)
	if len(tree.Missing.Layouts)+len(tree.Missing.Plugins) != 0 || len(tree.Notes) != 0 {
		t.Errorf("a longer requires is silent: %+v %v", tree.Missing, tree.Notes)
	}
}

func TestResolveEdgeCases(t *testing.T) {
	// A page template missing at every level is an error naming the section.
	_, err := Resolve(parse(t, treeHead+"sections:\n  - { id: a, title: Alpha, folder: alpha, template: nope }\n"), layoutNeedsOf)
	if err == nil || !strings.Contains(err.Error(), "a") || !strings.Contains(err.Error(), "nope") {
		t.Errorf("missing template: %v", err)
	}
	// A blueprint with only files has no nodes, and still has the folder's layout as a need.
	tree, err := Resolve(parse(t, treeHead), layoutNeedsOf)
	if err != nil || len(tree.Nodes) != 0 || !slices.Equal(tree.Needs.Layouts, []string{"docs"}) {
		t.Errorf("files only: %+v %v", tree, err)
	}
	// {{…}} in titles is left as written.
	tree, err = Resolve(parse(t, treeHead+"sections:\n  - { id: a, title: \"{{product}} guide\", folder: alpha }\n"), layoutNeedsOf)
	if err != nil || find(tree.Nodes, "section", "{{product}} guide") == nil {
		t.Errorf("placeholder title: %+v %v", tree.Nodes, err)
	}
	// A template whose layout is not known still resolves: the layout is listed as needed.
	tp := parse(t, treeHead+"sections:\n  - { id: a, title: Alpha, folder: alpha, template: lesson }\n")
	if tree, err = Resolve(tp, nil); err != nil || !slices.Contains(tree.Needs.Layouts, "course") {
		t.Errorf("nil layoutNeeds: %+v %v", tree.Needs, err)
	}
	// The blueprint's own .zen/templates wins over the built-in one.
	dir := t.TempDir()
	put(t, filepath.Join(dir, "blueprints", "own"), map[string]string{
		"blueprint.yml":             "id: own\nname: Own\nversion: 1.0.0\nsections:\n  - { id: a, title: Alpha, folder: alpha, template: how-to }\n",
		".zen/templates/how-to.yml": "id: how-to\nname: Mine\nlayout: wide\nplugins: [diagram]\nskeleton: |\n  # {{title}}\n",
	})
	got, _ := List(dir)
	own := got[0]
	own.PageSource = pageTemplates()
	tree, err = Resolve(own, nil)
	if n := find(tree.Nodes, "section", "Alpha"); err != nil || n == nil || n.Layout != "wide" || !slices.Equal(n.Plugins, []string{"diagram"}) {
		t.Errorf("own template: %+v %v", n, err)
	}
}

// UsedBy lists, for each page template id, the blueprints that use it.
func TestUsedBy(t *testing.T) {
	a := parse(t, "id: a\nname: A\nsections:\n  - { id: s, title: S, folder: s, template: how-to }\n")
	b := parse(t, "id: b\nname: B\nhome: { template: overview }\nsections:\n  - { id: s, title: S, folder: s, template: how-to, index: { layout: glossary } }\n")
	got := UsedBy([]Template{a, b})
	if !slices.Equal(got["how-to"], []string{"a", "b"}) || !slices.Equal(got["overview"], []string{"b"}) || !slices.Equal(got["glossary-index"], []string{"b"}) || !slices.Equal(got["section-index"], []string{"a"}) || !slices.Equal(got["home"], []string{"a"}) {
		t.Errorf("used by: %v", got)
	}
}
