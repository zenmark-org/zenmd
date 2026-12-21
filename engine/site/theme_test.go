package site

import (
	"html/template"
	"strings"
	"testing"
)

func themeFake() *fake {
	f := newFake()
	f.home = "README.md"
	f.page("README.md", "Home", "<p>Welcome to the <em>site</em>.</p><p>Second.</p>")
	f.page("guide/a.md", "Alpha", "<h1>Alpha</h1><p>About &amp; alpha.</p>")
	f.tree = []NavNode{{Title: "Home", Path: "README.md", Kind: "page"}, {Title: "guide", Path: "guide", Kind: "group", Children: []NavNode{{Title: "Alpha", Path: "guide/a.md", Kind: "page"}}}}
	f.files["theme/site.css"] = "body { color: red }"
	f.files["images/logo.svg"] = "<svg/>"
	f.files["images/icon.png"] = "png"
	f.files["images/card.png"] = "card"
	return f
}

// Tokens become custom properties in _zen/theme.css, light and dark; never in the HTML.
func TestThemeTokensCSS(t *testing.T) {
	th := &Theme{Tokens: map[string]string{"accent": "#0b5fff", "font-ui": "Inter, sans-serif", "measure": "70ch"}, Dark: map[string]string{"accent": "#7aa7ff"}}
	_, out := build(t, themeFake(), Options{Theme: th})
	css := read(t, out, "_zen/theme.css")
	contains(t, "theme.css", css, "--accent: #0b5fff;", "--font-ui: Inter, sans-serif;", "--measure: 70ch;", "--accent: #7aa7ff;",
		"@media (prefers-color-scheme: dark)", `:root[data-theme="dark"]`, "max-width: calc(var(--measure)", "--btn-primary-bg: var(--accent);")
	// The dark value comes after the light one.
	if strings.Index(css, "#7aa7ff") < strings.Index(css, "#0b5fff") {
		t.Errorf("dark before light:\n%s", css)
	}
	page := read(t, out, "guide/a.html")
	lacks(t, "page", page, "#0b5fff", "--accent", "style=")
	contains(t, "page", page, `href="../_zen/theme.css"`)

	// Without dark:, the light values hold in both schemes.
	_, out = build(t, themeFake(), Options{Theme: &Theme{Tokens: map[string]string{"bg": "#fbf8f1"}}})
	css = read(t, out, "_zen/theme.css")
	contains(t, "both", css, `:root:not([data-theme="light"])`, "--bg: #fbf8f1;")
	lacks(t, "both", css, "@media (prefers-color-scheme: dark)")
}

// A value that is not a valid token never reaches theme.css, even if a caller skipped the config's checks.
func TestThemeTokensChecked(t *testing.T) {
	th := &Theme{Tokens: map[string]string{"accent": "red;} body{display:none", "fg": "#111", "nope": "red"}}
	rep, out := build(t, themeFake(), Options{Theme: th})
	css := read(t, out, "_zen/theme.css")
	lacks(t, "css", css, "display:none", "--nope")
	contains(t, "css", css, "--fg: #111;")
	if !hasWarn(rep, "accent") {
		t.Errorf("no warning: %v", rep.Warnings)
	}
}

// Stylesheet order: zen.css, plugin styles, the theme's CSS, theme.css, then the folder's own css:.
func TestThemeStylesheetOrder(t *testing.T) {
	f := themeFake()
	f.with("guide/a.md", func(p *Page) { p.CSS = []string{"/_plugins/tabs/tabs.css?v=1"} })
	f.assets["/_plugins/tabs/tabs.css"] = ".t{}"
	th := &Theme{
		Tokens: map[string]string{"accent": "blue"},
		Files:  map[string][]byte{"paper.css": []byte(".p{}"), "fonts/a.woff2": []byte("font")},
		CSS:    []string{"paper.css"},
		UserCSS: []string{"theme/site.css"},
	}
	_, out := build(t, f, Options{Theme: th})
	page := read(t, out, "guide/a.html")
	order := []string{`href="../_zen/zen.css"`, `tabs.css"`, `href="../_zen/theme/paper.css"`, `href="../_zen/theme.css"`, `href="../theme/site.css"`}
	last := -1
	for _, o := range order {
		i := strings.Index(page, o)
		if i < 0 || i < last {
			t.Fatalf("%s missing or out of order:\n%s", o, page)
		}
		last = i
	}
	if read(t, out, "_zen/theme/fonts/a.woff2") != "font" || read(t, out, "_zen/theme/paper.css") != ".p{}" || read(t, out, "theme/site.css") != "body { color: red }" {
		t.Error("theme files not copied")
	}
}

// Paths outside the folder, or missing, are refused with a warning; a theme file name cannot climb out of _zen/theme.
func TestThemePathsRefused(t *testing.T) {
	th := &Theme{UserCSS: []string{"../x.css", "/etc/x.css", "missing.css", "_zen/x.css"}, Logo: "../logo.svg", Favicon: "/abs.png",
		Files: map[string][]byte{"../evil.css": []byte("x"), "ok.css": []byte("y")}, CSS: []string{"../evil.css", "ok.css"}}
	rep, out := build(t, themeFake(), Options{Theme: th})
	page := read(t, out, "README.html")
	lacks(t, "page", page, "x.css", "logo.svg", "abs.png", "evil.css", `rel="icon"`)
	contains(t, "page", page, `href="_zen/theme/ok.css"`)
	if has(out, "../evil.css") || has(out, "evil.css") {
		t.Error("a theme file outside _zen/theme was written")
	}
	for _, w := range []string{"../x.css", "missing.css", "logo", "favicon"} {
		if !hasWarn(rep, w) {
			t.Errorf("no warning for %s: %v", w, rep.Warnings)
		}
	}
}

// A theme stylesheet that loads from the web is warned about (the CSP blocks it anyway).
func TestThemeRemoteImportWarned(t *testing.T) {
	th := &Theme{Files: map[string][]byte{"a.css": []byte(`@import url("https://fonts.example/x.css"); .a{}`)}, CSS: []string{"a.css"}}
	rep, _ := build(t, themeFake(), Options{Theme: th})
	if !hasWarn(rep, "a.css", "the web") {
		t.Errorf("no warning: %v", rep.Warnings)
	}
}

// No theme: no theme.css, nothing new in the page.
func TestNoThemeNoChange(t *testing.T) {
	_, out := build(t, themeFake(), Options{})
	if has(out, "_zen/theme.css") {
		t.Error("theme.css without a theme")
	}
	page := read(t, out, "README.html")
	lacks(t, "page", page, "theme.css", "og:", `rel="icon"`, "zen-site-footer", "zen-site-brand", "zen-site-scheme")
}
