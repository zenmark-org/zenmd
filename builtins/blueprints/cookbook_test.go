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
	examples := []string{"recipes/soups/bean-soup.md", "techniques/example-technique.md",
		"menus/example-menu.md", "glossary/simmer.md", "glossary/blanch.md", "glossary/fold.md"}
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

// The example recipe has its pictures, only when it is made, and they are shown. Its cover is found by name.
func TestCookbookExampleRecipe(t *testing.T) {
	pics := []string{"assets/images/recipes/soups/bean-soup.svg", "recipes/soups/images/bean-soup-1.svg",
		"recipes/soups/images/bean-soup-2.svg", "recipes/soups/images/bean-soup-3.svg"}
	with, without := freshCookbook(t, "true"), freshCookbook(t, "false")
	for _, f := range pics {
		if !exists(with, f) || exists(without, f) {
			t.Errorf("%s is not made with the examples only", f)
		}
	}
	p, err := specbookSession(t, with).Page("recipes/soups/bean-soup.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"bean-soup.svg", "bean-soup-1.svg", "bean-soup-2.svg", "bean-soup-3.svg", "zl-recipe-cover",
		"zl-recipe-cols", "Cook</dt><dd>40 min"} {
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

func pageHTML(t *testing.T, s *session.Session, page, layout string) string {
	t.Helper()
	p, err := s.Page(page)
	if err != nil {
		t.Fatalf("%s: %v", page, err)
	}
	if p.Layout.Name != layout {
		t.Errorf("%s: layout %s, want %s", page, p.Layout.Name, layout)
	}
	if len(p.Warnings) != 0 || strings.Contains(p.HTML, "zen-plugin-error") {
		t.Errorf("%s: warnings %v", page, p.Warnings)
	}
	return p.HTML
}

func contains(t *testing.T, what, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s: no %q in:\n%s", what, w, got)
		}
	}
}

// The home is a book's cover: the title, the tagline, the author and the contents to depth 2.
func TestCookbookCover(t *testing.T) {
	root := freshCookbook(t, "true")
	contains(t, "index.md", readFile(t, root, "index.md"), "layout: cover")
	html := pageHTML(t, specbookSession(t, root), "index.md", "cover")
	contains(t, "home", html, "zl-cover-contents", ">Our kitchen<", "zl-cover-tagline")
	nav := html[strings.Index(html, "zl-cover-contents"):]
	contains(t, "contents", nav, "recipes/index.md", "recipes/soups/index.md", "recipes/baking/index.md",
		"techniques/index.md", "techniques/example-technique.md", "menus/index.md", "glossary/index.md", "shopping-list.md")
	if strings.Contains(nav, "bean-soup") || strings.Contains(nav, "simmer") {
		t.Error("the contents go deeper than 2, or list the terms")
	}
	tp := filepath.Join(t.TempDir(), "Kitchen")
	createCookbook(t, tp, map[string]string{"title": "Our kitchen", "author": "A. Cook"})
	contains(t, "author", pageHTML(t, specbookSession(t, tp), "index.md", "cover"), `zl-cover-author">A. Cook<`)
}

