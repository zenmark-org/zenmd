package layouts

import (
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/structure"
)

const recipeBody = "# Bean soup\n\nA thick soup.\n\n## Ingredients\n\n- 200 g beans\n\n### For the top\n\n- parsley\n\n## Method\n\n1. Soak.\n2. Boil.\n\n## Tips\n\nBetter the next day.\n"

func TestRecipeFacts(t *testing.T) {
	p := page(t, nil, "---\nlayout: recipe\nservings: 4\nprep: 20m\ncook: 1h10m\ndifficulty: easy\ncuisine: <b>Romanian</b>\ndiet: [vegan]\ntags: [soup, winter]\ncover: https://example.com/c.png\n---\n"+recipeBody)
	mustHave(t, p.HTML, `data-zen-layout="recipe"`, "<dt>Servings</dt><dd>4</dd>", "<dt>Prep</dt><dd>20 min</dd>", "<dt>Cook</dt><dd>1 h 10 min</dd>",
		"<dt>Total</dt><dd>1 h 30 min</dd>", "<dt>Difficulty</dt><dd>Easy</dd>", "&lt;b&gt;Romanian&lt;/b&gt;",
		"<li>vegan</li><li>soup</li><li>winter</li>", `src="https://example.com/c.png"`)
	last := -1
	for _, f := range []string{"Servings", "Prep", "Cook", "Total", "Difficulty", "Cuisine"} {
		i := strings.Index(p.HTML, "<dt>"+f+"</dt>")
		if i <= last {
			t.Errorf("%s is out of order", f)
		}
		last = i
	}
	if strings.Count(p.HTML, "<h1") != 1 || strings.Count(p.HTML, "Bean soup") != 1 {
		t.Errorf("the title shows once:\n%s", p.HTML)
	}
	if noVer(p.Assets.CSS) != "/_layouts/recipe/recipe.css" || len(p.Assets.JS) != 0 {
		t.Errorf("assets %+v", p.Assets)
	}

	p = page(t, nil, "---\nlayout: recipe\nprep: 20m\n---\n"+recipeBody)
	mustHave(t, p.HTML, "<dt>Prep</dt>")
	for _, no := range []string{"Servings", "Total", "Cook<", "Difficulty", "Cuisine", "zl-recipe-cover", "zl-recipe-tags", "zl-recipe-source"} {
		if strings.Contains(p.HTML, no) {
			t.Errorf("%s shows without its field:\n%s", no, p.HTML)
		}
	}
	p = page(t, nil, "---\nlayout: recipe\n---\n"+recipeBody)
	if strings.Contains(p.HTML, "zl-recipe-facts") {
		t.Errorf("an empty row of facts:\n%s", p.HTML)
	}
}

func TestRecipeColumns(t *testing.T) {
	order := func(html string, parts ...string) {
		t.Helper()
		last := -1
		for _, s := range parts {
			i := strings.Index(html, s)
			if i <= last {
				t.Errorf("%q is missing or out of order in\n%s", s, html)
			}
			last = i
		}
	}
	p := page(t, nil, "---\nlayout: recipe\n---\n"+recipeBody)
	order(p.HTML, "zl-recipe-lead", "A thick soup.", "zl-recipe-cols", "zl-recipe-ingredients", ">Ingredients</h2>", "parsley", "zl-recipe-method", ">Method</h2>", "Boil.", ">Tips</h2>")

	// A section before Ingredients stays above the columns.
	p = page(t, nil, "---\nlayout: recipe\n---\n# S\n\n## Story\n\nOld.\n\n## INGREDIENTS\n\n- a\n\n## Method\n\n1. b\n")
	order(p.HTML, "zl-recipe-lead", "Old.", "zl-recipe-cols", ">INGREDIENTS</h2>", "zl-recipe-method")

	// Another language names its own heading.
	p = page(t, nil, "---\nlayout: { name: recipe, ingredients: Ingrediente }\n---\n# Ciorbă\n\n## Ingrediente\n\n- fasole\n\n## Mod de preparare\n\n1. Fierbe.\n")
	order(p.HTML, "zl-recipe-ingredients", "fasole", "zl-recipe-method", "Fierbe.")

	// Without the section, one column with everything.
	p = page(t, nil, "---\nlayout: recipe\n---\n# S\n\nText.\n\n## Method\n\n1. b\n")
	order(p.HTML, "Text.", ">Method</h2>")
	if strings.Contains(p.HTML, "zl-recipe-cols") {
		t.Errorf("columns without ingredients:\n%s", p.HTML)
	}
}

