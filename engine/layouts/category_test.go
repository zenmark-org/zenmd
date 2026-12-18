package layouts

import "testing"

func TestCategoriesOrder(t *testing.T) {
	want := []struct{ id, label string }{
		{"pages", "General pages"},
		{"docs", "Technical documentation"},
		{"reference", "Reference and glossary"},
		{"project", "Specs and releases"},
		{"present", "Presentations and courses"},
		{"other", "Other"},
	}
	if len(Categories) != len(want) {
		t.Fatalf("%d categories, want %d: %+v", len(Categories), len(want), Categories)
	}
	for i, w := range want {
		c := Categories[i]
		if c.ID != w.id || c.Label != w.label || c.Description == "" {
			t.Errorf("category %d = %+v, want %s / %s with a description", i, c, w.id, w.label)
		}
		if CategoryIndex(w.id) != i || CategoryLabel(w.id) != w.label || CategoryOf(w.id) != w.id {
			t.Errorf("helpers disagree for %s", w.id)
		}
	}
}

func TestCategoryFallback(t *testing.T) {
	for in, want := range map[string]string{"": "other", "nope": "other", " Present ": "present", "DOCS": "docs", "<b>": "other"} {
		if got := CategoryOf(in); got != want {
			t.Errorf("CategoryOf(%q) = %q, want %q", in, got, want)
		}
	}
	if CategoryLabel("nope") != "Other" || CategoryLabel("") != "Other" {
		t.Error("an unknown id is labelled Other")
	}
	if CategoryIndex("nope") != len(Categories)-1 || CategoryIndex("") != len(Categories)-1 {
		t.Error("an unknown id sorts with other")
	}
}
