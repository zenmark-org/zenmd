package specs

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "specs" || m.APIVersion != plugins.APIVersion || !plugins.ValidSemVer(m.Version) {
		t.Fatalf("%+v", m)
	}
	if plugins.CategoryLabel(plugins.CategoryOf(m)) != "Links and reuse" {
		t.Fatalf("category %q", m.Category)
	}
	if len(m.Blocks) != 1 || m.Blocks[0] != "spec-board" {
		t.Fatalf("blocks %v", m.Blocks)
	}
	o, ok := m.Config["root"]
	if !ok || o.Type != "string" || o.Default != "specs" {
		t.Fatalf("root option %+v", o)
	}
	if err := plugins.CheckHelp(m.Help); err != nil {
		t.Fatal(err)
	}
	p := New()
	if _, ok := plugins.BlockHookOf(p); !ok {
		t.Fatal("block hook")
	}
	if _, ok := p.(plugins.PageCheckHook); !ok {
		t.Fatal("page check hook")
	}
	if _, ok := p.(interface{ Assets() any }); ok {
		_ = ok
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(p); err != nil {
		t.Fatal(err)
	}
}

func TestHelpSnippets(t *testing.T) {
	sn := New().Manifest().Help.Snippets
	if len(sn) != 2 {
		t.Fatalf("want 2 snippets, got %d", len(sn))
	}
	f := newCtx("README.md", boardPages(), nil)
	for i, s := range sn {
		if !strings.Contains(s.Markdown, ":::spec-board") {
			t.Fatalf("snippet %d: %q", i, s.Markdown)
		}
	}
	if !strings.Contains(sn[1].Markdown, "by=wave") {
		t.Fatalf("second snippet is by wave: %q", sn[1].Markdown)
	}
	// the snippets' attributes render
	if out := block(t, f, map[string]string{"by": "wave"}); !strings.Contains(out, "<table") {
		t.Fatal("by wave")
	}
	if out := block(t, f, nil); !strings.Contains(out, "<section") {
		t.Fatal("by status")
	}
	// the wrong block name is refused
	if _, err := New().(plugins.BlockHook).RenderBlock(f.ctx, plugins.Block{Name: "other"}); err == nil {
		t.Fatal("other block")
	}
}
