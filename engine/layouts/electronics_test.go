package layouts

import (
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func electronicsFolder(t *testing.T, files map[string]string) *Data {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &Data{Path: "README.md", images: NewImages(FolderFS(root)), resolve: func(v string) (string, bool) { return "/_ws" + v, true }}
}

func TestLogo(t *testing.T) {
	d := electronicsFolder(t, map[string]string{".zenmd.yml": "version: 1\nlogo: img/a b.svg\n", "img/a b.svg": "<svg/>"})
	if got := d.Logo(); got != "/_ws/img/a%20b.svg" {
		t.Errorf("logo %q", got)
	}
	for _, cfg := range []string{"", "version: 1\n", "version: 1\nlogo: ../x.png\n", "version: 1\nlogo: /etc/x.png\n", "version: 1\nlogo: https://e.com/x.png\n"} {
		if got := electronicsFolder(t, map[string]string{".zenmd.yml": cfg}).Logo(); got != "" {
			t.Errorf("%q: logo %q", cfg, got)
		}
	}
	// A file the page may not show is no logo; neither is a folder without files.
	d.resolve = func(string) (string, bool) { return "", false }
	if d.Logo() != "" || (&Data{}).Logo() != "" || (&Data{images: NewImages(fstest.MapFS{}), resolve: d.resolve}).Logo() != "" {
		t.Error("want no logo")
	}
}

func TestMarkDone(t *testing.T) {
	d := electronicsFolder(t, map[string]string{
		"done.md": "---\nstatus: Done\n---\n# D\n",
		"open.md": "---\nstatus: building\n---\n# O\n",
	})
	const h = `<h2 id="w">W</h2>
<ol>
<li><strong>A:</strong> <a data-zen-link="internal" data-path="done.md">a</a></li>
<li><a data-path="open.md">b</a> <a data-path="done.md">c</a></li>
<li><a data-path="gone.md">d</a></li>
<li>no link<ul><li>nested</li></ul></li>
<li class="x"><p><a data-path="done.md">e</a></p></li>
</ol>
<div><ol><li><a data-path="done.md">inside a box</a></li></ol></div>`
	got := string(d.MarkDone(template.HTML(h)))
	want := strings.Replace(h, `<li><strong>A:</strong>`, `<li data-done="" class="zl-done"><strong>A:</strong>`, 1)
	want = strings.Replace(want, `<li class="x">`, `<li class="x zl-done" data-done="">`, 1)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := (&Data{}).MarkDone(h); got != h {
		t.Errorf("without a folder nothing is marked: %s", got)
	}
}

func TestCoverFigure(t *testing.T) {
	const fig = `<div data-zen-plugin="figure" data-zen-name="figure"><div class="zen-block"><div class="zen-block-body"><figure><img src="a.svg" alt=""><figcaption>Front</figcaption></figure></div></div></div>`
	for name, c := range map[string]struct{ body, figure string }{
		"plugin figure": {`<h2 id="a">A</h2>` + "\n<p>t</p>\n" + fig + "\n<p><img src=\"b.png\"></p>\n", fig},
		"image":         {"<p>t <img src=\"icon.png\"> t</p>\n<p><img src=\"b.png\" alt=\"B\"></p>\n<p>z</p>", `<p><img src="b.png" alt="B"></p>`},
		"linked image":  {`<p><a href="x"><img src="b.png"></a></p>`, `<p><a href="x"><img src="b.png"></a></p>`},
		"figure":        {`<figure><img src="c.png"/></figure>`, `<figure><img src="c.png"/></figure>`},
		"diagram":       {`<p>t</p><div data-zen-plugin="lini" data-zen-name="lini"><div></div></div>`, `<div data-zen-plugin="lini" data-zen-name="lini"><div></div></div>`},
		"in a step":     {`<ol><li><img src="s.png"></li></ol>`, ""},
		"other plugin":  {`<div data-zen-plugin="callout"><img src="s.png"></div>`, ""},
		"missing":       {`<div data-zen-plugin="figure"><figure><div>Image not found</div></figure></div>`, ""},
		"none":          {"<p>text</p>\n", ""},
	} {
		// The page's own H1 is not part of the body.
		d := &Data{Content: template.HTML("<h1>T</h1>\n" + c.body)}
		if got := string(d.CoverFigure()); got != c.figure {
			t.Errorf("%s: figure %q, want %q", name, got, c.figure)
		}
		if got, want := string(d.BodyWithoutCoverFigure()), strings.Replace(c.body, c.figure, "", 1); got != want {
			t.Errorf("%s: body %q, want %q", name, got, want)
		}
	}
	d := &Data{Content: template.HTML(`<h1>T</h1><p>lead</p><h2 id="a">A</h2>` + fig + `<p>x</p>`)}
	s := d.SectionsWithoutCoverFigure()
	if len(s) != 2 || s[0].Text != "" || s[1].ID != "a" || strings.Contains(string(s[1].HTML), "a.svg") || !strings.Contains(string(s[1].HTML), "<p>x</p>") {
		t.Errorf("sections %+v", s)
	}
	if len(d.Sections()) != 2 || !strings.Contains(string(d.Content), "a.svg") {
		t.Error("the page itself is left as it is")
	}
}

func TestLegend(t *testing.T) {
	wrap := func(c string) template.HTML {
		return template.HTML(`<p>1: not a caption.</p><figure><img src="a.svg"><figcaption>` + c + `</figcaption></figure><p>after</p>`)
	}
	for in, want := range map[string]string{
		"1: light. 2: button.": `<ol class="zl-legend"><li value="1">light</li><li value="2">button</li></ol>`,
		"1: light; 3: the <strong>big</strong> button, 2.5 mm: red.":                                          `<ol class="zl-legend"><li value="1">light</li><li value="3">the <strong>big</strong> button, 2.5 mm: red</li></ol>`,
		"1: a &lt;script&gt; &amp; more.\n2: b":                                                               `<ol class="zl-legend"><li value="1">a &lt;script&gt; &amp; more</li><li value="2">b</li></ol>`,
		`<span class="zf-label">Figure 1</span>: 1: light. 2: button.<div class="zf-extra"><p>more</p></div>`: `<span class="zf-label">Figure 1</span><ol class="zl-legend"><li value="1">light</li><li value="2">button</li></ol><div class="zf-extra"><p>more</p></div>`,
	} {
		if got := (&Data{}).Legend(wrap(in)); got != wrap(want) {
			t.Errorf("%q:\ngot  %s\nwant %s", in, got, wrap(want))
		}
	}
	for _, other := range []string{"Front of the lamp", "Step 1: light.", "2: button.", "1:30 is the time.", `<span class="zf-label">Figure 1</span>: The lamp.`, "<em>1: light.</em>", ""} {
		if got := (&Data{}).Legend(wrap(other)); got != wrap(other) {
			t.Errorf("%q changed: %s", other, got)
		}
	}
}
