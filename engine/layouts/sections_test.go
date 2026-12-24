package layouts

import (
	"html/template"
	"strings"
	"testing"
)

func sectionsOf(t *testing.T, content string) []Section {
	t.Helper()
	d := &Data{Content: template.HTML(content)}
	ss := d.Sections()
	var all strings.Builder
	for _, s := range ss {
		all.WriteString(string(s.HTML))
	}
	if all.String() != string(d.Body()) {
		t.Errorf("the sections do not add up to the body:\n%q\n%q", all.String(), d.Body())
	}
	return ss
}

func TestSections(t *testing.T) {
	ss := sectionsOf(t, `<h1 id="t">T</h1>
<p>Intro<br>two <img src="a.png"></p>
<h2 id="one">One <em>&amp; only</em></h2>
<h3 id="sub">Sub</h3><p>x</p>
<h2>Two</h2><ul><li>y</li></ul>
`)
	if len(ss) != 3 {
		t.Fatalf("%d sections: %+v", len(ss), ss)
	}
	if ss[0].ID != "" || ss[0].Text != "" || !strings.Contains(string(ss[0].HTML), "Intro") {
		t.Errorf("introduction %+v", ss[0])
	}
	if ss[1].ID != "one" || ss[1].Text != "One & only" || !strings.HasPrefix(string(ss[1].HTML), `<h2 id="one">`) || !strings.Contains(string(ss[1].HTML), "Sub") {
		t.Errorf("first %+v", ss[1])
	}
	if ss[2].ID != "" || ss[2].Text != "Two" {
		t.Errorf("second %+v", ss[2])
	}
}

func TestSectionsNestedHeadingDoesNotSplit(t *testing.T) {
	ss := sectionsOf(t, `<h2 id="a">A</h2><div class="note"><h2 id="in">Inside</h2><p>x</p></div><svg><path d="M0"/></svg><h2 id="b">B</h2>`)
	if len(ss) != 2 || ss[0].ID != "a" || ss[1].ID != "b" {
		t.Errorf("%+v", ss)
	}
}

func TestSectionsEmptyAndPlain(t *testing.T) {
	if ss := sectionsOf(t, "<h1>T</h1>\n"); len(ss) != 0 {
		t.Errorf("an empty page has sections: %+v", ss)
	}
	if ss := sectionsOf(t, "<p>Only text</p>"); len(ss) != 1 || ss[0].Text != "" {
		t.Errorf("%+v", ss)
	}
}
