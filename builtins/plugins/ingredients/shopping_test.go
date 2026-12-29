package ingredients

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// folderPage renders name of a folder holding files.
func folderPage(t *testing.T, files map[string]string, name string) render.Page {
	t.Helper()
	parent := t.TempDir()
	root := filepath.Join(parent, "book")
	// A recipe beside the folder, which no link may reach.
	if err := os.WriteFile(filepath.Join(parent, "outside.md"), []byte(recipe("Out", "2", "- 1 secret")), 0o644); err != nil {
		t.Fatal(err)
	}
	for n, body := range files {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	r := render.New(reg, nil, ws).WithPages(func(glob string) (out []plugins.PageInfo) {
		for n := range files {
			out = append(out, plugins.PageInfo{Path: n})
		}
		return out
	}, nil)
	p, err := r.Render(name, []byte(files[name]))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func recipe(title, servings, list string) string {
	return "---\nservings: " + servings + "\n---\n# " + title + "\n\n:::ingredients\n" + list + "\n:::\n"
}

func TestShoppingFromPage(t *testing.T) {
	menu := "---\nservings: 4\n---\n# Menu\n\n- [Soup](../recipes/soup.md)\n\n| Day | Dinner |\n|---|---|\n| Mon | [Stew](../recipes/stew.md#method) and [soup again](../recipes/soup.md) |\n\n" +
		"[About](../about.md), [web](https://example.com/x.md), [gone](../recipes/gone.md), [out](../../outside.md)\n\n:::shopping-list{from=page}\n:::\n"
	files := map[string]string{
		"menus/week.md":   menu,
		"recipes/soup.md": recipe("Soup", "2", "- 120 g lentils\n- 1 onion\n- salt\n- <img src=x onerror=alert(1)> & \\<b>peas\\</b>"),
		"recipes/stew.md": recipe("Stew", "4", "- 80 g lentils\n- 2 onions"),
		"about.md":        "# About\n",
	}
	p := folderPage(t, files, "menus/week.md")
	// The soup is for 2 and the menu for 4, so it counts twice, once.
	for _, want := range []string{"320 g lentils", "4 onions", ">salt<", "Soup, Stew", "&lt;b&gt;peas", `class="zen-block`} {
		if !strings.Contains(p.HTML, want) {
			t.Errorf("missing %q in\n%s", want, p.HTML)
		}
	}
	if strings.Contains(p.HTML, "<img") || strings.Contains(p.HTML, "<b>peas") {
		t.Errorf("markup got through:\n%s", p.HTML)
	}
	if strings.Contains(p.HTML, "secret") {
		t.Errorf("a file outside the folder was read:\n%s", p.HTML)
	}
	w := strings.Join(p.Warnings, " | ")
	if len(p.Warnings) != 2 || !strings.Contains(w, "gone.md") || !strings.Contains(w, "outside") {
		t.Errorf("warnings %q", w)
	}

	// No servings on the menu: the recipes' own. No recipes: a line that says so.
	files["menus/week.md"] = "# Menu\n\n[s](../recipes/soup.md)\n\n:::shopping-list{from=page}\n:::\n"
	if p := folderPage(t, files, "menus/week.md"); !strings.Contains(p.HTML, "120 g lentils") {
		t.Errorf("%s", p.HTML)
	}
	files["menus/week.md"] = "# Menu\n\n:::shopping-list{from=page}\n:::\n"
	if p := folderPage(t, files, "menus/week.md"); !strings.Contains(p.HTML, "Nothing on the list") || len(p.Warnings) != 0 {
		t.Errorf("%v\n%s", p.Warnings, p.HTML)
	}
}

func TestShoppingFolderList(t *testing.T) {
	files := map[string]string{
		"shopping-list.md": "# Shop\n\n:::shopping-list\n:::\n",
		"a.md":             recipe("A", "2", "- 120 g lentils\n- salt"),
	}
	p := folderPage(t, files, "shopping-list.md")
	if !strings.Contains(p.HTML, "kept in the app or the browser") || len(p.Assets.JS) != 1 || len(p.Warnings) != 0 {
		t.Errorf("%v\n%s", p.Warnings, p.HTML)
	}
	p = folderPage(t, files, "a.md")
	for _, want := range []string{`data-list="shopping-list.md"`, `class="zi-data"`, `&#34;i&#34;:&#34;lentil&#34;`} {
		if !strings.Contains(p.HTML, want) {
			t.Errorf("missing %q in\n%s", want, p.HTML)
		}
	}
	if p := page(t, ":::shopping-list{from=folder}\n:::\n"); !strings.Contains(p.HTML, "zen-plugin-error") {
		t.Errorf("%s", p.HTML)
	}
}

func TestShoppingManifest(t *testing.T) {
	m := New().Manifest()
	if strings.Join(m.Blocks, ",") != "ingredients,shopping-list" {
		t.Errorf("blocks %v", m.Blocks)
	}
}
