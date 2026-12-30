package measure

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
)

// on is a folder config that turns measure on, as a hardware folder does (it is off by default).
func on(t *testing.T) *config.Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("plugins:\n  measure: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.Load(filepath.Join(t.TempDir(), "none.yml"), dir)
}

func page(t *testing.T, src string) render.Page {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, on(t), nil).Render("log.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func check(src string) []plugins.Problem {
	return New().(plugins.PageCheckHook).CheckPage(plugins.Context{Path: "log.md"}, nil, []byte(src))
}

const example = `:::measure
| Date | Test | Expected | Measured | Result |
|---|---|---|---|---|
| 2026-12-30 | board: 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |
| | led resistor | 330 Ω ±5% | 329 Ω | |
| | led | Blinks every second | | open |
:::
`

const (
	passBadge = `<span class="zen-status zen-status-pass">pass</span>`
	failBadge = `<span class="zen-status zen-status-fail">fail</span>`
	openBadge = `<span class="zen-status zen-status-open">open</span>`
	worked    = `title="worked out from the values"`
)

func rows(t *testing.T, html string) []string {
	t.Helper()
	i := strings.Index(html, "<tbody>")
	if i < 0 {
		t.Fatalf("no tbody: %s", html)
	}
	j := strings.Index(html, "</tbody>")
	return strings.Split(html[i:j], "<tr>")[1:]
}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "measure" || m.APIVersion != plugins.APIVersion || !plugins.ValidSemVer(m.Version) || m.Default {
		t.Fatalf("%+v", m)
	}
	if plugins.CategoryOf(m) != "figures" || len(m.Blocks) != 1 || m.Blocks[0] != "measure" {
		t.Fatalf("%+v", m)
	}
	if err := plugins.CheckHelp(m.Help); err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Help.Snippets {
		if p := page(t, s.Markdown); !strings.Contains(p.HTML, "zen-status") || len(p.Warnings) != 0 {
			t.Fatalf("snippet %q: %v %s", s.Title, p.Warnings, p.HTML)
		}
	}
	if len(m.Help.Snippets) == 0 {
		t.Fatal("no snippets")
	}
}

func TestTables(t *testing.T) {
	// two tables, text between, any case, other columns kept, one table that does not count
	p := page(t, `:::measure
First.

| Net | EXPECTED | measured | Note |
|---|---|---|---|
| 5V | 5 V ±5% | 5.1 V | usb |

Then.

| expected | Measured |
|---|---|
| ≥ 3 V | 2 V |

| Expected | Other |
|---|---|
| 1 V | x |
:::
`)
	for _, w := range []string{"First.", "Then.", ">Net<", ">Note<", ">usb<", passBadge, failBadge, "1 pass", "1 fail", "0 open"} {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("missing %q in %s", w, p.HTML)
		}
	}
	if n := strings.Count(p.HTML, ">Result<"); n != 2 {
		t.Errorf("a Result column is added to each table that counts, got %d: %s", n, p.HTML)
	}
	if n := strings.Count(p.HTML, "zen-status-"); n != 2 {
		t.Errorf("badges: %d", n)
	}
	if len(p.Warnings) != 0 {
		t.Error(p.Warnings)
	}

	// renamed columns
	p = page(t, ":::measure{expected=Soll measured=Ist result=Ergebnis}\n| Test | Soll | Ist | Ergebnis |\n|---|---|---|---|\n| a | 3 V | 3 V | |\n:::\n")
	if !strings.Contains(p.HTML, passBadge) || strings.Contains(p.HTML, ">Result<") || strings.Count(p.HTML, "<th>") != 4 {
		t.Errorf("renamed: %s", p.HTML)
	}

	// only Expected, and an empty block: nothing added, nothing broken
	p = page(t, ":::measure\n| Test | Expected |\n|---|---|\n| a | 3 V |\n:::\n")
	if strings.Contains(p.HTML, "zen-status") || strings.Contains(p.HTML, "zm-summary") || !strings.Contains(p.HTML, "<table>") {
		t.Errorf("only expected: %s", p.HTML)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "Expected") {
		t.Errorf("warnings: %v", p.Warnings)
	}
	p = page(t, ":::measure\n:::\n")
	if strings.Contains(p.HTML, "zm-summary") || len(p.Warnings) != 0 {
		t.Errorf("empty: %v %s", p.Warnings, p.HTML)
	}

	// nested: judged once
	p = page(t, ":::measure\n:::measure\n| Expected | Measured |\n|---|---|\n| 1 V | 1 V |\n:::\n:::\n")
	if n := strings.Count(p.HTML, "zen-status-"); n != 1 || strings.Count(p.HTML, "zm-summary") != 1 {
		t.Errorf("nested: %s", p.HTML)
	}

	// 500 rows are all judged; past 2000 the rest stay as they are, with a warning
	big := func(n int) string {
		var b strings.Builder
		b.WriteString(":::measure\n| Test | Expected | Measured |\n|---|---|---|\n")
		for i := range n {
			fmt.Fprintf(&b, "| t%d | 1 V | 1 V |\n", i)
		}
		b.WriteString(":::\n")
		return b.String()
	}
	p = page(t, big(500))
	if n := strings.Count(p.HTML, passBadge); n != 500 || len(p.Warnings) != 0 {
		t.Errorf("500 rows: %d %v", n, p.Warnings)
	}
	p = page(t, big(2005))
	if n := strings.Count(p.HTML, passBadge); n != 2000 {
		t.Errorf("limit: %d", n)
	}
	if !strings.Contains(p.HTML, ">t2004<") || !strings.Contains(p.HTML, "2000 pass") {
		t.Error("the rest is shown")
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "2000") {
		t.Errorf("warnings: %v", p.Warnings)
	}
}

