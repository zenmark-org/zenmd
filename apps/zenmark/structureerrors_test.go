package app

import (
	"reflect"
	"testing"
)

func TestStructureErrorsBinding(t *testing.T) {
	dir := tree(t, map[string]string{
		".zen/templates/guide.yml": "id: guide\nname: Guide\nstructure:\n  - section: { heading: Steps, severity: error }\n",
		"README.md":                "# Home\n\n[G](a.md) [B](b.md)\n",
		"a.md":                     "---\ntemplate: guide\n---\n# A\n",
		"b.md":                     "---\ntemplate: guide\n---\n# B\n\n## Steps\n",
	})
	z, _, _, _ := newTestZen(t, dir, "README.md", "read")
	got, err := z.StructureErrors()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if _, err := z.CloseFolder(); err != nil {
		t.Fatal(err)
	}
	if _, err := z.StructureErrors(); err == nil {
		t.Error("no folder is open: want an error")
	}
}
