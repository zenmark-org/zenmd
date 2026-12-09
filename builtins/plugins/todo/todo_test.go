package todo

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func md(src string) (string, error) { return "<p>" + src + "</p>", nil }

func render(t *testing.T, ctx plugins.Context, body string) string {
	t.Helper()
	out, err := New().(plugins.BlockHook).RenderBlock(ctx, plugins.Block{Name: "todo", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "todo" || m.APIVersion != plugins.APIVersion || !plugins.ValidSemVer(m.Version) || !m.Default {
		t.Fatalf("%+v", m)
	}
	if plugins.CategoryOf(m) != "text" {
		t.Fatalf("category %q", m.Category)
	}
	if len(m.Blocks) != 1 || m.Blocks[0] != "todo" {
		t.Fatalf("blocks %v", m.Blocks)
	}
	if err := plugins.CheckHelp(m.Help); err != nil {
		t.Fatal(err)
	}
	if len(m.Help.Snippets) == 0 {
		t.Fatal("no snippets")
	}
	for _, s := range m.Help.Snippets {
		if !strings.Contains(s.Markdown, "todo") {
			t.Fatalf("snippet %q", s.Markdown)
		}
	}
	p := New()
	if _, ok := plugins.BlockHookOf(p); !ok {
		t.Fatal("block hook")
	}
	if _, ok := p.(plugins.PageCheckHook); !ok {
		t.Fatal("page check hook")
	}
	if err := plugins.NewRegistry().Register(p); err != nil {
		t.Fatal(err)
	}
}

func TestRenderReader(t *testing.T) {
	out := render(t, plugins.Context{Markdown: md}, "Explain the **cache**.")
	for _, w := range []string{"zen-block", "zen-todo", "Todo", "Explain the **cache**."} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in %s", w, out)
		}
	}
}

func TestRenderWithoutMarkdownEscapes(t *testing.T) {
	out := render(t, plugins.Context{}, "<script>alert(1)</script>")
	if strings.Contains(out, "<script") || !strings.Contains(out, "&lt;script&gt;") {
		t.Fatalf("not escaped: %s", out)
	}
}

func TestRenderScriptGoesThroughMarkdown(t *testing.T) {
	var got string
	ctx := plugins.Context{Markdown: func(s string) (string, error) { got = s; return "<p>ok</p>", nil }}
	out := render(t, ctx, "<script>alert(1)</script>")
	if got != "<script>alert(1)</script>" || strings.Contains(out, "<script") {
		t.Fatalf("got %q out %s", got, out)
	}
}

func TestExportHidesTodo(t *testing.T) {
	for _, output := range []string{"site", "print"} {
		ctx := plugins.Context{Markdown: md, Output: output, Export: map[string]string{"scheme": "light"}}
		if out := render(t, ctx, "gap"); out != "" {
			t.Errorf("%s: want nothing, got %s", output, out)
		}
		ctx.Export["drafts"] = "false"
		if out := render(t, ctx, "gap"); out != "" {
			t.Errorf("%s drafts=false: want nothing, got %s", output, out)
		}
		ctx.Export["drafts"] = "true"
		if out := render(t, ctx, "gap"); !strings.Contains(out, "zen-todo") {
			t.Errorf("%s drafts=true: want the box, got %q", output, out)
		}
	}
}

func TestOtherBlockRefused(t *testing.T) {
	if _, err := New().(plugins.BlockHook).RenderBlock(plugins.Context{}, plugins.Block{Name: "other"}); err == nil {
		t.Fatal("other block")
	}
}

func check(src string) []plugins.Problem {
	return New().(plugins.PageCheckHook).CheckPage(plugins.Context{Path: "a.md"}, nil, []byte(src))
}

func TestCheckForms(t *testing.T) {
	src := "---\ntitle: x\n---\n# T\n\n" + // line 6 is blank
		"```todo\nWrite the intro.\nMore.\n```\n\n" + // fence at 7
		":::todo\nAdd a diagram.\n:::\n\n" + // 13
		"```{todo}\n:class: x\nMyST fence.\n```\n\n" + // 17
		":::{todo}\nMyST colons.\n:::\n"
	ps := check(src)
	want := []struct {
		line int
		msg  string
	}{{7, "todo: Write the intro."}, {13, "todo: Add a diagram."}, {17, "todo: MyST fence."}, {22, "todo: MyST colons."}}
	if len(ps) != len(want) {
		t.Fatalf("got %+v", ps)
	}
	for i, w := range want {
		if ps[i].Line != w.line || ps[i].Message != w.msg || ps[i].Severity != "suggestion" {
			t.Errorf("%d: got %+v want %+v", i, ps[i], w)
		}
	}
}

func TestCheckIgnoresCodeAndOtherBlocks(t *testing.T) {
	src := "````markdown\n```todo\nin code\n```\n````\n\n```go\n:::todo\nnot a todo\n:::\n```\n\n:::note\nx\n:::\n\nTodo list: text.\n"
	if ps := check(src); len(ps) != 0 {
		t.Fatalf("got %+v", ps)
	}
}

func TestCheckLongAndEmpty(t *testing.T) {
	ps := check(":::todo\n" + strings.Repeat("word ", 60) + "\n:::\n\n:::todo\n:::\n")
	if len(ps) != 2 {
		t.Fatalf("got %+v", ps)
	}
	if len(ps[0].Message) > 100 || !strings.HasSuffix(ps[0].Message, "...") {
		t.Errorf("long: %q", ps[0].Message)
	}
	if ps[1].Message != "todo" {
		t.Errorf("empty: %q", ps[1].Message)
	}
}

func TestCheckUnclosedRunsToEnd(t *testing.T) {
	ps := check("```todo\nOpen one.\n")
	if len(ps) != 1 || ps[0].Message != "todo: Open one." {
		t.Fatalf("got %+v", ps)
	}
}

func TestCSS(t *testing.T) {
	b, err := fs.ReadFile(New().(interface{ Assets() fs.FS }).Assets(), "todo.css")
	if err != nil {
		t.Fatal(err)
	}
	c := string(b)
	if !strings.Contains(c, ".zen-todo") || !strings.Contains(c, "forced-colors") || !strings.Contains(c, "@media print") {
		t.Fatalf("css missing parts:\n%s", c)
	}
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(`).MatchString(c) {
		t.Error("plugin CSS must use tokens, not hex or rgb")
	}
	if e := New().(interface{ Entry() plugins.Assets }).Entry(); len(e.CSS) != 1 || e.CSS[0] != "todo.css" {
		t.Fatalf("entry %+v", e)
	}
}
