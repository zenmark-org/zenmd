package blueprints_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// modelBlueprints follow the blueprint model (specs/engine/blueprint-hierarchy): every page from a
// page template, no requires:, no loose page files.
var modelBlueprints = []string{"techdocs", "learning", "planner", "cookbook"}

// wantNeeds is what each one's blueprint.yml used to write as requires:, now worked out (at least).
var wantNeeds = map[string]enginetemplates.Needs{
	"techdocs": {Layouts: []string{"glossary"}, Plugins: []string{"codeblock"}},
	"learning": {Layouts: []string{"landing", "course", "term", "glossary"}, Plugins: []string{"quiz", "check"}},
	"planner":  {Layouts: []string{"landing", "wide"}, Plugins: []string{"diagram"}},
	"cookbook": {Layouts: []string{"cover", "landing", "recipe", "docs", "technique", "term", "glossary"}, Plugins: []string{"ingredients", "timer", "menu-planner"}},
}

var wantVersion = map[string]string{"techdocs": "2.12.0", "learning": "1.4.0", "planner": "1.4.0", "cookbook": "2.0.0"}

func builtinLayoutNeeds() func(string) []string {
	reg := builtins.Layouts("test")
	return func(id string) []string {
		if l := reg.Get(id); l != nil {
			return l.Manifest().Requires
		}
		return nil
	}
}

// builtinBlueprint is a built-in blueprint as New from Blueprint reads it.
func builtinBlueprint(t *testing.T, id string) enginetemplates.Template {
	t.Helper()
	list, _ := enginetemplates.Builtins(blueprints.FS)
	for _, tp := range list {
		if tp.ID == id && tp.Err == "" {
			return tp
		}
	}
	t.Fatalf("no valid blueprint %s", id)
	return enginetemplates.Template{}
}

func TestBuiltinsFollowTheModel(t *testing.T) {
	needs := builtinLayoutNeeds()
	for _, id := range modelBlueprints {
		raw, err := fs.ReadFile(blueprints.FS, id+"/blueprint.yml")
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`(?m)^requires:`).Match(raw) {
			t.Errorf("%s: blueprint.yml still writes requires:", id)
		}
		if regexp.MustCompile(`index: *\{[^}]*layout:`).Match(raw) {
			t.Errorf("%s: an index still uses layout: instead of template:", id)
		}
		tp := builtinBlueprint(t, id) // with its files: a blueprint may ship page templates in .zen/templates
		tp.PageSource = pagetemplates.FS
		for _, s := range tp.Sections {
			if s.Folder != "" && s.Index.Template == "" {
				t.Errorf("%s: section %s has no index: { template: … }", id, s.ID)
			}
		}
		tree, err := enginetemplates.Resolve(tp, needs)
		if err != nil {
			t.Fatal(err)
		}
		if len(tree.Notes) != 0 {
			t.Errorf("%s: notes: %v", id, tree.Notes)
		}
		var walk func(ns []enginetemplates.Node)
		walk = func(ns []enginetemplates.Node) {
			for _, n := range ns {
				if n.Template == "" || n.Layout == "" {
					t.Errorf("%s: %s %q has no page template or layout: %+v", id, n.Role, n.Title, n)
				}
				walk(n.Children)
			}
		}
		walk(tree.Nodes)
		if len(tree.Nodes) == 0 {
			t.Errorf("%s: no nodes", id)
		}
		// Worked out, the needs are what blueprint.yml used to write.
		w := wantNeeds[id]
		for _, l := range w.Layouts {
			if !slices.Contains(tree.Needs.Layouts, l) {
				t.Errorf("%s: needs %+v lack layout %s", id, tree.Needs, l)
			}
		}
		for _, p := range w.Plugins {
			if !slices.Contains(tree.Needs.Plugins, p) {
				t.Errorf("%s: needs %+v lack plugin %s", id, tree.Needs, p)
			}
		}
		if tp.Version != wantVersion[id] {
			t.Errorf("%s: version %s, want %s", id, tp.Version, wantVersion[id])
		}
		// Every page comes from a page template: the blueprint has no page files of its own.
		_ = fs.WalkDir(blueprints.FS, id, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".md") {
				t.Errorf("%s: a loose page file: %s", id, p)
			}
			return nil
		})
	}
}

var dateRE = regexp.MustCompile(`(?m)^date: \d{4}-\d\d-\d\d$`)

// A fresh techdocs folder makes the same files as 2.11.0 (testdata/techdocs-2.11.0), byte for byte: the indexes
// now come from the section-index, releases-index and glossary-index templates, which write the same frontmatter.
// Only the copies in .zen/templates differ (the new versions of the page templates, the same set of files).
func TestTechdocsKeepsItsPages(t *testing.T) {
	root := fresh(t, "techdocs")
	golden := filepath.Join("testdata", "techdocs-2.11.0")
	seen := map[string]bool{}
	err := filepath.WalkDir(golden, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(golden, p)
		rel = filepath.ToSlash(rel)
		seen[rel] = true
		want, _ := os.ReadFile(p)
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Errorf("%s is no longer made: %v", rel, err)
			return nil
		}
		gs := dateRE.ReplaceAllString(string(got), "date: DATE")
		if gs == string(want) {
			return nil
		}
		t.Errorf("%s differs from 2.11.0:\n--- want\n%s\n--- got\n%s", rel, want, gs)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing new beside the page templates the folder carries.
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if !seen[rel] && !strings.HasPrefix(rel, ".zen/templates/") {
			t.Errorf("%s is new", rel)
		}
		return nil
	})
	var have []string
	ents, _ := os.ReadDir(filepath.Join(root, ".zen", "templates"))
	for _, e := range ents {
		have = append(have, e.Name())
	}
	if want := []string{"api-reference.yml", "explanation.yml", "how-to.yml", "overview.yml", "reference.yml", "release-notes.yml", "term.yml", "troubleshooting.yml", "tutorial.yml"}; !slices.Equal(have, want) {
		t.Errorf(".zen/templates: %v", have)
	}
}
