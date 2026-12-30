package layouts

// Tests for the hardware layouts project, part and manual (specs/plugins/electronics-layouts). They are
// loaded from their folders, not through IDs: registering them (embed line and IDs) is the lead's
// integration step. The fixtures have the shape of a hardware project folder: its README, its owner's
// manual and a part page.

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/plugins/figure"
	"github.com/zenmark-org/zenmd/engine/config"
	core "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/structure"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

var electronics = []string{"project", "part", "manual"}

func loadElectronics(t *testing.T, id string) *core.Layout {
	t.Helper()
	l, err := core.LoadFS(os.DirFS(id), id)
	if err != nil {
		t.Fatalf("the %s layout does not load: %v", id, err)
	}
	return l
}

func electronicsRender(t *testing.T, path, src string) render.Page {
	t.Helper()
	reg := core.NewRegistry()
	reg.SetAssetVersion("0.0-test")
	if err := reg.Register(load("article")); err != nil {
		t.Fatal(err)
	}
	for _, id := range electronics {
		if err := reg.Register(loadElectronics(t, id)); err != nil {
			t.Fatal(err)
		}
	}
	pl := plugins.NewRegistry()
	if err := pl.Register(figure.New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(pl, (*config.Config)(nil), nil).WithLayouts(reg, nil).Render(path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// ordered is inOrder for parts that repeat: each is found after the one before.
func ordered(t *testing.T, html string, parts ...string) {
	t.Helper()
	last := -1
	for _, s := range parts {
		i := strings.Index(html[last+1:], s)
		if i < 0 {
			t.Errorf("%q is missing or out of order in\n%s", s, html)
			return
		}
		last += 1 + i
	}
}

func lacks(t *testing.T, html string, nots ...string) {
	t.Helper()
	for _, n := range nots {
		if strings.Contains(html, n) {
			t.Errorf("unexpected %q in\n%s", n, html)
		}
	}
}

func layoutCSS(t *testing.T, id string) string {
	t.Helper()
	b, err := os.ReadFile(id + "/" + id + ".css")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const projectPage = `---
layout: project
status: building
next: "fill in the [project page](docs/plan/project.md)"
version: "1.2"
cover: https://example.com/box.png
---
# My Project

One sentence: what it is and what it does.

![Block diagram](https://example.com/blocks.png)

## The way through

1. **Plan:** write the [plan](docs/plan/index.md).
2. **Test each part** on a breadboard.
3. Solder the main board.

## Folders

| Folder | What |
|---|---|
| docs/ | The documentation |

## Commands

` + "`make`" + ` lists them all.
`

func TestProjectLayout(t *testing.T) {
	p := electronicsRender(t, "README.md", projectPage)
	mustHave(t, p.HTML, `data-zen-layout="project"`, "<h1>My Project</h1>", `class="zl-project-picture" src="https://example.com/box.png"`,
		`<span class="zen-status zen-status-in-progress">Building</span>`, "<dt>Next step</dt>", ">project page</a>", "<dt>Version</dt><dd>1.2</dd>")
	ordered(t, p.HTML, "zl-project-head", "<h1>My Project", "zl-project-intro", "One sentence", "blocks.png", "zl-project-facts",
		`class="zl-project-steps"`, ">The way through</h2>", "Plan:", "Solder the main board.",
		`class="zl-project-section"`, ">Folders</h2>", `class="zl-project-section"`, ">Commands</h2>")
	if noVer(p.Assets.CSS) != "/_layouts/project/project.css" || len(p.Assets.JS) != 0 {
		t.Errorf("assets %+v", p.Assets)
	}
	if r := loadElectronics(t, "project").Manifest().Requires; strings.Join(r, ",") != "specs" {
		t.Errorf("requires %v: the status badge is the specs plugin's", r)
	}

	for status, want := range map[string]string{
		"planning": `zen-status-draft">Planning<`, "testing": `zen-status-in-progress">Testing<`,
		"done": `zen-status-done">Done<`, "waiting <b>": `zen-status-other">waiting &lt;b&gt;<`,
	} {
		p = electronicsRender(t, "README.md", "---\nlayout: project\nstatus: \""+status+"\"\n---\n# T\n")
		mustHave(t, p.HTML, want)
		lacks(t, p.HTML, "<dt>Next step", "<dt>Version", "zl-project-picture")
	}

	// No facts, no steps section, another language.
	p = electronicsRender(t, "README.md", "---\nlayout: project\n---\n# T\n\nLead.\n\n## Folders\n\n1. a\n")
	lacks(t, p.HTML, "zl-project-facts", "zl-project-steps")
	mustHave(t, p.HTML, "Lead.", ">Folders</h2>")
	p = electronicsRender(t, "README.md", "---\nlayout: { name: project, steps: Drumul }\n---\n# T\n\n## DRUMUL\n\n1. a\n")
	mustHave(t, p.HTML, `class="zl-project-steps"`)

	// Frontmatter cannot inject.
	p = electronicsRender(t, "README.md", "---\nlayout: project\nversion: \"<script>v</script>\"\nnext: \"<script>alert(1)</script> [go](javascript:alert(2))\"\n---\n# T\n")
	lacks(t, p.HTML, "<script", `href="javascript`)
	mustHave(t, p.HTML, "&lt;script&gt;v")

	css := layoutCSS(t, "project")
	mustHave(t, css, ".zl-project-steps > ol", "counter(list-item)", "strong:first-child", "repeat(4,", "repeat(2,", "overflow-wrap: anywhere", "@media print")
}

const partPage = `---
layout: part
value: 330 Ω
package: "0805"
refs: [R1, R2]
qty: 2
datasheet: https://example.com/ds.pdf
supplier: Mouser
url: https://example.com/buy
image: https://example.com/r.jpg
id: r-330
---
# Resistor 330 Ω

Limits the LED's current.

## Where it is used

- [The main board](board.md)

## Test it

1. Set the multimeter to Ω.
2. Read about 330.

## Notes

Keep spares.

## Pins

| Pin | Goes to |
|---|---|
| 1 | LED |
`

// The template's own output: the page's sanitiser must also let data-part through (engine/render, the lead's).
func TestPartID(t *testing.T) {
	r, err := loadElectronics(t, "part").Apply(core.Input{Title: "T", Frontmatter: map[string]any{"id": "r-330"}})
	if err != nil {
		t.Fatal(err)
	}
	mustHave(t, r.HTML, `<article class="zl-part" data-part="r-330">`)
}

func TestPartLayout(t *testing.T) {
	p := electronicsRender(t, "docs/wiki/parts/r.md", partPage)
	mustHave(t, p.HTML, `data-zen-layout="part"`, `class="zl-part-picture" src="https://example.com/r.jpg"`,
		"<th scope=\"row\">Value</th><td>330 Ω</td>", "<th scope=\"row\">Package</th><td>0805</td>",
		"<th scope=\"row\">Refs</th><td>R1, R2</td>", "<th scope=\"row\">Qty</th><td>2</td>",
		`href="https://example.com/ds.pdf" data-zen-link="external" rel="noopener noreferrer">Datasheet</a>`,
		`href="https://example.com/buy" data-zen-link="external" rel="noopener noreferrer">Mouser</a>`)
	// Pins right under the head; the rest in the page's order.
	ordered(t, p.HTML, "zl-part-head", "<h1>Resistor", "Limits the LED", "zl-part-facts", `class="zl-part-pins"`, ">Pins</h2>",
		`class="zl-part-used"`, `class="zl-part-test"`, "Read about 330.", `class="zl-part-section"`, "Keep spares.")
	if strings.Count(p.HTML, ">Pins</h2>") != 1 {
		t.Errorf("pins show once:\n%s", p.HTML)
	}
	if noVer(p.Assets.CSS) != "/_layouts/part/part.css" || len(p.Assets.JS) != 0 {
		t.Errorf("assets %+v", p.Assets)
	}

	// No frontmatter fields: no picture, no facts, no data-part.
	p = electronicsRender(t, "r.md", "---\nlayout: part\n---\n# LED\n\nA light.\n")
	lacks(t, p.HTML, "zl-part-picture", "zl-part-facts", "data-part", "zl-part-pins")
	mustHave(t, p.HTML, "A light.")

	// Only http and https links.
	for _, bad := range []string{"javascript:alert(1)", "JavaScript:alert(1)", "data:text/html,x", "file:///etc/passwd", "//evil.example", "ds.pdf", "http:x"} {
		p = electronicsRender(t, "r.md", "---\nlayout: part\ndatasheet: \""+bad+"\"\nurl: \""+bad+"\"\n---\n# T\n")
		lacks(t, p.HTML, "Datasheet", "Supplier", "href=", "ZgotmplZ")
	}
	p = electronicsRender(t, "r.md", "---\nlayout: part\ndatasheet: HTTP://example.com/a\nurl: https://example.com/b\n---\n# T\n")
	mustHave(t, p.HTML, ">Datasheet</a>", ">Supplier page</a>")
	p = electronicsRender(t, "r.md", "---\nlayout: part\nsupplier: <b>x</b>\nvalue: <i>y</i>\nid: '\"><script>'\nurl: javascript:alert(1)\n---\n# T\n")
	lacks(t, p.HTML, "<b>x", "<i>y", "<script", "href=")
	mustHave(t, p.HTML, "&lt;b&gt;x", "&lt;i&gt;y")

	p = electronicsRender(t, "r.md", "---\nlayout: { name: part, pins: Picioare, test: Probă, used: Folosit }\n---\n# T\n\n## Folosit\n\n- a\n\n## Probă\n\n1. b\n\n## Picioare\n\nc\n")
	ordered(t, p.HTML, `class="zl-part-pins"`, `class="zl-part-used"`, `class="zl-part-test"`)
	mustHave(t, layoutCSS(t, "part"), ".zl-part-test > ol", "li::marker", "@media print")
}

const manualPage = `---
layout: manual
---
# My Project: manual

For the person who uses it. No building, no code.

## What it does

A small lamp with one button.

:::figure{src=https://example.com/front.svg alt="Front of the lamp" width=440 nonumber}
1: light. 2: button.
:::

## Use

| You do | It does |
|---|---|
| Press the button | The light turns on |

## Facts

| | |
|---|---|
| Power | USB-C, 5 V |
`

func TestManualLayout(t *testing.T) {
	p := electronicsRender(t, "docs/public/manual/manual.md", manualPage)
	mustHave(t, p.HTML, `data-zen-layout="manual"`, "zl-manual-paged", `class="zl-manual-cover"`, "<h1>My Project: manual</h1>",
		`aria-label="Contents"`, "1: light. 2: button.", "<th></th>")
	ordered(t, p.HTML, "zl-manual-cover", "For the person", "zl-manual-contents", `href="#what-it-does"`, `href="#use"`, `href="#facts"`,
		`class="zl-manual-section"`, `id="what-it-does"`, `class="zl-manual-section"`, `id="use"`, `class="zl-manual-section"`, `id="facts"`)
	lacks(t, p.HTML, "zl-manual-picture")
	if noVer(p.Assets.JS) != "" || !strings.Contains(noVer(p.Assets.CSS), "/_layouts/manual/manual.css") {
		t.Errorf("assets %+v", p.Assets)
	}

	p = electronicsRender(t, "m.md", "---\nlayout: { name: manual, pages: false }\ncover: https://example.com/c.png\n---\n# T\n\nLead.\n")
	lacks(t, p.HTML, "zl-manual-paged", "zl-manual-contents", "zl-manual-section")
	mustHave(t, p.HTML, `class="zl-manual-picture" src="https://example.com/c.png"`)

	// A page that starts with a section has a cover with the title only.
	p = electronicsRender(t, "m.md", "---\nlayout: manual\n---\n## Start\n\nPlug it in.\n")
	lacks(t, p.HTML, "zl-manual-intro", "zl-manual-picture")
	ordered(t, p.HTML, "zl-manual-cover", "zl-manual-contents", `class="zl-manual-section"`, "Plug it in.")

	css := layoutCSS(t, "manual")
	mustHave(t, css, "break-after: page", ".zl-manual-paged .zl-manual-section { break-before: page", "counter(zl-manual)",
		":has(thead th:nth-child(2):last-child)", "thead th:empty")
}

// Against a real folder: the logo, the tick of a done page, and the manual's cover figure and legend,
// all as they come out of the page's sanitiser.
func TestElectronicsInAFolder(t *testing.T) {
	dir := pictureFolder(t, map[string]string{
		".zenmd.yml":    "version: 1\nlogo: logo.svg\n",
		"logo.svg":      "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
		"front.svg":     "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
		"docs/plan.md":  "---\nstatus: done\n---\n# Plan\n",
		"docs/build.md": "# Build\n",
	})
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewRegistry()
	for _, id := range append([]string{"article"}, electronics...) {
		l := load("article")
		if id != "article" {
			l = loadElectronics(t, id)
		}
		if err := reg.Register(l); err != nil {
			t.Fatal(err)
		}
	}
	pl := plugins.NewRegistry()
	if err := pl.Register(figure.New()); err != nil {
		t.Fatal(err)
	}
	s := pictureSite{images: core.NewImages(core.FolderFS(ws.Root()))}
	r := render.New(pl, nil, ws).WithLayouts(reg, s)

	html := renderPage(t, r, "README.md", "---\nlayout: project\n---\n# P\n\n## The way through\n\n1. [Plan](docs/plan.md)\n2. [Build](docs/build.md)\n")
	mustHave(t, html, `class="zl-project-logo" src="/_ws/logo.svg`, `data-path="docs/plan.md"`)
	lacks(t, html, "zl-project-picture")
	if strings.Count(html, "zl-done") != 1 || !strings.Contains(html, `<li class="zl-done">`) && !strings.Contains(html, `data-done=""`) {
		t.Errorf("one done card:\n%s", html)
	}
	ordered(t, html, "zl-done", "docs/plan.md", "docs/build.md")

	html = renderPage(t, r, "manual.md", "---\nlayout: manual\n---\n# M\n\nLead.\n\n## What it does\n\nA lamp.\n\n:::figure{src=front.svg alt=\"Front\" nonumber}\n1: light. 2: button.\n:::\n")
	ordered(t, html, "zl-manual-cover", "<h1>M</h1>", "zl-manual-figure", "front.svg", `<ol class="zl-legend"><li value="1">light</li><li value="2">button</li></ol>`,
		"Lead.", "zl-manual-contents", `class="zl-manual-section"`, "A lamp.")
	if strings.Count(html, "front.svg") != 1 {
		t.Errorf("the figure shows once:\n%s", html)
	}
	mustHave(t, layoutCSS(t, "project"), "li[data-done]", "li.zl-done", ".zl-project-logo")
	mustHave(t, layoutCSS(t, "manual"), "ol.zl-legend", "counter(list-item)")
}

func TestCategories(t *testing.T) {
	colour := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`)
	for _, id := range electronics {
		l := loadElectronics(t, id)
		m := l.Manifest()
		if m.Category != "pages" || m.Description == "" || m.Version == "" || m.Help.Summary == "" || len(m.Help.Snippets) == 0 || !l.HasTemplate() || l.HasScript() {
			t.Errorf("%s: incomplete %+v", id, m)
		}
		if css := layoutCSS(t, id); colour.MatchString(css) || strings.Contains(css, "transition") || strings.Contains(css, "animation") {
			t.Errorf("%s: tokens only and no motion", id)
		}
		if _, err := fs.Stat(os.DirFS(id), id+".css"); err != nil {
			t.Error(err)
		}
		tpl, err := structure.ParseLayout(id, m.Structure)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range m.Help.Snippets {
			if p := electronicsRender(t, "a.md", s.Markdown); p.Layout.Name != id || len(p.Warnings) != 0 {
				t.Errorf("%s: snippet %q: %s %v", id, s.Title, p.Layout.Name, p.Warnings)
			}
			if probs := structure.Check(structure.Analyse([]byte(s.Markdown)), nil, tpl); len(probs) != 0 {
				t.Errorf("%s: snippet %q: %+v", id, s.Title, probs)
			}
		}
		if probs := structure.Check(structure.Analyse([]byte("Text\n\n![](a.png)\n")), nil, tpl); len(probs) < 2 {
			t.Errorf("%s: a page without a title and alt text: %+v", id, probs)
		}
	}
}
