package layouts

// Tests for the built-in "spec" layout (builtins/layouts/spec) and its page
// template (builtins/pagetemplates/spec.yml). The layout is loaded from its
// folder, not through IDs: registering it (embed line and IDs) is the lead's
// integration step.

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/config"
	core "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/structure"
)

func loadSpec(t *testing.T) *core.Layout {
	t.Helper()
	l, err := core.LoadFS(os.DirFS("spec"), "spec")
	if err != nil {
		t.Fatalf("the spec layout does not load: %v", err)
	}
	return l
}

func specRender(t *testing.T, path, src string) render.Page {
	t.Helper()
	reg := core.NewRegistry()
	reg.SetAssetVersion("0.0-test")
	if err := reg.Register(load("article")); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(loadSpec(t)); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(plugins.NewRegistry(), (*config.Config)(nil), nil).WithLayouts(reg, nil).Render(path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func specTemplate(t *testing.T) *structure.Template {
	t.Helper()
	l := loadSpec(t)
	tpl, err := structure.ParseLayout("spec", l.Manifest().Structure)
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

func specCheck(t *testing.T, src string) []structure.Problem {
	t.Helper()
	return structure.Check(structure.Analyse([]byte(src)), nil, specTemplate(t))
}

func specProblems(ps []structure.Problem) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "%s %s: %s | ", p.Severity, p.Rule, p.Message)
	}
	return b.String()
}

// the nine sections, in the order the layout asks for them
var specSections = []string{"Purpose", "Behaviour", "Architecture", "Interfaces", "Tests", "UI", "Security", "Notes", "Prompt"}

func specBody(order ...string) string {
	if len(order) == 0 {
		order = specSections
	}
	var b strings.Builder
	b.WriteString("# plugins/specs\n\n")
	for _, s := range order {
		fmt.Fprintf(&b, "## %s\n\n", s)
		if s == "Tests" {
			b.WriteString("| # | Behaviour | Test |\n|---|---|---|\n| 1 | It works | `a_test.go: TestA` |\n\n")
		} else {
			b.WriteString("Text.\n\n")
		}
	}
	return b.String()
}

const specFront = "---\nlayout: spec\nstatus: in-progress\nwave: 80\ndepends-on: [engine/page-query]\nowns: [\"builtins/plugins/specs/**\"]\ntarget: 0.9.0\nbranch: feature/plugins-specs\n---\n"

