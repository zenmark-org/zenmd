package parts

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

const yml = `currency: EUR
groups: [Electronics, Enclosure]
parts:
  - id: m3-screw
    name: M3 screw
    group: Enclosure
    qty: 4
    cost: 0.05
  - id: resistor
    name: Resistor
    refs: [R1, R2]
    value: 330 Ω
    group: Electronics
    status: have
    cost: 0.10
    supplier: Shop
    url: https://example.com/r
    used: LED current
    image: img/r.png
    page: ../docs/r.md
  - id: glue
    name: Glue
    status: ordered
  - id: solder
    name: Solder
    group: Tools
    cost: 0
`

func parse(t *testing.T, name, src string) (List, []Problem) {
	t.Helper()
	return Parse(name, []byte(src))
}

func byID(l List, id string) Part {
	for _, p := range l.Parts {
		if p.ID == id {
			return p
		}
	}
	return Part{}
}

func TestParse(t *testing.T) {
	l, probs := parse(t, "parts.yml", yml)
	if len(probs) != 0 {
		t.Fatalf("problems: %v", probs)
	}
	if l.Currency != "EUR" || len(l.Parts) != 4 {
		t.Fatalf("list %+v", l)
	}
	if want := []string{"Electronics", "Enclosure", "Tools", "Other"}; !reflect.DeepEqual(l.Groups, want) {
		t.Errorf("groups %v", l.Groups)
	}
	r := byID(l, "resistor")
	want := Part{ID: "resistor", Name: "Resistor", Value: "330 Ω", Group: "Electronics", Supplier: "Shop", URL: "https://example.com/r",
		Used: "LED current", Image: "img/r.png", Page: "../docs/r.md", Refs: []string{"R1", "R2"}, Qty: 2, Cost: 0.10, HasCost: true, Status: Have, Line: 9}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("resistor\n%+v\n%+v", r, want)
	}
	g := byID(l, "glue")
	if g.Qty != 1 || g.Status != Ordered || g.HasCost || g.Group != "Other" {
		t.Errorf("glue %+v", g)
	}
	if s := byID(l, "solder"); !s.HasCost || s.Cost != 0 || s.Status != Needed {
		t.Errorf("solder %+v", s)
	}

	for _, sep := range []string{",", ";"} {
		csv := "\ufeff" + strings.ReplaceAll("id,name,refs,qty,value,group,status,cost\nres,Resistor,R1 R2,,330,Electronics,have,0.1\n\ncap,\"Cap|a\",,3,,,,\n", ",", sep)
		l, probs := parse(t, "parts.CSV", csv)
		if len(probs) != 0 || len(l.Parts) != 2 {
			t.Fatalf("csv %q: %v %+v", sep, probs, l)
		}
		p := l.Parts[0]
		if p.ID != "res" || p.Qty != 2 || !reflect.DeepEqual(p.Refs, []string{"R1", "R2"}) || p.Status != Have || p.Cost != 0.1 || p.Line != 2 {
			t.Errorf("csv %q: %+v", sep, p)
		}
		if c := l.Parts[1]; c.Qty != 3 || c.Name != "Cap|a" || c.Group != "Other" || c.Line != 4 {
			t.Errorf("csv %q: %+v", sep, c)
		}
	}
	if l, _ := parse(t, "p.csv", "id,name,refs\nx,X,R1;R2\n"); len(l.Parts) != 1 || l.Parts[0].Qty != 2 {
		t.Errorf("refs split on ;: %+v", l)
	}
	for _, empty := range []string{"", "\n", "parts: []\n", "# nothing\n"} {
		if l, probs := parse(t, "parts.yaml", empty); len(l.Parts) != 0 || len(probs) != 0 {
			t.Errorf("empty %q: %v %+v", empty, probs, l)
		}
	}
	if l, probs := parse(t, "parts.csv", ""); len(l.Parts) != 0 || len(probs) != 0 {
		t.Errorf("empty csv: %v %+v", probs, l)
	}
}

func has(ps []Problem, sev, sub string) bool {
	for _, p := range ps {
		if p.Severity == sev && strings.Contains(p.Message, sub) {
			return true
		}
	}
	return false
}

func TestProblems(t *testing.T) {
	l, probs := parse(t, "parts.yml", `parts:
  - {id: a, name: A, refs: [R1]}
  - {id: a, name: A again, refs: [R1]}
  - {id: b, name: B, status: lost, qty: 0, cost: cheap, url: "javascript:alert(1)"}
  - {id: c, name: C, qty: 1.5, cost: -1, url: "ftp://x"}
  - {id: Bad_Id, name: Bad}
  - {name: No id}
  - {id: noname}
  - just a string
`)
	for _, c := range []struct{ sev, msg string }{
		{"error", `duplicate id "a"`}, {"warning", `duplicate ref "R1"`}, {"warning", `unknown status "lost"`},
		{"warning", `qty "0"`}, {"warning", `qty "1.5"`}, {"warning", `cost "cheap"`}, {"warning", `cost "-1"`},
		{"warning", "javascript:alert(1)"}, {"warning", "ftp://x"}, {"warning", `id "Bad_Id"`},
		{"warning", "no id"}, {"warning", "no name"}, {"warning", "not a part"},
	} {
		if !has(probs, c.sev, c.msg) {
			t.Errorf("missing %s %q in %v", c.sev, c.msg, probs)
		}
	}
	if len(l.Parts) != 5 {
		t.Fatalf("parts with a problem are still shown: %+v", l.Parts)
	}
	if b := byID(l, "b"); b.Qty != 1 || b.HasCost || b.Status != Needed {
		t.Errorf("b %+v", b)
	}
	for _, p := range probs {
		if p.Line < 1 {
			t.Errorf("no line: %+v", p)
		}
	}
	for name, src := range map[string]string{
		"parts.yml": "parts: [",
		"a.yml":     "- id: x",
		"b.yml":     "parts: 3",
		"parts.txt": "x",
		"parts.csv": "foo,bar\n1,2\n",
		"quote.csv": "id,name\n\"a,b\n",
	} {
		if l, probs := parse(t, name, src); len(l.Parts) != 0 || len(probs) != 1 || probs[0].Severity != "error" {
			t.Errorf("%s: %v %+v", name, probs, l)
		}
	}
}

