package sitetemplates

// The blueprint model (specs/engine/blueprint-hierarchy): four things build on each other,
// from the top down.
//
//	Blueprint        a named collection of page structures: a folder's sections
//	  └ Page template  the structure of one kind of page, for one layout, with the plugins it uses
//	      └ Layout       how the page looks (visual rendering)
//	          └ Plugin     what a block does (functional)
//
// A blueprint gives every page, the home and each section's index included, a page template, and
// what the blueprint needs (its layouts and plugins) is worked out from them: Resolve.

import (
	"fmt"
	"slices"
	"strings"
)

// The page templates a page falls back to when the blueprint names none.
const (
	DefaultIndexTemplate  = "section-index"  // a folder section's index (layout landing)
	GlossaryIndexTemplate = "glossary-index" // what index: { layout: glossary } reads as
	DefaultHomeTemplate   = "home"           // the home when home.template is not given
)

// IndexLayoutNote is the advice for an index made from a bare layout other than glossary and landing.
const IndexLayoutNote = "Use a page template for the index: index: { template: … }"

// PageLayoutNote is the advice for a page made from a bare layout.
const PageLayoutNote = "Use a page template for the page: template: … (layout: still works)"

// Node is one page of a blueprint, as Settings and zenmd blueprint show it.
type Node struct {
	Role     string   `json:"role"`     // "home" | "section" | "index" | "page"
	Title    string   `json:"title"`    // section or page title, with {{…}} left as written
	File     string   `json:"file"`     // the file it writes, relative to the new folder
	Template string   `json:"template"` // page template id ("" only for a legacy layout-only page)
	Layout   string   `json:"layout"`   // the template's layout, or the folder's
	Plugins  []string `json:"plugins"`  // the template's plugins
	Note     string   `json:"note"`     // "" or the advice of behaviours 6–8
	Children []Node   `json:"children"` // a section's index and pages
}

// Tree is what a blueprint is made of, from the home down, in sidebar order: the home, each
// section (its index first, then the pages that follow a page template of their own), then the
// root pages.
type Tree struct {
	Nodes   []Node   `json:"nodes"`
	Needs   Needs    `json:"needs"`   // layouts and plugins, worked out
	Written Needs    `json:"written"` // what blueprint.yml's requires: says, if anything
	Missing Needs    `json:"missing"` // in Needs, not in Written (when Written is given)
	Notes   []string `json:"notes"`   // the notes of the nodes, then what requires: lacks
}

// Resolve walks a blueprint and finds the page template of its home, each section's index, each
// section and each page that names one (the blueprint's own .zen/templates, then the copy on this
// Mac, then the built-in one, as the generator looks them up). Each node carries its template,
// layout and plugins; Needs is their union, plus the folder's layout and what each layout itself
// requires, which layoutNeeds gives (the plugin ids a layout requires; nil for none).
// A template missing at every level is an error that names the section.
func Resolve(t Template, layoutNeeds func(id string) []string) (Tree, error) {
	var tree Tree
	needs := newNeedSet(layoutNeeds)
	needs.layout(t.Layout)
	var err error
	if tree.Nodes, err = t.nodes(); err != nil {
		return Tree{}, err
	}
	var fill func(ns []Node, where string) error
	fill = func(ns []Node, where string) error {
		for i := range ns {
			n := &ns[i]
			if n.Template != "" {
				if _, err := t.pageTemplate(n.Template); err != nil { // not found anywhere
					return fmt.Errorf("%s: %w", nodeWhere(*n, where), err)
				}
				pt := parsePage(n.Template, mustBytes(t, n.Template))
				if pt.Err != "" {
					return fmt.Errorf("%s: page template %s: %s", nodeWhere(*n, where), n.Template, pt.Err)
				}
				n.Plugins = pt.Plugins
				if n.Layout == "" { // an index given a layout of its own keeps it
					n.Layout = pt.Layout
				}
			}
			if n.Layout == "" {
				n.Layout = t.Layout
			}
			needs.layout(n.Layout)
			needs.plugins(n.Plugins)
			if n.Note != "" {
				tree.Notes = append(tree.Notes, n.Note)
			}
			if err := fill(n.Children, n.Title); err != nil {
				return err
			}
		}
		return nil
	}
	if err := fill(tree.Nodes, ""); err != nil {
		return Tree{}, err
	}
	tree.Needs = needs.needs()
	tree.Written = Needs{Layouts: slices.Clone(t.Requires.Layouts), Plugins: slices.Clone(t.Requires.Plugins)}
	if len(tree.Written.Layouts)+len(tree.Written.Plugins) > 0 {
		tree.Missing = Needs{Layouts: minus(tree.Needs.Layouts, tree.Written.Layouts), Plugins: minus(tree.Needs.Plugins, tree.Written.Plugins)}
		if m := tree.Missing; len(m.Layouts)+len(m.Plugins) > 0 {
			var parts []string
			if len(m.Layouts) > 0 {
				parts = append(parts, "layouts "+strings.Join(m.Layouts, ", "))
			}
			if len(m.Plugins) > 0 {
				parts = append(parts, "plugins "+strings.Join(m.Plugins, ", "))
			}
			tree.Notes = append(tree.Notes, "requires: in blueprint.yml lacks "+strings.Join(parts, " and ")+" (writing requires: is optional: it is worked out from the page templates)")
		}
	}
	tree.tidy()
	return tree, nil
}

