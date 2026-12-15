package xref

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/builtins/plugins/figure"
	"github.com/zenmark-org/zenmd/builtins/plugins/math"
	"github.com/zenmark-org/zenmd/builtins/plugins/table"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
	xhtml "golang.org/x/net/html"
)

// folder makes a workspace with a few pages and files, and a renderer with the
// built-ins that number things, xref last (as in the build), and MyST on.
func folder(t *testing.T) *render.Renderer {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		".zenmd.yml":        "markdown:\n  dialects: [myst]\n",
		"guide/start.md":    "# Getting started\n\ntext\n",
		"guide/advanced.md": "---\ntitle: Advanced use\n---\nno heading\n",
		"plain.md":          "just text\n",
		"pic.png":           "x",
		"data.zip":          "x",
		"img/a.png":         "x",
		"files/report.pdf":  "%PDF",
		"files/a.tar.gz":    "x",
		"files/tool.exe":    "MZ",
		"files/run.sh":      "#!",
		"files/page.html":   "<b>",
		".hidden/a.zip":     "x",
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
	reg := plugins.NewRegistry()
	for _, p := range []plugins.Plugin{figure.New(), table.New(), math.New(), New()} {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	dr, err := dialects.NewRegistry(myst.New())
	if err != nil {
		t.Fatal(err)
	}
	return render.New(reg, config.Load("", dir), ws).WithDialects(dr)
}

func page(t *testing.T, src string) render.Page {
	t.Helper()
	p, err := folder(t).Render("page.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p.HTML = versionQuery.ReplaceAllString(p.HTML, "") // the folder's files carry a ?v= stamp
	return p
}

// versionQuery is the ?v= stamp of a /_ws/ URL, which changes with the file.
var versionQuery = regexp.MustCompile(`\?v=[0-9a-z]+`)

func contains(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in\n%s", w, s)
		}
	}
}

func lacks(t *testing.T, s string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(s, b) {
			t.Errorf("unexpected %q in\n%s", b, s)
		}
	}
}

func warned(p render.Page, sub string) int {
	n := 0
	for _, w := range p.Warnings {
		if strings.Contains(w, sub) {
			n++
		}
	}
	return n
}

var attrsRE = regexp.MustCompile(` data-zen-attrs="[^"]*"`)

