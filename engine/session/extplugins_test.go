package session

import (
	"strings"
	"testing"
)

func TestPluginsSortedByCategory(t *testing.T) {
	files := map[string]string{
		"README.md": "# Home\n",
		// external plugins: one in the same category as built-ins, one with none, one unknown
		".zen/plugins/zfig/plugin.yml":   "id: zfig\nversion: 1.0.0\napiVersion: 1\ncategory: Figures\n",
		".zen/plugins/aplain/plugin.yml": "id: aplain\nversion: 1.0.0\napiVersion: 1\n",
		".zen/plugins/odd/plugin.yml":    "id: odd\nversion: 1.0.0\napiVersion: 1\ncategory: x\n",
	}
	z, _, _ := openWith(t, pluginTree(t, files), t.TempDir(), true)
	list := z.Plugins()
	rank := map[string]int{"text": 0, "layout": 1, "figures": 2, "code": 3, "links": 4, "interactive": 5, "other": 6}
	for i := 1; i < len(list); i++ {
		a, b := list[i-1], list[i]
		if a.Status == "invalid" || b.Status == "invalid" {
			continue
		}
		ra, rb := rank[a.Category], rank[b.Category]
		if ra > rb || (ra == rb && a.ID > b.ID) {
			t.Errorf("%s (%s) before %s (%s)", a.ID, a.Category, b.ID, b.Category)
		}
	}
	if got := infoOf(t, z, "diagram"); got.Category != "figures" || got.CategoryLabel != "Figures and data" {
		t.Errorf("diagram: %+v", got)
	}
	if got := infoOf(t, z, "codeblock"); got.Category != "code" || got.CategoryLabel != "Code" {
		t.Errorf("codeblock: %+v", got)
	}
	zfig := infoOf(t, z, "zfig")
	if zfig.Category != "figures" || zfig.Source != "folder" {
		t.Errorf("zfig: %+v", zfig)
	}
	idx := func(id string) int {
		for i, p := range list {
			if p.ID == id {
				return i
			}
		}
		return -1
	}
	if idx("diagram") > idx("zfig") {
		t.Error("a folder plugin sorts by id inside its category, after diagram")
	}
	if a := infoOf(t, z, "aplain"); a.Category != "other" || a.CategoryLabel != "Other" {
		t.Errorf("aplain: %+v", a)
	}
	if o := infoOf(t, z, "odd"); o.Category != "other" || !strings.Contains(o.Problem, `unknown category "x"; it is listed under Other`) {
		t.Errorf("odd: %+v", o)
	}
}