func TestSafeURL(t *testing.T) {
	for u, want := range map[string]bool{"https://a.b/c": true, "HTTP://a.b": true, "javascript:alert(1)": false, "//a.b": false, "a/b": false, "https://": false, "data:text/html,x": false} {
		if SafeURL(u) != want {
			t.Errorf("SafeURL(%q) = %v", u, !want)
		}
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{"a-1": true, "": false, "A": false, "a_b": false, "../a": false} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q)", id)
		}
	}
}

func TestTotals(t *testing.T) {
	l, _ := parse(t, "parts.yml", yml)
	all := l.Totals()
	if all.Parts != 4 || all.Pieces != 8 || all.Have != 1 || !all.HasCost || math.Abs(all.Cost-0.40) > 1e-9 {
		t.Errorf("totals %+v", all)
	}
	e := l.GroupTotals("Electronics")
	if e.Parts != 1 || e.Pieces != 2 || e.Have != 1 || math.Abs(e.Cost-0.20) > 1e-9 {
		t.Errorf("electronics %+v", e)
	}
	if o := l.GroupTotals("Other"); o.HasCost || o.Parts != 1 {
		t.Errorf("other %+v", o)
	}
	for _, c := range []struct {
		cur  string
		v    float64
		want string
	}{{"EUR", 1.2, "€1.20"}, {"usd", 3, "$3.00"}, {"GBP", 0, "£0.00"}, {"CHF", 2.5, "2.50 CHF"}, {"", 2.5, "2.50"}, {"", 0.004, "0.004"}} {
		if got := Money(c.cur, c.v); got != c.want {
			t.Errorf("Money(%q, %v) = %q, want %q", c.cur, c.v, got, c.want)
		}
	}
}

func TestFilter(t *testing.T) {
	l, _ := parse(t, "parts.yml", yml)
	ids := func(l List) (out []string) {
		for _, p := range l.Parts {
			out = append(out, p.ID)
		}
		return out
	}
	if got := ids(l.Filter("", nil)); len(got) != 4 {
		t.Errorf("all %v", got)
	}
	f := l.Filter("electronics", nil)
	if !reflect.DeepEqual(ids(f), []string{"resistor"}) || !reflect.DeepEqual(f.Groups, []string{"Electronics"}) || f.Totals().Pieces != 2 || f.Currency != "EUR" {
		t.Errorf("group %+v", f)
	}
	if got := ids(l.Filter("", []Status{Ordered, Have})); !reflect.DeepEqual(got, []string{"resistor", "glue"}) {
		t.Errorf("status %v", got)
	}
	if got := l.Filter("Tools", []Status{Have}); len(got.Parts) != 0 || got.Totals().Parts != 0 {
		t.Errorf("none %+v", got)
	}
}

func TestLimits(t *testing.T) {
	big := "parts:\n  - {id: a, name: \"" + strings.Repeat("x", MaxFile) + "\"}\n"
	if l, probs := parse(t, "parts.yml", big); len(l.Parts) != 0 || !has(probs, "error", "1 MB") {
		t.Errorf("big: %v", probs)
	}
	many := func(n int) string {
		var sb strings.Builder
		sb.WriteString("id,name\n")
		for i := range n {
			fmt.Fprintf(&sb, "p%d,P\n", i)
		}
		return sb.String()
	}
	if l, probs := parse(t, "p.csv", many(MaxParts)); len(l.Parts) != MaxParts || len(probs) != 0 {
		t.Errorf("max: %d %v", len(l.Parts), probs)
	}
	if l, probs := parse(t, "p.csv", many(MaxParts+5)); len(l.Parts) != MaxParts || !has(probs, "error", "2000") {
		t.Errorf("over: %d %v", len(l.Parts), probs)
	}
	bomb := "a: &a [x,x,x,x,x,x,x,x,x]\nb: &b [*a,*a,*a,*a,*a,*a,*a,*a]\nparts: [*b]\n"
	if l, probs := parse(t, "parts.yml", bomb); len(l.Parts) != 0 || !has(probs, "error", "aliases") {
		t.Errorf("aliases: %v %+v", probs, l)
	}
	// A huge number or a control character does no harm.
	l, probs := parse(t, "parts.yml", "parts:\n  - {id: a, name: \"a\\e[31m\\nb\", qty: 99999999999999999999, cost: 1e300}\n")
	if len(probs) != 2 || l.Parts[0].Qty != 1 || l.Parts[0].HasCost || strings.ContainsAny(l.Parts[0].Name, "\x1b\n") {
		t.Errorf("huge: %v %+v", probs, l.Parts)
	}
}
