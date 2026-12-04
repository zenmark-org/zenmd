package plugins

import "testing"

func TestCategoriesOrder(t *testing.T) {
	var ids []string
	for _, c := range Categories {
		ids = append(ids, c.ID)
		if c.Label == "" || c.Description == "" {
			t.Errorf("category %q lacks a label or description", c.ID)
		}
	}
	want := []string{"text", "layout", "figures", "code", "links", "interactive", "other"}
	if len(ids) != len(want) {
		t.Fatalf("categories %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("categories %v, want %v", ids, want)
		}
	}
}

func TestCategoryLabel(t *testing.T) {
	for id, want := range map[string]string{
		"text": "Text and notes", "layout": "Layout", "figures": "Figures and data", "code": "Code",
		"links": "Links and reuse", "interactive": "Interactive", "other": "Other",
		"nope": "Other", "": "Other",
	} {
		if got := CategoryLabel(id); got != want {
			t.Errorf("CategoryLabel(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestCategoryOfUnknownAndEmpty(t *testing.T) {
	for cat, want := range map[string]string{"figures": "figures", "": "other", "Figures": "other", "nope": "other", "other": "other"} {
		if got := CategoryOf(Manifest{Category: cat}); got != want {
			t.Errorf("CategoryOf(%q) = %q, want %q", cat, got, want)
		}
	}
}

func TestCategoryIndex(t *testing.T) {
	if CategoryIndex("text") != 0 || CategoryIndex("other") != len(Categories)-1 || CategoryIndex("zzz") != len(Categories)-1 {
		t.Fatal("CategoryIndex")
	}
}
