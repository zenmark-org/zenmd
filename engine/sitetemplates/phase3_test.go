package sitetemplates

import (
	"strings"
	"testing"
)

// home: { tagline: … } fills the {{tagline}} of the home template, as index.tagline does for an index.
func TestHomeTagline(t *testing.T) {
	m := "id: docs\nname: Docs\nversion: 1.0.0\nlayout: landing\nhome: { template: home, tagline: \"Small steps\" }\nsections:\n  - { id: a, title: Alpha, folder: alpha, template: how-to }\ntemplates: [how-to]\n"
	files := map[string]string{".zen/templates/home.yml": "id: home\nname: Home\nfields:\n  title: { required: true }\n  tagline: { default: \"{{tagline}}\" }\nskeleton: |\n  # {{title}}\n\n  {{sections}}\n"}
	target, _ := buildSections(t, m, files)
	if got := read(t, target, "index.md"); got != "---\ntagline: Small steps\n---\n# My Docs\n\n- [Alpha](alpha/index.md)\n" {
		t.Errorf("home:\n%q", got)
	}
	// With no tagline, no field.
	m = strings.Replace(m, ", tagline: \"Small steps\"", "", 1)
	target, _ = buildSections(t, m, files)
	if got := read(t, target, "index.md"); strings.Contains(got, "tagline") {
		t.Errorf("home without a tagline:\n%q", got)
	}
}

// A page's set: value that is a flow mapping is written as one (layoutOptions: { id: first-path }), not as quoted text.
func TestSetFlowMapping(t *testing.T) {
	m := "id: docs\nname: Docs\nversion: 1.0.0\nlayout: docs\nsections:\n  - id: a\n    title: Alpha\n    folder: alpha\n    template: how-to\n    pages:\n      - { file: one.md, title: One, set: { layoutOptions: \"{ id: first-path }\", note: \"{not a mapping\" } }\ntemplates: [how-to]\n"
	target, _ := buildSections(t, m, nil)
	got := read(t, target, "alpha/one.md")
	if !strings.HasPrefix(got, "---\nlayoutOptions: { id: first-path }\nnote: ") || strings.Contains(got, "'{ id") {
		t.Errorf("page:\n%q", got)
	}
}
