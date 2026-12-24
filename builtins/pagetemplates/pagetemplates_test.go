package pagetemplates

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/structure"
	"gopkg.in/yaml.v3"
)

func TestBuiltinPageTemplates(t *testing.T) {
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".yml")
		have[id] = true
		data, _ := fs.ReadFile(FS, e.Name())
		var p struct {
			ID, Name, Description, Layout, Skeleton, Version string
			Fields                                           map[string]any
		}
		if err := yaml.Unmarshal(data, &p); err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if p.ID != id || p.Name == "" || p.Description == "" || (p.Layout == "" && id != "home") || len(p.Fields) == 0 || strings.TrimSpace(p.Skeleton) == "" {
			t.Errorf("%s: id, name, description, layout, fields and skeleton are all needed: %+v", e.Name(), p)
		}
		if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(p.Version) {
			t.Errorf("%s: version %q is not a version such as 1.0.0 (installed copies are updated by it)", id, p.Version)
		}
		if _, ok := p.Fields["title"]; !ok && id != "term" && id != "release-notes" { // a term's title is the H1 of its skeleton, a release's is its version
			t.Errorf("%s: no title field", id)
		}
	}
	for _, id := range IDs {
		if !have[id] {
			t.Errorf("missing page template %s", id)
		}
	}
	if len(have) != len(IDs) {
		t.Errorf("IDs %v do not match the files %v", IDs, have)
	}
	// The ones the spec names: release notes need a version and a date; a term uses the term layout.
	data, _ := fs.ReadFile(FS, "release-notes.yml")
	for _, w := range []string{"version:", "required: true", "date:"} {
		if !strings.Contains(string(data), w) {
			t.Errorf("release-notes lacks %q", w)
		}
	}
	if d, _ := fs.ReadFile(FS, "term.yml"); !strings.Contains(string(d), "layout: term") {
		t.Error("term must use the term layout")
	} else if !strings.Contains(string(d), "skeleton: |\n  # {{title}}\n") || strings.Contains(string(d), "title:") {
		t.Error("a term starts with # {{title}} and has no title in its frontmatter")
	}
}

// The release-notes page template: the release layout, no title and no H1 (the
// version is the title); version and date are required, name is optional.
func TestReleaseNotesTemplate(t *testing.T) {
	data, _ := fs.ReadFile(FS, "release-notes.yml")
	src := string(data)
	for _, w := range []string{"layout: release", "version: { type: string, required: true }", "date:", "required: true", "name:", "skeleton: |\n  ## Added\n"} {
		if !strings.Contains(src, w) {
			t.Errorf("release-notes lacks %q", w)
		}
	}
	if strings.Contains(src, "# {{title}}") || strings.Contains(src, "\n  title:") || strings.Contains(src, "version: 1.0.0\nlayout") {
		t.Errorf("release-notes has a title or an H1 or the old version:\n%s", src)
	}
	if !strings.Contains(src, "\nversion: 1.2.0\n", "cover: images/dish.jpg", "](images/step.jpg)") {
		t.Errorf("release-notes version must be bumped to 1.1.0 (installed copies get the update):\n%s", src)
	}
}

// The api-reference page template: a title, a paragraph and one openapi block, which the structure check asks for.
func TestAPIReferenceTemplate(t *testing.T) {
	data, err := fs.ReadFile(FS, "api-reference.yml")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	for _, w := range []string{"id: api-reference", "layout: docs", "title: { required: true }", "version: 1.2.0\n", ":::openapi{file=/reference/openapi.yaml}", "reference/openapi.yaml", "block:", "name: openapi", "severity: warning"} {
		if !strings.Contains(src, w) {
			t.Errorf("api-reference lacks %q", w)
		}
	}
	found := false
	for _, id := range IDs {
		found = found || id == "api-reference"
	}
	if !found {
		t.Error("api-reference is not in IDs")
	}
	tpl, err := structure.Parse("api-reference", data)
	if err != nil {
		t.Fatalf("structure: %v", err)
	}
	var sk struct{ Skeleton string }
	_ = yaml.Unmarshal(data, &sk)
	page := strings.ReplaceAll(sk.Skeleton, "{{title}}", "Pets API")
	if ps := structure.Check(structure.Analyse([]byte(page)), tpl, nil); len(ps) != 0 {
		t.Errorf("the skeleton does not pass its own check: %+v", ps)
	}
	// without the block it warns
	noBlock := "# Pets API\n\nWhat this API is for.\n"
	ps := structure.Check(structure.Analyse([]byte(noBlock)), tpl, nil)
	if len(ps) != 1 || ps[0].Severity != "warning" || !strings.Contains(ps[0].Message, "openapi") {
		t.Errorf("a missing block: %+v", ps)
	}
}