func inert(t *testing.T, h string) {
	t.Helper()
	doc, err := xhtml.Parse(strings.NewReader(h))
	if err != nil {
		t.Fatal(err)
	}
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "script", "svg", "iframe", "style", "object", "embed", "img":
				t.Errorf("hostile element <%s> in\n%s", n.Data, h)
			}
			for _, a := range n.Attr {
				if strings.HasPrefix(strings.ToLower(a.Key), "on") || strings.HasPrefix(strings.ToLower(a.Val), "javascript:") {
					t.Errorf("hostile attribute %s=%q in\n%s", a.Key, a.Val, h)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "xref" || !m.Default || m.APIVersion != plugins.APIVersion || m.Version == "" || m.Description == "" {
		t.Fatalf("manifest %+v", m)
	}
	if strings.Join(m.Blocks, ",") != "toctree" {
		t.Errorf("blocks %v", m.Blocks)
	}
	if strings.Join(m.Inlines, ",") != "ref,numref,doc,download" {
		t.Errorf("inlines %v", m.Inlines)
	}
	if m.Help.Summary == "" || len(m.Help.Snippets) < 4 {
		t.Errorf("help %+v", m.Help)
	}
	for _, name := range []string{"ref", "numref", "doc", "download", "toctree"} {
		if !strings.Contains(m.Help.Summary, "{"+name+"}") {
			t.Errorf("the summary does not name {%s}", name)
		}
	}
	forms := strings.Builder{}
	for _, s := range m.Help.Snippets {
		forms.WriteString(s.Markdown)
	}
	for _, f := range []string{":ref[", ":numref[", ":doc[", ":download[", ":::toctree", "{ref}`", "{numref}`", "{doc}`", "{download}`", "```{toctree}"} {
		if !strings.Contains(forms.String(), f) {
			t.Errorf("no help snippet shows %q", f)
		}
	}
}

func TestRefToATargetBeforeAHeading(t *testing.T) {
	p := page(t, "(sec)=\n## A section\n\nSee {ref}`sec`, {ref}`go there <sec>` and :ref[sec].\n")
	contains(t, p.HTML, `id="sec"`, `href="#sec"`, ">A section</a>", ">go there</a>")
	if strings.Count(p.HTML, `href="#sec"`) != 3 {
		t.Errorf("want 3 links:\n%s", p.HTML)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestNumrefToFiguresTablesAndEquations(t *testing.T) {
	src := "```{figure} img/a.png\n:name: fig-a\n\nA cap.\n```\n\n" +
		"```{table} Sales\n:name: tab-s\n\n| a | b |\n|---|---|\n| 1 | 2 |\n```\n\n" +
		"```{math}\n:label: eq-e\n\na=b\n```\n\n" +
		"{numref}`fig-a`, {numref}`tab-s`, {numref}`Fig. %s <fig-a>`, :numref[fig-a], {eq}`eq-e`, {numref}`eq-e`.\n"
	p := page(t, src)
	contains(t, p.HTML, `href="#fig-a"`, ">Figure 1</a>", `href="#tab-s"`, ">Table 1</a>", ">Fig. 1</a>", `href="#eq-e"`, ">(1)</a>")
	if strings.Count(p.HTML, ">Figure 1</a>") != 2 {
		t.Errorf("the zen form should read the same:\n%s", p.HTML)
	}
	lacks(t, p.HTML, "⟦", "⟧")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	// a numref to a target that has no number reads as a plain ref, with a warning
	p = page(t, "(sec)=\n# S\n\n{numref}`sec`\n")
	contains(t, p.HTML, `href="#sec"`)
	if warned(p, "sec") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestUnknownLabelWarnsAndStaysText(t *testing.T) {
	p := page(t, "A {ref}`nowhere`, {ref}`Some text <nowhere>`, {numref}`nowhere2`.\n")
	lacks(t, p.HTML, `href="#nowhere`, "⟦")
	contains(t, p.HTML, "nowhere", "Some text")
	if warned(p, "nowhere,") != 1 || warned(p, "nowhere2,") != 1 {
		t.Errorf("want one warning per label: %v", p.Warnings)
	}
}

func TestHostileText(t *testing.T) {
	p := page(t, "{ref}`<script>alert(1)</script>` {ref}`<img src=x onerror=alert(1)> <(sec)>` {doc}`<script>x</script>` {download}`javascript:alert(1)` :ref[\"><b onclick=x>]\n")
	inert(t, p.HTML)
	lacks(t, p.HTML, "<script", `href="javascript:`, "<b ")
	for _, w := range p.Warnings {
		if strings.ContainsAny(w, "<>") {
			t.Errorf("a warning carries hostile text: %q", w)
		}
	}
}

func TestDocLinksAndTitles(t *testing.T) {
	p := page(t, "{doc}`guide/start`, {doc}`guide/advanced.md`, {doc}`Read this <guide/start>`, {doc}`plain`, :doc[guide/start].\n")
	contains(t, p.HTML, `data-path="guide/start.md"`, ">Getting started</a>", `data-path="guide/advanced.md"`, ">Advanced use</a>", ">Read this</a>", ">plain</a>")
	if strings.Count(p.HTML, ">Getting started</a>") != 2 {
		t.Errorf("zen form: %s", p.HTML)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	// a page that is not there warns, and still reads as text
	p = page(t, "{doc}`guide/missing`\n")
	contains(t, p.HTML, "missing")
	if warned(p, "guide/missing") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestDocWithoutAFolderUsesTheFileName(t *testing.T) {
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	dr, _ := dialects.NewRegistry(myst.New())
	cfg := config.Default()
	r := render.New(reg, cfg, nil).WithDialects(dr)
	p, err := r.Render("page.md", []byte(":doc[guide/start-here.md]\n"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, p.HTML, "start-here")
	lacks(t, p.HTML, "<script")
}

func TestDownload(t *testing.T) {
	p := page(t, "{download}`pic.png`, {download}`Get the picture <pic.png>`, :download[pic.png].\n")
	contains(t, p.HTML, `href="/_ws/pic.png"`, ">pic.png</a>", ">Get the picture</a>")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	p = page(t, "{download}`nothing.png`\n")
	lacks(t, p.HTML, `href="/_ws`)
	if warned(p, "nothing.png") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestDownloadAnyFile(t *testing.T) {
	r := folder(t)
	pg := func(md string) render.Page {
		t.Helper()
		p, err := r.Render("page.md", []byte(md))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := pg("{download}`files/report.pdf`, {download}`Get it <files/a.tar.gz>`, :download[files/report.pdf], [plain](files/report.pdf), {download}`data.zip`\n")
	contains(t, p.HTML, `download`, `>report.pdf</a>`, `>Get it</a>`, `>plain</a>`, `>data.zip</a>`)
	if n := regexp.MustCompile(`<a [^>]*href="/_ws/files/report\.pdf\?v=[^"]+"[^>]*download=""|<a download="" [^>]*href="/_ws/files/report\.pdf\?v=[^"]+"`).FindAllString(p.HTML, -1); len(n) != 3 {
		t.Errorf("want 3 download links to report.pdf with ?v= and download, got %d in %s", len(n), p.HTML)
	}
	contains(t, p.HTML, `/_ws/files/a.tar.gz?v=`, `/_ws/data.zip?v=`)
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	for _, bad := range []string{"files/tool.exe", "files/run.sh", "files/page.html", ".hidden/a.zip", "files/missing.pdf"} {
		p := pg("{download}`" + bad + "`\n")
		lacks(t, p.HTML, `href="/_ws`, `download=""`)
		if len(p.Warnings) != 1 {
			t.Errorf("%s: warnings %v", bad, p.Warnings)
		}
	}
	// an image is still a link, and gets the download attribute; a page does not
	p = pg("{download}`pic.png`, {download}`plain.md`\n")
	if !regexp.MustCompile(`<a [^>]*href="/_ws/pic.png[^>]*download=""|<a download="" [^>]*href="/_ws/pic.png`).MatchString(p.HTML) {
		t.Errorf("image: %s", p.HTML)
	}
	if regexp.MustCompile(`<a [^>]*data-zen-link="internal"[^>]*download=|<a download=[^>]*data-zen-link="internal"`).MatchString(p.HTML) {
		t.Errorf("a page link must not download: %s", p.HTML)
	}
	// a file is never shown inline as an image
	p = pg("![x](files/report.pdf)\n")
	lacks(t, p.HTML, "<img", "/_ws")
}

func TestOutsideTheFolderIsRefused(t *testing.T) {
	for _, path := range []string{"../secret.md", "guide/../../secret.md", "/etc/passwd", "/guide/start", "C:\\x.md", "https://example.com/a.md", "guide\\start", "a\x00b", "file:///etc/passwd"} {
		for _, form := range []string{"{doc}`%s`", "{download}`%s`", ":doc[%s]", ":download[%s]"} {
			p := page(t, strings.Replace(form, "%s", path, 1)+"\n")
			lacks(t, p.HTML, `data-zen-link="internal"`, `href="/_ws`, `href="https`, `href="file`, `data-zen-link="external"`)
			if len(p.Warnings) == 0 {
				t.Errorf("%s %q: no warning", form, path)
			}
		}
	}
	p := page(t, ":::toctree\n../secret\n/etc/passwd\nguide/start\n:::\n")
	contains(t, p.HTML, "Getting started")
	lacks(t, p.HTML, "secret", "passwd")
	if len(p.Warnings) < 2 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestToctree(t *testing.T) {
	for name, src := range map[string]string{
		"myst": "```{toctree}\n:caption: Contents\n:maxdepth: 2\n\nguide/start\nCustom name <guide/advanced>\nplain\n```\n",
		"zen":  ":::toctree{caption=Contents maxdepth=2}\nguide/start\nCustom name <guide/advanced>\nplain\n:::\n",
	} {
		p := page(t, src)
		contains(t, p.HTML, "Contents", "<ul>", `data-path="guide/start.md"`, ">Getting started</a>", ">Custom name</a>", `data-path="guide/advanced.md"`, `data-path="plain.md"`, ">plain</a>")
		if len(p.Warnings) != 0 {
			t.Errorf("%s: warnings %v", name, p.Warnings)
		}
	}
	// a link to a site, an unknown entry, a glob and an unknown option
	p := page(t, "```{toctree}\n:glob:\n:titlesonly:\n:bogus: 1\n\nhttps://example.com\nSite <https://example.org/x>\nmissing/page\nguide/*\n```\n")
	contains(t, p.HTML, `href="https://example.com"`, ">Site</a>")
	for _, sub := range []string{"missing/page", "guide/*", "bogus"} {
		if warned(p, sub) != 1 {
			t.Errorf("want one warning for %q: %v", sub, p.Warnings)
		}
	}
	// hidden draws nothing
	p = page(t, "before\n\n```{toctree}\n:hidden:\n\nguide/start\n```\n\nafter\n")
	lacks(t, p.HTML, "Getting started")
	// hostile entries
	p = page(t, "```{toctree}\n<script>alert(1)</script> <guide/start>\n<img src=x onerror=alert(1)>\n```\n")
	inert(t, p.HTML)
	// an empty toctree warns
	p = page(t, ":::toctree\n:::\n")
	if len(p.Warnings) != 1 {
		t.Errorf("empty toctree: %v", p.Warnings)
	}
}

func TestKitClasses(t *testing.T) {
	p := page(t, "```{toctree}\nguide/start\n```\n")
	contains(t, p.HTML, "zen-block")
}

func TestParentFolderStaysInsideTheFolder(t *testing.T) {
	r := folder(t)
	p, err := r.Render("guide/p.md", []byte("{doc}`../plain` {doc}`start` {doc}`../../plain`\n"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, p.HTML, `data-path="plain.md"`, `data-path="guide/start.md"`)
	if strings.Count(p.HTML, `data-zen-link="internal"`) != 2 {
		t.Errorf("only the two inside the folder link:\n%s", p.HTML)
	}
	if warned(p, "{doc} needs") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

// ---- toctree: sidebar links, root paths, self, glob, reversed, numbered, maxdepth ----

// tocRenderer makes a folder of files (MyST on) and a renderer that also gives
// built-ins Context.Pages, answered from the files.
func tocRenderer(t *testing.T, files map[string]string) *render.Renderer {
	t.Helper()
	dir := t.TempDir()
	if _, ok := files[".zenmd.yml"]; !ok {
		files[".zenmd.yml"] = "markdown:\n  dialects: [myst]\n"
	}
	var names []string
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(n, ".md") {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	dr, err := dialects.NewRegistry(myst.New())
	if err != nil {
		t.Fatal(err)
	}
	pages := func(glob string) []plugins.PageInfo {
		var out []plugins.PageInfo
		for _, n := range names {
			if plugins.MatchGlob(glob, n) {
				title, _, _ := strings.Cut(strings.TrimPrefix(files[n], "# "), "\n")
				out = append(out, plugins.PageInfo{Path: n, Title: title})
			}
		}
		return out
	}
	return render.New(reg, config.Load("", dir), ws).WithDialects(dr).WithPages(pages, nil)
}

func tocRender(t *testing.T, files map[string]string, at, src string) render.Page {
	t.Helper()
	p, err := tocRenderer(t, files).Render(at, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// order is the link texts of the page, in order.
func order(h string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<a [^>]*>(.*?)</a>`).FindAllStringSubmatch(h, -1) {
		out = append(out, m[1])
	}
	return out
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// fakeCtx is a Context over a set of page paths, to call BlockLinks directly.
func fakeCtx(at string, pages ...string) plugins.Context {
	has := func(p string) bool {
		for _, x := range pages {
			if x == p {
				return true
			}
		}
		return false
	}
	return plugins.Context{
		Path: at,
		PageTitle: func(p string) (string, bool) {
			j := path.Join(path.Dir(at), p)
			return p, has(j) || has(j+".md")
		},
		Pages: func(glob string) []plugins.PageInfo {
			var out []plugins.PageInfo
			sorted := append([]string(nil), pages...)
			sort.Strings(sorted)
			for _, x := range sorted {
				if plugins.MatchGlob(glob, x) {
					out = append(out, plugins.PageInfo{Path: x})
				}
			}
			return out
		},
	}
}

func blockLinks(t *testing.T, ctx plugins.Context, attrs map[string]string, body string) []string {
	t.Helper()
	h, ok := New().(plugins.LinkHook)
	if !ok {
		t.Fatal("xref is not a plugins.LinkHook")
	}
	if attrs == nil {
		attrs = map[string]string{}
	}
	return h.BlockLinks(ctx, plugins.Block{Name: "toctree", Body: body, Attrs: attrs})
}

func TestToctreeHiddenLinks(t *testing.T) {
	files := map[string]string{"a.md": "# A\n", "b.md": "# B\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n:hidden:\n\na\nB page <b>\n```\n")
	lacks(t, p.HTML, "<a ", "<ul>")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	got := blockLinks(t, fakeCtx("index.md", "a.md", "b.md"), map[string]string{"hidden": ""}, "a\nB page <b>\nnope\nhttps://example.com\nself\n")
	same(t, got, []string{"a", "b"})
}

func TestToctreeRootPath(t *testing.T) {
	r := folder(t)
	p, err := r.Render("guide/sub/p.md", []byte("```{toctree}\n/guide/start\nThe plain one </plain>\n/../x\n/guide/../../x\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	contains(t, p.HTML, `data-path="guide/start.md"`, `data-path="plain.md"`, ">Getting started</a>", ">The plain one</a>")
	if warned(p, "toctree:") != 2 {
		t.Errorf("want two warnings, got %v", p.Warnings)
	}
	got := blockLinks(t, fakeCtx("guide/sub/p.md", "guide/start.md"), nil, "/guide/start\n/../x\n")
	same(t, got, []string{"../start"})
}

func TestToctreeSelf(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\nself\na\nThis page <self>\n```\n")
	same(t, order(p.HTML), []string{"Home", "A", "This page"})
	contains(t, p.HTML, `data-path="index.md"`)
	same(t, blockLinks(t, fakeCtx("index.md", "index.md", "a.md"), nil, "self\na\n"), []string{"a"})
}

func TestToctreeGlob(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "guide/start.md": "# Start\n", "guide/advanced.md": "# Advanced\n", "guide/sub/deep.md": "# Deep\n", "plain.md": "# Plain\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n:glob:\n\nguide/*\nplain\n*\n```\n")
	// path order, the page itself left out, the plain entry stays plain
	same(t, order(p.HTML), []string{"Advanced", "Start", "Plain", "Plain"})
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	// from the root, and beyond
	p = tocRender(t, files, "guide/start.md", "```{toctree}\n:glob:\n\n/guide/sub/*\n*\n```\n")
	same(t, order(p.HTML), []string{"Deep", "Advanced"})
	ctx := fakeCtx("index.md", "index.md", "guide/start.md", "guide/advanced.md", "x.md")
	same(t, blockLinks(t, ctx, map[string]string{"glob": ""}, "guide/*\n"), []string{"guide/advanced.md", "guide/start.md"})
	// never outside the folder
	p = tocRender(t, files, "index.md", "```{toctree}\n:glob:\n\n../*\n/../*\n```\n")
	lacks(t, p.HTML, "<a ")
	if warned(p, "toctree:") < 2 {
		t.Errorf("warnings %v", p.Warnings)
	}
	same(t, blockLinks(t, ctx, map[string]string{"glob": ""}, "../*\n"), nil)
	// a pattern with a limit
	var many []string
	for i := 0; i < 6000; i++ {
		many = append(many, "d/"+strconv.Itoa(10000+i)+".md")
	}
	if n := len(blockLinks(t, fakeCtx("index.md", many...), map[string]string{"glob": ""}, "d/*\n")); n != plugins.MaxPages {
		t.Errorf("5000 at most, got %d", n)
	}
}

func TestToctreeGlobNoMatch(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "plain.md": "# Plain\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n:glob:\n\nnothing/*\nplain\n```\n")
	if warned(p, "nothing/* matches no page") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
	contains(t, p.HTML, ">Plain</a>")
	// without :glob: a pattern is a warning, as before
	p = tocRender(t, files, "index.md", "```{toctree}\n*\nplain\n```\n")
	if warned(p, "toctree:") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
	same(t, order(p.HTML), []string{"Plain"})
}

func TestToctreeReversed(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n", "b.md": "# B\n", "c.md": "# C\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n:reversed:\n\nc\na\nb\n```\n")
	same(t, order(p.HTML), []string{"B", "A", "C"})
	p = tocRender(t, files, "index.md", "```{toctree}\n:glob:\n:reversed:\n\n?.md\n```\n")
	same(t, order(p.HTML), []string{"C", "B", "A"})
	ctx := fakeCtx("index.md", "a.md", "b.md", "c.md")
	same(t, blockLinks(t, ctx, map[string]string{"reversed": ""}, "c\na\nb\n"), []string{"b", "a", "c"})
}

func TestToctreeNumbered(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n"}
	for _, opt := range []string{":numbered:", ":numbered: 2"} {
		p := tocRender(t, files, "index.md", "```{toctree}\n"+opt+"\n\na\n```\n")
		contains(t, p.HTML, "<ol>", "</ol>")
		lacks(t, p.HTML, "<ul>")
	}
	contains(t, tocRender(t, files, "index.md", "```{toctree}\na\n```\n").HTML, "<ul>")
}

var chain = map[string]string{
	"index.md": "# Home\n",
	"a.md":     "# A\n\n```{toctree}\nb\n```\n",
	"b.md":     "# B\n\n```{toctree}\nc\n```\n",
	"c.md":     "# C\n\n```{toctree}\nd\n```\n",
	"d.md":     "# D\n\n```{toctree}\ne\n```\n",
	"e.md":     "# E\n",
}

func TestToctreeMaxdepth(t *testing.T) {
	cases := map[string][]string{
		"":                           {"A"},
		":maxdepth: 1":               {"A"},
		":maxdepth: 2":               {"A", "B"},
		":maxdepth: 3":               {"A", "B", "C"},
		":maxdepth: 4":               {"A", "B", "C", "D"},
		":maxdepth: 9":               {"A", "B", "C", "D"},
		":maxdepth: 2\n:titlesonly:": {"A", "B"},
	}
	for opt, want := range cases {
		p := tocRender(t, chain, "index.md", "```{toctree}\n"+opt+"\n\na\n```\n")
		same(t, order(p.HTML), want)
		if len(p.Warnings) != 0 {
			t.Errorf("%q: warnings %v", opt, p.Warnings)
		}
	}
	// nested lists in the same block
	p := tocRender(t, chain, "index.md", "```{toctree}\n:maxdepth: 3\n\na\n```\n")
	if strings.Count(p.HTML, "<ul>") != 3 || strings.Count(p.HTML, "zx-toctree") != 1 {
		t.Errorf("nesting:\n%s", p.HTML)
	}
	// the zen form reads the same
	p = tocRender(t, chain, "index.md", ":::toctree{maxdepth=2}\na\n:::\n")
	same(t, order(p.HTML), []string{"A", "B"})
}

func TestToctreeMaxdepthBad(t *testing.T) {
	for _, v := range []string{"x", "2.5", "", "-"} {
		p := tocRender(t, chain, "index.md", "```{toctree}\n:maxdepth: "+v+"\n\na\n```\n")
		if warned(p, "maxdepth") != 1 {
			t.Errorf("%q: warnings %v", v, p.Warnings)
		}
		same(t, order(p.HTML), []string{"A"})
	}
}

func TestToctreeMaxdepthCycle(t *testing.T) {
	files := map[string]string{
		"index.md": "# Home\n",
		"x.md":     "# X\n\n```{toctree}\ny\nx\nindex\n```\n",
		"y.md":     "# Y\n\n```{toctree}\nx\n```\n",
	}
	p := tocRender(t, files, "index.md", "```{toctree}\n:maxdepth: 4\n\nx\n```\n")
	same(t, order(p.HTML), []string{"X", "Y"})
	// a page that lists itself
	p = tocRender(t, files, "x.md", "```{toctree}\n:maxdepth: 4\n\nx\ny\n```\n")
	same(t, order(p.HTML), []string{"X", "Y", "Home", "Y"})
}

func TestToctreeIncludeHidden(t *testing.T) {
	files := map[string]string{
		"index.md": "# Home\n",
		"a.md":     "# A\n\n```{toctree}\n:hidden:\n\nb\n```\n\n```{toctree}\nc\n```\n",
		"b.md":     "# B\n",
		"c.md":     "# C\n",
	}
	p := tocRender(t, files, "index.md", "```{toctree}\n:maxdepth: 2\n\na\n```\n")
	same(t, order(p.HTML), []string{"A", "C"})
	p = tocRender(t, files, "index.md", "```{toctree}\n:maxdepth: 2\n:includehidden:\n\na\n```\n")
	same(t, order(p.HTML), []string{"A", "B", "C"})
}

func TestToctreeMaxdepthLimit(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n"}
	var big strings.Builder
	big.WriteString("# Big\n\n```{toctree}\n")
	for i := 0; i < 300; i++ {
		name := "p" + strconv.Itoa(i)
		files[name+".md"] = "# " + name + "\n"
		big.WriteString(name + "\n")
	}
	big.WriteString("```\n")
	files["big.md"] = big.String()
	p := tocRender(t, files, "index.md", "```{toctree}\n:maxdepth: 2\n\nbig\n```\n")
	if n := len(order(p.HTML)); n < 2 || n > 1+200 {
		t.Errorf("nested entries: %d", n)
	}
}

func TestToctreeTitlesOnly(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n:titlesonly:\n\na\n```\n")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	p = tocRender(t, files, "index.md", "```{toctree}\n:titlesonly:\n:bogus: 1\n\na\n```\n")
	if warned(p, "bogus") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestToctreeBroken(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\na\nmissing\n../out\n```\n")
	same(t, order(p.HTML), []string{"A"})
	if warned(p, "toctree:") != 2 {
		t.Errorf("warnings %v", p.Warnings)
	}
	same(t, blockLinks(t, fakeCtx("index.md", "a.md"), nil, "a\nmissing\n../out\n"), []string{"a"})
	// nothing left
	p = tocRender(t, files, "index.md", "```{toctree}\nmissing\n```\n")
	if warned(p, "toctree has no entries to list") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestToctreeTitleEscaped(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n", "a.md": "# A\n"}
	p := tocRender(t, files, "index.md", "```{toctree}\n<b onmouseover=x>hi</b> <a>\na <b> <a>\n```\n")
	inert(t, p.HTML)
	contains(t, p.HTML, "a &lt;b&gt;")
	lacks(t, p.HTML, "<b>", "<b ")
}
