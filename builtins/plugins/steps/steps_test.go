package steps

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// The plugin is off by default, so a page turns it on.
const on = "---\nplugins:\n  steps: {}\n---\n"

func newRenderer(t *testing.T) *render.Renderer {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	return render.New(reg, nil, nil)
}

func mystRenderer(t *testing.T) *render.Renderer {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("markdown:\n  dialects: [myst]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	dr, err := dialects.NewRegistry(myst.New())
	if err != nil {
		t.Fatal(err)
	}
	return render.New(reg, config.Load("", dir), nil).WithDialects(dr)
}

func renderPage(t *testing.T, r *render.Renderer, src string) render.Page {
	t.Helper()
	p, err := r.Render("a.md", []byte(on+src))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.HTML, "zen-plugin-error") {
		t.Fatalf("plugin error: %s", p.HTML)
	}
	return p
}

var attrsRE = regexp.MustCompile(` data-zen-attrs="[^"]*"`)

func bare(s string) string { return attrsRE.ReplaceAllString(s, "") }

func has(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
}

func hasNot(t *testing.T, got string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(got, w) {
			t.Errorf("unexpected %q in %s", w, got)
		}
	}
}

const figure = "```lini\n|box#a| \"A\"\n```\n"

const basic = ":::steps\n- board, st*: The board **and** strips\n- feather: FeatherS3\n- w*: The wires\n\n" + figure + ":::\n"

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "steps" || m.APIVersion != plugins.APIVersion || m.Default || m.Version == "" {
		t.Errorf("manifest = %+v", m)
	}
	if strings.Join(m.Blocks, ",") != "steps" {
		t.Errorf("blocks = %v", m.Blocks)
	}
	if _, ok := New().(plugins.BlockHook); !ok {
		t.Error("not a BlockHook")
	}
	e := New().(plugins.AssetProvider).Entry()
	if strings.Join(e.JS, ",") != "steps.js" || strings.Join(e.CSS, ",") != "steps.css" {
		t.Errorf("entry %+v", e)
	}
	if err := plugins.NewRegistry().Register(New()); err != nil {
		t.Fatal(err)
	}
}

func TestParseSteps(t *testing.T) {
	steps, rest, ok := ParseSteps("- board, pcb, st*, sb*: The board and its copper strips\n- feather: FeatherS3 *D*\n\n```lini\nx\n```\n")
	if !ok || len(steps) != 2 {
		t.Fatalf("ok=%v steps=%+v", ok, steps)
	}
	if strings.Join(steps[0].IDs, "|") != "board|pcb|st*|sb*" || steps[0].Caption != "The board and its copper strips" {
		t.Errorf("step 1 = %+v", steps[0])
	}
	if strings.Join(steps[1].IDs, "|") != "feather" || steps[1].Caption != "FeatherS3 *D*" {
		t.Errorf("step 2 = %+v", steps[1])
	}
	if strings.TrimSpace(rest) != "```lini\nx\n```" {
		t.Errorf("rest = %q", rest)
	}

	// the list ends at the first line that isn't a list item; the caption may hold a colon
	steps, rest, ok = ParseSteps("* a: One: two\n+ b: Three\nfigure text\n- not a step\n")
	if !ok || len(steps) != 2 || steps[0].Caption != "One: two" || steps[1].IDs[0] != "b" {
		t.Errorf("steps = %+v ok=%v", steps, ok)
	}
	if !strings.HasPrefix(rest, "figure text") || !strings.Contains(rest, "- not a step") {
		t.Errorf("rest = %q", rest)
	}

	// no list, or no figure
	if _, _, ok := ParseSteps("```lini\nx\n```\n"); ok {
		t.Error("no steps must not be ok")
	}
	if _, _, ok := ParseSteps("- a: One\n"); ok {
		t.Error("no figure must not be ok")
	}
	if _, _, ok := ParseSteps(""); ok {
		t.Error("empty must not be ok")
	}
}

func TestRenderMarkup(t *testing.T) {
	got := renderPage(t, newRenderer(t), basic).HTML
	has(t, got, `class="zen-block zen-steps"`, `<ol class="zen-steps-list">`, "<li><code>board, st*</code>", "<strong>and</strong>", "<li><code>w*</code>", `class="zen-steps-figure"`, "language-lini")
	if i, j := strings.Index(got, "zen-steps-list"), strings.Index(got, "zen-steps-figure"); i < 0 || j < i {
		t.Errorf("the list must come before the figure: %s", got)
	}
	if strings.Count(got, "<li>") < 3 {
		t.Errorf("want three steps: %s", got)
	}
	// the caption is not wrapped in a paragraph inside the item
	hasNot(t, got, "<li><code>board, st*</code> <p>", "<script")
}

