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
// page template, no requires:. learning and planner join in phase 3.
var modelBlueprints = []string{"techdocs"}

func builtinLayoutNeeds() func(string) []string {
	reg := builtins.Layouts("test")
	return func(id string) []string {
		if l := reg.Get(id); l != nil {
			return l.Manifest().Requires
		}
		return nil
	}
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
		tp, err := enginetemplates.ParseManifest(raw)
		if err != nil {
			t.Fatal(err)
		}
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
		if !slices.Contains(tree.Needs.Plugins, "codeblock") || !slices.Contains(tree.Needs.Layouts, "glossary") {
			t.Errorf("%s: needs %+v", id, tree.Needs)
		}
	}
}

var (
	dateRE    = regexp.MustCompile(`(?m)^date: \d{4}-\d\d-\d\d$`)
	taglineRE = regexp.MustCompile(`(?m)^tagline: (.*)\n`)
)

// movedTagline is a 2.11.0 index page as it reads now: the tagline moved from the frontmatter to the
// line under the title (behaviour 4 of the spec).
func movedTagline(old string) string {
	m := taglineRE.FindStringSubmatchIndex(old)
	if m == nil {
		return old
	}
	tag := old[m[2]:m[3]]
	s := old[:m[0]] + old[m[1]:]
	i := strings.Index(s, "\n# ")
	j := strings.Index(s[i+1:], "\n") + i + 1
	return s[:j+1] + "\n" + tag + "\n" + s[j+1:]
}

// A fresh techdocs folder makes the same files as 2.11.0 (testdata/techdocs-2.11.0), byte for byte, except:
//   - the section indexes with a tagline, where the tagline is now the line under the title (index frontmatter comes
//     from the section-index and releases-index templates);
//   - the copies in .zen/templates, which have the new versions (same set of files).
func TestTechdocsKeepsItsPages(t *testing.T) {
	root := fresh(t, "techdocs")
	golden := filepath.Join("testdata", "techdocs-2.11.0")
	seen := map[string]bool{}
	var differs []string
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
		differs = append(differs, rel)
		if !strings.HasSuffix(rel, "/index.md") || gs != movedTagline(string(want)) {
			t.Errorf("%s differs from 2.11.0:\n--- want\n%s\n--- got\n%s", rel, want, gs)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("indexes whose tagline moved: %v", differs)
	wantMoved := []string{"explanation/index.md", "getting-started/index.md", "how-tos/index.md", "reference/index.md", "releases/index.md", "troubleshooting/index.md"}
	slices.Sort(differs)
	if !slices.Equal(differs, wantMoved) {
		t.Errorf("changed files %v, want %v", differs, wantMoved)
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
