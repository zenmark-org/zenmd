package comment

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zenmark-org/zenmd/engine/dialects"
)

var names = map[string]bool{"note": true, "toc": true, "mermaid": true, "list-table": true}

func known(n string) bool { return names[n] }

func scan(src string) []dialects.Span {
	return New().(dialects.KnownScanner).ScanKnown([]byte(src), known)
}

func one(t *testing.T, src string) dialects.Span {
	t.Helper()
	sp := scan(src)
	if len(sp) != 1 {
		t.Fatalf("%q: %d spans, want 1: %+v", src, len(sp), sp)
	}
	return sp[0]
}

func none(t *testing.T, src string) {
	t.Helper()
	if sp := scan(src); len(sp) != 0 {
		t.Errorf("%q: unexpected spans %+v", src, sp)
	}
}

func TestOnlyKnownNames(t *testing.T) {
	none(t, "<!-- unknown thing -->\n")
	none(t, "<!-- Note x -->\n")
	sp := one(t, "<!-- note x -->\n")
	if sp.Name != "note" {
		t.Errorf("name %q", sp.Name)
	}
}

func TestNoSpaceNoBlock(t *testing.T) { none(t, "<!--note-->\n<!--note x-->\n") }

func TestMidParagraphStays(t *testing.T) {
	none(t, "text <!-- note x --> more\n")
	none(t, "text <!-- toc -->\n")
}

func TestTodoStays(t *testing.T) { none(t, "<!-- TODO fix this -->\n") }

func TestIndentFourIsCode(t *testing.T) {
	none(t, "    <!-- toc -->\n")
	none(t, "\t<!-- toc -->\n")
	one(t, "   <!-- toc -->\n")
}

func TestSkipsCode(t *testing.T) {
	none(t, "```\n<!-- toc -->\n```\n")
	none(t, "~~~\n<!-- toc -->\n~~~\n")
	none(t, "````\n```\n<!-- toc -->\n```\n````\n")
	none(t, "```md\n<!-- note\nx\n-->\n```\n")
	// the fence ends, a block after it counts
	sp := one(t, "```\nx\n```\n<!-- toc -->\n")
	if sp.Name != "toc" {
		t.Errorf("%+v", sp)
	}
	// not inside another comment block
	sp = one(t, "<!-- note\n<!-- toc\n-->\n")
	if sp.Name != "note" {
		t.Errorf("%+v", sp)
	}
}

func TestOneLine(t *testing.T) {
	src := "a\n\n<!-- toc -->\n\nb\n"
	sp := one(t, src)
	if sp.Name != "toc" || sp.Body != "" {
		t.Errorf("%+v", sp)
	}
	if got := src[sp.Start:sp.End]; got != "<!-- toc -->" {
		t.Errorf("range %q", got)
	}
	none(t, "<!-- toc --> trailing\n")
}

func TestMultiLine(t *testing.T) {
	src := "<!-- note Heads up\nThis only shows here.\n\nMore.\n  -->  \nafter\n"
	sp := one(t, src)
	if sp.Name != "note" || sp.Body != "This only shows here.\n\nMore.\n" {
		t.Errorf("%+v", sp)
	}
	if got := src[sp.Start:sp.End]; got != "<!-- note Heads up\nThis only shows here.\n\nMore.\n  -->" {
		t.Errorf("range %q", got)
	}
}

func TestCloserNotAlone(t *testing.T) {
	sp := scan("<!-- note\nbody text -->\nmore\n")
	if len(sp) != 1 || sp[0].Name != "" || len(sp[0].Warnings) != 1 ||
		sp[0].Warnings[0] != "comment: a block must end with --> on its own line" {
		t.Fatalf("%+v", sp)
	}
	if sp[0].Start != sp[0].End {
		t.Errorf("warning span must be empty: %+v", sp[0])
	}
	// the block after the broken comment still counts
	sp = scan("<!-- note\nbody text -->\n<!-- toc -->\n")
	if len(sp) != 2 || sp[1].Name != "toc" {
		t.Errorf("%+v", sp)
	}
}

func TestOrdinaryCommentInBody(t *testing.T) {
	// documented: an ordinary one-line comment in the body ends the comment as
	// HTML does, so the block is not one and the page gets the warning.
	sp := scan("<!-- note\na\n<!-- aside -->\nb\n-->\n")
	if len(sp) != 1 || sp[0].Name != "" || len(sp[0].Warnings) != 1 {
		t.Errorf("%+v", sp)
	}
}

func TestNeverClosed(t *testing.T) {
	none(t, "<!-- note x\nbody\nmore\n")
	none(t, "<!-- note x\n")
}

func TestArgAndTitle(t *testing.T) {
	sp := one(t, "<!-- note Heads up -->\n")
	if sp.Attrs["arg"] != "Heads up" || sp.Attrs["title"] != "Heads up" {
		t.Errorf("%v", sp.Attrs)
	}
	sp = one(t, "<!-- mermaid /diagrams/flow.mmd -->\n")
	if sp.Attrs["arg"] != "/diagrams/flow.mmd" {
		t.Errorf("%v", sp.Attrs)
	}
	sp = one(t, "<!-- note Multi word title\nbody\n-->\n")
	if sp.Attrs["arg"] != "Multi word title" || sp.Body != "body\n" {
		t.Errorf("%+v", sp)
	}
}

