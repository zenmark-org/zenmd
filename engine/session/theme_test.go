package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/extplugins"
)

func themeFolder(t *testing.T, zenyml string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "README.md", "# Home\n\nWelcome to *the* notes.\n", 0o644)
	write(t, dir, "guide.md", "# Guide\n\nHow to.\n", 0o644)
	write(t, dir, "images/logo.svg", "<svg/>", 0o644)
	write(t, dir, "images/icon.png", "png", 0o644)
	write(t, dir, "theme/site.css", "a { color: green }", 0o644)
	if zenyml != "" {
		write(t, dir, ".zenmd.yml", zenyml, 0o644)
	}
	return dir
}

// export.theme with a built-in theme: its tokens and stylesheet, the folder's tokens over them, the branding.
func TestBuildThemeBuiltin(t *testing.T) {
	dir := themeFolder(t, `export:
  theme:
    name: paper
    tokens:
      accent: "#0b5fff"
    css: [theme/site.css]
    logo: images/logo.svg
    favicon: images/icon.png
    footer: "© 2026 Ada · [Source](https://example.com) <b>no html</b>"
`)
	r := runBuild(t, dir, t.TempDir(), SiteOptions{})
	if r.err != nil {
		t.Fatal(r.err, r.stderr)
	}
	css := r.read(t, "_zen/theme.css")
	for _, w := range []string{"--accent: #0b5fff;", "--bg: #fbf8f1;", "--accent: #e0a46f;"} {
		if !strings.Contains(css, w) {
			t.Errorf("theme.css lacks %s:\n%s", w, css)
		}
	}
	if !r.has("_zen/theme/paper.css") || !r.has("theme/site.css") || !r.has("images/logo.svg") {
		t.Errorf("files: %v", r.files(t))
	}
	page := r.read(t, "guide.html")
	for _, w := range []string{
		`href="_zen/theme/paper.css"`, `href="_zen/theme.css"`, `href="theme/site.css"`, `<link rel="icon" href="images/icon.png">`,
		`<img src="images/logo.svg" alt=""><span>` + filepath.Base(dir) + `</span>`,
		`<footer class="zen-site-footer">© 2026 Ada · <a href="https://example.com"`, `&lt;b&gt;no html&lt;/b&gt;</footer>`,
	} {
		if !strings.Contains(page, w) {
			t.Errorf("page lacks %s:\n%s", w, page)
		}
	}
	if strings.Contains(page, "<b>no html") || strings.Contains(page, "<p>") && strings.Contains(page, "zen-site-footer\"><p>") {
		t.Errorf("footer HTML not escaped:\n%s", page)
	}
	if r.stderr != "" {
		t.Errorf("warnings: %s", r.stderr)
	}
}

// Bad values are warnings; an unknown theme name falls back to default.
func TestBuildThemeWarnings(t *testing.T) {
	dir := themeFolder(t, "export:\n  theme:\n    name: nosuch\n    tokens:\n      accent: 'red; x'\n    logo: ../out.svg\n")
	r := runBuild(t, dir, t.TempDir(), SiteOptions{})
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, w := range []string{"export.theme.tokens.accent", "export.theme.logo", "theme nosuch"} {
		if !strings.Contains(r.stderr, w) {
			t.Errorf("no warning for %s:\n%s", w, r.stderr)
		}
	}
	if strings.Contains(r.read(t, "_zen/theme.css"), "red; x") {
		t.Error("bad token written")
	}
}