func TestRecipeSource(t *testing.T) {
	p := page(t, nil, "---\nlayout: recipe\nsource: \"[Grandma](https://example.com/soup)\"\n---\n"+recipeBody)
	mustHave(t, p.HTML, "zl-recipe-source", `href="https://example.com/soup"`, "Grandma")
	p, err := renderer(t, nil, nil).Render("r.md", []byte("---\nlayout: recipe\nsource: \"[x](javascript:alert(1)) <script>alert(2)</script>\"\n---\n"+recipeBody))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.HTML, "javascript:") || strings.Contains(p.HTML, "<script") {
		t.Errorf("unsafe source:\n%s", p.HTML)
	}
}

func TestRecipeCSS(t *testing.T) {
	b, err := files.ReadFile("recipe/recipe.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	mustHave(t, css, "container-type: inline-size", "@container", "@media print", "container-type: normal")
	if m := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(`).FindString(css); m != "" {
		t.Errorf("a colour that is not a token: %s", m)
	}
}

func TestRecipeStructure(t *testing.T) {
	data, err := pagetemplates.FS.ReadFile("recipe.yml")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := structure.Parse("recipe", data)
	if err != nil {
		t.Fatal(err)
	}
	lay := layoutStructure(t, "recipe")
	check := func(src string) string {
		var out []string
		for _, p := range structure.Check(structure.Analyse([]byte(src)), tpl, lay) {
			out = append(out, p.Severity+" "+p.Message)
		}
		return strings.Join(out, "\n")
	}
	if got := check("---\nlayout: recipe\nservings: 4\nprep: 20m\ndifficulty: easy\n---\n" + recipeBody); got != "" {
		t.Errorf("a good recipe has problems:\n%s", got)
	}
	got := check("---\nlayout: recipe\nprep: a while\ndifficulty: brutal\n---\n# S\n\nText.\n\n## Method\n\nJust cook it.\n")
	for _, w := range []string{"servings is required", "prep must be a duration", "difficulty must be one of easy, medium, hard", "Ingredients", "list"} {
		if !strings.Contains(got, w) {
			t.Errorf("no problem about %q in\n%s", w, got)
		}
	}
}

// The cover and a step's photo have one shape whatever the photo's, on screen and in print.
func TestRecipePhotos(t *testing.T) {
	p := page(t, nil, "---\nlayout: recipe\ncover: https://example.com/c.png\n---\n# Soup\n\n## Ingredients\n\n- beans\n\n## Method\n\n1. Chop.\n\n   ![Chopped](https://example.com/1.png)\n\n2. Boil.\n")
	if !regexp.MustCompile(`(?s)zl-recipe-method.*<ol>.*<li>.*<p><img src="https://example.com/1.png" alt="Chopped"`).MatchString(p.HTML) {
		t.Errorf("the photo is not in its step:\n%s", p.HTML)
	}
	b, err := files.ReadFile("recipe/recipe.css")
	if err != nil {
		t.Fatal(err)
	}
	screen, print, _ := strings.Cut(string(b), "@media print")
	for _, w := range []string{"aspect-ratio: 2 / 1", "ol > li > p > img:not([width])", "aspect-ratio: 3 / 2"} {
		if !strings.Contains(screen, w) {
			t.Errorf("no %q", w)
		}
	}
	if !strings.Contains(print, "img:not([width]) { max-width: 4.5cm") {
		t.Error("print keeps the photos at screen size")
	}
}
