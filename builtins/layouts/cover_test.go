package layouts_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zenmark-org/zenmd/builtins/layouts"
	core "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/structure"
)

// coverRegistry is the built-ins with the cover layout loaded from its folder
// (registered or not).
func coverRegistry(t *testing.T) *core.Registry {
	t.Helper()
	reg := layouts.Registry("0.0-test")
	if reg.Get("cover") == nil {
		l, err := core.LoadFS(os.DirFS("cover"), "cover")
		if err != nil {
			t.Fatal(err)
		}
		if err := reg.Register(l); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

// shelf is a sidebar: page path to the pages under it.
type shelf map[string][]core.Child

func (s shelf) Breadcrumb(string) []core.Crumb             { return nil }
func (s shelf) Neighbours(string) (*core.Link, *core.Link) { return nil, nil }
func (s shelf) Children(p string) []core.Child             { return s[p] }

var cookbook = shelf{
	"README.md":  {{Title: "Recipes <i>all</i>", Path: "recipes.md"}, {Title: "Pantry", Path: "pantry.md"}},
	"recipes.md": {{Title: "Soups", Path: "soups.md"}},
	"soups.md":   {{Title: "Bean soup", Path: "bean.md"}},
	"bean.md":    {{Title: "Too deep", Path: "deep.md"}},
}

func cover(t *testing.T, site core.Site, src string) string {
	t.Helper()
	r := render.New(plugins.NewRegistry(), nil, nil).WithLayouts(coverRegistry(t), site)
	p, err := r.Render("README.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	return p.HTML
}

func has(t *testing.T, html string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(html, w) {
			t.Errorf("missing %q in\n%s", w, html)
		}
	}
}

func hasNot(t *testing.T, html string, nots ...string) {
	t.Helper()
	for _, w := range nots {
		if strings.Contains(html, w) {
			t.Errorf("unwanted %q in\n%s", w, html)
		}
	}
}

func coverCSS(t *testing.T) (screen, print string) {
	t.Helper()
	b, err := os.ReadFile("cover/cover.css")
	if err != nil {
		t.Fatal(err)
	}
	screen, print, ok := strings.Cut(string(b), "@media print")
	if !ok {
		t.Fatal("no print styles")
	}
	return screen, print
}

func TestCoverFields(t *testing.T) {
	html := cover(t, nil, "---\nlayout: cover\ncover: https://example.com/c.png\ntagline: Cook & eat\nauthor: <b>Ada</b>\nedition: 2027\n---\n# The Book\n\nWelcome.\n")
	has(t, html, `data-zen-layout="cover"`, `<div class="zl-cover-backdrop"><img src="https://example.com/c.png" alt=""></div>`, "zl-cover-bg", "zl-cover-sheet", "<h1>The Book</h1>",
		`<p class="zl-cover-tagline">Cook &amp; eat</p>`, `<p class="zl-cover-author">&lt;b&gt;Ada&lt;/b&gt;</p>`,
		`<p class="zl-cover-edition">2027</p>`, "Welcome.")
	if strings.Count(html, "<h1") != 1 {
		t.Errorf("the title shows once:\n%s", html)
	}
	if i, j := strings.Index(html, "zl-cover-title"), strings.Index(html, "Welcome."); i < 0 || j < i {
		t.Error("the text follows the cover")
	}

	html = cover(t, nil, "---\nlayout: { name: cover, background: false }\ncover: https://example.com/c.png\n---\n# The Book\n")
	has(t, html, `<img class="zl-cover-image" src="https://example.com/c.png" alt="">`)
	hasNot(t, html, "zl-cover-backdrop", "zl-cover-bg")

	html = cover(t, nil, "---\nlayout: cover\n---\n# The Book\n")
	has(t, html, "<h1>The Book</h1>")
	hasNot(t, html, "zl-cover-image", "zl-cover-tagline", "zl-cover-author", "zl-cover-edition", "zl-cover-contents")

	screen, _ := coverCSS(t)
	has(t, screen, "max-height: 60vh", "container-type: inline-size", "@container", "var(--radius)", "var(--fg-muted)")
	if m := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(`).FindString(screen); m != "" {
		t.Errorf("a colour that is not a token: %s", m)
	}
	hasNot(t, screen, "transition", "animation")
}

func TestCoverContents(t *testing.T) {
	html := cover(t, cookbook, "---\nlayout: cover\n---\n# The Book\n")
	has(t, html, "Contents</h2>", `<ol class="zl-cover-list">`,
		`<a href="#" data-zen-link="internal" data-path="recipes.md"`, "Recipes &lt;i&gt;all&lt;/i&gt;", `data-path="pantry.md"`, `data-path="soups.md"`)
	hasNot(t, html, `data-path="bean.md"`, "zl-cover-columns")
	if strings.Count(html, `<li class="zl-cover-entry">`) != 2 {
		t.Errorf("two numbered entries:\n%s", html)
	}
	if i, j, k := strings.Index(html, "recipes.md"), strings.Index(html, "soups.md"), strings.Index(html, "pantry.md"); !(i < j && j < k) {
		t.Errorf("the sidebar's order, each page's own under it:\n%s", html)
	}

	html = cover(t, cookbook, "---\nlayout: { name: cover, depth: 1 }\n---\n# B\n")
	hasNot(t, html, `data-path="soups.md"`, "<ul")
	html = cover(t, cookbook, "---\nlayout: { name: cover, depth: 3 }\n---\n# B\n")
	has(t, html, `data-path="bean.md"`)
	hasNot(t, html, `data-path="deep.md"`)
	html = cover(t, cookbook, "---\nlayout: { name: cover, depth: 12 }\n---\n# B\n")
	has(t, html, `data-path="bean.md"`)
	hasNot(t, html, `data-path="deep.md"`)

	css, _ := coverCSS(t)
	has(t, css, "counter(", "var(--font-ui)")
}

func TestCoverColumns(t *testing.T) {
	entries := func(n int) shelf {
		s := shelf{}
		for i := range n {
			s["README.md"] = append(s["README.md"], core.Child{Title: fmt.Sprint("P", i), Path: fmt.Sprintf("p%d.md", i)})
		}
		return s
	}
	hasNot(t, cover(t, entries(24), "---\nlayout: cover\n---\n# B\n"), "zl-cover-columns")
	has(t, cover(t, entries(25), "---\nlayout: cover\n---\n# B\n"), "zl-cover-columns")
	css, _ := coverCSS(t)
	has(t, css, "columns: 2", "break-inside: avoid")
}

var runtimeStub = fstest.MapFS{
	"static/zen.js":  {Data: []byte("/*js*/")},
	"static/zen.css": {Data: []byte("/*css*/")},
}

// build writes the files as a folder and builds its site, so the sidebar is the engine's own.
func build(t *testing.T, files map[string]string) (read func(string) string) {
	t.Helper()
	dir, out, cfg := t.TempDir(), t.TempDir(), t.TempDir()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := session.SiteEnv{GlobalPath: filepath.Join(cfg, "config.yml"), Runtime: runtimeStub, Layouts: coverRegistry(t)}
	if err := session.WriteSite(env, session.SiteOptions{Dir: dir, Out: out}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	return func(rel string) string {
		b, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
}

// contents is the contents block of a page: the site's sidebar, outside it, lists pages too.
func contents(html string) string {
	_, rest, ok := strings.Cut(html, `<nav class="zl-cover-contents`)
	if !ok {
		return ""
	}
	block, _, _ := strings.Cut(rest, "</nav>")
	return block
}

func TestCoverHidden(t *testing.T) {
	files := map[string]string{
		"README.md": "---\nlayout: cover\nnav: { children: folder }\n---\n# Book\n",
		"open.md":   "# Open page\n",
		"secret.md": "---\nnav: { hidden: true }\n---\n# Secret page\n",
	}
	block := contents(build(t, files)("index.html"))
	has(t, block, "Open page")
	hasNot(t, block, "Secret page")

	files["README.md"] = "---\nlayout: { name: cover, contents: false }\nnav: { children: folder }\n---\n# Book\n"
	html := build(t, files)("index.html")
	has(t, html, `data-zen-layout="cover"`)
	hasNot(t, html, "zl-cover-contents")
}

func TestCoverExport(t *testing.T) {
	read := build(t, map[string]string{
		"README.md": "---\nlayout: cover\nnav: { children: folder }\n---\n# Book\n",
		"soup.md":   "# Soup\n",
	})
	block := contents(read("index.html"))
	has(t, block, `href="soup.html"`, "Soup")

	_, print := coverCSS(t)
	has(t, print, "break-after: page", "text-decoration: none", "container-type: normal")
}

func TestCoverLoads(t *testing.T) {
	l, err := core.LoadFS(os.DirFS("cover"), "cover")
	if err != nil {
		t.Fatal(err)
	}
	m := l.Manifest()
	if m.Category != "pages" || !l.HasTemplate() || l.HasScript() || m.Description == "" || m.Help.Summary == "" || len(m.Help.Snippets) == 0 {
		t.Errorf("manifest %+v", m)
	}
	fields := map[string]string{}
	for _, f := range m.Fields {
		fields[f.Name] = f.Type
	}
	if want := "map[author:string cover:image edition:string tagline:string]"; fmt.Sprint(fields) != want {
		t.Errorf("fields %v", fields)
	}
	opts := map[string]string{}
	for _, o := range m.Options {
		opts[o.Name] = fmt.Sprint(o.Type, " ", o.Default)
	}
	if want := "map[background:bool true contents:bool true depth:int 2]"; fmt.Sprint(opts) != want {
		t.Errorf("options %v", opts)
	}
	if _, err := structure.ParseLayout("cover", m.Structure); err != nil {
		t.Errorf("structure: %v", err)
	}
}
