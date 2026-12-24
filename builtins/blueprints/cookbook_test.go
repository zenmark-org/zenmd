package blueprints_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/session"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

var cookbookCategories = []string{"breakfast", "starters", "soups", "mains", "sides", "desserts", "baking", "drinks"}

func freshCookbook(t *testing.T, examples string) string {
	t.Helper()
	list, _ := enginetemplates.Builtins(blueprints.FS)
	for _, tp := range list {
		if tp.ID != "cookbook" {
			continue
		}
		if tp.Err != "" {
			t.Fatal(tp.Err)
		}
		tp.PageSource = pagetemplates.FS
		target := filepath.Join(t.TempDir(), "Kitchen")
		if _, err := enginetemplates.Create(tp, target, map[string]string{"title": "Our kitchen", "examples": examples}); err != nil {
			t.Fatal(err)
		}
		return target
	}
	t.Fatal("no cookbook")
	return ""
}

// noProblems fails on every error and warning of zenmd check.
func noProblems(t *testing.T, root string) {
	t.Helper()
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml")}, session.CheckOptions{Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pages == 0 {
		t.Error("no pages were checked")
	}
	for _, r := range rep.Results {
		for _, p := range r.Problems {
			if p.Severity != "suggestion" {
				t.Errorf("%s:%d: %s: %s", r.Path, p.Line, p.Severity, p.Message)
			}
		}
	}
}

func TestCookbookPages(t *testing.T) {
	examples := []string{"recipes/soups/bean-soup.md", "techniques/example-technique.md", "menus/example-menu.md"}
	for _, on := range []string{"true", "false"} {
		root := freshCookbook(t, on)
		for _, f := range examples {
			if exists(root, f) != (on == "true") {
				t.Errorf("examples %s: %s", on, f)
			}
		}
		s := specbookSession(t, root)
		cards := func(page string) int {
			p, err := s.Page(page)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Warnings) != 0 || p.Layout.Name != "landing" {
				t.Errorf("%s: layout %s, warnings %v", page, p.Layout.Name, p.Warnings)
			}
			return strings.Count(p.HTML, `class="zl-card"`)
		}
		if n := cards("index.md"); n != 3 {
			t.Errorf("the home has %d cards", n)
		}
		if n := cards("recipes/index.md"); n != len(cookbookCategories) {
			t.Errorf("Recipes has %d cards", n)
		}
		for _, c := range cookbookCategories {
			want := 0
			if c == "soups" && on == "true" {
				want = 1
			}
			if n := cards("recipes/" + c + "/index.md"); n != want {
				t.Errorf("%s has %d cards, want %d", c, n, want)
			}
		}
		noProblems(t, root)
		if on == "true" { // deleting the examples leaves no broken link
			for _, f := range examples {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(f))); err != nil {
					t.Fatal(err)
				}
			}
			noProblems(t, root)
		}
	}
}

// The example recipe has its pictures, only when it is made, and they are shown.
func TestCookbookExampleRecipe(t *testing.T) {
	pics := []string{"bean-soup.svg", "bean-soup-1.svg", "bean-soup-2.svg", "bean-soup-3.svg"}
	with, without := freshCookbook(t, "true"), freshCookbook(t, "false")
	for _, f := range pics {
		if !exists(with, "recipes/soups/images/"+f) || exists(without, "recipes/soups/images/"+f) {
			t.Errorf("%s is not made with the examples only", f)
		}
	}
	p, err := specbookSession(t, with).Page("recipes/soups/bean-soup.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range append(pics, "zl-recipe-cover", "zl-recipe-cols", "Cook</dt><dd>40 min") {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("no %q in:\n%s", w, p.HTML)
		}
	}
	if len(p.Warnings) != 0 || strings.Contains(p.HTML, "{{") {
		t.Errorf("warnings %v", p.Warnings)
	}
}

// A recipe file without frontmatter gets the recipe layout and a card on its category's page.
func TestCookbookNewRecipe(t *testing.T) {
	root := freshCookbook(t, "false")
	src := "# Lentil soup\n\nThick.\n\n## Ingredients\n\n- 200 g beans\n\n## Method\n\n1. Boil.\n"
	if err := os.WriteFile(filepath.Join(root, "recipes", "soups", "lentil-soup.md"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s := specbookSession(t, root)
	p, err := s.Page("recipes/soups/lentil-soup.md")
	if err != nil {
		t.Fatal(err)
	}
	if p.Layout.Name != "recipe" || !strings.Contains(p.HTML, "zl-recipe-cols") {
		t.Errorf("layout %s", p.Layout.Name)
	}
	idx, _ := s.Page("recipes/soups/index.md")
	if !strings.Contains(idx.HTML, "<strong>Lentil soup</strong>") {
		t.Errorf("no card:\n%s", idx.HTML)
	}
}