// 1: the header shows the fields; missing ones are left out; status defaults to draft.
func TestSpecHeader(t *testing.T) {
	l := loadSpec(t)
	m := l.Manifest()
	if m.ID != "spec" || len(m.Requires) != 1 || m.Requires[0] != "specs" || !l.HasTemplate() || !l.HasScript() {
		t.Errorf("manifest: %+v", m)
	}
	p := specRender(t, "specs/plugins/specs/spec.md", specFront+specBody())
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	for _, w := range []string{
		`<dl`, `zen-status zen-status-in-progress`, `>In progress<`,
		`>Wave<`, `>80<`, `>Target<`, `>0.9.0<`, `>Branch<`, `>feature/plugins-specs<`,
		`>Depends on<`, `engine/page-query`, `>Owns<`, `builtins/plugins/specs/**`,
		`data-zen-layout="spec"`, `class="zen-block`,
	} {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("header lacks %q in %s", w, p.HTML)
		}
	}
	// The header is the plugin kit's frame, not a card: the cards plugin styles .zen-card as a column, which on a page
	// with a card stretched the facts to 24em tall and pushed Copy Prompt to the bottom.
	if strings.Contains(p.HTML, "zen-card") {
		t.Errorf("the header must not use the cards plugin's class zen-card: %s", p.HTML)
	}
	// the header sits above the title
	if h, i := strings.Index(p.HTML, "<dl"), strings.Index(p.HTML, "<h1"); h < 0 || i < 0 || h > i {
		t.Errorf("the header must come before the page title: dl %d h1 %d", h, i)
	}
	if noVer(p.Assets.JS) != "/_layouts/spec/spec.js" || noVer(p.Assets.CSS) != "/_layouts/spec/spec.css" {
		t.Errorf("assets %+v", p.Assets)
	}

	// nothing set: the card still shows, status draft, the other keys left out
	bare := specRender(t, "specs/x/spec.md", "---\nlayout: spec\n---\n# x\n")
	if !strings.Contains(bare.HTML, `zen-status zen-status-draft`) || !strings.Contains(bare.HTML, ">Draft<") {
		t.Errorf("a missing status is draft: %s", bare.HTML)
	}
	for _, w := range []string{">Wave<", ">Target<", ">Branch<", ">Depends on<", ">Owns<"} {
		if strings.Contains(bare.HTML, w) {
			t.Errorf("a missing key is left out, found %q in %s", w, bare.HTML)
		}
	}
	// an empty list is left out too
	empty := specRender(t, "specs/x/spec.md", "---\nlayout: spec\ndepends-on: []\nowns: []\n---\n# x\n")
	if strings.Contains(empty.HTML, ">Owns<") || strings.Contains(empty.HTML, ">Depends on<") {
		t.Errorf("empty lists are left out: %s", empty.HTML)
	}

	// a status in another case is unknown: shown as written, with the other style
	up := specRender(t, "specs/x/spec.md", "---\nlayout: spec\nstatus: Done\n---\n# x\n")
	if !strings.Contains(up.HTML, "zen-status-other") || strings.Contains(up.HTML, "zen-status-done") || !strings.Contains(up.HTML, ">Done<") {
		t.Errorf("Done is Other: %s", up.HTML)
	}
	labels := map[string]string{"draft": "Draft", "specified": "Specified", "in-progress": "In progress", "done": "Done"}
	if odd := specRender(t, "specs/x/spec.md", "---\nlayout: spec\nstatus: someday\n---\n# x\n"); !strings.Contains(odd.HTML, ">someday<") || !strings.Contains(odd.HTML, "zen-status-other") {
		t.Errorf("an unknown status shows as written: %s", odd.HTML)
	}
	for _, s := range []string{"draft", "specified", "in-progress", "done"} {
		q := specRender(t, "specs/x/spec.md", "---\nlayout: spec\nstatus: "+s+"\n---\n# x\n")
		if !strings.Contains(q.HTML, "zen-status-"+s+`"`) || !strings.Contains(q.HTML, ">"+labels[s]+"<") {
			t.Errorf("status %s: %s", s, q.HTML)
		}
	}

	// 50 owned paths all show, in a list the CSS wraps
	var owns []string
	for i := 0; i < 50; i++ {
		owns = append(owns, fmt.Sprintf("pkg/p%d/**", i))
	}
	many := specRender(t, "specs/x/spec.md", "---\nlayout: spec\nowns: ["+strings.Join(owns, ", ")+"]\n---\n# x\n")
	for _, o := range owns {
		if !strings.Contains(many.HTML, o) {
			t.Fatalf("owns entry %s missing", o)
		}
	}
	css, _ := os.ReadFile("spec/spec.css")
	if !regexp.MustCompile(`flex-wrap:\s*wrap`).Match(css) {
		t.Error("the lists must wrap (flex-wrap: wrap)")
	}
}

// 2 (Go side): the template can't check an id, so it prints depends-on as text and the script links the valid ones.
func TestSpecDependsLinks(t *testing.T) {
	p := specRender(t, "specs/plugins/specs/spec.md", "---\nlayout: spec\ndepends-on: [engine/page-query, ../../etc/passwd, \"javascript:alert(1)\"]\nlayoutOptions: { root: docs/specs }\n---\n# x\n")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	for _, w := range []string{`class="zl-spec-dep"`, ">engine/page-query<", ">../../etc/passwd<", `&#34;root&#34;:&#34;docs/specs&#34;`} {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("missing %q in %s", w, p.HTML)
		}
	}
	if strings.Contains(p.HTML, "<a ") || strings.Contains(p.HTML, "href=") {
		t.Errorf("Go makes no dependency link (the script does): %s", p.HTML)
	}
	// the root defaults to specs
	d := specRender(t, "specs/x/spec.md", "---\nlayout: spec\ndepends-on: [a/b]\n---\n# x\n")
	if !strings.Contains(d.HTML, `&#34;root&#34;:&#34;specs&#34;`) {
		t.Errorf("default root: %s", d.HTML)
	}
}

