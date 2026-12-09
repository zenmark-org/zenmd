package render

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// A layout's requires: plugins count as used on its pages, so their styles
// load even when the page itself has none of their blocks.
func TestLayoutRequiresLoadsPluginCSS(t *testing.T) {
	reg := plugins.NewRegistry()
	if err := reg.Register(rewriter{}); err != nil {
		t.Fatal(err)
	}
	lreg := layouts.NewRegistry()
	if err := lreg.Register(layoutFS(t, "needs", "id: needs\nversion: 1.0.0\nrequires: [rw]\n", nil)); err != nil {
		t.Fatal(err)
	}
	r := New(reg, nil, nil).WithLayouts(lreg, nil)
	has := func(src string) bool {
		pg, err := r.Render("a.md", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range pg.Assets.CSS {
			if strings.HasPrefix(u, "/_plugins/rw/rw.css") {
				return true
			}
		}
		return false
	}
	if !has("---\nlayout: needs\n---\n# T\n") {
		t.Error("a page in the layout should load the required plugin's CSS")
	}
	if has("# T\n") {
		t.Error("a page in another layout should not load it")
	}
}
