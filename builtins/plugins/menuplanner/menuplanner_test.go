package menuplanner

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	builtinlayouts "github.com/zenmark-org/zenmd/builtins/layouts"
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
	return pageWith(t, root, name, output, false)
}

// readOnlyPage is the page as a read-only app shows it.
func readOnlyPage(t *testing.T, root, name string) string {
	t.Helper()
	return pageWith(t, root, name, "", true).HTML
}

func pageWith(t *testing.T, root, name, output string, ro bool) render.Page {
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
	r = r.WithReadOnly(ro)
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

// invoke runs the plugin's action for the page at path.
func invoke(t *testing.T, root, path, payload string) (map[string]any, error) {
	t.Helper()
	out, err := New().(plugins.ActionHook).Action(plugins.Context{Path: path, Workspace: root}, []byte(payload))
	if err != nil {
		return nil, err
	}
	var v map[string]any
	return v, json.Unmarshal(out, &v)
}

const lentil = "recipes/soups/lentil-tomato-soup.md"

func addBook(t *testing.T) string {
	files := cookbook()
	files[".zenmd.yml"] += "templates:\n  \"menus/**\": menu\n"
	files["menus/sunday.md"] = "# Sunday\n\n## Courses\n\n- **Main:** [Cod](../recipes/mains/cod.md)\n"
	files["menus/plain.md"] = "# Plain\n"
	return folder(t, files)
}

func TestActionMenus(t *testing.T) {
	root := addBook(t)
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, "menus/plain.md"), old, old); err != nil {
		t.Fatal(err)
	}
	got, err := invoke(t, root, lentil, `{"op":"menus"}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	want := `{"menus":[{"hasCourses":true,"path":"menus/sunday.md","title":"Sunday","week":false},{"hasCourses":false,"path":"menus/plain.md","title":"Plain","week":false}]}`
	if string(b) != want {
		t.Errorf("%s", b)
	}
	got, err = invoke(t, t.TempDir(), lentil, `{"op":"menus"}`)
	if list, ok := got["menus"].([]any); err != nil || !ok || len(list) != 0 {
		t.Errorf("an empty list, not null: %v %v", got, err)
	}
}

func TestActionAddNewMenu(t *testing.T) {
	root := addBook(t)
	got, err := invoke(t, root, lentil, `{"op":"add","new":{"title":"Sunday","week":false},"course":"Soup"}`)
	if err != nil || got["path"] != "menus/sunday-2.md" || got["title"] != "Sunday" || got["already"] != false {
		t.Fatal(got, err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "menus/sunday-2.md"))
	for _, want := range []string{"servings: 4\n", "- **Soup:** [Lentil and tomato soup](../recipes/soups/lentil-tomato-soup.md)", ":::shopping-list{from=page}"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in %s", want, b)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "menus/sunday.md")); strings.Contains(string(b), "lentil") {
		t.Errorf("the old menu changed: %s", b)
	}
	got, err = invoke(t, root, lentil, `{"op":"add","new":{"week":true},"course":"Lunch","day":"Friday"}`)
	if err != nil || got["title"] != "Menu for "+time.Now().Format("2006-01-02") {
		t.Fatal(got, err)
	}
	b, _ = os.ReadFile(filepath.Join(root, got["path"].(string)))
	if !strings.Contains(string(b), "### Friday\n\n- **Lunch:** [Lentil and tomato soup]") {
		t.Errorf("%s", b)
	}

	// Into an existing one, and again.
	for _, already := range []bool{false, true} {
		got, err = invoke(t, root, lentil, `{"op":"add","menu":"menus/sunday.md","course":"Soup","day":""}`)
		if err != nil || got["path"] != "menus/sunday.md" || got["title"] != "Sunday" || got["already"] != already {
			t.Fatal(got, err)
		}
	}
}

func TestActionAddUsesContextPath(t *testing.T) {
	root := addBook(t)
	other := `"path":"recipes/mains/chili.md","picks":[{"path":"recipes/mains/chili.md","course":"Main"}]`
	for _, to := range []string{`"menu":"menus/sunday.md"`, `"new":{"title":"N"}`} {
		got, err := invoke(t, root, lentil, `{"op":"add",`+to+`,"course":"Soup",`+other+`}`)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(root, got["path"].(string)))
		if strings.Contains(string(b), "chili") || !strings.Contains(string(b), "lentil-tomato-soup.md") {
			t.Errorf("%s", b)
		}
	}
	for _, page := range []string{"", "../x.md", "recipes/gone.md", "menus/sunday.md"} {
		if _, err := invoke(t, root, page, `{"op":"add","menu":"menus/sunday.md","course":"Main"}`); err == nil {
			t.Errorf("added the page %q", page)
		}
	}
}

func TestActionAddLimits(t *testing.T) {
	root := addBook(t)
	for name, payload := range map[string]string{
		"huge":       `{"op":"add","new":{"title":"` + strings.Repeat("x", 1<<17) + `"},"course":"Soup"}`,
		"long title": `{"op":"add","new":{"title":"` + strings.Repeat("x", 201) + `"},"course":"Soup"}`,
		"neither":    `{"op":"add","course":"Soup"}`,
		"both":       `{"op":"add","menu":"menus/sunday.md","new":{"title":"x"},"course":"Soup"}`,
		"bad course": `{"op":"add","new":{"title":"x"},"course":"<b>"}`,
		"no day":     `{"op":"add","new":{"title":"x","week":true},"course":"Lunch"}`,
		"outside":    `{"op":"add","menu":"../x.md","course":"Soup"}`,
		"not a menu": `{"op":"add","menu":"about.md","course":"Soup"}`,
	} {
		if got, err := invoke(t, root, lentil, payload); err == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
	if _, err := invoke(t, "", lentil, `{"op":"menus"}`); err == nil {
		t.Error("with no folder")
	}
	if found, _ := os.ReadDir(filepath.Join(root, "menus")); len(found) != 3 {
		t.Errorf("menus holds %v", found)
	}
}

// A block the recipe layout renders gets the plugin's script and styles on the page, in the app and
// in an exported site.
func TestAddToMenuAssetsOnRecipePage(t *testing.T) {
	root := folder(t, cookbook())
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{"", "site", "read-only app"} {
		r := render.New(reg, nil, ws).WithLayouts(builtinlayouts.Registry("1", "recipe"), nil)
		if output == "read-only app" {
			r = r.WithReadOnly(true)
		} else if output != "" {
			r = r.WithOutput(output, nil)
		}
		p, err := r.Render(lentil, []byte("---\nlayout: recipe\n---\n# Lentil soup\n"))
		if err != nil {
			t.Fatal(err)
		}
		assets := strings.Join(append(p.Assets.JS, p.Assets.CSS...), " ")
		for _, want := range []string{"/_plugins/menu-planner/planner.js", "/_plugins/menu-planner/addtomenu.css"} {
			if !strings.Contains(assets, want) {
				t.Errorf("%q: missing %s in %s\n%s", output, want, assets, p.HTML)
			}
		}
		if !strings.Contains(p.HTML, `data-zen-name="add-to-menu"`) || !strings.Contains(p.HTML, `data-course="Soup"`) {
			t.Errorf("%q: the block:\n%s", output, p.HTML)
		}
		if got := strings.Contains(p.HTML, `data-readonly="true"`); got != (output != "") {
			t.Errorf("%q: read only %v", output, got)
		}
	}
	// planner.js hands the block to addtomenu.js, which the plugin serves.
	src, err := fs.ReadFile(New().(plugins.AssetProvider).Assets(), "addtomenu.js")
	if err != nil || len(src) == 0 {
		t.Error(err)
	}
}

// A read-only app (a build without the editor) draws no Save or Add to menu button and refuses
// both writes, while the list of menus still answers.
func TestReadOnlyApp(t *testing.T) {
	root := folder(t, cookbook())
	before, _ := os.ReadDir(filepath.Join(root, "menus"))
	act := New().(plugins.ActionHook)
	ctx := plugins.Context{Path: lentil, Workspace: root, ReadOnly: true}
	for _, payload := range []string{
		`{"op":"save","title":"Supper","picks":[{"path":"recipes/mains/chili.md","course":"Main"}]}`,
		`{"op":"add","new":{"title":"Sunday","week":false},"course":"Soup"}`,
	} {
		if out, err := act.Action(ctx, []byte(payload)); err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Errorf("%s: %s %v", payload, out, err)
		}
	}
	if _, err := act.Action(ctx, []byte(`{"op":"menus"}`)); err != nil {
		t.Errorf("menus: %v", err)
	}
	after, _ := os.ReadDir(filepath.Join(root, "menus"))
	if len(after) != len(before) {
		t.Errorf("a file was written: %d -> %d", len(before), len(after))
	}
	// The recipe page's button is in TestAddToMenuAssetsOnRecipePage's read-only case.
	if html := readOnlyPage(t, root, "menus/index.md"); !strings.Contains(html, `class="zm-planner"`) || !strings.Contains(html, `data-readonly="true"`) {
		t.Errorf("the planner:\n%s", html)
	}
}
