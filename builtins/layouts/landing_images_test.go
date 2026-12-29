package layouts

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	esite "github.com/zenmark-org/zenmd/engine/site"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

type pictureSite struct {
	site
	images *core.Images
}

func (s pictureSite) PageImages() *core.Images { return s.images }

func pictureFolder(t *testing.T, files map[string]string) string {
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
	return dir
}

func pictureRenderer(t *testing.T, dir string, children []core.Child) *render.Renderer {
	t.Helper()
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := pictureSite{site: site{children: children}, images: core.NewImages(core.FolderFS(ws.Root()))}
	return render.New(plugins.NewRegistry(), nil, ws).WithLayouts(Registry("0.0-test"), s)
}

func renderPage(t *testing.T, r *render.Renderer, path, src string) string {
	t.Helper()
	p, err := r.Render(path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	return p.HTML
}

func TestLandingCardImages(t *testing.T) {
	dir := pictureFolder(t, map[string]string{
		`assets/images/r/a "<b>.jpeg`: "a",
		"assets/images/r/soup.png":    "s",
		"r/soup.md":                   "# Soup\n",
	})
	children := []core.Child{{Title: "Markup", Path: `r/a "<b>.md`, Summary: "One."}, {Title: "Soup", Path: "r/soup.md", Summary: "Two."}, {Title: "Bare", Path: "r/bare.md"}}
	html := renderPage(t, pictureRenderer(t, dir, children), "r/index.md", "---\nlayout: landing\n---\n# Recipes\n")
	if n := strings.Count(html, "<img"); n != 2 {
		t.Fatalf("%d pictures:\n%s", n, html)
	}
	mustHave(t, html, `src="/_ws/assets/images/r/soup.png?v=`, `src="/_ws/assets/images/r/a%20%22%3Cb%3E.jpeg?v=`, `alt=""`, `loading="lazy"`)
	if strings.Contains(html, "<b>") {
		t.Errorf("markup from a file name:\n%s", html)
	}
	// The picture is above the title, the title above the paragraph.
	i, s, p := strings.Index(html, "soup.png"), strings.Index(html, "<strong>Soup"), strings.Index(html, "Two.")
	if !(i < s && s < p) {
		t.Errorf("order %d %d %d:\n%s", i, s, p, html)
	}

	css, err := files.ReadFile("landing/landing.css")
	if err != nil {
		t.Fatal(err)
	}
	mustHave(t, string(css), "aspect-ratio: 3 / 2", "object-fit: cover", "subgrid", "@media print", "break-inside: avoid")
}

func TestLandingHeroImage(t *testing.T) {
	dir := pictureFolder(t, map[string]string{"assets/images/r/soups.jpeg": "s", "own.png": "o"})
	r := pictureRenderer(t, dir, nil)
	html := renderPage(t, r, "r/soups/index.md", "---\nlayout: landing\n---\n# Soups\n")
	mustHave(t, html, `class="zl-hero-cover" src="/_ws/assets/images/r/soups.jpeg?v=`)
	html = renderPage(t, r, "r/soups/index.md", "---\nlayout: landing\ncover: /own.png\n---\n# Soups\n")
	mustHave(t, html, `class="zl-hero-cover" src="/_ws/own.png?v=`)
	html = renderPage(t, r, "r/soups/index.md", "---\nlayout: { name: landing, hero-image: false }\n---\n# Soups\n")
	if strings.Contains(html, "<img") {
		t.Errorf("hero-image: false:\n%s", html)
	}
	html = renderPage(t, r, "r/soups/index.md", "---\nlayout: { name: landing, hero-image: false }\ncover: /own.png\n---\n# Soups\n")
	mustHave(t, html, `src="/_ws/own.png?v=`)
	// A page that is not a landing page has no hero.
	html = renderPage(t, r, "r/soups/index.md", "# Soups\n")
	if strings.Contains(html, "<img") {
		t.Errorf("article:\n%s", html)
	}
}

func TestRecipeCoverFallback(t *testing.T) {
	dir := pictureFolder(t, map[string]string{"assets/images/r/Soups.jpeg": "s", "assets/images/r/soups/lentil.jpeg": "l", "own.png": "o"})
	r := pictureRenderer(t, dir, nil)
	cover := func(path, front, want string) {
		t.Helper()
		html := renderPage(t, r, path, "---\n"+front+"\n---\n# T\n")
		if want == "" {
			if strings.Contains(html, "zl-recipe-cover") {
				t.Errorf("%s %s: a cover:\n%s", path, front, html)
			}
			return
		}
		mustHave(t, html, `class="zl-recipe-cover" src="/_ws/`+want+`?v=`)
	}
	cover("r/soups/lentil.md", "layout: recipe", "assets/images/r/soups/lentil.jpeg")
	cover("r/soups/bean.md", "layout: recipe", "assets/images/r/Soups.jpeg")
	cover("r/soups/bean.md", "layout: recipe\ncover: /own.png", "own.png")
	cover("r/soups/bean.md", "layout: { name: recipe, category-cover: false }", "")
	cover("r/soups/lentil.md", "layout: { name: recipe, category-cover: false }", "assets/images/r/soups/lentil.jpeg")
	cover("r/soups/bean.md", "layout: { name: recipe, category-cover: false }\ncover: /own.png", "own.png")
}

type pictureInput struct {
	t    *testing.T
	dir  string
	r    *render.Renderer
	list []string
}

func (in pictureInput) Pages() ([]string, error)   { return in.list, nil }
func (in pictureInput) Home() string               { return "r/index.md" }
func (in pictureInput) Tree() []esite.NavNode      { return nil }
func (in pictureInput) Slug(string) (string, bool) { return "", false }
func (in pictureInput) Runtime() (js, css []byte)  { return []byte("js"), []byte("css") }
func (in pictureInput) WorkspaceFile(p string) (fs.File, error) {
	return os.DirFS(in.dir).Open(p)
}
func (in pictureInput) Asset(u string) (fs.File, error) {
	u, _, _ = strings.Cut(strings.TrimPrefix(u, "/_layouts/"), "?")
	return files.Open(u)
}
func (in pictureInput) Render(p string) (esite.Page, error) {
	b, err := os.ReadFile(filepath.Join(in.dir, filepath.FromSlash(p)))
	if err != nil {
		return esite.Page{}, err
	}
	pg, err := in.r.Render(p, b)
	return esite.Page{Path: p, Title: pg.Title, HTML: pg.HTML, Layout: pg.Layout.Name, CSS: pg.Assets.CSS, JS: pg.Assets.JS, Warnings: pg.Warnings}, err
}

func TestExportCopiesCardImages(t *testing.T) {
	dir := pictureFolder(t, map[string]string{
		"r/index.md":                   "---\nlayout: landing\n---\n# Recipes\n",
		"r/a b.md":                     "# A\n",
		"assets/images/r/a b.jpeg":     "a",
		"assets/images/r.jpeg":         "r",
		"assets/images/r/nobody.jpeg":  "n",
		"assets/images/other/pic.jpeg": "o",
	})
	children := []core.Child{{Title: "A", Path: "r/a b.md"}}
	in := pictureInput{t: t, dir: dir, r: pictureRenderer(t, dir, children), list: []string{"r/a b.md", "r/index.md"}}
	out := t.TempDir()
	rep, err := esite.Build(in, esite.Options{Out: out, NoPrint: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Warnings) != 0 {
		t.Errorf("warnings %v", rep.Warnings)
	}
	for name, want := range map[string]bool{"a b.jpeg": true, "nobody.jpeg": false, "pic.jpeg": false, "r.jpeg": true} {
		found := false
		_ = filepath.WalkDir(out, func(_ string, d fs.DirEntry, _ error) error {
			found = found || d != nil && d.Name() == name
			return nil
		})
		if found != want {
			t.Errorf("%s copied: %v, want %v", name, found, want)
		}
	}
	page, err := os.ReadFile(filepath.Join(out, "r", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	mustHave(t, string(page), `src="../assets/images/r/a%20b.jpeg"`, `src="../assets/images/r.jpeg"`)
}