func TestRows(t *testing.T) {
	src := []byte(example)
	p := page(t, string(src))
	if string(src) != example {
		t.Error("the source changed")
	}
	r := rows(t, p.HTML)
	if len(r) != 3 {
		t.Fatalf("%d rows", len(r))
	}
	for i := range 2 {
		if !strings.Contains(r[i], passBadge) || !strings.Contains(r[i], worked) || !strings.Contains(r[i], "zm-worked") {
			t.Errorf("row %d is worked out: %s", i, r[i])
		}
	}
	if !strings.Contains(r[2], openBadge) || strings.Contains(r[2], worked) {
		t.Errorf("row 3: %s", r[2])
	}

	p = page(t, `:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| a | 3 V | 2 V | |
| b | 3 V | 2 V | ✓ |
| c | 3 V | 3 V | fail |
| d | 3 V | 3 V | ok |
| e | text | x | ✗ |
| f | 3 V | | |
| g | text | x | |
| h | 3 V | 2 V | retest |
:::
`)
	r = rows(t, p.HTML)
	has := func(i int, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(r[i], w) {
				t.Errorf("row %d: missing %q in %s", i, w, r[i])
			}
		}
	}
	has(0, failBadge, worked)
	has(1, passBadge, "the values say fail")
	has(2, failBadge, "the values say pass")
	has(3, passBadge)
	has(4, failBadge)
	has(5, openBadge)
	has(6, openBadge)
	has(7, "retest", "the values say fail")
	for _, i := range []int{1, 2, 3, 4, 5, 6} {
		if strings.Contains(r[i], worked) {
			t.Errorf("row %d is not worked out: %s", i, r[i])
		}
	}
	if strings.Contains(r[3], "the values say") || strings.Contains(r[7], "zen-status") {
		t.Errorf("%s %s", r[3], r[7])
	}

	// cell text and option text cannot inject HTML
	p = page(t, ":::measure{result=\"<script>x</script>\"}\n| Test | Expected | Measured |\n|---|---|---|\n"+
		"| <img src=x onerror=alert(1)> | <script>alert(2)</script> | &lt;script&gt;alert(3)&lt;/script&gt; |\n:::\n")
	for _, bad := range []string{"<script", "onerror"} {
		if strings.Contains(p.HTML, bad) {
			t.Errorf("%q in %s", bad, p.HTML)
		}
	}
	if !strings.Contains(p.HTML, "&lt;script&gt;x&lt;/script&gt;") {
		t.Errorf("the added heading is text: %s", p.HTML)
	}
}

func TestSummary(t *testing.T) {
	var b strings.Builder
	b.WriteString(":::measure\nIntro.\n\n| Expected | Measured | Result |\n|---|---|---|\n")
	b.WriteString(strings.Repeat("| 1 V | 1 V | |\n", 5))
	b.WriteString("| 1 V | 2 V | |\n| 1 V | | |\n| text | | |\n| | | |\n:::\n")
	p := page(t, b.String())
	want := `<div class="zm-summary"><span>5 pass</span> · <strong>1 fail</strong> · <span>2 open</span></div>`
	if !strings.Contains(p.HTML, want) {
		t.Fatalf("want %s in %s", want, p.HTML)
	}
	if i, j, k := strings.Index(p.HTML, "Intro."), strings.Index(p.HTML, "zm-summary"), strings.Index(p.HTML, "<table>"); !(i < j && j < k) {
		t.Error("the summary is above the first table")
	}
	p = page(t, example)
	if !strings.Contains(p.HTML, `<span>0 fail</span>`) {
		t.Errorf("no fail is not strong: %s", p.HTML)
	}
}

