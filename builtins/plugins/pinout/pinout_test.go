package pinout

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
	xhtml "golang.org/x/net/html"
)

const feather = `| Pin | Name | Side  | Use    | Kind   |
|-----|------|-------|--------|--------|
| 1   | RST  | left  |        | control |
| 2   | 3V3  | left  | 3.3 V  | power  |
| 4   | GND  | left  | Ground | ground |
| 7   | IO14 | right | LED    | gpio   |
| 8   | IO17 | right | Button | gpio   |
`

// page renders src as a page of a folder that holds files, with only pinout on.
func page(t *testing.T, src string, files map[string]string) render.Page {
	t.Helper()
	dir := t.TempDir()
	all := map[string]string{".zenmd.yml": "plugins:\n  pinout: true\n"}
	for k, v := range files {
		all[k] = v
	}
	for f, body := range all {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ws, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, config.Load("", dir), ws).Render("page.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func block(attrs, body string) string { return ":::pinout" + attrs + "\n" + body + ":::\n" }

func has(t *testing.T, s string, want ...string) {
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

func warned(ws []string, sub string) bool {
	for _, w := range ws {
		if strings.Contains(w, sub) {
			return true
		}
	}
	return false
}

func said(ps []plugins.Problem, sub string) bool {
	for _, p := range ps {
		if strings.Contains(p.Message, sub) {
			return true
		}
	}
	return false
}

func TestParse(t *testing.T) {
	pins, probs := ParseTable(feather, nil)
	if len(probs) != 0 || len(pins) != 5 {
		t.Fatalf("pins %d, problems %v", len(pins), probs)
	}
	if p := pins[1]; p != (Pin{Number: "2", Name: "3V3", Side: "left", Use: "3.3 V", Kind: "power", Line: 4}) {
		t.Errorf("pin 2 = %+v", p)
	}
	// case, no outer pipes, escaped pipe, extra columns
	pins, probs = ParseTable("PIN | NAME | note | SIDE\n:--|--:|---|---\n1 | a\\|b | x | R\n", nil)
	if len(probs) != 0 || len(pins) != 1 || pins[0].Name != "a|b" || pins[0].Side != "right" {
		t.Errorf("pins %+v %v", pins, probs)
	}
	// renamed columns
	pins, probs = ParseTable("| Broche | Nom | Côté | Usage | Type |\n|-|-|-|-|-|\n| 1 | IO1 | t | LED | GPIO |\n",
		map[string]string{"pin": "broche", "name": "Nom", "side": "côté", "use": "usage", "kind": "type"})
	if len(probs) != 0 || len(pins) != 1 || pins[0].Side != "top" || pins[0].Use != "LED" || pins[0].Kind != "gpio" {
		t.Errorf("renamed %+v %v", pins, probs)
	}
	for _, f := range []struct{ name, data string }{
		{"p.csv", "\ufeffPin,Name,Side,Use\n1,IO1,right,\"LED, red\"\n"},
		{"p.yml", "- {Pin: 1, name: IO1, side: right, use: \"LED, red\"}\n"},
		{"p.yaml", "pins:\n  - Pin: 1\n    Name: IO1\n    Side: right\n    Use: LED, red\n"},
	} {
		pins, probs = ParseFile(f.name, []byte(f.data), nil)
		if len(probs) != 0 || len(pins) != 1 || pins[0].Number != "1" || pins[0].Use != "LED, red" || pins[0].Side != "right" {
			t.Errorf("%s: %+v %v", f.name, pins, probs)
		}
	}
	for _, bad := range []struct{ name, data string }{{"p.yml", "a: [\n"}, {"p.txt", "x"}, {"p.csv", ""}, {"p.yml", "just text"}} {
		if pins, probs = ParseFile(bad.name, []byte(bad.data), nil); len(pins) != 0 || len(probs) == 0 {
			t.Errorf("%s %q: %+v %v", bad.name, bad.data, pins, probs)
		}
	}
	// src in a page
	p := page(t, block("{src=pins.csv}", ""), map[string]string{"pins.csv": "Pin,Name\n1,FROMFILE\n"})
	has(t, p.HTML, "FROMFILE", "<svg")
	// src cannot leave the folder
	p = page(t, block("{src=../secret.csv}", ""), nil)
	has(t, p.HTML, "zen-plugin-error", "outside the folder")
	lacks(t, p.HTML, "<svg")
}

func TestLayout(t *testing.T) {
	pins, probs := ParseTable("|Pin|Name|Side|\n|-|-|-|\n|1|a|l|\n|2|b|\n|3|c|b|\n|4|d|bottom|\n|5|e|Left|\n", nil)
	var got []string
	for _, p := range pins {
		got = append(got, p.Name+":"+p.Side)
	}
	if strings.Join(got, " ") != "a:left b:left c:bottom d:bottom e:left" || len(probs) != 0 {
		t.Errorf("sides %v %v", got, probs)
	}
	// order along a side follows the table: y grows on the left, x on the bottom
	svg := Draw("M", pins, false)
	at := func(name, attr string) float64 {
		m := regexp.MustCompile(`<text [^>]*\b` + attr + `="(-?[0-9.]+)"[^>]*>` + name + `</text>`).FindStringSubmatch(svg)
		if m == nil {
			t.Fatalf("no text %s in %s", name, svg)
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	if !(at("a", "y") < at("b", "y") && at("b", "y") < at("e", "y")) {
		t.Error("left pins are not top to bottom")
	}
	if !(at("c", "x") < at("d", "x")) {
		t.Error("bottom pins are not left to right")
	}

	table := func(n int, side func(int) string) string {
		var sb strings.Builder
		sb.WriteString("|Pin|Name|Side|\n|-|-|-|\n")
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&sb, "|%d|p%d|%s|\n", i, i, side(i))
		}
		return sb.String()
	}
	pins, probs = ParseTable(table(90, func(int) string { return "left" }), nil)
	if len(pins) != 80 || !said(probs, "80") {
		t.Errorf("per side: %d %v", len(pins), probs)
	}
	sides := []string{"left", "right", "top", "bottom"}
	pins, probs = ParseTable(table(260, func(i int) string { return sides[i%4] }), nil)
	if len(pins) != MaxPins || !said(probs, "200") {
		t.Errorf("in all: %d %v", len(pins), probs)
	}
	height := func(s string) int {
		m := regexp.MustCompile(`^<svg[^>]* height="([0-9]+)"`).FindStringSubmatch(s)
		if m == nil {
			t.Fatalf("no height: %.200s", s)
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	one, _ := ParseTable(table(1, func(int) string { return "left" }), nil)
	many, _ := ParseTable(table(80, func(int) string { return "left" }), nil)
	if height(Draw("M", many, false)) < 80*20 || height(Draw("M", one, false)) >= 300 {
		t.Error("the module does not grow with its pins")
	}
	// cells are cut at 120 characters; long names are cut in the drawing, whole in <title>
	long := strings.Repeat("n", 300)
	pins, _ = ParseTable("|Pin|Name|\n|-|-|\n|1|"+long+"|\n", nil)
	if len([]rune(pins[0].Name)) > 121 {
		t.Errorf("cell not cut: %d", len(pins[0].Name))
	}
	svg = Draw("M", []Pin{{Number: "1", Name: strings.Repeat("n", 60), Side: "left"}}, false)
	has(t, svg, "…</text>", strings.Repeat("n", 60)+"</title>")
}

func TestKinds(t *testing.T) {
	marks := map[string]bool{}
	for _, k := range []string{"power", "ground", "gpio", "analog", "bus", "control", "nc", ""} {
		m := mark(k, 0, 0)
		if marks[m] {
			t.Errorf("kind %q has the mark of another", k)
		}
		marks[m] = true
		lacks(t, m, "#", "rgb(", "hsl(")
	}
	svg := Draw("M", []Pin{{Number: "1", Name: "a", Side: "left", Kind: "power"}, {Number: "2", Name: "b", Side: "left", Kind: "bus"}}, false)
	has(t, svg, ">power</text>", ">bus</text>")
	lacks(t, svg, ">ground</text>", ">gpio</text>", ">analog</text>")
	pins, probs := ParseTable("|Pin|Name|Side|Kind|\n|-|-|-|-|\n|1|a|middle|magic|\n", nil)
	if pins[0].Kind != "" || pins[0].Side != "left" || !said(probs, `kind "magic"`) || !said(probs, `side "middle"`) {
		t.Errorf("%+v %v", pins, probs)
	}
}

func TestDraw(t *testing.T) {
	src := block(`{title="FeatherS3[D]" part=feathers3d}`, feather)
	p := page(t, src, nil)
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	h := p.HTML
	has(t, h, `class="zen-block zen-pinout"`, `class="zen-pinout-drawing"`, "<svg", "viewbox=", "<title>FeatherS3[D]</title>",
		"<title>2 3V3: 3.3 V</title>", "<title>1 RST</title>", `data-pin="7"`, `data-net="LED"`, `data-part="feathers3d"`,
		">FeatherS3[D]</text>", ">IO14</text>", ">LED</text>", "data-used", "data-muted", `font-weight="700"`, "data-ring")
	// after sanitising, the drawing keeps every element and attribute Go wrote
	raw := draw("FeatherS3[D]", "feathers3d", mustPins(t), false)
	if a, b := shape(t, raw), shape(t, between(h, "<svg", "</svg>")); a != b {
		t.Errorf("the sanitiser changed the drawing:\n%s\n%s", a, b)
	}
	// text from cells is only text, everywhere
	evil := `</text></svg><script>alert(1)</script><img src=x onerror=alert(2)> & "q"`
	p = page(t, block(`{title="<b>T</b>" part="\"><x>"}`, "|Pin|Name|Use|\n|-|-|-|\n|<i>|"+evil+"|[l](javascript:x) **b**|\n"), nil)
	lacks(t, p.HTML, "<script", "<img", "<i>", "<b>", "<x>", "<a ")
	has(t, p.HTML, "&lt;script&gt;")
	if strings.Count(p.HTML, "</svg>") != 1 {
		t.Error("cell text closed the svg")
	}
	for _, s := range []string{Draw(evil, []Pin{{Number: evil, Name: evil, Use: evil, Side: "top"}}, false)} {
		lacks(t, s, "<script", "<img", "<i>")
	}
	// default title
	has(t, page(t, block("", "|Pin|Name|\n|-|-|\n|1|a|\n"), nil).HTML, "<title>Pinout</title>")
}

func mustPins(t *testing.T) []Pin {
	pins, probs := ParseTable(feather, nil)
	if len(probs) != 0 {
		t.Fatal(probs)
	}
	return pins
}

func between(s, from, to string) string {
	i, j := strings.Index(s, from), strings.LastIndex(s, to)
	if i < 0 || j < 0 {
		return ""
	}
	return s[i : j+len(to)]
}

// shape lists each element of an svg with its attribute names, in order.
func shape(t *testing.T, s string) string {
	z := xhtml.NewTokenizer(strings.NewReader(s))
	var sb strings.Builder
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			return sb.String()
		}
		tok := z.Token()
		if tt == xhtml.StartTagToken || tt == xhtml.SelfClosingTagToken {
			sb.WriteString(tok.Data)
			for _, a := range tok.Attr {
				sb.WriteString(" " + a.Key + "=" + a.Val)
			}
			sb.WriteString("\n")
		}
	}
}

func TestTable(t *testing.T) {
	h := page(t, block("", feather), nil).HTML
	has(t, h, "<table>", ">Pin</th>", ">Name</th>", ">Use</th>", ">Kind</th>", `<tr data-i="0">`, "<td>RST</td>", "<td>control</td>")
	if i, j := strings.Index(h, "<td>RST</td>"), strings.Index(h, "<td>IO17</td>"); i < 0 || j < i {
		t.Error("table order")
	}
	h = page(t, block("{table=false}", feather), nil).HTML
	lacks(t, h, "<table")
	has(t, h, "<svg")
	h = page(t, block("{used=true}", feather), nil).HTML
	lacks(t, h, ">RST<", "<title>1 RST")
	has(t, h, "<td>IO14</td>", "<title>7 IO14: LED</title>")
	p := page(t, block("{used=true nope=1}", "|Pin|Name|\n|-|-|\n|1|a|\n"), nil)
	has(t, p.HTML, "zen-block-status", "No pins")
	if !warned(p.Warnings, "nope") {
		t.Errorf("unknown option: %v", p.Warnings)
	}
	h = page(t, block("{pin=Broche name=Nom}", "|Broche|Nom|\n|-|-|\n|1|a|\n"), nil).HTML
	has(t, h, ">Broche</th>", ">Nom</th>", "<td>a</td>")
}

func TestCheckPage(t *testing.T) {
	read := func(p string) ([]byte, error) {
		if p == "ok.csv" {
			return []byte("Pin,Name\n1,a\n1,b\n"), nil
		}
		return nil, fmt.Errorf("%s was not found in the folder", p)
	}
	src := "# T\n\n" + // line 1, 2
		"::::tabs\n:::pinout\n|Pin|Name|Side|\n|-|-|-|\n|1|a|left|\n|1|b|up|\n:::\n::::\n\n" + // opener line 4
		":::pinout\n| A | B |\n|-|-|\n| 1 | 2 |\n:::\n\n" +
		":::pinout{src=gone.yml}\n:::\n\n" +
		"```{pinout}\n:src: ok.csv\n```\n\n" +
		"```\n:::pinout\nnot a table\n:::\n```\n"
	ps := New().(plugins.PageCheckHook).CheckPage(plugins.Context{ReadFile: read}, nil, []byte(src))
	for _, w := range []string{`pin number "1" is used twice`, `side "up"`, `no "Pin" column`, "gone.yml was not found"} {
		if !said(ps, w) {
			t.Errorf("missing %q: %v", w, ps)
		}
	}
	lines := map[int]bool{}
	twice := 0
	for _, p := range ps {
		lines[p.Line] = true
		if strings.Contains(p.Message, "used twice") {
			twice++
		}
	}
	if !lines[8] || twice != 2 || len(ps) != 5 {
		t.Errorf("lines or count: %+v", ps)
	}
	p := page(t, block("", "|Pin|Name|Kind|\n|-|-|-|\n|1|a|zap|\n|1|b||\n"), nil)
	if !warned(p.Warnings, `kind "zap"`) || !warned(p.Warnings, "used twice") {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "pinout" || m.Category != "figures" || len([]rune(m.Help.Summary)) > 500 || len(m.Help.Snippets) == 0 {
		t.Errorf("%+v", m)
	}
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	for _, s := range m.Help.Snippets {
		p := page(t, s.Markdown, nil)
		if len(p.Warnings) != 0 || !strings.Contains(p.HTML, "<svg") {
			t.Errorf("snippet %s: %v", s.Title, p.Warnings)
		}
	}
	css, err := assets.ReadFile("assets/pinout.css")
	if err != nil {
		t.Fatal(err)
	}
	// Expand moves the svg out of the block: the drawing's rules hang from the svg itself
	has(t, string(css), "svg[data-pinout] [data-base]", "svg[data-pinout] g[data-lit]", "svg[data-pinout] g[data-muted]")
	lacks(t, string(css), ".zen-pinout g", ".zen-pinout text", ".zen-pinout [data-base]")
	has(t, Draw("M", []Pin{{Number: "1", Side: "left"}}, false), "data-pinout")
	lacks(t, string(css), "rgb(", "hsl(", "transition:", "animation")
	if regexp.MustCompile(`#[0-9a-fA-F]{3}`).Match(css) {
		t.Error("hex colour in the CSS")
	}
}
