package openapi_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/builtins/plugins/openapi"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/session/sessiontest"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// The showcase page renders without a warning, and shows what the page says it does.
func TestShowcaseOpenAPI(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "examples", "showcase")
	src, err := os.ReadFile(filepath.Join(dir, "plugins", "openapi.md"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "plugins", "petstore.yaml")); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(openapi.New()); err != nil {
		t.Fatal(err)
	}
	dr, err := dialects.NewRegistry(myst.New()) // the showcase folder turns MyST on
	if err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, config.Load("", dir), ws).WithDialects(dr).Render("plugins/openapi.md", src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.HTML, "zen-plugin-error") || len(p.Warnings) != 0 {
		t.Fatalf("error or warnings: %v\n%s", p.Warnings, p.HTML)
	}
	for _, want := range []string{`class="zo-method">GET</span>`, `id="schema-Pet"`, "Swagger Petstore"} {
		if !strings.Contains(p.HTML, want) {
			t.Errorf("the showcase page lacks %q", want)
		}
	}
}

// Editing the OpenAPI file re-renders the open page: the watcher passes .yaml
// (since #57), and the next render reads the file again.
func TestReloadOnFileChange(t *testing.T) {
	dir := sessiontest.Tree(t, map[string]string{
		"README.md":        "# Home\n\n:::openapi{file=/api/openapi.yaml}\n:::\n",
		"api/openapi.yaml": "openapi: 3.0.0\ninfo: {title: First, version: \"1\"}\npaths: {}\n",
	})
	reg := plugins.NewRegistry()
	if err := reg.Register(openapi.New()); err != nil {
		t.Fatal(err)
	}
	sink := &sessiontest.Sink{}
	cfg := t.TempDir()
	s := session.New(session.Options{GlobalPath: filepath.Join(cfg, "config.yml"), Registry: reg, Events: sink, Watch: true})
	t.Cleanup(s.Close)
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	pg, err := s.Page("README.md")
	if err != nil || !strings.Contains(pg.HTML, "First") {
		t.Fatalf("first render: %v %s", err, pg.HTML)
	}
	sink.Reset()
	if err := os.WriteFile(filepath.Join(dir, "api", "openapi.yaml"), []byte("openapi: 3.0.0\ninfo: {title: Second, version: \"1\"}\npaths: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	changed := false
	for time.Now().Before(deadline) && !changed {
		for _, e := range sink.All() {
			if e.Name == "page:changed" {
				changed = true
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !changed {
		t.Fatalf("no page:changed after editing the file: %v", sink.All())
	}
	pg, err = s.Page("README.md")
	if err != nil || !strings.Contains(pg.HTML, "Second") || strings.Contains(pg.HTML, "First") {
		t.Fatalf("second render: %v %s", err, pg.HTML)
	}
}
