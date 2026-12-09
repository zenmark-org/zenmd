package specs

import (
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

var tagRE = regexp.MustCompile(`<[^>]*>`)

func text(s string) string { return strings.Join(strings.Fields(tagRE.ReplaceAllString(s, " ")), " ") }

func boardPages() []plugins.PageInfo {
	return []plugins.PageInfo{
		sp("b/two", "done", 2, map[string]any{"target": "0.9.0"}),
		sp("a/one", "done", 1, map[string]any{"target": "0.8.0"}),
		sp("c/three", "in-progress", 3, map[string]any{"depends-on": []any{"a/one", "b/two"}, "target": "0.9.0"}),
		sp("d/four", "specified", 3, nil),
		pg("specs/e/five/spec.md", "Five", map[string]any{"status": "specified"}),
		pg("specs/f/six/spec.md", "Six", nil),
		pg("specs/_template/spec.md", "Template", nil),
	}
}

func TestBoardByStatus(t *testing.T) {
	f := newCtx("specs/README.md", boardPages(), nil)
	out := block(t, f, nil)
	// four columns in order, each a section with an h3 holding name and count
	secs := regexp.MustCompile(`(?s)<section[^>]*>.*?</section>`).FindAllString(out, -1)
	if len(secs) != 4 {
		t.Fatalf("want 4 sections, got %d:\n%s", len(secs), out)
	}
	heads := []string{"Draft 1", "Specified 2", "In progress 1", "Done 2"}
	for i, s := range secs {
		h := regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`).FindStringSubmatch(s)
		if h == nil || text(h[1]) != heads[i] {
			t.Fatalf("column %d heading = %v, want %q", i, h, heads[i])
		}
	}
	// ordered by wave then id; no wave last
	if !(strings.Index(secs[1], "d/four") < strings.Index(secs[1], "e/five")) {
		t.Fatalf("specified order:\n%s", secs[1])
	}
	if !(strings.Index(secs[3], "a/one") < strings.Index(secs[3], "b/two")) {
		t.Fatalf("done order:\n%s", secs[3])
	}
	// a card: link with the title, the id, wave and target
	c := secs[2]
	if !strings.Contains(c, `<a`) || !strings.Contains(c, `href="c/three/spec.md"`) || !strings.Contains(text(c), "Title of c/three") ||
		!strings.Contains(text(c), "c/three") || !strings.Contains(text(c), "wave 3") || !strings.Contains(text(c), "0.9.0") {
		t.Fatalf("card:\n%s", c)
	}
	if strings.Contains(out, "Template") || strings.Contains(out, "Other") {
		t.Fatalf("no template, no Other column:\n%s", out)
	}
	if len(*f.warns) != 0 {
		t.Fatalf("warnings: %v", *f.warns)
	}
	// links are relative to the page that holds the board
	f = newCtx("docs/wiki/board.md", boardPages(), nil)
	if out = block(t, f, nil); !strings.Contains(out, `href="../../specs/c/three/spec.md"`) {
		t.Fatalf("relative link:\n%s", out)
	}
	// the Other column and its warning
	pages := append(boardPages(), pg("specs/g/odd/spec.md", "Odd", map[string]any{"status": "wip"}))
	f = newCtx("specs/README.md", pages, nil)
	out = block(t, f, map[string]string{"by": "status"})
	secs = regexp.MustCompile(`(?s)<section[^>]*>.*?</section>`).FindAllString(out, -1)
	if len(secs) != 5 || text(secs[4]) == "" || !strings.Contains(text(secs[4]), "Other 1") || !strings.Contains(secs[4], "Odd") {
		t.Fatalf("Other column:\n%s", out)
	}
	if len(*f.warns) != 1 || !strings.Contains((*f.warns)[0], "g/odd") || !strings.Contains((*f.warns)[0], "wip") {
		t.Fatalf("warnings: %v", *f.warns)
	}
	// the root attribute overrides the option
	pages = []plugins.PageInfo{pg("plans/x/spec.md", "Plan X", nil)}
	f = newCtx("README.md", pages, nil)
	f.ctx.Config["root"] = "specs"
	if out = block(t, f, map[string]string{"root": "plans"}); !strings.Contains(out, "Plan X") {
		t.Fatalf("root attr:\n%s", out)
	}
	if out = block(t, f, nil); !strings.Contains(out, "No specs under") {
		t.Fatalf("option root:\n%s", out)
	}
	f.ctx.Config["root"] = "plans"
	if out = block(t, f, nil); !strings.Contains(out, "Plan X") {
		t.Fatalf("option root:\n%s", out)
	}
	// a board on a spec page works, two boards on a page too
	f = newCtx("specs/c/three/spec.md", boardPages(), nil)
	if out = block(t, f, nil); !strings.Contains(out, "c/three") {
		t.Fatal("board on a spec page")
	}
	if out2 := block(t, f, nil); out2 != out {
		t.Fatal("a board must not depend on earlier boards")
	}
}

func TestBoardByWave(t *testing.T) {
	f := newCtx("specs/README.md", boardPages(), nil)
	out := block(t, f, map[string]string{"by": "wave"})
	secs := regexp.MustCompile(`(?s)<section[^>]*>.*?</section>`).FindAllString(out, -1)
	if len(secs) != 4 {
		t.Fatalf("want waves 1, 2, 3 and No wave, got %d:\n%s", len(secs), out)
	}
	for i, h := range []string{"Wave 1", "Wave 2", "Wave 3", "No wave"} {
		m := regexp.MustCompile(`(?s)<h3[^>]*>(.*?)</h3>`).FindStringSubmatch(secs[i])
		if m == nil || !strings.HasPrefix(text(m[1]), h) {
			t.Fatalf("section %d heading = %v, want %q", i, m, h)
		}
	}
	w3 := secs[2]
	if !strings.Contains(w3, "<table") {
		t.Fatalf("a table:\n%s", w3)
	}
	for _, h := range []string{"Spec", "Status", "Depends on", "Target"} {
		if !strings.Contains(w3, ">"+h+"</th>") {
			t.Fatalf("header %q:\n%s", h, w3)
		}
	}
	row := regexp.MustCompile(`(?s)<tr>.*?c/three.*?</tr>`).FindString(w3)
	if !strings.Contains(row, `href="c/three/spec.md"`) || !strings.Contains(row, "zen-status-in-progress") || !strings.Contains(text(row), "In progress") ||
		!strings.Contains(text(row), "a/one, b/two") || !strings.Contains(text(row), "0.9.0") {
		t.Fatalf("row:\n%s", row)
	}
	if !strings.Contains(secs[3], "Six") || strings.Contains(secs[3], "Title of") {
		t.Fatalf("No wave section:\n%s", secs[3])
	}
}

func TestBoardStatic(t *testing.T) {
	for _, by := range []string{"status", "wave"} {
		out := block(t, newCtx("specs/README.md", boardPages(), nil), map[string]string{"by": by})
		low := strings.ToLower(out)
		for _, bad := range []string{"<script", "onclick", "onload", "javascript:", "<button", "<style"} {
			if strings.Contains(low, bad) {
				t.Fatalf("%s: found %q:\n%s", by, bad, out)
			}
		}
	}
	if len(New().(interface{ Entry() plugins.Assets }).Entry().JS) != 0 {
		t.Fatal("no script")
	}
	// an unknown by is a warning and the default
	f := newCtx("specs/README.md", boardPages(), nil)
	out := block(t, f, map[string]string{"by": "colour"})
	if len(*f.warns) != 1 || !strings.Contains(out, "Draft") {
		t.Fatalf("by: %v\n%s", *f.warns, out)
	}
}

func TestBoardEmpty(t *testing.T) {
	f := newCtx("README.md", nil, nil)
	for _, by := range []string{"status", "wave"} {
		out := block(t, f, map[string]string{"by": by})
		if !strings.Contains(text(out), "No specs under specs/") || strings.Contains(out, "<table") || strings.Contains(out, "<section") {
			t.Fatalf("%s:\n%s", by, out)
		}
	}
	f.ctx.Pages = nil
	if out := block(t, f, nil); !strings.Contains(text(out), "No specs under specs/") {
		t.Fatalf("no Pages:\n%s", out)
	}
}

func TestBoardEscapes(t *testing.T) {
	bad := `<script>alert(1)</script>`
	pages := []plugins.PageInfo{
		pg("specs/"+bad+"/spec.md", bad, map[string]any{"status": "draft", "target": bad, "wave": 1, "depends-on": []any{bad}}),
		pg("specs/x/spec.md", bad, map[string]any{"status": bad}),
		pg("specs/y/spec.md", "Y", map[string]any{"status": "done", "target": `"><img src=x onerror=alert(1)>`}),
	}
	for _, by := range []string{"status", "wave"} {
		f := newCtx("specs/README.md", pages, nil)
		out := block(t, f, map[string]string{"by": by})
		if strings.Contains(out, "<script") || strings.Contains(out, "<img") {
			t.Fatalf("%s: not escaped:\n%s", by, out)
		}
		if !strings.Contains(out, "&lt;script&gt;") {
			t.Fatalf("%s: text should be shown escaped:\n%s", by, out)
		}
	}
}
