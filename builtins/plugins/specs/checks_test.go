package specs

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func TestUnknownDependency(t *testing.T) {
	pages := []plugins.PageInfo{
		sp("a", "specified", 2, map[string]any{"depends-on": []any{"x/y", "b"}}),
		sp("b", "specified", 1, nil),
	}
	ps := checkSpec(t, pages, nil, "a", "")
	if !has(ps, "error", `depends on "x/y", which is not a spec under specs/`) {
		t.Fatalf("%+v", ps)
	}
	if has(ps, "error", `"b"`) || has(ps, "warning", `"b"`) {
		t.Fatalf("b is fine: %+v", ps)
	}
	for _, p := range ps {
		if p.Line != 0 {
			t.Fatalf("whole page problems have line 0: %+v", p)
		}
	}
}

func TestDependencyWave(t *testing.T) {
	pages := []plugins.PageInfo{
		sp("a", "specified", 4, map[string]any{"depends-on": []any{"same", "later", "done-same", "earlier", "nowave"}}),
		sp("same", "specified", 4, nil),
		sp("later", "draft", 5, nil),
		sp("done-same", "done", 4, nil),
		sp("earlier", "specified", 3, nil),
		pg("specs/nowave/spec.md", "No wave", map[string]any{"status": "draft"}),
	}
	ps := checkSpec(t, pages, nil, "a", "")
	if !has(ps, "warning", `depends on "same" (wave 4), which is not in an earlier wave`) {
		t.Fatalf("same: %+v", ps)
	}
	if !has(ps, "warning", `depends on "later" (wave 5), which is not in an earlier wave`) {
		t.Fatalf("later: %+v", ps)
	}
	for _, id := range []string{"done-same", "earlier", "nowave"} {
		if has(ps, "warning", `"`+id+`"`) || has(ps, "error", `"`+id+`"`) {
			t.Fatalf("%s should be fine: %+v", id, ps)
		}
	}
}

func TestCycle(t *testing.T) {
	pages := []plugins.PageInfo{
		sp("a", "draft", 1, map[string]any{"depends-on": []any{"b"}}),
		sp("b", "draft", 2, map[string]any{"depends-on": []any{"c"}}),
		sp("c", "draft", 3, map[string]any{"depends-on": []any{"a"}}),
		sp("d", "draft", 4, map[string]any{"depends-on": []any{"a"}}),
		sp("self", "draft", 5, map[string]any{"depends-on": []any{"self"}}),
	}
	for id, want := range map[string]string{"a": "a → b → c → a", "b": "b → c → a → b", "c": "c → a → b → c", "self": "self → self"} {
		ps := checkSpec(t, pages, nil, id, "")
		if !has(ps, "error", want) {
			t.Errorf("%s: want cycle %q: %+v", id, want, ps)
		}
	}
	// d only depends on a cycle, it is not in it
	for _, p := range checkSpec(t, pages, nil, "d", "") {
		if strings.Contains(p.Message, "→") {
			t.Fatalf("d is not in the cycle: %+v", p)
		}
	}
}

func TestOwnsOverlap(t *testing.T) {
	pages := []plugins.PageInfo{
		sp("a", "in-progress", 3, map[string]any{"owns": []any{"engine/index/**", "docs/x.md"}}),
		sp("b", "specified", 3, map[string]any{"owns": []any{"engine/index/meta.go"}}),
		sp("c", "done", 3, map[string]any{"owns": []any{"engine/index/**"}}),
		sp("d", "specified", 4, map[string]any{"owns": []any{"engine/index/**"}}),
		sp("e", "specified", 3, map[string]any{"owns": []any{"engine/nav/**"}}),
		pg("specs/f/spec.md", "F", map[string]any{"status": "specified", "owns": []any{"engine/index/**"}}),
	}
	ps := checkSpec(t, pages, nil, "a", "")
	if !has(ps, "error", `"engine/index/**"`) || !has(ps, "error", `"engine/index/meta.go"`) || !has(ps, "error", `"b"`) {
		t.Fatalf("a vs b: %+v", ps)
	}
	n := 0
	for _, p := range ps {
		if p.Severity == "error" {
			n++
			for _, no := range []string{`"c"`, `"d"`, `"e"`, `"f"`} {
				if strings.Contains(p.Message, no) {
					t.Fatalf("a must not clash with %s: %+v", no, p)
				}
			}
		}
	}
	if n != 1 {
		t.Fatalf("want one error, got %+v", ps)
	}
	// a done spec itself is not checked
	if ps = checkSpec(t, pages, nil, "c", ""); has(ps, "error", "overlap") || has(ps, "error", "owns") {
		t.Fatalf("done: %+v", ps)
	}
}

func TestOverlapBothSides(t *testing.T) {
	pages := []plugins.PageInfo{
		sp("a", "specified", 3, map[string]any{"owns": []any{"engine/index/**"}}),
		sp("b", "specified", 3, map[string]any{"owns": []any{"engine/index/meta.go"}}),
	}
	pa := checkSpec(t, pages, nil, "a", "")
	pb := checkSpec(t, pages, nil, "b", "")
	if !has(pa, "error", `"b"`) || !has(pb, "error", `"a"`) {
		t.Fatalf("a: %+v b: %+v", pa, pb)
	}
	if !has(pb, "error", `"engine/index/**"`) || !has(pb, "error", `"engine/index/meta.go"`) {
		t.Fatalf("both entries named: %+v", pb)
	}
}

