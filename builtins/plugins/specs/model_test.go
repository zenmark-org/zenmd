package specs

import (
	"reflect"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func TestSpecsFromPages(t *testing.T) {
	pages := []plugins.PageInfo{
		pg("specs/engine/nav/spec.md", "Nav", nil),
		pg("specs/_template/spec.md", "Template", nil),
		pg("specs/_template/sub/spec.md", "Template sub", nil),
		pg("specs/README.md", "Readme", nil),
		pg("specs/engine/nav/notes.md", "Notes", nil),
		pg("specs/spec.md", "No id", nil),
		pg("plans/a/spec.md", "Plan A", nil),
		pg("specs/plugins/specs/spec.md", "Specs", nil),
	}
	got := specsFromPages("specs", pages)
	var ids []string
	for _, s := range got {
		ids = append(ids, s.ID)
	}
	if want := []string{"engine/nav", "plugins/specs"}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if got[0].Path != "specs/engine/nav/spec.md" || got[0].Title != "Nav" {
		t.Fatalf("spec = %+v", got[0])
	}
	// the root option
	got = specsFromPages("plans", pages)
	if len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("plans = %+v", got)
	}
	// a root written with slashes is the same
	if got = specsFromPages("./plans/", pages); len(got) != 1 {
		t.Fatalf("plans/ = %+v", got)
	}
	if got = specsFromPages("", pages); len(got) != 2 {
		t.Fatalf("empty root should be specs: %+v", got)
	}
}

func TestSpecFields(t *testing.T) {
	s := parseSpec("specs/a/spec.md", "specs", "A", map[string]any{
		"status":     "in-progress",
		"wave":       3,
		"depends-on": []any{"x/y", "z"},
		"owns":       []any{"engine/**", "/docs/a.md", "./docs/b.md", "dir/"},
		"target":     "0.9.0",
		"branch":     "feature/a",
	})
	if s.ID != "a" || s.Status != "in-progress" || !s.HasWave || s.Wave != 3 || s.Target != "0.9.0" || s.Branch != "feature/a" {
		t.Fatalf("%+v", s)
	}
	if !reflect.DeepEqual(s.DependsOn, []string{"x/y", "z"}) {
		t.Fatalf("depends-on %v", s.DependsOn)
	}
	if !reflect.DeepEqual(s.Owns, []string{"engine/**", "docs/a.md", "docs/b.md", "dir"}) {
		t.Fatalf("owns normalised: %v", s.Owns)
	}
	// missing status is draft, missing wave is no wave
	s = parseSpec("specs/b/spec.md", "specs", "B", map[string]any{})
	if s.Status != "draft" || s.HasWave || len(s.DependsOn) != 0 {
		t.Fatalf("%+v", s)
	}
	s = parseSpec("specs/b/spec.md", "specs", "B", nil)
	if s.Status != "draft" {
		t.Fatalf("no frontmatter: %+v", s)
	}
	// other number types
	for _, w := range []any{int64(4), uint64(4), float64(4)} {
		if s = parseSpec("specs/b/spec.md", "specs", "B", map[string]any{"wave": w}); !s.HasWave || s.Wave != 4 {
			t.Fatalf("wave %T: %+v", w, s)
		}
	}
	// bad values are ignored and noted
	s = parseSpec("specs/b/spec.md", "specs", "B", map[string]any{"wave": "soon", "depends-on": "x", "owns": []any{1, "ok"}})
	if s.HasWave || len(s.DependsOn) != 0 || len(s.Owns) != 0 || len(s.Bad) != 3 {
		t.Fatalf("%+v", s)
	}
	if s = parseSpec("specs/b/spec.md", "specs", "B", map[string]any{"wave": 1.5}); s.HasWave || len(s.Bad) != 1 {
		t.Fatalf("fractional wave: %+v", s)
	}
}