// tidy makes every list a list (never null in JSON).
func (t *Tree) tidy() {
	list := func(x *[]string) {
		if *x == nil {
			*x = []string{}
		}
	}
	var nodes func(ns []Node)
	nodes = func(ns []Node) {
		for i := range ns {
			list(&ns[i].Plugins)
			if ns[i].Children == nil {
				ns[i].Children = []Node{}
			}
			nodes(ns[i].Children)
		}
	}
	if t.Nodes == nil {
		t.Nodes = []Node{}
	}
	nodes(t.Nodes)
	for _, n := range []*Needs{&t.Needs, &t.Written, &t.Missing} {
		list(&n.Layouts)
		list(&n.Plugins)
	}
	list(&t.Notes)
}

func mustBytes(t Template, id string) []byte {
	b, _ := t.pageTemplateBytes(id)
	return b
}

func nodeWhere(n Node, parent string) string {
	switch n.Role {
	case "home":
		return "home"
	case "index":
		return "section " + parent + ": index"
	case "page":
		if parent != "" {
			return "section " + parent + ": page " + n.File
		}
		return "home: page " + n.File
	}
	return "section " + n.Title
}

// nodes is the outline of a blueprint without looking anything up: the page template each page
// names (or falls back to), in sidebar order. A page that follows its section's template is not
// repeated; one with a template or layout of its own is a child of its section. Placeholders in
// titles stay as written, and pages with a when: are all listed (their needs count).
func (t Template) nodes() ([]Node, error) {
	var out []Node
	if len(t.Sections) > 0 {
		home := Node{Role: "home", Title: "", File: "index.md", Template: DefaultHomeTemplate}
		if t.Home != nil {
			home.Title = t.Home.Title
			if t.Home.Template != "" {
				home.Template = t.Home.Template
			}
		}
		out = append(out, home)
	}
	for _, s := range t.Sections {
		n := Node{Role: "section", Title: s.Title, Template: s.Template}
		if s.File != "" {
			n.File = s.File
			out = append(out, n)
			continue
		}
		n.File = s.Folder
		tid, layout, _, note := s.indexSpec()
		n.Children = append(n.Children, Node{Role: "index", Title: s.Title, File: s.Folder + "/index.md", Template: tid, Layout: layout, Note: note})
		for _, p := range s.Pages {
			if c, ok := pageNode(s.Folder+"/", p); ok {
				n.Children = append(n.Children, c)
			}
		}
		out = append(out, n)
	}
	if t.Home != nil && len(t.Sections) > 0 {
		for _, p := range t.Home.Pages {
			if c, ok := pageNode("", p); ok {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// pageNode is the node of a page with a template or a layout of its own.
func pageNode(dir string, p Page) (Node, bool) {
	switch {
	case p.Template != "":
		return Node{Role: "page", Title: p.Title, File: dir + p.File, Template: p.Template}, true
	case p.Layout != "":
		return Node{Role: "page", Title: p.Title, File: dir + p.File, Layout: p.Layout, Note: PageLayoutNote}, true
	}
	return Node{}, false
}

// indexSpec says how a folder section's index is made: the page template, the layout that replaces
// the template's (only for a legacy index.layout of another kind, or one given with a template),
// whether the layout is always written to the frontmatter, and the note for a legacy key.
func (s Section) indexSpec() (tmpl, layout string, force bool, note string) {
	switch {
	case s.Index.Template != "":
		return s.Index.Template, s.Index.Layout, false, ""
	case s.Index.Layout == "glossary":
		return GlossaryIndexTemplate, "", true, ""
	case s.Index.Layout == "" || s.Index.Layout == "landing":
		return DefaultIndexTemplate, "", true, ""
	}
	return DefaultIndexTemplate, s.Index.Layout, true, IndexLayoutNote
}

// needSet collects layouts and plugins, each once, in the order met.
type needSet struct {
	layouts, plugs []string
	of             func(string) []string
}

func newNeedSet(of func(string) []string) *needSet { return &needSet{of: of} }

func (n *needSet) layout(id string) {
	if id == "" || slices.Contains(n.layouts, id) {
		return
	}
	n.layouts = append(n.layouts, id)
	if n.of != nil {
		n.plugins(n.of(id))
	}
}

func (n *needSet) plugins(ids []string) {
	for _, id := range ids {
		if !slices.Contains(n.plugs, id) {
			n.plugs = append(n.plugs, id)
		}
	}
}

func (n *needSet) needs() Needs {
	l, p := slices.Clone(n.layouts), slices.Clone(n.plugs)
	slices.Sort(l)
	slices.Sort(p)
	return Needs{Layouts: l, Plugins: p}
}

// minus is the ids of a that are not in b.
func minus(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

// Used lists the page template ids a blueprint uses, once each, with no lookup: the home, each
// section's template and index, and the pages that name one.
func (t Template) Used() []string {
	nodes, _ := t.nodes()
	var out []string
	var walk func(ns []Node)
	walk = func(ns []Node) {
		for _, n := range ns {
			if n.Template != "" && !slices.Contains(out, n.Template) {
				out = append(out, n.Template)
			}
			walk(n.Children)
		}
	}
	walk(nodes)
	return out
}

// UsedBy says which blueprints use each page template: the ids of the blueprints, in the order
// given, under each page template id. Blueprints that are invalid are left out.
func UsedBy(blueprints []Template) map[string][]string {
	out := map[string][]string{}
	for _, b := range blueprints {
		if b.Err != "" {
			continue
		}
		for _, id := range b.Used() {
			out[id] = append(out[id], b.ID)
		}
	}
	return out
}
