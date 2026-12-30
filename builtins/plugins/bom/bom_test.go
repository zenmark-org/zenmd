package bom

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

const partsFile = `currency: EUR
groups: [Electronics, Enclosure]
parts:
  - {id: screw, name: M3 screw, group: Enclosure, qty: 4, cost: 0.05}
  - {id: resistor, name: Resistor, refs: [R1, R2], value: 330 Ω, group: Electronics, status: have, cost: 0.10, supplier: Shop, url: "https://example.com/r?a=1&b=2", used: LED current}
  - {id: led, name: LED, group: Electronics, status: ordered}
  - {id: evil, name: "<img src=x onerror=alert(1)> | *a*", used: "<script>x</script>", value: "**v**", supplier: Bad, url: "javascript:alert(1)"}
`

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	if _, ok := files[".zenmd.yml"]; !ok { // bom is off by default: a hardware folder turns it on
		files[".zenmd.yml"] = "plugins:\n  bom: {}\n"
	}
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func base(extra map[string]string) map[string]string {
	m := map[string]string{"hardware/parts.yml": partsFile, "README.md": "# Home\n"}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// page renders the markdown src as the page at name of the folder, through the sanitiser.
func page(t *testing.T, root, name, src string) render.Page {
	t.Helper()
	ws, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	gp := filepath.Join(t.TempDir(), "none.yml")
	p, err := render.New(reg, config.Load(gp, root), ws).Render(name, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func body(t *testing.T, root, attrs string) string {
	t.Helper()
	return page(t, root, "docs/index.md", ":::bom"+attrs+"\n:::\n").HTML
}

func want(t *testing.T, got string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(got, s) {
			t.Errorf("missing %q in\n%s", s, got)
		}
	}
}

func not(t *testing.T, got string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if strings.Contains(got, s) {
			t.Errorf("unwanted %q in\n%s", s, got)
		}
	}
}

// view is the part of the page that is the table or the cards.
func view(s, class string) string {
	i := strings.Index(s, `<div class="`+class+`">`)
	if i < 0 {
		return ""
	}
	s = s[i:]
	if class == "zb-table" {
		if j := strings.Index(s, `<div class="zb-cards">`); j > 0 {
			return s[:j]
		}
	}
	return s
}

func TestManifest(t *testing.T) {
	r := plugins.NewRegistry()
	if err := r.Register(New()); err != nil {
		t.Fatal(err)
	}
	m := New().Manifest()
	if m.ID != "bom" || m.Category != "figures" {
		t.Errorf("manifest %+v", m)
	}
	if _, ok := New().(plugins.PageCheckHook); !ok {
		t.Error("no PageCheckHook")
	}
}

func TestTable(t *testing.T) {
	root := folder(t, base(map[string]string{"docs/wiki/parts/resistor.md": "# Resistor\n"}))
	got := body(t, root, "")
	want(t, got, "zb-view-table")
	tb := view(got, "zb-table")
	want(t, tb,
		">Electronics</caption>", ">Enclosure</caption>", ">Other</caption>",
		">Status</th>", ">Part</th>", ">Refs</th>", ">Qty</th>", ">Cost</th>", ">Used for</th>",
		`data-part="resistor"`, `data-refs="R1 R2"`, "330 Ω", "LED current", "€0.10",
		`class="zen-tick"`, "checked", "ordered",
		`href="https://example.com/r?a=1&amp;b=2"`, "Shop",
		`data-path="docs/wiki/parts/resistor.md"`,
		"2 parts · 1 in hand · €0.20", "1 part · 0 in hand · €0.20",
		"Total: 4 parts · 1 in hand · €0.40",
		"&lt;img src=x onerror=alert(1)&gt; | *a*", "javascript:alert(1)",
	)
	not(t, got, "<script", "<img src=x", `href="javascript`, "<em>", "<strong>v")
	if e, n := strings.Index(tb, ">Electronics<"), strings.Index(tb, ">Enclosure<"); e > n || n > strings.Index(tb, ">Other<") {
		t.Error("group order")
	}

	// No part has a cost: no column, no money in the totals.
	root = folder(t, map[string]string{"hardware/parts.yml": "parts:\n  - {id: a, name: A}\n"})
	got = body(t, root, "")
	not(t, got, ">Cost</th>", "0.00")
	want(t, got, "Total: 1 part · 0 in hand", `data-refs=""`)

	// An empty file and a missing one.
	for _, files := range []map[string]string{{"hardware/parts.yml": ""}, {"a.md": "x"}} {
		got = body(t, folder(t, files), "")
		want(t, got, "No parts yet. Add them to hardware/parts.yml.")
		not(t, got, "<table", "Total:", "zen-plugin-error")
	}
}

func TestCards(t *testing.T) {
	root := folder(t, base(map[string]string{"assets/images/parts/resistor.png": "png", "docs/wiki/parts/resistor.md": "# R\n"}))
	got := body(t, root, "{view=cards}")
	want(t, got, "zb-view-cards")
	c := view(got, "zb-cards")
	want(t, c,
		`src="/_ws/assets/images/parts/resistor.png"`, `loading="lazy"`,
		"× 4", "× 2", "× 1", "R1 R2", "330 Ω",
		"zen-status zen-status-done", ">have</span>", "zen-status-in-progress", ">ordered</span>", "zen-status-specified", ">needed</span>",
		`data-part="screw"`, `data-refs="R1 R2"`, ">Electronics<",
		`<span class="zb-noimg">LED</span>`,
		"&lt;img src=x onerror",
	)
	not(t, got, "<img src=x", "<script", "javascript:alert(1)\"")
	if !regexp.MustCompile(`<a [^>]*data-path="docs/wiki/parts/resistor\.md"[^>]*>\s*<span class="zb-pic">`).MatchString(c) {
		t.Errorf("a card with a page is a link:\n%s", c)
	}
	if strings.Count(c, "<a ") != 1 || strings.Count(c, "<img") != 1 {
		t.Errorf("one link and one picture:\n%s", c)
	}
	// A card with no picture names the part once.
	if strings.Count(c, ">LED<") != 1 {
		t.Errorf("LED named once:\n%s", c)
	}
}

func TestNoSwitch(t *testing.T) {
	root := folder(t, base(nil))
	got := body(t, root, "")
	want(t, got, "zb-switchable", `class="zb-table"`, `class="zb-cards"`)
	for _, v := range []string{"table", "cards"} {
		got = body(t, root, "{view="+v+" switch=false}")
		not(t, got, "zb-switchable")
		other := map[string]string{"table": "cards", "cards": "table"}[v]
		not(t, got, `class="zb-`+other+`"`)
		want(t, got, `class="zb-`+v+`"`)
		sf := New().(plugins.ScriptFree)
		if !sf.ScriptFree(got) {
			t.Error("no script is needed")
		}
	}
	if New().(plugins.ScriptFree).ScriptFree(body(t, root, "")) {
		t.Error("the switch needs the script")
	}
	// An unknown view warns and shows the table.
	p := page(t, root, "a.md", ":::bom{view=grid}\n:::\n")
	want(t, p.HTML, "zb-view-table")
	want(t, strings.Join(p.Warnings, "\n"), "view")
}

func TestSource(t *testing.T) {
	one := func(id string) string { return "parts:\n  - {id: " + id + ", name: " + id + "}\n" }
	outside := folder(t, map[string]string{"secret.yml": one("secret")})
	root := folder(t, map[string]string{
		"hardware/parts.yml": one("default"), "cfg/list.yml": one("fromcfg"), "docs/near.csv": "id,name\nnear,Near\n",
		"notes.txt": "x",
	})
	if err := os.Symlink(filepath.Join(outside, "secret.yml"), filepath.Join(root, "link.yml")); err != nil {
		t.Skip("no symlinks")
	}
	want(t, body(t, root, ""), `data-part="default"`)
	want(t, body(t, root, "{src=near.csv}"), `data-part="near"`)
	want(t, body(t, root, "{src=/cfg/list.yml}"), `data-part="fromcfg"`)
	for _, src := range []string{"/link.yml", "../../secret.yml", "/notes.txt"} {
		got := body(t, root, "{src="+src+"}")
		want(t, got, "zen-plugin-error")
		not(t, got, `data-part="secret"`)
	}
	// The plugin option, from the folder's root, and the block over it.
	if err := os.WriteFile(filepath.Join(root, ".zenmd.yml"), []byte("plugins:\n  bom:\n    src: cfg/list.yml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want(t, body(t, root, ""), `data-part="fromcfg"`)
	want(t, body(t, root, "{src=near.csv}"), `data-part="near"`)
}

func TestFilters(t *testing.T) {
	root := folder(t, base(nil))
	got := body(t, root, "{group=Electronics}")
	want(t, got, `data-part="resistor"`, `data-part="led"`, "Total: 2 parts · 1 in hand · €0.20")
	not(t, got, `data-part="screw"`)
	got = body(t, root, `{status="ordered, have"}`)
	want(t, got, `data-part="resistor"`, `data-part="led"`)
	not(t, got, `data-part="screw"`, `data-part="evil"`)
	got = body(t, root, "{group=Nothing}")
	want(t, got, "No parts match.")
	p := page(t, root, "a.md", ":::bom{status=lost colour=red}\n:::\n")
	want(t, strings.Join(p.Warnings, "\n"), "lost", "colour")
}

func TestPictures(t *testing.T) {
	outside := folder(t, map[string]string{"o.png": "png"})
	root := folder(t, map[string]string{
		"hardware/parts.yml": `parts:
  - {id: own, name: Own, image: img/a b.png}
  - {id: byid, name: ById}
  - {id: two, name: Two}
  - {id: climb, name: Climb, image: ../../o.png}
  - {id: linked, name: Linked}
  - {id: text, name: Text, image: parts.yml}
`,
		"hardware/img/a b.png": "png", "assets/images/parts/ById.WEBP": "w", "assets/images/parts/two.svg": "s",
		"assets/images/parts/two.jpg": "j", "assets/images/parts/own.png": "p", "pics/byid.png": "p",
	})
	if err := os.Symlink(filepath.Join(outside, "o.png"), filepath.Join(root, "assets/images/parts/linked.png")); err != nil {
		t.Skip("no symlinks")
	}
	got := body(t, root, "{view=cards}")
	want(t, got, `src="/_ws/hardware/img/a%20b.png"`, `src="/_ws/assets/images/parts/ById.WEBP"`, `src="/_ws/assets/images/parts/two.jpg"`)
	want(t, got, ">Climb</span>", ">Linked</span>", ">Text</span>")
	not(t, got, "o.png", "linked.png", "parts.yml\"")
	got = body(t, root, "{view=cards images=pics}")
	want(t, got, `src="/_ws/pics/byid.png"`)
	not(t, got, "ById.WEBP")
	not(t, body(t, root, "{view=cards images=../x}"), "ById.WEBP")

	probs := check(t, root, "a.md", ":::bom\n:::\n")
	for _, s := range []string{"climb", "text"} {
		if !has(probs, "warning", `image of "`+s+`"`) {
			t.Errorf("no warning for %s: %v", s, probs)
		}
	}
}

func TestPages(t *testing.T) {
	outside := folder(t, map[string]string{"o.md": "# O\n"})
	root := folder(t, map[string]string{
		"hardware/parts.yml": `parts:
  - {id: own, name: Own, page: notes/own.md}
  - {id: byid, name: ById}
  - {id: gone, name: Gone, page: nope.md}
  - {id: climb, name: Climb, page: ../../o.md}
  - {id: linked, name: Linked}
`,
		"hardware/notes/own.md": "# Own\n", "docs/wiki/parts/byid.md": "# B\n", "p/byid.md": "# B\n",
	})
	if err := os.Symlink(filepath.Join(outside, "o.md"), filepath.Join(root, "docs/wiki/parts/linked.md")); err != nil {
		t.Skip("no symlinks")
	}
	got := body(t, root, "")
	want(t, got, `data-path="hardware/notes/own.md"`, `data-path="docs/wiki/parts/byid.md"`)
	not(t, got, "nope.md", "o.md", "linked.md")
	want(t, body(t, root, "{pages=p}"), `data-path="p/byid.md"`)
	probs := check(t, root, "a.md", ":::bom\n:::\n")
	for _, s := range []string{"gone", "climb"} {
		if !has(probs, "warning", `page of "`+s+`"`) {
			t.Errorf("no warning for %s: %v", s, probs)
		}
	}
}

// check runs CheckPage with a ReadFile over the folder.
func check(t *testing.T, root, name, src string) []plugins.Problem {
	t.Helper()
	ctx := plugins.Context{Path: name, Workspace: root, Config: map[string]any{}, ReadFile: func(p string) ([]byte, error) {
		rel, err := plugins.ResolvePath(name, p)
		if err != nil {
			return nil, err
		}
		return fs.ReadFile(os.DirFS(root), rel)
	}}
	return New().(plugins.PageCheckHook).CheckPage(ctx, nil, []byte(src))
}

func has(ps []plugins.Problem, sev, sub string) bool {
	for _, p := range ps {
		if p.Severity == sev && strings.Contains(p.Message, sub) {
			return true
		}
	}
	return false
}

func TestCheckPage(t *testing.T) {
	root := folder(t, map[string]string{
		"hardware/parts.yml": "parts:\n  - {id: a, name: A}\n  - {id: a, name: B, status: lost}\n",
		"other.csv":          "id,name,cost\nx,X,abc\n",
	})
	src := "---\ntitle: x\n---\n# P\n\n```md\n:::bom{src=/nope.yml}\n```\n\n:::bom\n:::\n\n:::note\n```{bom}\n:src: /other.csv\n```\n:::\n\n:::bom{view=cards}\n:::\n"
	probs := check(t, root, "a.md", src)
	if len(probs) != 3 {
		t.Fatalf("problems: %+v", probs)
	}
	if !has(probs, "error", `hardware/parts.yml:3: duplicate id "a"`) || !has(probs, "warning", "unknown status") || !has(probs, "warning", `other.csv:2: cost "abc"`) {
		t.Errorf("%+v", probs)
	}
	if probs[0].Line != 10 {
		t.Errorf("line of the block: %+v", probs[0])
	}
	if p := check(t, root, "a.md", "# no block\n"); len(p) != 0 {
		t.Errorf("%+v", p)
	}
	if p := check(t, root, "a.md", ":::bom{src=missing.yml}\n:::\n"); !has(p, "error", "missing.yml") {
		t.Errorf("missing: %+v", p)
	}
	big := folder(t, map[string]string{"hardware/parts.yml": "parts:\n" + strings.Repeat("#", 1<<20)})
	ctx := page(t, big, "a.md", ":::bom\n:::\n")
	want(t, ctx.HTML, "zen-plugin-error", "1 MB")
}

func TestAssets(t *testing.T) {
	a := New().(plugins.AssetProvider)
	for _, f := range append(append([]string{}, a.Entry().CSS...), a.Entry().JS...) {
		if _, err := fs.Stat(a.Assets(), f); err != nil {
			t.Error(err)
		}
	}
	css, _ := fs.ReadFile(a.Assets(), "bom.css")
	if m := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`).Find(css); m != nil {
		t.Errorf("colour %s", m)
	}
}

func TestLargeAndOddPaths(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("id,name,url,page\nodd,Odd,https://example.com/a?b=1&c=(2),my notes/a & b.md\n")
	for i := range 1999 {
		fmt.Fprintf(&sb, "p%d,Part %d,https://example.com/%d,\n", i, i, i)
	}
	root := folder(t, map[string]string{"hardware/parts.csv": sb.String(), "hardware/my notes/a & b.md": "# A\n"})
	p := page(t, root, "docs/deep/index.md", ":::bom{src=/hardware/parts.csv}\n:::\n")
	want(t, p.HTML, `data-path="hardware/my notes/a &amp; b.md"`, `href="https://example.com/a?b=1&amp;c=(2)"`, "Total: 2000 parts")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings: %v", p.Warnings)
	}
}
