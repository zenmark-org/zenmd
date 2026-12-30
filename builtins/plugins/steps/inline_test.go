package steps

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

const inlineSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10"/>` +
	`<g class="step"><title>The &lt;i&gt; *board*: here</title><g data-id="board"><rect width="1"/></g><g data-id="1"><path d="M0 0"/></g></g>` +
	`<g data-step="x" aria-label="Just a shape: {a} $b$"><circle r="1"/></g>` +
	`<g class="step"><title>Nothing: at all</title></g></svg>`

func newRendererWith(reg *plugins.Registry) *render.Renderer { return render.New(reg, nil, nil) }

// inline renders InlineSVG inside a page, as a plugin that allows the svg elements would.
type inlineHost struct{}

func (inlineHost) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID: "host", Version: "0.1.0", APIVersion: plugins.APIVersion, Blocks: []string{"host"},
		Allow: []plugins.AllowRule{
			{Element: "svg", Attrs: []string{"viewbox"}}, {Element: "g", Attrs: []string{"data-id", "data-step"}},
			{Element: "rect", Attrs: []string{"width", "height"}}, {Element: "path", Attrs: []string{"d"}}, {Element: "circle", Attrs: []string{"r"}},
		},
	}
}

func (inlineHost) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	return InlineSVG(ctx, inlineSVG, map[string]string{"class": "zen-host-figure", "start": "last"})
}

func TestInlineSVG(t *testing.T) {
	reg := plugins.NewRegistry()
	for _, p := range []plugins.Plugin{New(), inlineHost{}} {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	r := newRendererWith(reg)
	p, err := r.Render("a.md", []byte("---\nplugins:\n  steps: {}\n  host: {}\n---\n:::host\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, p.HTML, `data-zen-plugin="steps"`, `start`, `<div class="zen-block zen-steps">`,
		`<ol class="zen-steps-list">`, `<li><code>board, 1</code> The &lt;i&gt; *board*: here</li>`,
		`Just a shape: {a} $b$</li>`, `<li>Nothing: at all</li>`,
		`<div class="zen-steps-figure">`, `class="zen-steps-svg zen-host-figure"`, `<svg viewbox="0 0 10 10">`,
		`<g data-step="1">`, `<g data-id="board">`, `<g data-step="2" data-id="`)
	hasNot(t, p.HTML, "<title", "class=\"step\"", "<i>", "<em>")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings: %v", p.Warnings)
	}
	found := false
	for _, js := range p.Assets.JS {
		found = found || strings.HasSuffix(strings.Split(js, "?")[0], "steps/steps.js")
	}
	if !found {
		t.Errorf("the page does not load steps.js: %v", p.Assets.JS)
	}

	// With steps off the finished figure and the list show, with a warning.
	p, err = r.Render("a.md", []byte("---\nplugins:\n  steps: false\n  host: {}\n---\n:::host\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	has(t, p.HTML, `<ol class="zen-steps-list">`, `The &lt;i&gt; *board*: here`, "<svg viewbox", `zen-host-figure`)
	hasNot(t, p.HTML, `data-zen-plugin="steps"`, ":::")
	if !strings.Contains(strings.Join(p.Warnings, "\n"), "steps plugin is off") {
		t.Errorf("warnings: %v", p.Warnings)
	}

	// Not an SVG.
	if _, err := InlineSVG(plugins.Context{}, "<p>no</p>", nil); err == nil {
		t.Error("no error for a text that is not an SVG")
	}
}
