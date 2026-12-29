package layouts

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/builtins/plugins/callout"
	core "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/structure"
	"gopkg.in/yaml.v3"
)

// techniqueLayout loads the layout from its folder, so the tests hold whether or not it is registered.
func techniqueLayout(t *testing.T) *core.Layout {
	t.Helper()
	l, err := core.LoadFS(os.DirFS("technique"), "technique")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func techniquePage(t *testing.T, src string) render.Page {
	t.Helper()
	reg := Registry("0.0-test", "article")
	if err := reg.Register(techniqueLayout(t)); err != nil {
		t.Fatal(err)
	}
	pl := plugins.NewRegistry()
	if err := pl.Register(callout.New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(pl, nil, nil).WithLayouts(reg, nil).Render("techniques/p.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	return p
}

// Modelled on the legume technique pages of a cookbook.
const techniqueBody = `# Legumes on the stove

Cook dried legumes from scratch.

They have almost no sodium.

:::warning{title="Kidney beans"}
Boil them hard.
:::

## Steps

1. Sort and rinse.
2. Soak overnight.

   ![Beans in water](https://example.com/soak.png)

3. Simmer.
   - Low heat.

## Times

| Legume | Simmer |
|---|---|
| Lentils | 15 min |

## Common mistakes

- **Old beans.** They may never soften.
- Use **not** too much water.

## Sources

A guide.
`

func inOrder(t *testing.T, html string, parts ...string) {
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

func techniqueCSS(t *testing.T) (screen, print string) {
	t.Helper()
	b, err := os.ReadFile("technique/technique.css")
	if err != nil {
		t.Fatal(err)
	}
	screen, print, _ = strings.Cut(string(b), "@media print")
	return
}

func TestTechniqueHead(t *testing.T) {
	p := techniquePage(t, "---\nlayout: technique\ntime: 1h30m\nequipment: [Heavy pot, <b>lid</b>]\ntags: [legumes, stove]\ncover: https://example.com/c.png\n---\n"+techniqueBody)
	mustHave(t, p.HTML, `data-zen-layout="technique"`, `class="zl-technique-cover" src="https://example.com/c.png"`,
		"<dt>Time</dt><dd>1 h 30 min</dd>", "<dt>Equipment</dt><dd>Heavy pot, &lt;b&gt;lid&lt;/b&gt;</dd>", "<dt>Good for</dt><dd>legumes, stove</dd>")
	// the cover, the title, the facts, then the page's first section, whose first paragraph CSS shows before the facts
	inOrder(t, p.HTML, "zl-technique-cover", "<h1>Legumes on the stove</h1>", "zl-technique-facts", "zl-technique-intro", "Cook dried legumes")
	if strings.Count(p.HTML, "<h1") != 1 {
		t.Errorf("the title shows once:\n%s", p.HTML)
	}
	screen, _ := techniqueCSS(t)
	mustHave(t, screen, "aspect-ratio: 2 / 1", ".zl-technique-intro { display: contents", ".zl-technique-intro > p:first-of-type", "font-size: 1.25rem")

	p = techniquePage(t, "---\nlayout: technique\ntime: 20m\n---\n"+techniqueBody)
	mustHave(t, p.HTML, "<dt>Time</dt>")
	for _, no := range []string{"Equipment", "Good for", "zl-technique-cover"} {
		if strings.Contains(p.HTML, no) {
			t.Errorf("%s shows without its field:\n%s", no, p.HTML)
		}
	}
	p = techniquePage(t, "---\nlayout: technique\n---\n"+techniqueBody)
	if strings.Contains(p.HTML, "zl-technique-facts") {
		t.Errorf("an empty row of facts:\n%s", p.HTML)
	}
}

func TestTechniqueSteps(t *testing.T) {
	p := techniquePage(t, "---\nlayout: technique\n---\n"+techniqueBody)
	if !regexp.MustCompile(`(?s)<div class="zl-technique-steps"><h2 id="steps">Steps</h2>\s*<ol>.*<img src="https://example.com/soak.png" alt="Beans in water".*<li>.*Simmer.*<ul>.*Low heat.*</ul>\s*</li>\s*</ol>`).MatchString(p.HTML) {
		t.Errorf("the steps keep their list, photo and sub-list:\n%s", p.HTML)
	}
	screen, _ := techniqueCSS(t)
	mustHave(t, screen, ".zl-technique-steps > ol > li", "li::marker", "var(--font-ui)", "ol > li > p > img:not([width])", "width: 100%")
	if regexp.MustCompile(`\.zl-technique-steps > ol[^{]*\{[^}]*list-style:\s*none`).MatchString(screen) {
		t.Error("the numbers are the list's own")
	}

	// headings in another case, and another language
	p = techniquePage(t, "---\nlayout: technique\n---\n# S\n\n## STEPS\n\n1. a\n")
	mustHave(t, p.HTML, `<div class="zl-technique-steps">`)
	p = techniquePage(t, "---\nlayout: { name: technique, steps: Pași, mistakes: Greșeli }\n---\n# S\n\n## Pași\n\n1. a\n\n## Greșeli\n\n- b\n")
	mustHave(t, p.HTML, `<div class="zl-technique-steps">`, `<div class="zl-technique-mistakes">`)

	// a list that is not ordered is shown as written; a page without the sections is plain text
	p = techniquePage(t, "---\nlayout: technique\n---\n# S\n\n## Steps\n\n- a\n")
	mustHave(t, p.HTML, "<ul>")
	p = techniquePage(t, "---\nlayout: technique\n---\n# S\n\nJust text.\n\n1. one\n")
	mustHave(t, p.HTML, "Just text.", "<ol>")
	if strings.Contains(p.HTML, "zl-technique-steps") || strings.Contains(p.HTML, "zl-technique-mistakes") {
		t.Errorf("sections out of nowhere:\n%s", p.HTML)
	}
}

func TestTechniqueMistakes(t *testing.T) {
	p := techniquePage(t, "---\nlayout: technique\n---\n"+techniqueBody)
	mustHave(t, p.HTML, `<div class="zl-technique-mistakes">`, "<li><strong>Old beans.</strong> They may never soften.</li>")
	if noVer(p.Assets.JS) != "/_layouts/technique/technique.js" {
		t.Errorf("assets %+v", p.Assets)
	}
	screen, _ := techniqueCSS(t)
	mustHave(t, screen, ".zl-technique-mistakes > ul", "grid-template-columns: repeat(2", "@container",
		"border: 1px solid var(--rule)", "border-radius: var(--radius)", ".zl-technique-title")
	// only the script knows whether text stands before the bold words
	if strings.Contains(screen, "strong:first-child") {
		t.Error("CSS cannot tell a bold lead from bold words in a sentence")
	}
}

func TestTechniqueOrder(t *testing.T) {
	p := techniquePage(t, "---\nlayout: technique\n---\n"+techniqueBody)
	inOrder(t, p.HTML, "zl-technique-intro", "Cook dried", "almost no sodium", "zen-callout", "zl-technique-steps",
		"zl-technique-section", ">Times</h2>", "<table", "zl-technique-mistakes", ">Sources</h2>")
	screen, _ := techniqueCSS(t)
	// the callout stays under the head: everything of the intro but the lead comes after the facts
	for _, w := range []string{`\.zl-technique-facts \{[^}]*order: 2`, `\.zl-technique-intro > \* \{[^}]*order: 3`, `\.zl-technique-intro > p:first-of-type \{[^}]*order: 1`} {
		if !regexp.MustCompile(w).MatchString(screen) {
			t.Errorf("no %s", w)
		}
	}
}

func TestTechniqueTemplate(t *testing.T) {
	data, err := pagetemplates.FS.ReadFile("technique.yml")
	if err != nil {
		t.Fatal(err)
	}
	var tp struct {
		Version, Layout, Category, Skeleton string
		Fields                              map[string]struct{ Type string }
	}
	if err := yaml.Unmarshal(data, &tp); err != nil {
		t.Fatal(err)
	}
	if tp.Version != "2.0.0" || tp.Layout != "technique" || tp.Category != "pages" {
		t.Errorf("%+v", tp)
	}
	for name, typ := range map[string]string{"time": "duration", "equipment": "list", "cover": "image", "tags": "list"} {
		if tp.Fields[name].Type != typ {
			t.Errorf("field %s: %q", name, tp.Fields[name].Type)
		}
	}
	tpl, err := structure.Parse("technique", data)
	if err != nil {
		t.Fatal(err)
	}
	lay, err := structure.ParseLayout("technique", techniqueLayout(t).Manifest().Structure)
	if err != nil {
		t.Fatal(err)
	}
	v1 := "# T\n\nWhat it is, and which dishes need it.\n\n## Steps\n\n1. The first step\n\n## Common mistakes\n\n- What goes wrong, and how to save it.\n"
	for name, page := range map[string]string{"version 1": v1, "skeleton": strings.ReplaceAll(tp.Skeleton, "{{title}}", "T")} {
		if ps := structure.Check(structure.Analyse([]byte(page)), tpl, lay); len(ps) != 0 {
			t.Errorf("%s: %+v", name, ps)
		}
	}
	mustHave(t, tp.Skeleton, "# {{title}}", "## Steps", "## Common mistakes", "- **")
	ps := structure.Check(structure.Analyse([]byte("# T\n\n## Steps\n\n- a\n")), tpl, lay)
	if len(ps) != 1 || ps[0].Severity != "warning" {
		t.Errorf("an unordered Steps list warns: %+v", ps)
	}
}

func TestTechniquePrint(t *testing.T) {
	screen, print := techniqueCSS(t)
	mustHave(t, screen, "container-type: inline-size")
	mustHave(t, print, "container-type: normal", "break-inside: avoid", "display: block", "list-style: disc")
	if m := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsl`).FindString(screen + print); m != "" {
		t.Errorf("a colour that is not a token: %s", m)
	}
	if regexp.MustCompile(`animation|transition`).MatchString(screen + print) {
		t.Error("no motion")
	}
}

func TestTechniqueLoads(t *testing.T) {
	m := techniqueLayout(t).Manifest()
	if m.ID != "technique" || m.Category != "pages" || m.Description == "" || m.Version == "" || m.Help.Summary == "" || len(m.Help.Snippets) == 0 {
		t.Errorf("%+v", m)
	}
	if len(m.Fields) != 4 || len(m.Options) != 2 {
		t.Errorf("fields %v options %v", m.Fields, m.Options)
	}
	for _, s := range m.Help.Snippets {
		techniquePage(t, strings.ReplaceAll(s.Markdown, "images/cover.png", "https://example.com/c.png"))
	}
}