func createCookbook(t *testing.T, target string, vals map[string]string) {
	t.Helper()
	list, _ := enginetemplates.Builtins(blueprints.FS)
	for _, tp := range list {
		if tp.ID == "cookbook" {
			tp.PageSource = pagetemplates.FS
			if _, err := enginetemplates.Create(tp, target, vals); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("no cookbook")
}

// Pictures are found by name: a category's, a recipe's, and the rule is written down.
func TestCookbookImages(t *testing.T) {
	root := freshCookbook(t, "true")
	contains(t, "README", readFile(t, root, "assets/images/recipes/README.txt"),
		"assets/images/recipes/<Category>.jpeg", "assets/images/recipes/<category>/<recipe>.jpeg", "assets/images/cover.jpeg")
	if !exists(root, "assets/images/recipes/soups/bean-soup.svg") || exists(root, "recipes/soups/images/bean-soup.svg") {
		t.Error("the example's picture does not follow the rule")
	}
	if strings.Contains(readFile(t, root, "recipes/soups/bean-soup.md"), "cover:") {
		t.Error("the example has a cover: line")
	}
	// A category's picture is on its card and its recipes, whatever the case of the name.
	for f, b := range map[string]string{
		"assets/images/recipes/Mains.jpeg": "x",
		"recipes/mains/stew.md":            "---\nservings: 2\n---\n# Stew\n\n## Ingredients\n\n- 1 onion\n\n## Method\n\n1. Cook.\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(f)), []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := specbookSession(t, root)
	contains(t, "Recipes", pageHTML(t, s, "recipes/index.md", "landing"), "Mains.jpeg")
	contains(t, "the recipe", pageHTML(t, s, "recipes/mains/stew.md", "recipe"), "Mains.jpeg")
}

// Techniques have their own layout and the technique template, also for a file dropped in.
func TestCookbookLayouts(t *testing.T) {
	root := freshCookbook(t, "true")
	cfg := readFile(t, root, ".zenmd.yml")
	contains(t, ".zenmd.yml", cfg, `"**/index.md": landing`, `"recipes/**": recipe`, `"techniques/**": technique`,
		`"glossary/**": term`)
	if strings.Index(cfg, `"**/index.md"`) > strings.Index(cfg, `"recipes/**"`) {
		t.Error("**/index.md is not first")
	}
	contains(t, "rules", cfg[strings.Index(cfg, "templates:"):], `"techniques/**": technique`, `"glossary/**": term`)
	contains(t, "template", readFile(t, root, ".zen/templates/technique.yml"), "version: 2.0.0", "layout: technique")
	src := readFile(t, root, "techniques/example-technique.md")
	contains(t, "example", src, "time: ", "equipment: [")
	if err := os.WriteFile(filepath.Join(root, "techniques", "poach.md"), []byte("# Poach\n\n## Steps\n\n1. Poach.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := specbookSession(t, root)
	contains(t, "example", pageHTML(t, s, "techniques/example-technique.md", "technique"), ">Time<", ">Equipment<", "zl-technique-steps")
	pageHTML(t, s, "techniques/poach.md", "technique")
}

// The glossary lists its terms, and the examples link them where they are used.
func TestCookbookGlossary(t *testing.T) {
	root := freshCookbook(t, "true")
	contains(t, "index", readFile(t, root, "glossary/index.md"), "layout: glossary", "children: folder")
	s := specbookSession(t, root)
	contains(t, "glossary", pageHTML(t, s, "glossary/index.md", "glossary"), "Simmer", "Blanch", "Fold")
	for _, f := range []string{"simmer", "blanch", "fold"} {
		pageHTML(t, s, "glossary/"+f+".md", "term")
	}
	contains(t, "recipe", readFile(t, root, "recipes/soups/bean-soup.md"), "(../../glossary/simmer.md)", "(../../glossary/fold.md)")
	contains(t, "technique", readFile(t, root, "techniques/example-technique.md"), "(../glossary/blanch.md)")
	without := freshCookbook(t, "false")
	if !exists(without, "glossary/index.md") || exists(without, "glossary/simmer.md") {
		t.Error("the glossary without examples is wrong")
	}
}

// Timers in the steps, the shopping list and the menu planner.
func TestCookbookPlugins(t *testing.T) {
	root := freshCookbook(t, "true")
	contains(t, "recipe template", readFile(t, root, ".zen/templates/recipe.yml"), "version: 1.3.0", "plugins: [ingredients, timer]")
	menu := readFile(t, root, ".zen/templates/menu.yml")
	contains(t, "menu template", menu, "version: 1.1.0", "## Shopping list", ":::shopping-list{from=page}")
	if strings.Index(menu, "## Courses") > strings.Index(menu, "## Shopping list") {
		t.Error("the shopping list is before the courses")
	}
	contains(t, "example menu", readFile(t, root, "menus/example-menu.md"), ":::shopping-list{from=page}")
	contains(t, "list", readFile(t, root, "shopping-list.md"), "# Shopping list", ":::shopping-list\n:::")
	s := specbookSession(t, root)
	contains(t, "recipe", pageHTML(t, s, "recipes/soups/bean-soup.md", "recipe"), "timer")
	pageHTML(t, s, "shopping-list.md", "docs")
	html := pageHTML(t, s, "menus/index.md", "landing")
	contains(t, "planner", html, "menu-planner", `class="zl-card"`)
	contains(t, "menus index", readFile(t, root, "menus/index.md"), "layoutOptions: { cards-first: true }")
	if strings.Index(html, "menu-planner") < strings.Index(html, `class="zl-cards"`) {
		t.Error("the planner is above the saved menus")
	}
}

// Rule 14: what was made by hand in the reference cookbook comes with every new one.
func TestCookbookLikeDashbook(t *testing.T) {
	for _, on := range []string{"true", "false"} {
		root := freshCookbook(t, on)
		index := readFile(t, root, "index.md")
		contains(t, "home", index, "layout: cover")
		if strings.Contains(index, "background") {
			t.Error("the home sets background: the default puts the picture behind the page")
		}
		recipes := readFile(t, root, "recipes/index.md")
		contains(t, "recipes", recipes, "nav: { children: folder, sort: title }")
		if strings.Contains(recipes, "](") {
			t.Errorf("recipes/index.md lists links:\n%s", recipes)
		}
		for _, c := range cookbookCategories {
			if strings.Contains(readFile(t, root, "recipes/"+c+"/index.md"), "parent:") {
				t.Errorf("%s needs nav.parent", c)
			}
		}
		contains(t, "settings", readFile(t, root, ".zenmd.yml"), `"techniques/**": technique`)
		contains(t, "technique", readFile(t, root, ".zen/templates/technique.yml"), "version: 2.0.0")
		contains(t, "recipe", readFile(t, root, ".zen/templates/recipe.yml"), "version: 1.3.0", "plugins: [ingredients, timer]")
		for _, f := range []string{"glossary/index.md", "shopping-list.md"} {
			if !exists(root, f) {
				t.Errorf("no %s", f)
			}
		}
		contains(t, "menus", readFile(t, root, "menus/index.md"), ":::menu-planner")
		// A new category needs no link.
		if err := os.MkdirAll(filepath.Join(root, "recipes", "preserves"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "recipes", "preserves", "index.md"), []byte("# Preserves\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		s := specbookSession(t, root)
		contains(t, "Recipes", pageHTML(t, s, "recipes/index.md", "landing"), "<strong>Preserves</strong>")
		contains(t, "contents", pageHTML(t, s, "index.md", "cover"), "recipes/preserves/index.md")
		noProblems(t, root)
	}
}

// A cookbook made with blueprint 1.1.0 still opens and checks clean.
func TestCookbookV1StillClean(t *testing.T) {
	noProblems(t, filepath.Join("testdata", "cookbook-1.1.0"))
}
