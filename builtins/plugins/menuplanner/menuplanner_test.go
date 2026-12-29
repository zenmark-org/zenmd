package menuplanner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "book")
	for n, body := range files {
		p := filepath.Join(root, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// cookbook is a small folder after the dashbook one.
func cookbook() map[string]string {
	return map[string]string{
		".zenmd.yml":                            "version: 1\nlayouts:\n  \"**/index.md\": landing\n  \"recipes/**\": recipe\n",
		"menus/index.md":                        "# Menus\n\n:::menu-planner\n:::\n",
		"recipes/index.md":                      "# Recipes\n",
		"recipes/mains/index.md":                "# Main dishes\n",
		"recipes/mains/chili.md":                "---\nservings: 2\nprep: 20m\ncook: 2h\ndiet: [vegan]\ntags: [legumes, oven]\n---\n# Oven kidney bean chili\n",
		"recipes/mains/cod.md":                  "---\nservings: 2\ncover: ../../pics/cod.jpg\n---\n# Cod <b>& \"quinoa\"\n",
		"recipes/soups/lentil-tomato-soup.md":   "---\nservings: 4\n---\n# Lentil and tomato soup\n",
		"recipes/toast.md":                      "# Toast\n",
		"recipes/mains/notes.md":                "---\nlayout: docs\n---\n# Not a recipe\n",
		"assets/images/recipes/mains/chili.jpg": "x",
		"assets/images/recipes/soups.jpg":       "x",
		"pics/cod.jpg":                          "x",
		"about.md":                              "# About\n",
	}
}

func page(t *testing.T, root, name, output string) render.Page {
	t.Helper()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	var list []plugins.PageInfo
	for n, body := range cookbook() {
		if !strings.HasSuffix(n, ".md") {
			continue
		}
		fm := map[string]any{}
		if rest, ok := strings.CutPrefix(body, "---\n"); ok {
			head, _, _ := strings.Cut(rest, "\n---\n")
			for _, line := range strings.Split(head, "\n") {
				k, v, _ := strings.Cut(line, ": ")
				fm[k] = v
			}
			if v, ok := fm["diet"].(string); ok {
				fm["diet"] = []any{strings.Trim(v, "[]")}
			}
			if v, ok := fm["tags"].(string); ok {
				var tags []any
				for _, x := range strings.Split(strings.Trim(v, "[]"), ", ") {
					tags = append(tags, x)
				}
				fm["tags"] = tags
			}
		}
		list = append(list, plugins.PageInfo{Path: n, Title: render.TitleOf(n, []byte(body)), Frontmatter: fm})
	}
	slices.SortFunc(list, func(a, b plugins.PageInfo) int { return strings.Compare(a.Path, b.Path) })
	r := render.New(reg, nil, ws).WithPages(func(glob string) (out []plugins.PageInfo) {
		for _, p := range list {
			if plugins.MatchGlob(glob, p.Path) {
				out = append(out, p)
			}
		}
		return out
	}, nil)
	if output != "" {
		r = r.WithOutput(output, nil)
	}
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Render(name, src)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlannerCards(t *testing.T) {
	root := folder(t, cookbook())
	got := page(t, root, "menus/index.md", "").HTML
	for _, want := range []string{
		`data-zen-name="menu-planner"`, `data-servings="2"`,
		`data-path="recipes/mains/chili.md"`, `data-title="Oven kidney bean chili"`, `data-course="Main"`, `data-course="Soup"`,
		`data-search="oven kidney bean chili legumes oven vegan"`, "2 h 20 min · vegan",
		"/_ws/assets/images/recipes/mains/chili.jpg", "/_ws/assets/images/recipes/soups.jpg", "/_ws/pics/cod.jpg", `loading="lazy"`,
		"Main dishes", "Soups", "Other",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, not := range []string{"Not a recipe", "About", `data-path="recipes/index.md"`, `data-path="recipes/mains/index.md"`, "<b>&", "data-readonly"} {
		if strings.Contains(got, not) {
			t.Errorf("%q in\n%s", not, got)
		}
	}
	if a, b, c := strings.Index(got, `data-path="recipes/toast.md"`), strings.Index(got, "chili.md"), strings.Index(got, "lentil-tomato-soup.md"); !(b >= 0 && b < c && c < a) {
		t.Errorf("order: %d %d %d", a, b, c)
	}
	if got := page(t, root, "menus/index.md", "site").HTML; !strings.Contains(got, `data-readonly="true"`) {
		t.Errorf("an exported site can't save:\n%s", got)
	}

	files := cookbook()
	files["menus/index.md"] = "# Menus\n\n:::menu-planner{from=recipes/soups}\n:::\n\n:::menu-planner{from=../..}\n:::\n\n:::menu-planner{from=nothing}\n:::\n"
	p := page(t, folder(t, files), "menus/index.md", "")
	if strings.Contains(p.HTML, "chili.md") || !strings.Contains(p.HTML, "lentil-tomato-soup.md") {
		t.Errorf("from:\n%s", p.HTML)
	}
	if !strings.Contains(p.HTML, "zen-plugin-error") || !strings.Contains(p.HTML, "No recipes") {
		t.Errorf("a bad and an empty from:\n%s", p.HTML)
	}
}

func TestSaveAction(t *testing.T) {
	root := folder(t, cookbook())
	act := New().(plugins.ActionHook)
	save := func(workspace, payload string) (map[string]any, error) {
		out, err := act.Action(plugins.Context{Path: "menus/index.md", Workspace: workspace}, []byte(payload))
		if err != nil {
			return nil, err
		}
		var v map[string]any
		return v, json.Unmarshal(out, &v)
	}
	one := `{"path":"recipes/mains/chili.md","course":"Main"}`
	got, err := save(root, `{"op":"save","title":"Supper","servings":3,"picks":[`+one+`]}`)
	if err != nil || got["path"] != "menus/supper.md" {
		t.Fatal(got, err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "menus/supper.md"))
	if !strings.Contains(string(b), "- **Main:** [Oven kidney bean chili](../recipes/mains/chili.md)") || !strings.Contains(string(b), "servings: 3") {
		t.Errorf("%s", b)
	}
	got, err = save(root, `{"op":"save","title":"Supper","picks":[`+one+`,{"path":"recipes/gone.md","course":"Main"}]}`)
	if err != nil || got["path"] != nil || len(got["gone"].([]any)) != 1 {
		t.Fatal(got, err)
	}
	// No title: the date.
	got, err = save(root, `{"op":"save","week":true,"picks":[{"path":"recipes/mains/chili.md","course":"Monday Dinner"}]}`)
	if err != nil || got["path"] != "menus/menu-for-"+time.Now().Format("2006-01-02")+".md" {
		t.Fatal(got, err)
	}

	many := strings.TrimSuffix(strings.Repeat(one+",", 101), ",")
	for name, c := range map[string][2]string{
		"no folder":   {"", `{"op":"save","title":"x","picks":[` + one + `]}`},
		"not json":    {root, `nope`},
		"unknown op":  {root, `{"op":"delete"}`},
		"no picks":    {root, `{"op":"save","title":"x","picks":[]}`},
		"101 picks":   {root, `{"op":"save","title":"x","picks":[` + many + `]}`},
		"long title":  {root, `{"op":"save","title":"` + strings.Repeat("x", 201) + `","picks":[` + one + `]}`},
		"bad course":  {root, `{"op":"save","title":"x","picks":[{"path":"recipes/mains/chili.md","course":"<b>"}]}`},
		"bad serving": {root, `{"op":"save","title":"x","servings":1000,"picks":[` + one + `]}`},
		"outside":     {root, `{"op":"save","title":"x","picks":[{"path":"../x.md","course":"Main"}]}`},
		"huge":        {root, `{"op":"save","title":"` + strings.Repeat("x", 1<<17) + `"}`},
	} {
		got, err := save(c[0], c[1])
		if err == nil && got["gone"] == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
	if found, _ := os.ReadDir(filepath.Join(root, "menus")); len(found) != 3 {
		t.Errorf("menus holds %v", found)
	}
}

// The page text the script copies (planner.test.ts) is the one Go writes.
func TestPageText(t *testing.T) {
	data, err := os.ReadFile("testdata/menu.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Title, Date, Markdown string
		Servings                    int
		Week                        bool
		Picks                       []recipes.Pick
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		d, err := time.Parse("2006-01-02", c.Date)
		if err != nil {
			t.Fatal(err)
		}
		m := recipes.Menu{Title: c.Title, Date: d, Servings: c.Servings, Week: c.Week, Picks: c.Picks}
		if got := string(m.Markdown("menus")); got != c.Markdown {
			t.Errorf("%s:\n%q\nwant\n%q", c.Name, got, c.Markdown)
		}
	}
}