func TestBraces(t *testing.T) {
	sp := one(t, "<!-- note {title=\"Heads up\" class=wide} -->\n")
	if sp.Attrs["title"] != "Heads up" || sp.Attrs["class"] != "wide" {
		t.Errorf("%v", sp.Attrs)
	}
	if _, ok := sp.Attrs["arg"]; ok {
		t.Errorf("arg set with braces: %v", sp.Attrs)
	}
	// malformed braces: not a block
	none(t, "<!-- note {title=\"x -->\n")
}

func TestTitleNotOverridden(t *testing.T) {
	sp := one(t, "<!-- note Words\n:title: Explicit\nbody\n-->\n")
	if sp.Attrs["title"] != "Explicit" || sp.Attrs["arg"] != "Words" {
		t.Errorf("%v", sp.Attrs)
	}
}

func TestOptionLines(t *testing.T) {
	sp := one(t, "<!-- mermaid\n:file: diagrams/flow.mmd\n:class: dropdown\n:open:\ngraph TD\n-->\n")
	if sp.Attrs["file"] != "diagrams/flow.mmd" || sp.Attrs["class"] != "dropdown" || sp.Attrs["open"] != "true" {
		t.Errorf("%v", sp.Attrs)
	}
	if sp.Body != "graph TD\n" {
		t.Errorf("body %q", sp.Body)
	}
	// an option line later in the body is body text
	sp = one(t, "<!-- note\ntext\n:file: x\n-->\n")
	if sp.Body != "text\n:file: x\n" || len(sp.Attrs) != 0 {
		t.Errorf("%+v", sp)
	}
}

func TestBadOptionKey(t *testing.T) {
	sp := one(t, "<!-- note\n:1bad: x\n:ok: y\nbody\n-->\n")
	if _, ok := sp.Attrs["1bad"]; ok || sp.Attrs["ok"] != "y" {
		t.Errorf("%v", sp.Attrs)
	}
	if len(sp.Warnings) != 1 || !strings.Contains(sp.Warnings[0], "1bad") {
		t.Errorf("warnings %v", sp.Warnings)
	}
}

func TestHyphenName(t *testing.T) {
	if sp := one(t, "<!-- list-table x -->\n"); sp.Name != "list-table" {
		t.Errorf("%+v", sp)
	}
}

func TestCRLF(t *testing.T) {
	src := "<!-- note Hi\r\n:a: b\r\nbody\r\n-->\r\nnext\r\n"
	sp := one(t, src)
	if sp.Name != "note" || sp.Attrs["a"] != "b" || sp.Attrs["arg"] != "Hi" {
		t.Errorf("%+v", sp)
	}
	if got := src[sp.Start:sp.End]; !strings.HasSuffix(got, "-->") {
		t.Errorf("range %q", got)
	}
	one(t, "<!-- toc -->\r\n")
}

func TestEndOfFileNoNewline(t *testing.T) {
	src := "text\n\n<!-- toc -->"
	sp := one(t, src)
	if src[sp.Start:sp.End] != "<!-- toc -->" {
		t.Errorf("%+v", sp)
	}
	one(t, "<!-- note\nx\n-->")
}

func TestAfterListAndHeading(t *testing.T) {
	one(t, "# Title\n<!-- toc -->\n")
	one(t, "- item\n- item\n<!-- toc -->\n")
}

func TestConsecutiveBlocks(t *testing.T) {
	sp := scan("<!-- toc -->\n<!-- note x -->\n<!-- note\nb\n-->\n<!-- toc -->\n")
	if len(sp) != 4 {
		t.Fatalf("%+v", sp)
	}
	for i := 1; i < len(sp); i++ {
		if sp[i].Start < sp[i-1].End {
			t.Errorf("overlap %+v %+v", sp[i-1], sp[i])
		}
	}
}

func TestDetectFalse(t *testing.T) {
	d := New()
	if d.ID() != "comment" || d.Name() != "HTML comments" || d.Summary() == "" {
		t.Errorf("%s %s %s", d.ID(), d.Name(), d.Summary())
	}
	if d.Detect(fstest.MapFS{"README.md": {Data: []byte("<!-- toc -->")}}) || d.Detect(nil) {
		t.Error("Detect must be false")
	}
	if d.Scan([]byte("<!-- toc -->\n")) != nil {
		t.Error("Scan returns nil")
	}
}

func TestLinearScan(t *testing.T) {
	start := time.Now()
	// a huge comment
	big := "<!-- note x\n" + strings.Repeat("a line of text inside\n", 50000) + "-->\n"
	if len(big) < 1<<20 {
		t.Fatal("not 1 MB")
	}
	one(t, big)
	// many openers that never close
	scan(strings.Repeat("<!-- note x\n", 100000))
	// many openers with a bad closer
	scan(strings.Repeat("<!-- note x\ny -->\n", 50000))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("scan too slow: %v", d)
	}
}
