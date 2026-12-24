package pageimport

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"

	"github.com/zenmark-org/zenmd/engine/config"
)

func has(list []string, sub string) bool {
	return slices.ContainsFunc(list, func(s string) bool { return strings.Contains(s, sub) })
}

func TestParse(t *testing.T) {
	o := options(t)
	d, err := Parse(o, "<think>hm, # not this</think>\n```markdown\n"+answer+"```\n")
	if err != nil {
		t.Fatal(err)
	}
	if d.Folder != "recipes/soups" || d.Name != "bean-soup" || len(d.Folders) != 2 {
		t.Fatalf("draft = %+v", d)
	}
	for _, want := range []string{"---\nlayout: recipe\n", "servings: 6\n", "prep: 15m\n", "cook: 1h\n", "cuisine: Romanian\n", "# Bean soup\n", ":::ingredients\n- 500 g white beans\n- 1 onion\n:::\n", "1. Soak the beans.\n"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("lacks %q:\n%s", want, d.Text)
		}
	}
	if strings.Contains(d.Text, "_folder") || strings.Contains(d.Text, "_unsure") || strings.Contains(d.Text, "cover:") {
		t.Errorf("extra keys:\n%s", d.Text)
	}
}

func TestToCheck(t *testing.T) {
	o := options(t)
	d, err := Parse(o, "---\n_unsure: [\"the oven time\"]\ndifficulty: tricky\nprep: a while\n---\n# Salată de roșii\n\n## Ingrediente\n\n- 4 roșii\n\n# A second dish\n\nMore.\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"the oven time", "Servings: not in the photo, set to 4", "Difficulty", "Prep", "A second dish", "Method"} {
		if !has(d.Check, want) {
			t.Errorf("To check lacks %q: %v", want, d.Check)
		}
	}
	if !strings.Contains(d.Text, "servings: 4\n") || strings.Contains(d.Text, "tricky") || strings.Contains(d.Text, "a while") || strings.Contains(d.Text, "second dish") {
		t.Errorf("page:\n%s", d.Text)
	}
	if d.Name != "salată-de-roșii" {
		t.Errorf("name %q", d.Name)
	}
	// an invalid value of a required field
	d, _ = Parse(o, "---\nservings: a few\n---\n# X\n\nText.\n")
	if !has(d.Check, "Servings") || !strings.Contains(d.Text, "servings: 4\n") {
		t.Errorf("%v\n%s", d.Check, d.Text)
	}
	// an enum keeps its spelling; numbers in quotes are numbers
	d, _ = Parse(o, "---\nservings: \"8\"\ndifficulty: Easy\n---\n# X\n\nText.\n")
	if !strings.Contains(d.Text, "servings: 8\n") || !strings.Contains(d.Text, "difficulty: easy\n") {
		t.Errorf("%s", d.Text)
	}
	// text files say "file"
	o.Files = []string{write(t, filepath.Join(t.TempDir(), "n.txt"), "x")}
	d, _ = Parse(o, "# X\n\nText.\n")
	if !has(d.Check, "Servings: not in the file, set to 4") {
		t.Errorf("%v", d.Check)
	}
	for _, bad := range []string{"", "NOTHING", "NOTHING.\n", "<think>no end", "---\nservings: 2\n---\n"} {
		if _, err := Parse(o, bad); err == nil {
			t.Errorf("%q: no recipe", bad)
		}
	}
	// frontmatter that is not YAML keeps the lines that are
	d, _ = Parse(o, "Here it is:\n\n---\nservings: 2\nsource: Bunica: the blue book\n: : :\n---\n# X\n\nText.\n")
	if !strings.Contains(d.Text, "servings: 2\n") || !strings.Contains(d.Text, "the blue book") || strings.Contains(d.Text, "Here it is") {
		t.Errorf("%s", d.Text)
	}
}

