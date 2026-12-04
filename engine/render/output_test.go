package render

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// ctxPlugin keeps the context of its block and inline hooks.
func ctxPlugin(seen *[]plugins.Context, edit func(plugins.Context)) *fakePlugin {
	m := man("c", true)
	m.Blocks = []string{"c"}
	m.Inlines = []string{"ci"}
	return &fakePlugin{
		m: m,
		block: func(c plugins.Context, b plugins.Block) (string, error) {
			*seen = append(*seen, c)
			if edit != nil {
				edit(c)
			}
			return "<p>ok</p>", nil
		},
		inline: func(c plugins.Context, i plugins.Inline) (string, error) {
			*seen = append(*seen, c)
			return "<i>ok</i>", nil
		},
	}
}

func TestContextOutput(t *testing.T) {
	var seen []plugins.Context
	reg := newReg(t, ctxPlugin(&seen, nil))
	src := ":::c\nx\n:::\n\nText :ci[y].\n"

	// The app's reading view: no output, no export options.
	render(t, New(reg, config.Default(), fakeResolver{}), src)
	if len(seen) != 2 {
		t.Fatalf("hooks ran %d times", len(seen))
	}
	for _, c := range seen {
		if c.Output != "" || c.Export != nil {
			t.Errorf("reading view context: Output %q Export %v", c.Output, c.Export)
		}
	}

	// A site render: both hooks get both fields.
	seen = nil
	r := New(reg, config.Default(), fakeResolver{}).WithOutput("site", map[string]string{"lini": "static", "scheme": "dark"})
	render(t, r, src)
	if len(seen) != 2 {
		t.Fatalf("hooks ran %d times", len(seen))
	}
	for _, c := range seen {
		if c.Output != "site" || c.Export["lini"] != "static" || c.Export["scheme"] != "dark" {
			t.Errorf("site context: Output %q Export %v", c.Output, c.Export)
		}
	}

	// print, and an empty output makes Export nil again.
	seen = nil
	render(t, New(reg, config.Default(), fakeResolver{}).WithOutput("print", map[string]string{"lini": "auto"}), src)
	if seen[0].Output != "print" || seen[0].Export["lini"] != "auto" {
		t.Errorf("print context: %+v", seen[0])
	}
	seen = nil
	render(t, New(reg, config.Default(), fakeResolver{}).WithOutput("", map[string]string{"lini": "auto"}), src)
	if seen[0].Output != "" || seen[0].Export != nil {
		t.Errorf("empty output keeps Export: %+v", seen[0])
	}
}

func TestContextExportIsACopy(t *testing.T) {
	var seen []plugins.Context
	// The plugin changes its map on every call.
	reg := newReg(t, ctxPlugin(&seen, func(c plugins.Context) { c.Export["lini"] = "hacked"; c.Export["extra"] = "x" }))
	opts := map[string]string{"lini": "static"}
	r := New(reg, config.Default(), fakeResolver{}).WithOutput("site", opts)
	render(t, r, ":::c\na\n:::\n")
	render(t, r, ":::c\nb\n:::\n:::c\nc\n:::\n")
	if len(seen) != 3 {
		t.Fatalf("hooks ran %d times", len(seen))
	}
	if opts["lini"] != "static" || len(opts) != 1 {
		t.Errorf("the caller's map was changed: %v", opts)
	}
	// A fresh render sees the original values.
	var again []plugins.Context
	reg2 := newReg(t, ctxPlugin(&again, nil))
	r2 := New(reg2, config.Default(), fakeResolver{}).WithOutput("site", opts)
	render(t, r2, ":::c\na\n:::\n")
	if again[0].Export["lini"] != "static" || len(again[0].Export) != 1 {
		t.Errorf("a plugin's change leaked: %v", again[0].Export)
	}
	// Changing the map after WithOutput does not reach the renderer.
	opts["lini"] = "browser"
	again = nil
	render(t, r2, ":::c\na\n:::\n")
	if again[0].Export["lini"] != "static" {
		t.Errorf("the renderer shares the caller's map: %v", again[0].Export)
	}
}

// The second block of a page sees the original value although the first one changed its map.
func TestContextExportCopyPerBlock(t *testing.T) {
	var got []string
	m := man("c", true)
	m.Blocks = []string{"c"}
	p := &fakePlugin{m: m, block: func(c plugins.Context, b plugins.Block) (string, error) {
		got = append(got, c.Export["lini"])
		c.Export["lini"] = "hacked"
		return "<p>ok</p>", nil
	}}
	r := New(newReg(t, p), config.Default(), fakeResolver{}).WithOutput("site", map[string]string{"lini": "static"})
	render(t, r, ":::c\na\n:::\n\n:::c\nb\n:::\n")
	render(t, r, ":::c\nc\n:::\n")
	if len(got) != 3 || got[0] != "static" || got[1] != "static" || got[2] != "static" {
		t.Errorf("seen %v", got)
	}
}

// scriptFreePlugin returns "static" blocks that need no script and "live" ones that do.
type scriptFreePlugin struct{ assetPlugin }

func (p *scriptFreePlugin) ScriptFree(html string) bool { return strings.Contains(html, "static") }

func TestScriptFreeOutputLoadsNoScript(t *testing.T) {
	m := man("sf", true)
	m.Blocks = []string{"sf"}
	p := &scriptFreePlugin{assetPlugin{fakePlugin{m: m, block: func(_ plugins.Context, b plugins.Block) (string, error) {
		return "<p>" + strings.TrimSpace(b.Body) + "</p>", nil
	}}}}
	r := New(newReg(t, p), config.Default(), fakeResolver{})

	all := render(t, r, ":::sf\nstatic\n:::\n\n:::sf\nstatic again\n:::\n")
	if len(all.Assets.JS) != 0 || len(all.Assets.CSS) != 1 {
		t.Errorf("all static: styles stay, scripts go: %+v", all.Assets)
	}
	mixed := render(t, r, ":::sf\nstatic\n:::\n\n:::sf\nlive\n:::\n")
	if len(mixed.Assets.JS) != 1 || len(mixed.Assets.CSS) != 1 {
		t.Errorf("mixed keeps the script: %+v", mixed.Assets)
	}
	live := render(t, r, ":::sf\nlive\n:::\n")
	if len(live.Assets.JS) != 1 {
		t.Errorf("live: %+v", live.Assets)
	}
	// A plugin without the method is as before.
	plain := &assetPlugin{*blockPlugin("plain", true, []string{"plain"}, nil)}
	pg := render(t, New(newReg(t, plain), config.Default(), fakeResolver{}), "```plain\nstatic\n```")
	if len(pg.Assets.JS) != 1 {
		t.Errorf("plain plugin: %+v", pg.Assets)
	}
}
