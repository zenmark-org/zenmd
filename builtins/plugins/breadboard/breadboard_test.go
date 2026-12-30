package breadboard

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/plugins/steps"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

const on = "---\nplugins:\n  steps: {}\n  breadboard: {}\n---\n"

type folder struct{ root string }

func (f folder) Root() string                                 { return f.root }
func (f folder) ResolveLink(from, href string) workspace.Link { return workspace.Link{} }

func setup(t *testing.T, files map[string]string) (*render.Renderer, folder) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg := plugins.NewRegistry()
	for _, p := range []plugins.Plugin{New(), steps.New()} {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	return render.New(reg, config.Load("", dir), folder{dir}), folder{dir}
}

func led(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../../engine/breadboard/testdata/led.breadboard.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func page(t *testing.T, r *render.Renderer, src string) render.Page {
	t.Helper()
	p, err := r.Render("a.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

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

const block = ":::breadboard{src=/hardware/led.breadboard.yml}\n:::\n"

func TestBlock(t *testing.T) {
	r, _ := setup(t, map[string]string{"hardware/led.breadboard.yml": led(t)})
	p := page(t, r, on+block)
	// The drawing survives the sanitiser, under the steps controls, with the list and the tables.
	has(t, p.HTML, `data-zen-plugin="breadboard"`, `data-zen-plugin="steps"`, "zen-breadboard-figure", "<svg ", "viewbox=",
		`data-breadboard="1"`, `<g data-id="R1">`, `stroke="currentColor"`, `stroke="green"`,
		"data-paper=", ">R1 330 Ω</text>", `<ol class="zen-steps-list">`, "<code>R1, 2</code> The resistor, and IO14 to it",
		"<table>", "<strong>b9</strong> (IO14)", "<td>bottom − rail, column 6</td>", "<td>330 Ω</td>")
	hasNot(t, p.HTML, "zen-plugin-error", "<title", "<script", "style=\"")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings: %v", p.Warnings)
	}
	js := strings.Join(p.Assets.JS, " ")
	if !strings.Contains(js, "breadboard/breadboard.js") || !strings.Contains(js, "steps/steps.js") {
		t.Errorf("assets: %v", p.Assets.JS)
	}

	// steps=false: the finished board, no controls. table=false: no tables.
	p = page(t, r, on+":::breadboard{src=/hardware/led.breadboard.yml steps=false table=false}\n:::\n")
	has(t, p.HTML, `class="zen-block zen-breadboard"`, "zen-breadboard-figure", `<g data-id="R1">`)
	hasNot(t, p.HTML, `data-zen-plugin="steps"`, "<table", "<ol")

	// A file that is missing or outside the folder, and a block without src.
	for _, src := range []string{"/nope.breadboard.yml", "../../etc/passwd", "/../x.breadboard.yml"} {
		p = page(t, r, on+":::breadboard{src="+src+"}\n:::\n")
		has(t, p.HTML, "zen-plugin-error")
		hasNot(t, p.HTML, "<svg")
	}
	p = page(t, r, on+":::breadboard\n:::\n")
	has(t, p.HTML, "zen-plugin-error", "src")

	// Text of the file is text on the page.
	r, _ = setup(t, map[string]string{"x.breadboard.yml": "parts:\n  R1: {kind: resistor, value: \"<img src=x onerror=a()>\", holes: [a1, a5]}\nsteps:\n  - {caption: \"<script>a()</script> [l](javascript:a) {{ x }} $y$ :i[z]\", show: [R1]}\n"})
	p = page(t, r, on+":::breadboard{src=/x.breadboard.yml}\n:::\n")
	hasNot(t, p.HTML, "<script", "<img", `href="javascript`, "zen-plugin-error")
	has(t, p.HTML, "&lt;script&gt;a()&lt;/script&gt;", "&lt;img src=x onerror=a()&gt;")

	// The manifest, and the script that opts the figure into the figure view.
	m := New().Manifest()
	if m.ID != "breadboard" || m.Category != "figures" || m.Default {
		t.Errorf("manifest %+v", m)
	}
	sub := New().(plugins.AssetProvider).Assets()
	for name, want := range map[string]string{"breadboard.js": "data-zen-zoomable", "breadboard.css": "var(--bg)"} {
		f, err := sub.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 8192)
		n, _ := f.Read(b)
		has(t, string(b[:n]), want)
		if name == "breadboard.css" && regexp.MustCompile(`#[0-9a-fA-F]{3}|rgb\(|hsl\(`).Match(b[:n]) {
			t.Error("the CSS has its own colours")
		}
	}
}

func TestCheckPage(t *testing.T) {
	r, _ := setup(t, map[string]string{"bad.breadboard.yml": "parts:\n  R1: {kind: coil, holes: [a1, a3]}\n"})
	for _, form := range []string{":::breadboard{src=/bad.breadboard.yml}\n:::\n", "```{breadboard} /bad.breadboard.yml\n```\n", ":::breadboard{src=\"bad.breadboard.yml\"}\n:::\n"} {
		probs := r.CheckPage("a.md", []byte(on+"# T\n\n"+form))
		if len(probs) == 0 || probs[0].Severity != "error" || probs[0].Line != 8 || !strings.Contains(probs[0].Message, "bad.breadboard.yml:2") {
			t.Errorf("%q: %+v", form, probs)
		}
	}
	// An example in a code fence is not a use.
	if probs := r.CheckPage("a.md", []byte(on+"````markdown\n:::breadboard{src=/bad.breadboard.yml}\n:::\n````\n")); len(probs) != 0 {
		t.Errorf("example: %+v", probs)
	}
	if probs := r.CheckPage("a.md", []byte(on+":::breadboard{src=/gone.yml}\n:::\n")); len(probs) != 1 {
		t.Errorf("missing file: %+v", probs)
	}
}