func TestMystForm(t *testing.T) {
	want := bare(renderPage(t, newRenderer(t), basic).HTML)
	src := "::::{steps}\n- board, st*: The board **and** strips\n- feather: FeatherS3\n- w*: The wires\n\n" + figure + "::::\n"
	if got := bare(renderPage(t, mystRenderer(t), src).HTML); got != want {
		t.Errorf("myst form differs:\n got %s\nwant %s", got, want)
	}
	fence := "````{steps}\n- board, st*: The board **and** strips\n- feather: FeatherS3\n- w*: The wires\n\n" + figure + "````\n"
	if got := bare(renderPage(t, mystRenderer(t), fence).HTML); got != want {
		t.Errorf("myst fence form differs:\n got %s\nwant %s", got, want)
	}
}

func TestOptions(t *testing.T) {
	p := renderPage(t, newRenderer(t), ":::steps{start=last play speed=fast}\n- a: One\n- b: Two\n\n"+figure+":::\n")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	has(t, p.HTML, "data-zen-attrs", "start", "last", "speed", "fast")
	for _, bad := range []string{"start=0", "start=soon", "speed=warp"} {
		p := renderPage(t, newRenderer(t), ":::steps{"+bad+"}\n- a: One\n\n"+figure+":::\n")
		if len(p.Warnings) == 0 {
			t.Errorf("%s: want a warning", bad)
		}
	}
}

func TestUnknownOption(t *testing.T) {
	p := renderPage(t, newRenderer(t), ":::steps{colour=red}\n- a: One\n\n"+figure+":::\n")
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "colour") {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestMalformed(t *testing.T) {
	for name, src := range map[string]string{
		"no figure": ":::steps\n- a: One\n:::\n",
		"no steps":  ":::steps\n" + figure + ":::\n",
		"empty":     ":::steps\n:::\n",
	} {
		p := renderPage(t, newRenderer(t), src)
		if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "needs a list of steps and then a figure") {
			t.Errorf("%s: warnings %v", name, p.Warnings)
		}
		hasNot(t, p.HTML, "zen-steps-list", "zen-steps-figure")
	}
	p := renderPage(t, newRenderer(t), ":::steps\n- a: One\n:::\n")
	has(t, p.HTML, "One")
}