// The skeletons of the pages that often show something carry an example image line
// inside an HTML comment: it shows the convention (assets/images/<section>/<page>-<n>.png
// and alt text) without a broken reference in a fresh page.
func TestSkeletonsShowImageExample(t *testing.T) {
	for _, id := range []string{"overview", "tutorial", "how-to", "explanation"} {
		data, err := fs.ReadFile(FS, id+".yml")
		if err != nil {
			t.Fatal(err)
		}
		var p struct{ Skeleton string }
		if err := yaml.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(`(?m)^<!--.*!\[[^\]]+\]\([./]*assets/images/[^)]*-1\.png\).*-->$`)
		if !re.MatchString(p.Skeleton) {
			t.Errorf("%s: no example image line in a comment, with alt text and assets/images/<section>/<page>-1.png", id)
		}
	}
}

// The page templates of the spec's table: each starts with the H1 from the title, has no title: of its own and the sections it names.
func TestKindsOfPageTemplates(t *testing.T) {
	want := map[string][]string{
		"post":    {"layout: post", "date:", "required: true"},
		"lesson":  {"layout: course", ":::check"},
		"adr":     {"## Context", "## Decision", "## Consequences"},
		"meeting": {"## Attendees", "## Agenda", "## Decisions", "## Actions", "- [ ] "},
		"readme":  {"## Summary", "## Getting started", "## Contents"},
	}
	for id, words := range want {
		data, err := fs.ReadFile(FS, id+".yml")
		if err != nil {
			t.Errorf("missing %s", id)
			continue
		}
		src := string(data)
		for _, w := range words {
			if !strings.Contains(src, w) {
				t.Errorf("%s lacks %q", id, w)
			}
		}
		if !strings.Contains(src, "skeleton: |\n  # {{title}}\n") || regexp.MustCompile(`(?m)^title:`).MatchString(src) {
			t.Errorf("%s: the skeleton starts with # {{title}} and there is no title: key", id)
		}
		if strings.Contains(src, "plugins:") {
			t.Errorf("%s has a plugins: key; that comes from another branch", id)
		}
	}
}

// The recipe page template: the recipe layout, and a skeleton that passes its own check.
func TestRecipeTemplate(t *testing.T) {
	data, err := fs.ReadFile(FS, "recipe.yml")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := structure.Parse("recipe", data)
	if err != nil {
		t.Fatal(err)
	}
	var sk struct{ Layout, Skeleton string }
	_ = yaml.Unmarshal(data, &sk)
	for _, w := range []string{"\nversion: 1.2.0\n", "cover: images/dish.jpg", "](images/step.jpg)", "\nplugins: [ingredients]\n", "  :::ingredients\n  - "} {
		if !strings.Contains(string(data), w) {
			t.Errorf("recipe lacks %q", w)
		}
	}
	if sk.Layout != "recipe" {
		t.Errorf("layout %q", sk.Layout)
	}
	page := "---\nservings: 4\n---\n" + strings.ReplaceAll(sk.Skeleton, "{{title}}", "Soup")
	if ps := structure.Check(structure.Analyse([]byte(page)), tpl, nil); len(ps) != 0 {
		t.Errorf("the skeleton does not pass its own check: %+v", ps)
	}
}

// The technique and menu page templates of the cookbook: their skeletons pass their own check, and a page
// without the section they ask for does not.
func TestCookbookTemplates(t *testing.T) {
	for id, section := range map[string]string{"technique": "Steps", "menu": "Courses"} {
		data, err := fs.ReadFile(FS, id+".yml")
		if err != nil {
			t.Fatal(err)
		}
		tpl, err := structure.Parse(id, data)
		if err != nil {
			t.Fatal(err)
		}
		var sk struct{ Skeleton string }
		_ = yaml.Unmarshal(data, &sk)
		if ps := structure.Check(structure.Analyse([]byte(strings.ReplaceAll(sk.Skeleton, "{{title}}", "T"))), tpl, nil); len(ps) != 0 {
			t.Errorf("%s: the skeleton does not pass its own check: %+v", id, ps)
		}
		if ps := structure.Check(structure.Analyse([]byte("# T\n\nText.\n")), tpl, nil); len(ps) != 1 || !strings.Contains(ps[0].Message, section) {
			t.Errorf("%s: %+v", id, ps)
		}
	}
}