// unsafeNodes is what of a page is raw HTML, a link or a picture.
func unsafeNodes(page string) []string {
	_, body, _ := config.SplitFrontmatter([]byte(page))
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	var out []string
	ast.Walk(md.Parser().Parse(text.NewReader(body)), func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		switch n.(type) {
		case *ast.RawHTML, *ast.HTMLBlock, *ast.Link, *ast.Image, *ast.AutoLink:
			if enter {
				out = append(out, n.Kind().String())
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

func TestOnlyTemplate(t *testing.T) {
	o := options(t)
	evil := "---\nlayout: slides\ncover: ../../etc/passwd\nevil: 1\n_folder: ../..\ntags: [a, \"<script>x</script>\", \"[t](http://t.example)\", {a: b}]\nsource: \"From [Bunica](http://bunica.example/x) <img src=x>\"\ncuisine: \"![p](http://p.example/i.png)\"\n---\n" +
		"# Soup <b>bold</b> [link](http://a.example)\n\n" +
		"<script>alert(1)</script>\n\n<!-- hidden\norder -->\n\n<div onclick=x>\nin a div\n</div>\n\n" +
		"See [the page](../secret.md), ![a picture](http://x.example/p.png), [ref][r], [short], <http://auto.example> and http://bare.example/x or www.bare.example or me@mail.example.\n\n" +
		"[r]: http://r.example\n[short]: javascript:alert(1)\n\n" +
		"a `<b> [code](x)` span, a lone ` tick and <i>x</i>\n` <img src=y> `\n\n" +
		"| `a | <img src=z> |` |\n|---|---|\n| 1 | 2 |\n\n" +
		":::note\nA note.\n:::\n\n::::{tab-set}\n:::{tab-item} One\ntext\n:::\n::::\n\n```{include} ../secret.md\n```\n\n````mermaid\ngraph TD\n````\n\n~~~lini\nx\n~~~\n\n" +
		":::ingredients\n- 1 egg <span>y</span> :kbd[Ctrl] {term}`x`\n:::\n\n> [!NOTE]\n> ![i](j)\n\n- item\n\n      <p>indented</p>\n"
	d, err := Parse(o, evil)
	if err != nil {
		t.Fatal(err)
	}
	if bad := unsafeNodes(d.Text); len(bad) > 0 {
		t.Errorf("still there: %v\n%s", bad, d.Text)
	}
	fm, body, _ := config.SplitFrontmatter([]byte(d.Text))
	if fm["layout"] != "recipe" || fm["cover"] != nil || fm["evil"] != nil {
		t.Errorf("frontmatter %v", fm)
	}
	for k, v := range fm {
		s := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(toString(v), "\n", " ")))
		for _, not := range []string{"http://", "<", "]("} {
			if strings.Contains(s, not) {
				t.Errorf("%s: %q", k, s)
			}
		}
	}
	if fm["source"] != "From Bunica" {
		t.Errorf("source %q", fm["source"])
	}
	b := string(body)
	for _, want := range []string{"# Soup bold link\n", "the page", "a picture", "ref", ":::ingredients\n- 1 egg y Ctrl", "A note.", "graph TD"} {
		if !strings.Contains(b, want) {
			t.Errorf("lacks %q:\n%s", want, b)
		}
	}
	for _, not := range []string{"<script", "alert(1)</", "onclick", "r.example", "x.example", "a.example", "javascript:", "```mermaid", "```{include}", "~~~lini", "hidden"} {
		if strings.Contains(b, not) {
			t.Errorf("holds %q:\n%s", not, b)
		}
	}
	// a block of a plugin the template does not list is shown as code
	for _, block := range []string{":::note\n", "::::{tab-set}\n"} {
		i := strings.Index(b, block)
		if i < 0 || !strings.HasSuffix(strings.TrimRight(b[:i], "\n"), "```") && !strings.HasSuffix(strings.TrimRight(b[:i], "\n"), "`````") {
			t.Errorf("%q is not in a code block:\n%s", block, b)
		}
	}
}

func toString(v any) string {
	if l, ok := v.([]any); ok {
		var s []string
		for _, x := range l {
			s = append(s, toString(x))
		}
		return strings.Join(s, " ")
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
