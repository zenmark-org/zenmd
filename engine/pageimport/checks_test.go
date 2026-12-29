package pageimport

import (
	"slices"
	"strings"
	"testing"
)

const checkedText = "---\nlayout: recipe\nservings: 4\n---\n# Bean soup\n\n## Ingredients\n\n:::ingredients\n- 500 g white beans\n:::\n\n## Method\n\n1. Soak the beans.\n2. Cook them.\n"

func kinds(c []Check) map[string]Check {
	m := map[string]Check{}
	for _, x := range c {
		m[x.Kind] = x
	}
	return m
}

func TestChecksKinds(t *testing.T) {
	o := options(t)
	d := Draft{Folder: "recipes/soups", Name: "bean-soup-2", Text: checkedText, Check: []string{
		"Servings: not in the photo, set to 4",
		"Unsure: the amount of 'white beans' is hard to read",
		"Missing section 'Method'",
		"bean-soup.md exists, so the name is bean-soup-2",
		"Nonsense: a field the template does not have",
		"A picture was left out: its box is too small.",
		"cook is required by the recipe template",
	}}
	got := Checks(o, d)
	if len(got) != len(d.Check) {
		t.Fatalf("%+v", got)
	}
	want := []Check{
		{Kind: "field", Field: "servings", Value: "4"},
		{Kind: "unsure", Quote: "white beans"},
		{Kind: "section", Section: "Method"},
		{Kind: "name", Value: "bean-soup-2"},
		{Kind: "other"},
		{Kind: "other"},
		{Kind: "field", Field: "cook"},
	}
	for i, w := range want {
		w.Text = d.Check[i]
		if got[i] != w {
			t.Errorf("%d: %+v, want %+v", i, got[i], w)
		}
	}
}

func TestQuoteFound(t *testing.T) {
	o := options(t)
	for note, want := range map[string]string{
		"Unsure: 'white beans' may be wrong":     "white beans",
		"Unsure: ‘Soak the beans’ is smudged":    "Soak the beans",
		"Unsure: „Cook them” is faint":           "Cook them",
		"Unsure: „Cook them“ is faint":           "Cook them",
		"Unsure: “500 g” or 800 g":               "500 g",
		`Unsure: "Bean soup" or bean stew`:       "Bean soup",
		"Unsure: 'black beans' is not in it":     "",
		"Unsure: the cook's note can't be read":  "",
		"Unsure: 'nothing', then 'Method' is it": "Method",
		"Unsure: the salt":                       "",
	} {
		got := Checks(o, Draft{Text: checkedText, Check: []string{note}})
		if len(got) != 1 || got[0].Kind != "unsure" || got[0].Quote != want {
			t.Errorf("%s: %+v, want %q", note, got, want)
		}
	}
}

func TestFixField(t *testing.T) {
	got, err := FixField(checkedText, "servings", "6")
	if err != nil || !strings.Contains(got, "\nservings: 6\n") || strings.Count(got, "servings") != 1 {
		t.Errorf("%v\n%s", err, got)
	}
	got, err = FixField(checkedText, "prep", "20m")
	if err != nil || !strings.Contains(got, "prep: 20m\n---\n# Bean soup") {
		t.Errorf("%v\n%s", err, got)
	}
	// a value cannot add lines or keys
	got, err = FixField(checkedText, "cuisine", "x\nlayout: evil\n---\n<script>y</script>")
	if err != nil || strings.Contains(got, "\nlayout: evil") || strings.Contains(got, "<script") {
		t.Errorf("%v\n%s", err, got)
	}
	if got, err = FixField("# Untitled\n\nText.\n", "title", "Stew"); err != nil || got != "# Stew\n\nText.\n" {
		t.Errorf("%v %q", err, got)
	}
	if got, err = FixField("# A\n", "servings", "2"); err != nil || got != "---\nservings: 2\n---\n# A\n" {
		t.Errorf("%v %q", err, got)
	}
	for _, field := range []string{"", "a b", "x:\ny", "layout", "layoutOptions.a"} {
		if _, err := FixField(checkedText, field, "1"); err == nil {
			t.Errorf("%q was set", field)
		}
	}
	if _, err := FixField(checkedText, "prep", " "); err == nil {
		t.Error("an empty value")
	}
}

func TestAddSection(t *testing.T) {
	o := options(t)
	text := "# A\n\nIntro.\n\n## Method\n\n1. Cook.\n\n## Tips\n\nKeep.\n"
	got, line, err := AddSection(o, text, "Ingredients")
	if err != nil || got != "# A\n\nIntro.\n\n## Ingredients\n\n\n## Method\n\n1. Cook.\n\n## Tips\n\nKeep.\n" || line != 5 {
		t.Errorf("%v %d %q", err, line, got)
	}
	// after the section before it, not at the end
	got, line, err = AddSection(o, "# A\n\n## Ingredients\n\n- x\n\n## Tips\n\nKeep.\n", "Method")
	if err != nil || got != "# A\n\n## Ingredients\n\n- x\n\n## Method\n\n\n## Tips\n\nKeep.\n" || line != 7 {
		t.Errorf("%v %d %q", err, line, got)
	}
	got, line, err = AddSection(o, "# A\n\nIntro.\n", "Method")
	if err != nil || got != "# A\n\nIntro.\n\n## Method\n\n" || line != 5 {
		t.Errorf("%v %d %q", err, line, got)
	}
	// a section already there, a heading in code, and one the template does not have
	if got, line, err = AddSection(o, text, "Method"); err != nil || got != text || line != 5 {
		t.Errorf("%v %d %q", err, line, got)
	}
	if got, _, err = AddSection(o, "# A\n\n```\n## Method\n```\n", "Method"); err != nil || !strings.HasSuffix(got, "```\n\n## Method\n\n") {
		t.Errorf("%v %q", err, got)
	}
	if _, _, err := AddSection(o, text, "Nope\n# x"); err == nil {
		t.Error("not a section of the template")
	}
}

func TestRecheck(t *testing.T) {
	o := options(t)
	o.Problems = func(string, string) []string { return nil }
	text := strings.Replace(checkedText, "\n## Method\n\n1. Soak the beans.\n2. Cook them.\n", "", 1)
	d := Draft{Folder: "recipes/soups", Name: "bean-soup", Text: text, Check: []string{"Unsure: the salt", "Title: not in the photo", "Prep: not in the photo", "Missing section 'Method'"}}
	texts := func(c []Check) []string {
		var out []string
		for _, x := range c {
			out = append(out, x.Text)
		}
		return out
	}
	if got := texts(Recheck(o, d, d.Text)); !slices.Equal(got, d.Check) {
		t.Errorf("unchanged: %q", got)
	}
	fixed := strings.Replace(checkedText, "servings: 4\n", "servings: 4\nprep: 20m\n", 1)
	if got := texts(Recheck(o, d, fixed)); !slices.Equal(got, d.Check[:2]) {
		t.Errorf("fixed: %q", got)
	}
}
