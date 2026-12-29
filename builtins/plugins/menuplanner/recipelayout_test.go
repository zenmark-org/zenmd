package menuplanner_test

import (
	"strings"
	"testing"

	builtinlayouts "github.com/zenmark-org/zenmd/builtins/layouts"
	"github.com/zenmark-org/zenmd/builtins/plugins/menuplanner"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

func TestAddToMenuButton(t *testing.T) {
	reg := plugins.NewRegistry()
	if err := reg.Register(menuplanner.New()); err != nil {
		t.Fatal(err)
	}
	page := func(reg *plugins.Registry, front string) render.Page {
		t.Helper()
		r := render.New(reg, nil, nil).WithLayouts(builtinlayouts.Registry("1", "recipe"), nil)
		p, err := r.Render("recipes/mains/chili.md", []byte("---\nlayout: recipe\n"+front+"---\n# Chili\n\nHot.\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Warnings) != 0 {
			t.Errorf("warnings %v", p.Warnings)
		}
		return p
	}
	const block = `data-zen-name="add-to-menu"`

	p := page(reg, "servings: 2\ntags: [oven]\n")
	at := strings.Index(p.HTML, block)
	if at < strings.Index(p.HTML, "zl-recipe-tags") || at < strings.Index(p.HTML, "zl-recipe-facts") || at > strings.Index(p.HTML, "</header>") {
		t.Errorf("in the header, after the facts and the tags:\n%s", p.HTML)
	}
	for _, front := range []string{"layoutOptions: { add-to-menu: false }\n", "plugins: { menu-planner: false }\n"} {
		p := page(reg, front)
		if strings.Contains(p.HTML, block) || strings.Contains(p.HTML, ":::") || strings.Contains(p.HTML, "zl-recipe-actions") {
			t.Errorf("%s:\n%s", front, p.HTML)
		}
	}
	// A build without the plugin shows nothing.
	if p := page(plugins.NewRegistry(), ""); strings.Contains(p.HTML, ":::") || strings.Contains(p.HTML, "add-to-menu</") {
		t.Errorf("without the plugin:\n%s", p.HTML)
	}
}
