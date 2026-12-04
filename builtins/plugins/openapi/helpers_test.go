package openapi

import (
	"os"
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

// testdata reads a file of testdata/.
func testdata(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// folder opens a folder holding files and returns a renderer for it, with
// the openapi plugin registered here (the built-in registry does it at merge).
func folder(t testing.TB, files map[string]string, dialect bool) *render.Renderer {
	t.Helper()
	dir := t.TempDir()
	if dialect {
		files[".zenmd.yml"] = "markdown:\n  dialects: [myst]\n"
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	r := render.New(reg, config.Load("", dir), ws)
	if dialect {
		dr, err := dialects.NewRegistry(myst.New())
		if err != nil {
			t.Fatal(err)
		}
		r = r.WithDialects(dr)
	}
	return r
}

// petstore is a folder with the Petstore at /api/openapi.yaml and docs/page.md's folder.
func petstore(t testing.TB) *render.Renderer {
	return folder(t, map[string]string{
		"api/openapi.yaml":       testdata(t, "petstore.yaml"),
		"api/openapi.json":       testdata(t, "petstore.json"),
		"api/swagger2.yaml":      testdata(t, "swagger2.yaml"),
		"api/refs.yaml":          testdata(t, "refs.yaml"),
		"api/schemas/pet.yaml":   testdata(t, "schemas/pet.yaml"),
		"api/schemas/owner.yaml": testdata(t, "schemas/owner.yaml"),
	}, false)
}

func renderAt(t testing.TB, r *render.Renderer, page, src string) render.Page {
	t.Helper()
	p, err := r.Render(page, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// html renders src as README.md and fails on a plugin error box.
func html(t testing.TB, r *render.Renderer, src string) string {
	t.Helper()
	p := renderAt(t, r, "README.md", src)
	if strings.Contains(p.HTML, "zen-plugin-error") {
		t.Fatalf("plugin error: %s", p.HTML)
	}
	return p.HTML
}

func warnings(t testing.TB, r *render.Renderer, src string) string {
	t.Helper()
	return strings.Join(renderAt(t, r, "README.md", src).Warnings, " | ")
}

var attrsRE = regexp.MustCompile(` data-zen-attrs="[^"]*"`)

func bare(s string) string { return attrsRE.ReplaceAllString(s, "") }

func has(t testing.TB, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in %s", w, got)
		}
	}
}

func hasNot(t testing.TB, got string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(got, w) {
			t.Errorf("unexpected %q in %s", w, got)
		}
	}
}

// order checks that the parts appear in the output in this order.
func order(t testing.TB, got string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(got[at:], p)
		if i < 0 {
			t.Errorf("%q is missing or out of order in %s", p, got[at:])
			return
		}
		at += i + len(p)
	}
}

const full = ":::openapi{file=/api/openapi.yaml}\n:::\n"
