package render

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/plugins/xref"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// tocFolder writes files into a folder (with MyST on unless the files say
// otherwise) and returns a renderer for it with xref and the extra plugins.
func tocFolder(t *testing.T, files map[string]string, extra ...plugins.Plugin) *Renderer {
	t.Helper()
	dir := t.TempDir()
	if _, ok := files[".zenmd.yml"]; !ok {
		files[".zenmd.yml"] = mystOn
	}
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return New(newReg(t, append([]plugins.Plugin{xref.New()}, extra...)...), config.Load("", dir), ws).WithDialects(mystReg(t))
}

var tocPages = map[string]string{
	"page1.md": "# Page One\n",
	"page2.md": "# Page Two\n",
	"page3.md": "# Page Three\n",
	"a.md":     "# A\n",
}

func tocPagesCopy() map[string]string {
	m := map[string]string{}
	for k, v := range tocPages {
		m[k] = v
	}
	return m
}

// internal lists the internal link paths in order.
func internal(ls []workspace.Link) []string {
	var out []string
	for _, l := range ls {
		if l.Kind == "internal" {
			out = append(out, l.Path)
		}
	}
	return out
}

func TestLinksToctree(t *testing.T) {
	r := tocFolder(t, tocPagesCopy())
	// the example of the MyST docs
	src := "# Home\n\n```{toctree}\nMy page name <page1>\npage2\n```\n"
	got := internal(r.Links("index.md", []byte(src)))
	if want := []string{"page1.md", "page2.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
	// the zen form needs no dialect
	z := tocFolder(t, map[string]string{".zenmd.yml": "version: 1\n", "page1.md": "# P\n"})
	if got := internal(z.Links("index.md", []byte(":::toctree\npage1\n:::\n"))); !reflect.DeepEqual(got, []string{"page1.md"}) {
		t.Errorf("zen form: %v", got)
	}
}

func TestLinksToctreeOrder(t *testing.T) {
	r := tocFolder(t, tocPagesCopy())
	src := "[first](a.md)\n\n```{toctree}\npage2\npage1\n```\n\nand [last](page3.md)\n"
	got := internal(r.Links("index.md", []byte(src)))
	if want := []string{"a.md", "page2.md", "page1.md", "page3.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
}

func TestLinksToctreeHidden(t *testing.T) {
	r := tocFolder(t, tocPagesCopy())
	src := "```{toctree}\n:hidden:\n\npage1\npage2\n```\n"
	if got := internal(r.Links("index.md", []byte(src))); !reflect.DeepEqual(got, []string{"page1.md", "page2.md"}) {
		t.Errorf("hidden: %v", got)
	}
	if p := render(t, r, src); strings.Contains(p.HTML, "Page One") {
		t.Errorf("hidden toctree drew something: %s", p.HTML)
	}
}

func TestLinksToctreeBroken(t *testing.T) {
	r := tocFolder(t, tocPagesCopy())
	src := "```{toctree}\npage1\nnope\n../../etc/passwd\n```\n"
	if got := internal(r.Links("index.md", []byte(src))); !reflect.DeepEqual(got, []string{"page1.md"}) {
		t.Errorf("broken entries must not be links: %v", got)
	}
	p, err := r.Render("index.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(p.Warnings, "\n"), "toctree:"); n != 2 {
		t.Errorf("want two toctree warnings: %v", p.Warnings)
	}
}

func TestLinksToctreeEdges(t *testing.T) {
	files := tocPagesCopy()
	if runtime.GOOS != "windows" { // Windows refuses < and > in file names: there the page cannot exist at all
		files["a <b>.md"] = "# Odd\n"
	}
	cases := map[string]struct {
		src  string
		want []string
	}{
		"crlf":          {"```{toctree}\r\npage1\r\npage2\r\n```\r\n", []string{"page1.md", "page2.md"}},
		"with .md":      {"```{toctree}\npage1.md\npage2\n```\n", []string{"page1.md", "page2.md"}},
		"angle title":   {"```{toctree}\na <b> <page1>\n```\n", []string{"page1.md"}},
		"tilde fence":   {"~~~\n```{toctree}\npage1\n```\n~~~\n", nil},
		"code fence":    {"````\n:::toctree\npage1\n:::\n````\n", nil},
		"in another":    {"::::note\ntext\n:::toctree\npage2\n:::\n::::\n", []string{"page2.md"}},
		"in a myst one": {"```{note}\n:::toctree\npage2\n:::\n```\n", []string{"page2.md"}},
		"lists itself":  {"```{toctree}\nindex\npage1\n```\n", []string{"index.md", "page1.md"}},
	}
	names := make([]string, 0, len(cases))
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names)
	files["index.md"] = "# Home\n"
	r := tocFolder(t, files, admonitions("note", "note"))
	for _, n := range names {
		c := cases[n]
		if got := internal(r.Links("index.md", []byte(c.src))); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: links %v, want %v", n, got, c.want)
		}
	}
}