func TestTooManySteps(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(":::steps\n")
	for i := 0; i < 205; i++ {
		sb.WriteString("- p" + string(rune('a'+i%26)) + ": Step\n")
	}
	sb.WriteString("\n" + figure + ":::\n")
	p := renderPage(t, newRenderer(t), sb.String())
	if n := strings.Count(p.HTML, "<li>"); n != 200 {
		t.Errorf("%d steps, want 200", n)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "200") {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestCaptionEscaped(t *testing.T) {
	p := renderPage(t, newRenderer(t), ":::steps\n- a<b: <script>x</script> caption\n\n"+figure+":::\n")
	hasNot(t, p.HTML, "<script>x")
}

func TestHelpSnippets(t *testing.T) {
	h := New().Manifest().Help
	if err := plugins.CheckHelp(h); err != nil {
		t.Fatal(err)
	}
	if h.Summary == "" || len(h.Snippets) == 0 {
		t.Fatalf("help %+v", h)
	}
	for _, s := range h.Snippets {
		r := newRenderer(t)
		if strings.Contains(s.Markdown, "{steps}") {
			r = mystRenderer(t)
		}
		p := renderPage(t, r, s.Markdown)
		if !strings.Contains(p.HTML, "zen-steps-list") || len(p.Warnings) != 0 {
			t.Errorf("%s: %s %v", s.Title, p.HTML, p.Warnings)
		}
	}
}

// The demo page's drawing compiles with the vendored Lini compiler, and every
// part name of its steps resolves to a data-id of the figure.
const compileIDs = `
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
const [dir, file] = process.argv.slice(1);
const w = await import(pathToFileURL(dir + "/lini_wasm.js").href);
w.initSync({ module: readFileSync(dir + "/lini_wasm_bg.wasm") });
const svg = w.compile(readFileSync(file, "utf8"));
console.log(JSON.stringify([...svg.matchAll(/data-id="([^"]*)"/g)].map((m) => m[1])));
`

func TestDemoNamesResolve(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found")
	}
	md, err := os.ReadFile("../../../examples/demo/plugins/steps.md")
	if err != nil {
		t.Fatal(err)
	}
	src := string(md)
	if !strings.HasPrefix(src, "---\n") || !strings.Contains(strings.SplitN(src, "\n---\n", 2)[0], "steps:") {
		t.Error("steps.md must turn the plugin on in its frontmatter")
	}
	m := regexp.MustCompile("(?s):::steps[^\n]*\n(.*?)\n:::\n").FindStringSubmatch(src)
	if m == nil {
		t.Fatal("no :::steps block in the demo page")
	}
	steps, _, ok := ParseSteps(m[1])
	if !ok || len(steps) < 4 || len(steps) > 5 {
		t.Fatalf("the demo wants 4 or 5 steps, got %d (ok=%v)", len(steps), ok)
	}
	lini, err := filepath.Abs("../../../examples/demo/plugins/figures/board-steps.lini")
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := filepath.Abs("../lini/assets")
	out, err := exec.Command(node, "--input-type=module", "-e", compileIDs, dir, lini).CombinedOutput()
	if err != nil {
		t.Fatalf("the drawing does not compile: %v\n%s", err, out)
	}
	var ids []string
	if err := json.Unmarshal(bytes.TrimSpace(out), &ids); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for i, s := range steps {
		for _, name := range s.IDs {
			if !matches(name, ids) {
				t.Errorf("step %d names %q, which is not in the drawing %v", i+1, name, ids)
			}
		}
	}
}

func matches(name string, ids []string) bool {
	name = strings.ToLower(name)
	for _, id := range ids {
		id = strings.ToLower(id)
		if id == name || (strings.HasSuffix(name, "*") && strings.HasPrefix(id, strings.TrimSuffix(name, "*"))) {
			return true
		}
	}
	return false
}

// The demo page renders its block with no warnings.
func TestDemoPageRenders(t *testing.T) {
	md, err := os.ReadFile("../../../examples/demo/plugins/steps.md")
	if err != nil {
		t.Fatal(err)
	}
	// over the demo folder, so the SVG file of the last block is found
	ws, err := workspace.Open("../../../examples/demo")
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, nil, ws).Render("plugins/steps.md", md)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 0 || strings.Contains(p.HTML, "zen-plugin-error") {
		t.Errorf("warnings %v: %s", p.Warnings, p.HTML)
	}
	if strings.Count(p.HTML, "zen-steps-list") != 1 {
		t.Errorf("want the live block rendered once (the syntax examples are code):\n%s", p.HTML)
	}
	if strings.Count(p.HTML, "zen-steps-src") != 1 || !strings.Contains(p.HTML, `board-groups.svg?v=`) {
		t.Errorf("want the SVG block rendered once with its image:\n%s", p.HTML)
	}
}

// ---- src: a figure from an SVG file of the folder (plugins/steps-svg-files) ----

const wiringSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><g class="step"><title>One</title><rect width="5" height="5"/></g></svg>`

// srcFolder makes a folder with SVG files and returns a renderer for it, the MyST dialect on.
func srcFolder(t *testing.T) *render.Renderer {
	t.Helper()
	dir := t.TempDir()
	for f, body := range map[string]string{
		"hw/wiring.svg":  wiringSVG,
		"docs/local.svg": wiringSVG,
		"docs/pic.png":   "x",
		"big.svg":        strings.Repeat("<!-- x -->", 150000) + wiringSVG, // over 1 MB: ReadFile refuses it, the browser can still fetch it
	} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("markdown:\n  dialects: [myst]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	dr, err := dialects.NewRegistry(myst.New())
	if err != nil {
		t.Fatal(err)
	}
	return render.New(reg, config.Load("", dir), ws).WithDialects(dr)
}

func srcPage(t *testing.T, r *render.Renderer, path, src string) render.Page {
	t.Helper()
	p, err := r.Render(path, []byte(on+src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSrcPaths(t *testing.T) {
	r := srcFolder(t)
	// relative to the page, and from the folder's root
	for _, c := range []struct{ page, src string }{
		{"a.md", "hw/wiring.svg"},
		{"a.md", "/hw/wiring.svg"},
		{"docs/b.md", "local.svg"},
		{"docs/b.md", "/hw/wiring.svg"},
		{"docs/b.md", "../hw/wiring.svg"},
	} {
		p := srcPage(t, r, c.page, ":::steps{src="+c.src+"}\n:::\n")
		has(t, p.HTML, `<img `)
		if c.src == "local.svg" {
			has(t, p.HTML, `docs/local.svg?v=`)
			hasNot(t, p.HTML, "wiring.svg")
		} else {
			has(t, p.HTML, `hw/wiring.svg?v=`)
		}
		hasNot(t, p.HTML, "zf-missing", "zen-plugin-error")
		if len(p.Warnings) != 0 {
			t.Errorf("%s %s: warnings %v", c.page, c.src, p.Warnings)
		}
	}
	// a path out of the folder is not an image of the page
	p := srcPage(t, r, "a.md", ":::steps{src=../../etc/x.svg}\n:::\n")
	has(t, p.HTML, "zf-missing")
	hasNot(t, p.HTML, "<img")
	// a file over 1 MB is still shown (the browser fetches it itself)
	p = srcPage(t, r, "a.md", ":::steps{src=big.svg}\n:::\n")
	has(t, p.HTML, `<img `, "big.svg")
	hasNot(t, p.HTML, "zf-missing")
}

func TestSrcNotSvg(t *testing.T) {
	r := srcFolder(t)
	p := srcPage(t, r, "a.md", ":::steps{src=docs/pic.png}\n:::\n")
	has(t, p.HTML, "zf-missing", "Image not found")
	hasNot(t, p.HTML, "<img", "zen-steps-src")
	if len(p.Warnings) == 0 {
		t.Error("want a warning")
	}
}

func TestSrcMyst(t *testing.T) {
	r := srcFolder(t)
	want := bare(srcPage(t, r, "a.md", ":::steps{src=hw/wiring.svg}\n:::\n").HTML)
	got := bare(srcPage(t, r, "a.md", "```{steps} hw/wiring.svg\n```\n").HTML)
	if got != want {
		t.Errorf("myst form differs:\n got %s\nwant %s", got, want)
	}
	got = bare(srcPage(t, r, "a.md", "::::{steps} hw/wiring.svg\n::::\n").HTML)
	if got != want {
		t.Errorf("myst container form differs:\n got %s\nwant %s", got, want)
	}
}

func TestSrcMissing(t *testing.T) {
	r := srcFolder(t)
	p := srcPage(t, r, "a.md", ":::steps{src=hw/none.svg}\n- a: First\n:::\n")
	has(t, p.HTML, "zf-missing", "Image not found: hw/none.svg")
	hasNot(t, p.HTML, "<img", "zen-steps-src")
	found := false
	for _, w := range p.Warnings {
		if strings.Contains(w, "image not found") {
			found = true
		}
	}
	if !found {
		t.Errorf("want an image-not-found warning, got %v", p.Warnings)
	}
}

func TestSrcMarkup(t *testing.T) {
	r := srcFolder(t)
	// no list: only the image, marked
	p := srcPage(t, r, "a.md", ":::steps{src=hw/wiring.svg}\n:::\n")
	has(t, p.HTML, `class="zen-block zen-steps zen-steps-src"`, `class="zen-steps-figure"`, `<img `)
	hasNot(t, p.HTML, "<ol", "zen-steps-plain")
	// a list: the numbered list first, then the image
	p = srcPage(t, r, "a.md", ":::steps{src=hw/wiring.svg}\n- a, b*: First **bold**\n- c: Second\n:::\n")
	has(t, p.HTML, `zen-steps-src`, `<ol class="zen-steps-list">`, "<li><code>a, b*</code>", "<strong>bold</strong>", "<li><code>c</code>", `<img `)
	if i, j := strings.Index(p.HTML, "zen-steps-list"), strings.Index(p.HTML, "<img "); i < 0 || j < i {
		t.Errorf("the list comes before the image: %s", p.HTML)
	}
	hasNot(t, p.HTML, "<script")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

// The demo's SVG has step groups, each with a title, and the demo page uses it.
func TestDemoSvgSteps(t *testing.T) {
	svg, err := os.ReadFile("../../../examples/demo/plugins/figures/board-groups.svg")
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if strings.Contains(s, "<style") || strings.Contains(s, "<script") {
		t.Error("the demo SVG uses presentation attributes only")
	}
	groups := regexp.MustCompile(`(?s)<g class="step"[^>]*>\s*<title>[^<]+</title>`).FindAllString(s, -1)
	if len(groups) < 3 || len(groups) > 5 {
		t.Errorf("want 3 to 5 step groups with a title, got %d", len(groups))
	}
	md, err := os.ReadFile("../../../examples/demo/plugins/steps.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), ":::steps{src=figures/board-groups.svg}") {
		t.Error("the demo page has no SVG block")
	}
}