// A folder theme needs the user's permission, like a folder layout; without it the default theme is used.
func TestBuildFolderThemeTrust(t *testing.T) {
	dir := themeFolder(t, "export:\n  theme:\n    name: brand\n")
	write(t, dir, ".zen/themes/brand/theme.yml", "description: Ours\ntokens:\n  accent: '#c00'\ncss: [brand.css]\n", 0o644)
	write(t, dir, ".zen/themes/brand/brand.css", "@font-face { src: url(fonts/a.woff2) } .x{}", 0o644)
	write(t, dir, ".zen/themes/brand/fonts/a.woff2", "font", 0o644)
	cfg := t.TempDir()

	r := runBuild(t, dir, cfg, SiteOptions{})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !strings.Contains(r.stderr, "theme brand") || !strings.Contains(r.stderr, "allow") {
		t.Errorf("no trust warning:\n%s", r.stderr)
	}
	if strings.Contains(r.read(t, "_zen/theme.css"), "#c00") || r.has("_zen/theme/brand.css") {
		t.Error("an undecided folder theme was used")
	}

	// Allowed (as Settings does it): used, its files copied.
	sub, err := loadFolderTheme(dir, "brand")
	if err != nil {
		t.Fatal(err)
	}
	if err := extplugins.LoadTrust(filepath.Join(cfg, "trusted-plugins.yml")).Set(sub, dir, true); err != nil {
		t.Fatal(err)
	}
	r = runBuild(t, dir, cfg, SiteOptions{Clean: true})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if strings.Contains(r.stderr, "theme brand") {
		t.Errorf("warned although allowed:\n%s", r.stderr)
	}
	if !strings.Contains(r.read(t, "_zen/theme.css"), "--accent: #c00;") || r.read(t, "_zen/theme/fonts/a.woff2") != "font" || !strings.Contains(r.read(t, "guide.html"), `href="_zen/theme/brand.css"`) {
		t.Errorf("allowed theme not used: %v", r.files(t))
	}

	// Changed since it was allowed: asked again, so the default is used.
	write(t, dir, ".zen/themes/brand/brand.css", "body{}", 0o644)
	r = runBuild(t, dir, cfg, SiteOptions{Clean: true})
	if !strings.Contains(r.stderr, "theme brand") || strings.Contains(r.read(t, "_zen/theme.css"), "#c00") {
		t.Errorf("a changed theme was used:\n%s", r.stderr)
	}
}

// A folder theme with a symlink out of its folder is refused.
func TestBuildFolderThemeSymlinkOut(t *testing.T) {
	dir := themeFolder(t, "export:\n  theme:\n    name: brand\n")
	write(t, dir, ".zen/themes/brand/theme.yml", "tokens:\n  accent: '#c00'\n", 0o644)
	secret := filepath.Join(t.TempDir(), "secret.css")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, ".zen/themes/brand/x.css")); err != nil {
		t.Skip(err)
	}
	if _, err := loadFolderTheme(dir, "brand"); err == nil {
		t.Error("a theme with a symlink out loaded")
	}
}

// Themes lists the built-ins and the folder's themes with their status, for Settings.
func TestThemesList(t *testing.T) {
	dir := themeFolder(t, "")
	write(t, dir, ".zen/themes/brand/theme.yml", "description: Ours\n", 0o644)
	write(t, dir, ".zen/themes/broken/theme.yml", "- no\n", 0o644)
	s := New(Options{GlobalPath: filepath.Join(t.TempDir(), "config.yml")})
	defer s.Close()
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	got := map[string]ThemeInfo{}
	var order []string
	for _, th := range s.Themes() {
		got[th.ID] = th
		order = append(order, th.ID)
	}
	if strings.Join(order, ",") != "default,paper,docs,mono,brand,broken" {
		t.Errorf("order %v", order)
	}
	if got["paper"].Source != "builtin" || got["paper"].Status != "on" || got["brand"].Status != "undecided" || got["brand"].Description != "Ours" || got["broken"].Status != "invalid" {
		t.Errorf("%+v", got)
	}
}

// export.theme.css and the favicon are read inside the folder only: a symlink out, a hidden file or a file that is
// not a stylesheet behind a .css name is refused.
func TestBuildThemeFilesConfined(t *testing.T) {
	dir := themeFolder(t, "export:\n  theme:\n    css: [out.css, .hidden/x.css, sneaky.css]\n    favicon: images/out.ico\n")
	outside := t.TempDir()
	write(t, outside, "secret.css", "secret", 0o644)
	write(t, outside, "secret.ico", "secret", 0o644)
	write(t, dir, ".hidden/x.css", "hidden", 0o644)
	write(t, dir, "notes.txt", "text", 0o644)
	for link, target := range map[string]string{
		"out.css": filepath.Join(outside, "secret.css"), "images/out.ico": filepath.Join(outside, "secret.ico"), "sneaky.css": filepath.Join(dir, "notes.txt"),
	} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Skip(err)
		}
	}
	r := runBuild(t, dir, t.TempDir(), SiteOptions{})
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, f := range r.files(t) {
		if b, _ := os.ReadFile(filepath.Join(r.out, f)); string(b) == "secret" || string(b) == "hidden" || string(b) == "text" {
			t.Errorf("%s copied", f)
		}
	}
	for _, w := range []string{"out.css", ".hidden/x.css", "sneaky.css", "out.ico"} {
		if !strings.Contains(r.stderr, w) {
			t.Errorf("no warning for %s:\n%s", w, r.stderr)
		}
	}
}