func TestMissingTestFiles(t *testing.T) {
	src := "---\nstatus: in-progress\n---\n# T\n\n## Tests\n\n| # | Behaviour | Test |\n|---|---|---|\n" +
		"| 1 | a | `pkg/a_test.go: TestA` |\n" + // line 10, exists
		"| 2 | b | `pkg/b_test.go: TestB` |\n" + // 11, missing
		"| 3 | c | `web/c.test.ts` and `web/d.test.js` |\n" + // 12, c ok, d missing
		"| 4 | d | `pkg/helper.go` `py/e_test.py` |\n" + // 13, e missing
		"\n## Notes\n\n| 5 | x | `pkg/notes_test.go` |\n"
	files := map[string]string{"pkg/a_test.go": "x", "web/c.test.ts": "x"}
	pages := []plugins.PageInfo{sp("a", "in-progress", 1, nil), sp("d", "done", 1, nil), sp("s", "specified", 1, nil), sp("dr", "draft", 1, nil)}
	ps := checkSpec(t, pages, files, "a", src)
	lines := map[int]string{}
	for _, p := range ps {
		if p.Severity != "warning" {
			t.Fatalf("a warning: %+v", p)
		}
		lines[p.Line] += p.Message + ";"
	}
	if len(ps) != 3 || !strings.Contains(lines[11], "pkg/b_test.go") || !strings.Contains(lines[12], "web/d.test.js") || !strings.Contains(lines[13], "py/e_test.py") {
		t.Fatalf("%+v", ps)
	}
	if ps = checkSpec(t, pages, files, "d", src); len(ps) != 3 {
		t.Fatalf("done is checked: %+v", ps)
	}
	for _, id := range []string{"s", "dr"} {
		if ps = checkSpec(t, pages, files, id, src); len(ps) != 0 {
			t.Fatalf("%s is not checked: %+v", id, ps)
		}
	}
}

func TestBadValues(t *testing.T) {
	pages := []plugins.PageInfo{
		pg("specs/a/spec.md", "A", map[string]any{"status": "specified", "wave": "three", "depends-on": "b", "owns": 7}),
		sp("b", "specified", 1, map[string]any{"owns": []any{"x"}}),
	}
	ps := checkSpec(t, pages, nil, "a", "")
	for _, k := range []string{"wave", "depends-on", "owns"} {
		if !has(ps, "warning", k) {
			t.Fatalf("%s: %+v", k, ps)
		}
	}
	for _, p := range ps {
		if p.Severity == "error" {
			t.Fatalf("a bad key is ignored: %+v", p)
		}
	}
}

func FuzzCheckPage(f *testing.F) {
	f.Add("specified", "3", "x", "y/**")
	f.Add("", "", "", "")
	f.Add("in-progress", "a", "\x00", "[")
	f.Fuzz(func(t *testing.T, status, wave, dep, own string) {
		for _, w := range []any{wave, 3, nil, []any{wave}, 2.5} {
			fm := map[string]any{"status": status, "wave": w, "depends-on": []any{dep, 1, nil}, "owns": []any{own, own + "/**"}}
			other := map[string]any{"status": "specified", "wave": 3, "owns": []any{own}, "depends-on": []any{"a"}}
			pages := []plugins.PageInfo{pg("specs/a/spec.md", "A", fm), pg("specs/b/spec.md", "B", other)}
			f := newCtx("specs/a/spec.md", pages, nil)
			New().(plugins.PageCheckHook).CheckPage(f.ctx, fm, []byte("## Tests\n| `a_test.go` |\n"))
			New().(plugins.BlockHook).RenderBlock(f.ctx, plugins.Block{Name: "spec-board", Attrs: map[string]string{"by": "wave"}})
			New().(plugins.BlockHook).RenderBlock(f.ctx, plugins.Block{Name: "spec-board"})
		}
	})
}

func TestManySpecs(t *testing.T) {
	if testing.Short() {
		t.Skip("-short")
	}
	var pages []plugins.PageInfo
	for i := 0; i < 2000; i++ {
		pages = append(pages, sp(fmt.Sprintf("area%d/f%d", i%40, i), "specified", i%2+1, map[string]any{
			"owns":       []any{fmt.Sprintf("pkg%d/**", i), fmt.Sprintf("docs/f%d.md", i)},
			"depends-on": []any{fmt.Sprintf("area%d/f%d", (i+1)%40, i+1)},
		}))
	}
	start := time.Now()
	checkSpec(t, pages, nil, "area0/f0", "")
	f := newCtx("specs/README.md", pages, nil)
	out := block(t, f, nil)
	out2 := block(t, f, map[string]string{"by": "wave"})
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("too slow: %v", d)
	}
	if !strings.Contains(out, "area0/f0") || !strings.Contains(out2, "area0/f0") {
		t.Fatal("board missing specs")
	}
}
