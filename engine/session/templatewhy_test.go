package session

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
)

func TestPageTemplateWhy(t *testing.T) {
	z := structureFolder(t)
	for path, want := range map[string]TemplateWhy{
		"guides/a.md":       {Source: "rule", ID: "guide", Rule: "guides/**", Layout: "article"},
		"guides/b.md":       {Source: "frontmatter", ID: "other", Layout: "article"},
		"guides/c.md":       {Source: "opt-out", Layout: "article"},
		"guides/d.md":       {Source: "layout", Layout: "article"}, // an unknown template follows nothing: the layout still applies
		"guides/index.md":   {Source: "layout", Layout: "article"}, // a folder's home follows no path rule
		"guides/x/index.md": {Source: "frontmatter", ID: "guide", Layout: "article"},
		"blog/x.md":         {Source: "layout", Layout: "post"},
		"plain.md":          {Source: "layout", Layout: "article"},
	} {
		p, err := z.Page(path)
		if err != nil {
			t.Fatal(err)
		}
		got := p.Template
		if got != want {
			t.Errorf("%s: %+v, want %+v", path, got, want)
		}
	}
}

func TestPageTemplateWhyJSON(t *testing.T) {
	z := structureFolder(t)
	p, _ := z.Page("guides/a.md")
	b, _ := json.Marshal(p)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	tm, _ := m["template"].(map[string]any)
	if tm["source"] != "rule" || tm["id"] != "guide" || tm["rule"] != "guides/**" {
		t.Errorf("template in %s", b)
	}
}

func TestPageOutline(t *testing.T) {
	z := structureFolder(t)
	byText := func(p Page) map[string]bool {
		m := map[string]bool{}
		for _, o := range p.Outline {
			m[o.Text] = o.Present
		}
		return m
	}
	a, _ := z.Page("guides/a.md") // no Steps section
	if got := byText(a); !reflect.DeepEqual(got, map[string]bool{"Steps": false}) {
		t.Errorf("a: %v", got)
	}
	ok, _ := z.Page("guides/ok.md")
	if got := byText(ok); !reflect.DeepEqual(got, map[string]bool{"Steps": true}) {
		t.Errorf("ok: %v", got)
	}
	if o := ok.Outline[0]; o.Depth != 0 || o.Line == 0 {
		t.Errorf("present item has its line: %+v", o)
	}
	if p, _ := z.Page("plain.md"); p.Outline == nil || len(p.Outline) != 0 {
		t.Errorf("no template: an empty list, not null: %#v", p.Outline)
	}
	pv, _ := z.Preview("guides/a.md", "# A\n\n## Steps\n")
	if got := byText(pv); !reflect.DeepEqual(got, map[string]bool{"Steps": true}) {
		t.Errorf("the preview's outline follows the editor's text: %v", got)
	}
}

func TestStructureErrorPages(t *testing.T) {
	z := structureFolder(t)
	got, err := z.StructureErrorPages()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	// guides/a.md lacks Steps (error); b.md's warning does not count; ok.md is clean; blog/x.md lacks date, x/index.md follows guide (errors).
	want := []string{"blog/x.md", "guides/a.md", "guides/x/index.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}