// linkPlugin is a built-in plugin that owns the block named by its id and
// answers its LinkHook with the words of the block's body.
type linkPlugin struct {
	id     string
	panics bool
	asked  *int
}

func (h linkPlugin) Manifest() plugins.Manifest {
	m := man(h.id, true)
	m.Blocks = []string{h.id}
	return m
}

func (h linkPlugin) BlockLinks(ctx plugins.Context, b plugins.Block) []string {
	if h.asked != nil {
		*h.asked++
	}
	if h.panics {
		panic("boom")
	}
	return strings.Fields(b.Body)
}

// externalLinkPlugin is a plugin that runs a program: never a built-in.
type externalLinkPlugin struct{ linkPlugin }

func (externalLinkPlugin) External() bool { return true }

func TestLinksHookBuiltinOnly(t *testing.T) {
	var builtinAsked, externalAsked, disabledAsked int
	r := tocFolder(t, tocPagesCopy(),
		linkPlugin{id: "bi", asked: &builtinAsked},
		externalLinkPlugin{linkPlugin{id: "ex", asked: &externalAsked}},
		linkPlugin{id: "off", asked: &disabledAsked},
	)
	src := "---\nplugins:\n  off: false\n---\n:::bi\npage1\n:::\n\n:::ex\npage2\n:::\n\n:::off\npage3\n:::\n"
	got := internal(r.Links("index.md", []byte(src)))
	if !reflect.DeepEqual(got, []string{"page1.md"}) {
		t.Errorf("links %v", got)
	}
	if builtinAsked != 1 || externalAsked != 0 || disabledAsked != 0 {
		t.Errorf("asked: builtin %d, external %d, disabled %d", builtinAsked, externalAsked, disabledAsked)
	}
}

func TestLinksHookPanic(t *testing.T) {
	r := tocFolder(t, tocPagesCopy(),
		linkPlugin{id: "bad", panics: true},
		linkPlugin{id: "good"},
	)
	src := "[x](a.md)\n\n:::bad\npage1\n:::\n\n:::good\npage2\n:::\n"
	got := internal(r.Links("index.md", []byte(src)))
	if !reflect.DeepEqual(got, []string{"a.md", "page2.md"}) {
		t.Errorf("links %v", got)
	}
}

func TestLinksZenContainer(t *testing.T) {
	r := tocFolder(t, map[string]string{".zenmd.yml": "version: 1\n", "page1.md": "# P\n"})
	src := ":::toctree{caption=\"x\"}\npage1\n:::\n"
	if got := internal(r.Links("index.md", []byte(src))); !reflect.DeepEqual(got, []string{"page1.md"}) {
		t.Errorf("links %v", got)
	}
}

func TestLinksToctreeRootAndGlob(t *testing.T) {
	files := tocPagesCopy()
	files["guide/start.md"] = "# Start\n"
	files["guide/more.md"] = "# More\n"
	r := tocFolder(t, files).WithLinkPages(func(glob string) []plugins.PageInfo {
		var out []plugins.PageInfo
		for _, p := range []string{"a.md", "guide/more.md", "guide/start.md", "page1.md"} {
			if plugins.MatchGlob(glob, p) {
				out = append(out, plugins.PageInfo{Path: p})
			}
		}
		return out
	})
	src := "```{toctree}\n:glob:\n:reversed:\n\n/guide/*\n/page1\n```\n"
	got := internal(r.Links("sub/index.md", []byte(src)))
	if want := []string{"page1.md", "guide/start.md", "guide/more.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
}
