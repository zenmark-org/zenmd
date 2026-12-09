package render

import (
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// declaredPlugin is a fakePlugin that declares its hooks, as external and script plugins do.
type declaredPlugin struct{ fakePlugin }

func (p *declaredPlugin) HasHook(name string) bool { return name == "block" }

// externalPlugin also says it runs a program.
type externalPlugin struct{ declaredPlugin }

func (p *externalPlugin) External() bool { return true }

func TestPagesBuiltinOnly(t *testing.T) {
	got := map[string]func(string) []plugins.PageInfo{}
	probe := func(id string) fakePlugin {
		m := man(id, true)
		m.Blocks = []string{id}
		return fakePlugin{m: m, block: func(c plugins.Context, b plugins.Block) (string, error) {
			got[id] = c.Pages
			return "<p>ok</p>", nil
		}}
	}
	builtin := probe("bi")
	script := &declaredPlugin{probe("sc")}
	external := &externalPlugin{declaredPlugin{probe("ex")}}
	reg := newReg(t, &builtin, script, external)

	used := map[string]int{}
	pages := func(glob string) []plugins.PageInfo {
		return []plugins.PageInfo{{Path: "a.md", Title: "A", Frontmatter: map[string]any{"k": "v"}}}
	}
	r := New(reg, config.Default(), rootResolver{root: "/x"}).WithPages(pages, func(p string) { used[p]++ })
	render(t, r, ":::bi\n:::\n\n:::sc\n:::\n\n:::ex\n:::\n")

	if got["bi"] == nil {
		t.Fatal("a built-in gets Pages")
	}
	if got["sc"] != nil || got["ex"] != nil {
		t.Errorf("script and external plugins must get nil Pages: script %v external %v", got["sc"] != nil, got["ex"] != nil)
	}
	if used["docs/page.md"] != 0 {
		t.Errorf("the page is marked as using Pages before any call: %v", used)
	}
	if l := got["bi"]("**"); len(l) != 1 || l[0].Path != "a.md" {
		t.Errorf("Pages gave %v", l)
	}
	if used["docs/page.md"] != 1 {
		t.Errorf("a call to Pages marks the page that made it: %v", used)
	}
}

func TestPagesNilWithoutFolder(t *testing.T) {
	var seen plugins.Context
	m := man("bi", true)
	m.Blocks = []string{"bi"}
	p := &fakePlugin{m: m, block: func(c plugins.Context, b plugins.Block) (string, error) { seen = c; return "<p>ok</p>", nil }}
	render(t, New(newReg(t, p), config.Default(), fakeResolver{}), ":::bi\n:::\n")
	if seen.Pages != nil {
		t.Error("render.HTML-style renderer (no pages source) must give nil Pages")
	}
}

func TestPagesBadGlobWarns(t *testing.T) {
	var res []plugins.PageInfo
	called := false
	m := man("bi", true)
	m.Blocks = []string{"bi"}
	p := &fakePlugin{m: m, block: func(c plugins.Context, b plugins.Block) (string, error) {
		res = c.Pages("a\x00b")
		return "<p>ok</p>", nil
	}}
	pages := func(glob string) []plugins.PageInfo { called = true; return []plugins.PageInfo{{Path: "a.md"}} }
	page := render(t, New(newReg(t, p), config.Default(), rootResolver{root: "/x"}).WithPages(pages, func(string) {}), ":::bi\n:::\n")
	if res != nil || called {
		t.Errorf("a bad glob gives nil without asking the session: %v %v", res, called)
	}
	found := false
	for _, w := range page.Warnings {
		found = found || w != "" && len(w) > 8 && w[:8] == `plugin "`
	}
	if !found {
		t.Errorf("no plugin warning: %q", page.Warnings)
	}
}