func TestCheckPage(t *testing.T) {
	if ps := check(example); len(ps) != 0 {
		t.Fatalf("%+v", ps)
	}
	src := "---\ntitle: x\n---\n# Log\n\n" + // lines 1-5
		":::measure\n\n" + // 6, 7
		"Some text\n\n" + // 8, 9
		"| Date | Test | Expected | Measured | Result |\n" + // 10
		"|---|---|---|---|---|\n" + // 11
		"| 2026 | board: 3.3 V rail | 3.2 to 3.4 V | 3.05 V | |\n" + // 12
		"| | contradiction | 3 V | 2 V | pass |\n" + // 13
		"| | units | 3 V | 2 A | |\n" + // 14
		"| | unreadable | 3 volts | 3 V | |\n" + // 15
		"| | waiting | 3 V | | |\n" + // 16
		"| | hand | Blinks | no | fail |\n" + // 17
		":::\n\n" +
		"```md\n:::measure\n| Expected | Measured |\n|---|---|\n| 1 V | 2 V |\n:::\n```\n\n" + // code: not a block
		"```measure\n| Name | Expected | Measured |\n|---|---|---|\n| fenced | 1 V | 2 V |\n```\n" // row on line 31
	ps := check(src)
	want := []struct {
		line     int
		sev, msg string
	}{
		{12, "warning", "board: 3.3 V rail: measured 3.05 V, expected 3.2 to 3.4 V"},
		{13, "warning", "contradiction: written pass, but the values say fail"},
		{14, "warning", "units: units do not match: measured 2 A, expected 3 V"},
		{15, "suggestion", "unreadable: cannot read the expected value \"3 volts\""},
		{17, "warning", "hand: written fail"},
		{31, "warning", "fenced: measured 2 V, expected 1 V"},
	}
	if len(ps) != len(want) {
		t.Fatalf("%+v", ps)
	}
	for i, w := range want {
		if ps[i].Line != w.line || ps[i].Severity != w.sev || !strings.Contains(ps[i].Message, w.msg) {
			t.Errorf("%d: %+v, want %+v", i, ps[i], w)
		}
	}
	// renamed columns, inside another container, CRLF, and no name column
	ps = check(":::tabs\r\n:::measure{expected=Soll measured=Ist}\r\n| Soll | Ist |\r\n|---|---|\r\n| 1 V | 2 V |\r\n:::\r\n:::\r\n")
	if len(ps) != 1 || ps[0].Line != 5 || !strings.Contains(ps[0].Message, "row 1: measured 2 V, expected 1 V") {
		t.Fatalf("%+v", ps)
	}
	// the renderer's page check (Problems, zenmd check) reports them too
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	found := render.New(reg, on(t), nil).CheckPage("log.md", []byte(src))
	if len(found) != len(want) || found[0].Plugin != "measure" {
		t.Fatalf("%+v", found)
	}
}

func TestNoBlock(t *testing.T) {
	src := "| Test | Expected | Measured | Result |\n|---|---|---|---|\n| a | 3 V | 2 V | |\n"
	p := page(t, src)
	for _, bad := range []string{"zen-status", "zm-", "zen-measure"} {
		if strings.Contains(p.HTML, bad) {
			t.Errorf("%q in %s", bad, p.HTML)
		}
	}
	if len(p.Assets.CSS) != 0 {
		t.Error(p.Assets)
	}
	if ps := check(src); len(ps) != 0 {
		t.Errorf("%+v", ps)
	}
}

func TestCSS(t *testing.T) {
	b, err := fs.ReadFile(New().(plugins.AssetProvider).Assets(), "measure.css")
	if err != nil {
		t.Fatal(err)
	}
	c := string(b)
	if regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgb\(|hsl\(`).MatchString(c) {
		t.Error("tokens only")
	}
	for _, w := range []string{".zen-status", ".zen-status-fail", ".zen-status-open", ".zm-worked", "var(--fg-muted)", "@media print", "forced-colors"} {
		if !strings.Contains(c, w) {
			t.Errorf("missing %s", w)
		}
	}
	if p := page(t, example); len(p.Assets.CSS) != 1 || len(p.Assets.JS) != 0 {
		t.Errorf("%+v", p.Assets)
	}
}