// 3: the body reads as docs does: a reading column and an On this page rail of h2 and h3.
func TestSpecBody(t *testing.T) {
	p := specRender(t, "specs/x/spec.md", specFront+specBody()+"### Detail\n\nMore.\n\n#### Deep\n\nx\n")
	for _, w := range []string{`zl-spec-text`, `On this page`, `href="#purpose"`, `href="#behaviour"`, `href="#detail"`, `<h1`, `<h2`} {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("missing %q in %s", w, p.HTML)
		}
	}
	if strings.Contains(p.HTML, `href="#deep"`) {
		t.Error("the rail lists h2 and h3 only")
	}
	if n := strings.Count(p.HTML, "<h1"); n != 1 {
		t.Errorf("the title shows %d times", n)
	}
	css, _ := os.ReadFile("spec/spec.css")
	for _, w := range []string{"grid-template-columns", "68ch", "position: sticky"} {
		if !strings.Contains(string(css), w) {
			t.Errorf("css lacks the docs-like %q", w)
		}
	}
}

// 5: the button is hidden in print; the header prints as a plain bordered box.
func TestSpecPrintCSS(t *testing.T) {
	b, err := os.ReadFile("spec/spec.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	i := strings.Index(css, "@media print")
	if i < 0 {
		t.Fatal("no @media print rules")
	}
	print := css[i:]
	if !regexp.MustCompile(`\.zl-spec-actions[^{}]*\{[^}]*display:\s*none`).MatchString(print) {
		t.Errorf("print must hide the button row: %s", print)
	}
	if !regexp.MustCompile(`\.zl-spec-head[^{}]*\{[^}]*border:\s*1px solid`).MatchString(print) {
		t.Errorf("print draws the header as a bordered box: %s", print)
	}
	for _, w := range []string{"prefers-reduced-motion", "forced-colors"} {
		if !strings.Contains(css, w) {
			t.Errorf("css lacks %s", w)
		}
	}
	// tokens only; the badge belongs to plugins/specs
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(`).MatchString(css) {
		t.Error("black and white tokens only: no hex, rgb or hsl")
	}
	if regexp.MustCompile(`\.zen-status[^{]*\{`).MatchString(css) {
		t.Error("spec.css must not define .zen-status (plugins/specs does)")
	}
}

// 6: field types become structure problems.
func TestSpecFields(t *testing.T) {
	ok := specCheck(t, specFront+specBody())
	if len(ok) != 0 {
		t.Errorf("a good spec: %s", specProblems(ok))
	}
	for _, c := range []struct{ front, name string }{
		{"status: someday", "status"},
		{"status: Done", "status"},
		{"wave: soon", "wave"},
		{"wave: 1.5", "wave"},
		{"depends-on: {a: b}", "depends-on"},
		{"owns: {a: b}", "owns"},
		{"target: [a]", "target"},
		{"branch: {a: b}", "branch"},
	} {
		ps := specCheck(t, "---\nlayout: spec\n"+c.front+"\n---\n"+specBody())
		found := false
		for _, p := range ps {
			if p.Rule == "fields" && strings.HasPrefix(p.Message, c.name+" ") {
				found = true
				if p.Source != "layout spec" {
					t.Errorf("%s: source %q", c.front, p.Source)
				}
				if c.name == "status" && p.Severity != "warning" {
					t.Errorf("status is a warning, got %s", p.Severity)
				}
			}
		}
		if !found {
			t.Errorf("%q: no fields problem for %s: %s", c.front, c.name, specProblems(ps))
		}
	}
	// the four statuses and a number written as text are fine
	for _, s := range []string{"draft", "specified", "in-progress", "done"} {
		if ps := specCheck(t, "---\nlayout: spec\nstatus: "+s+"\nwave: 3\n---\n"+specBody()); len(ps) != 0 {
			t.Errorf("status %s: %s", s, specProblems(ps))
		}
	}
}

// 7: missing and out-of-order sections; Tests without a table.
func TestSpecSections(t *testing.T) {
	front := "---\nlayout: spec\n---\n"
	if ps := specCheck(t, front+specBody()+"## Extra\n\nx\n"); len(ps) != 0 {
		t.Errorf("an extra section is allowed: %s", specProblems(ps))
	}
	// extra sections anywhere
	mid := strings.Replace(specBody(), "## Tests", "## Background\n\nx\n\n## Tests", 1)
	if ps := specCheck(t, front+mid); len(ps) != 0 {
		t.Errorf("an extra section between: %s", specProblems(ps))
	}

	ps := specCheck(t, front+"# x\n\n## Purpose\n\nx\n\n## Prompt\n\nx\n")
	for _, s := range []string{"Behaviour", "Architecture", "Interfaces", "Tests", "UI", "Security", "Notes"} {
		found := false
		for _, p := range ps {
			found = found || (p.Rule == "section" && p.Severity == "warning" && strings.Contains(p.Message, "'"+s+"'") && strings.Contains(p.Message, "Missing"))
		}
		if !found {
			t.Errorf("a missing %s is a warning naming it: %s", s, specProblems(ps))
		}
	}

	// out of order: Tests before Behaviour (the engine reports it as "out of order")
	swapped := []string{"Purpose", "Tests", "Behaviour", "Architecture", "Interfaces", "UI", "Security", "Notes", "Prompt"}
	got := specCheck(t, front+specBody(swapped...))
	found := false
	for _, p := range got {
		found = found || (p.Rule == "section" && strings.Contains(p.Message, "out of order"))
	}
	if !found {
		t.Errorf("out of order: %s", specProblems(got))
	}

	// Tests without a table
	noTable := strings.Replace(specBody(), "| # | Behaviour | Test |\n|---|---|---|\n| 1 | It works | `a_test.go: TestA` |", "Nothing here.", 1)
	got = specCheck(t, front+noTable)
	found = false
	for _, p := range got {
		found = found || (p.Rule == "table" && p.Severity == "warning")
	}
	if !found || len(got) != 1 {
		t.Errorf("Tests without a table is one table warning: %s", specProblems(got))
	}
}

// 8: the help snippet renders and passes structure.
func TestSpecHelp(t *testing.T) {
	h := loadSpec(t).Manifest().Help
	if h.Summary == "" || len(h.Snippets) != 1 {
		t.Fatalf("help: %+v", h)
	}
	for _, w := range []string{"status", "wave", "depends-on", "owns", "Purpose", "Prompt", "Tests"} {
		if !strings.Contains(h.Summary, w) {
			t.Errorf("the summary should explain %q", w)
		}
	}
	md := h.Snippets[0].Markdown
	if !strings.HasPrefix(md, "---\nlayout: spec\n") {
		t.Errorf("the snippet starts with the layout: %q", md)
	}
	p := specRender(t, "specs/demo/spec.md", md)
	if len(p.Warnings) != 0 || !strings.Contains(p.HTML, `data-zen-layout="spec"`) || !strings.Contains(p.HTML, "<dl") {
		t.Errorf("the snippet renders: %v %s", p.Warnings, p.HTML)
	}
	if ps := specCheck(t, md); len(ps) != 0 {
		t.Errorf("the snippet passes structure: %s", specProblems(ps))
	}
}

// 9 and 10: the page template writes every section and passes the layout's structure check.
func TestSpecPageTemplate(t *testing.T) {
	data, err := os.ReadFile("../pagetemplates/spec.yml")
	if err != nil {
		t.Fatal(err)
	}
	var tpl struct {
		ID, Name, Description, Layout, Version, Skeleton string
		Fields                                           map[string]struct {
			Required bool
			Default  string
		}
	}
	if err := yaml.Unmarshal(data, &tpl); err != nil {
		t.Fatal(err)
	}
	if tpl.ID != "spec" || tpl.Layout != "spec" || tpl.Name == "" || tpl.Description == "" || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(tpl.Version) {
		t.Errorf("template header: %+v", tpl)
	}
	if !tpl.Fields["title"].Required {
		t.Error("the title is required")
	}
	if tpl.Fields["status"].Default != "draft" {
		t.Error("status defaults to draft")
	}
	if _, err := structure.Parse("spec", data); err != nil {
		t.Errorf("structure: %v", err)
	}
	if !strings.HasPrefix(tpl.Skeleton, "# {{title}}\n") {
		t.Errorf("the skeleton starts with the title: %q", tpl.Skeleton)
	}
	if strings.Contains(tpl.Skeleton, "| Status |") || strings.Contains(tpl.Skeleton, "| Target version |") {
		t.Error("the facts table is replaced by frontmatter")
	}
	if !strings.Contains(tpl.Skeleton, "| # | Behaviour | Test |") {
		t.Error("the Tests table header")
	}
	// every section, in order, each with a hint line
	pos := -1
	for _, s := range specSections {
		i := strings.Index(tpl.Skeleton, "\n## "+s+"\n\n")
		if i < 0 || i < pos {
			t.Errorf("section %s missing or out of order", s)
		}
		pos = i
		rest := tpl.Skeleton[i+len("\n## "+s+"\n\n"):]
		if line, _, _ := strings.Cut(rest, "\n"); strings.TrimSpace(line) == "" || strings.HasPrefix(line, "## ") {
			t.Errorf("section %s has no hint", s)
		}
	}

	// what File > New Page writes: the layout line, the fields that have a default, then the skeleton
	page := "---\nlayout: spec\nstatus: " + tpl.Fields["status"].Default + "\n---\n" + strings.ReplaceAll(tpl.Skeleton, "{{title}}", "plugins/demo")
	if ps := specCheck(t, page); len(ps) != 0 {
		t.Errorf("the template's own output passes the layout's check: %s", specProblems(ps))
	}
	if p := specRender(t, "specs/plugins/demo/spec.md", page); len(p.Warnings) != 0 {
		t.Errorf("the output renders cleanly: %v", p.Warnings)
	}
}

// S1: frontmatter values are text; links only ever come from the script and point inside the folder.
func TestSpecEscapes(t *testing.T) {
	src := "---\nlayout: spec\nstatus: \"<script>alert(1)</script>\"\ntarget: \"javascript:alert(1)\"\nbranch: \"<img src=x onerror=alert(1)>\"\n" +
		"depends-on: [\"../../etc/passwd\", \"<b>x</b>\", \"javascript:alert(1)\", \"a/../b\"]\nowns: [\"<script>x</script>\"]\n---\n# x\n"
	p := specRender(t, "specs/x/spec.md", src)
	for _, bad := range []string{"<script", "<img", "<b>x", "href=", "<a "} {
		if strings.Contains(p.HTML, bad) {
			t.Errorf("found %q in %s", bad, p.HTML)
		}
	}
	if !strings.Contains(p.HTML, "&lt;script&gt;") {
		t.Errorf("the value shows as text: %s", p.HTML)
	}
	html, _ := os.ReadFile("spec/layout.html")
	if strings.Contains(string(html), "data-path") || strings.Contains(string(html), "template.HTML") || strings.Contains(string(html), "safe") {
		t.Error("the template builds no dependency link and marks nothing safe")
	}
}

// The header card lines up with the column below it. Its width comes from one grid on .zl-spec, measured in the
// page's font: a max-width of its own in ch was measured in the header's smaller UI font, so the card was narrower
// than the text and rail under it and not lined up with them.
func TestSpecHeadAlignsWithBody(t *testing.T) {
	b, err := os.ReadFile("spec/spec.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	if i := strings.Index(css, "@media"); i >= 0 {
		css = css[:i]
	}
	head := regexp.MustCompile(`\[data-zen-layout="spec"\] \.zl-spec-head \{([^}]*)\}`).FindStringSubmatch(css)
	if head == nil || strings.Contains(head[1], "max-width") {
		t.Errorf("the header must take its width from the .zl-spec grid, not a max-width of its own: %v", head)
	}
	spec := regexp.MustCompile(`\[data-zen-layout="spec"\] \.zl-spec \{([^}]*)\}`).FindStringSubmatch(css)
	if spec == nil || !regexp.MustCompile(`display:\s*grid`).MatchString(spec[1]) || !regexp.MustCompile(`grid-template-columns:\s*minmax\(0,\s*calc\(68ch \+ 200px \+ var\(--space-7\)\)\)`).MatchString(spec[1]) {
		t.Errorf(".zl-spec must be one centred grid column as wide as the body and its rail: %v", spec)
	}
}
