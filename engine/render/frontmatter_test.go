package render

import (
	"fmt"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

type fmPlugin struct{ got *[]string }

func (p fmPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "fm", Version: "1.0.0", APIVersion: plugins.APIVersion, Default: true, Blocks: []string{"fm"}}
}

func (p fmPlugin) RenderBlock(ctx plugins.Context, _ plugins.Block) (string, error) {
	*p.got = append(*p.got, fmt.Sprint(ctx.Frontmatter["servings"]))
	if ctx.Frontmatter != nil {
		ctx.Frontmatter["servings"] = "changed"
	}
	return "", nil
}

// Context.Frontmatter is the page's own frontmatter, a copy for each call.
func TestContextFrontmatter(t *testing.T) {
	var got []string
	reg := plugins.NewRegistry()
	if err := reg.Register(fmPlugin{&got}); err != nil {
		t.Fatal(err)
	}
	p, err := New(reg, nil, nil).Render("a.md", []byte("---\nservings: 4\n---\n:::fm\n:::\n\n:::fm\n:::\n"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got) != "[4 4]" || fmt.Sprint(p.Frontmatter["servings"]) != "4" {
		t.Errorf("got %v, page %v", got, p.Frontmatter)
	}
}
