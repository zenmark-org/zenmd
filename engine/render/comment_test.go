package render

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/dialects/comment"
	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

const commentOn = "markdown:\n  dialects: [comment]\n"

func commentReg(t *testing.T, ds ...dialects.Dialect) *dialects.Registry {
	t.Helper()
	r, err := dialects.NewRegistry(append([]dialects.Dialect{comment.New()}, ds...)...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func commentRenderer(t *testing.T, yml string, ps ...plugins.Plugin) *Renderer {
	t.Helper()
	return New(newReg(t, ps...), folderCfg(t, yml), fakeResolver{}).WithDialects(commentReg(t))
}

func TestSameAsContainer(t *testing.T) {
	note := admonitions("note", "note")
	r := commentRenderer(t, commentOn, note)
	got := render(t, r, "<!-- note {title=\"Heads up\"}\nBody **text**.\n-->\n")
	want := render(t, r, ":::note {title=\"Heads up\"}\nBody **text**.\n:::\n")
	contains(t, got.HTML, "data-zen-plugin")
	if got.HTML != want.HTML {
		t.Errorf("comment:\n%s\ncontainer:\n%s", got.HTML, want.HTML)
	}
	if len(got.Warnings) != 0 {
		t.Errorf("warnings %v", got.Warnings)
	}
	lacks(t, got.HTML, "<!--")
}

func TestSameAsFence(t *testing.T) {
	var seen []plugins.Block
	m := man("diagram", true)
	m.Blocks = []string{"mermaid"}
	p := &fakePlugin{m: m, block: func(_ plugins.Context, b plugins.Block) (string, error) {
		seen = append(seen, b)
		return "<figure>" + b.Body + "</figure>", nil
	}}
	r := commentRenderer(t, commentOn, p)
	render(t, r, "<!-- mermaid /diagrams/flow.mmd -->\n")
	render(t, r, "```mermaid {arg=\"/diagrams/flow.mmd\"}\n```\n")
	if len(seen) != 2 {
		t.Fatalf("%d calls", len(seen))
	}
	if seen[0].Attrs["arg"] != "/diagrams/flow.mmd" || seen[0].Name != "mermaid" || seen[0].Body != "" {
		t.Errorf("block %+v", seen[0])
	}
	// a multi-line diagram source is the body
	seen = nil
	render(t, r, "<!-- mermaid\ngraph TD\n  A-->B\n-->\n")
	if len(seen) != 0 {
		// "  A-->B" holds --> in the middle: HTML ends the comment there
		t.Errorf("block rendered despite --> inside a line: %+v", seen)
	}
}

func TestNestedInBody(t *testing.T) {
	note := admonitions("note", "note")
	tip := admonitions("tip", "tip")
	r := commentRenderer(t, commentOn, note, tip)
	p := render(t, r, "<!-- note Outer\nBefore.\n\n:::tip\nInner **tip**.\n:::\n\n```go\nx := 1\n```\n-->\n")
	if n := strings.Count(p.HTML, "data-zen-plugin"); n != 2 {
		t.Errorf("%d plugin blocks, want 2: %s", n, p.HTML)
	}
	contains(t, p.HTML, "Inner", "<strong>tip</strong>", "x := 1")
}

func TestTurnedOffPlugin(t *testing.T) {
	reg := newReg(t)
	reg.Deny(plugins.Manifest{ID: "note", Default: true, Blocks: []string{"note"}})
	r := New(reg, folderCfg(t, commentOn), fakeResolver{}).WithDialects(commentReg(t))
	own := render(t, r, ":::note\nx\n:::\n")
	p := render(t, r, "<!-- note\nx\n-->\n")
	if !strings.Contains(strings.Join(p.Warnings, "|"), `plugin "note" is not allowed`) {
		t.Fatalf("warnings %v", p.Warnings)
	}
	if strings.Join(p.Warnings, "|") != strings.Join(own.Warnings, "|") {
		t.Errorf("comment %v, container %v", p.Warnings, own.Warnings)
	}
	lacks(t, p.HTML, "data-zen-plugin")
}

func TestDialectOffComments(t *testing.T) {
	note := admonitions("note", "note")
	src := "<!-- note Hi\nbody\n-->\n"
	for name, r := range map[string]*Renderer{
		"not listed":   New(newReg(t, note), folderCfg(t, "version: 1\n"), fakeResolver{}).WithDialects(commentReg(t)),
		"not in build": New(newReg(t, note), folderCfg(t, commentOn), fakeResolver{}),
	} {
		p := render(t, r, src)
		lacks(t, p.HTML, "data-zen-plugin")
		if name == "not listed" && len(p.Warnings) != 0 {
			t.Errorf("%s: warnings %v", name, p.Warnings)
		}
	}
}

func TestOtherCommentsStay(t *testing.T) {
	note := admonitions("note", "note")
	r := commentRenderer(t, commentOn, note)
	p := render(t, r, "<!-- TODO fix this -->\n\n<!--note-->\n\n<!-- unknown x -->\n")
	lacks(t, p.HTML, "data-zen-plugin")
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

func TestCloserNotAloneWarning(t *testing.T) {
	note := admonitions("note", "note")
	r := commentRenderer(t, commentOn, note)
	p := render(t, r, "<!-- note\nbody -->\n")
	lacks(t, p.HTML, "data-zen-plugin")
	w := strings.Join(p.Warnings, "|")
	if strings.Count(w, "comment: a block must end with --> on its own line") != 1 {
		t.Errorf("warnings %v", p.Warnings)
	}
}

// bothCalled records which scan a dialect got.
type knownOnly struct {
	scan, scanKnown int
}

func (k *knownOnly) ID() string      { return "probe" }
func (k *knownOnly) Name() string    { return "Probe" }
func (k *knownOnly) Summary() string { return "probe" }
func (k *knownOnly) Scan([]byte) []dialects.Span {
	k.scan++
	return nil
}
func (k *knownOnly) Detect(root fs.FS) bool { return false }
func (k *knownOnly) ScanKnown(_ []byte, known func(string) bool) []dialects.Span {
	k.scanKnown++
	if !known("note") || known("nothing") {
		panic("known() wrong")
	}
	return nil
}

func TestKnownScannerCalled(t *testing.T) {
	probe := &knownOnly{}
	reg, err := dialects.NewRegistry(probe)
	if err != nil {
		t.Fatal(err)
	}
	r := New(newReg(t, admonitions("note", "note")), folderCfg(t, "markdown:\n  dialects: [probe]\n"), fakeResolver{}).WithDialects(reg)
	render(t, r, "text\n")
	if probe.scanKnown == 0 || probe.scan != 0 {
		t.Errorf("ScanKnown %d, Scan %d", probe.scanKnown, probe.scan)
	}
}

func TestCommentWithMyst(t *testing.T) {
	note := admonitions("note", "note")
	reg := commentReg(t, myst.New())
	r := New(newReg(t, note), folderCfg(t, "markdown:\n  dialects: [myst, comment]\n"), fakeResolver{}).WithDialects(reg)
	p := render(t, r, "```{note} One\nA\n```\n\n<!-- note Two\nB\n-->\n")
	if n := strings.Count(p.HTML, "data-zen-plugin"); n != 2 {
		t.Errorf("%d blocks: %s", n, p.HTML)
	}
}
