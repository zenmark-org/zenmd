package render

import (
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"strings"
	"testing"
)

// A page with Windows line endings (CRLF) renders to the same HTML as with LF,
// so a site exported on Windows from a CRLF checkout is the same site.
func TestCRLFRendersAsLF(t *testing.T) {
	lf := "---\ntitle: T\n---\n# Heading\n\nA paragraph\nwith two lines.\n\n```go\nx := 1\n\ny := 2\n```\n\n- a\n- b\n\n> quote\n"
	want, err := HTML([]byte(lf))
	if err != nil {
		t.Fatal(err)
	}
	got, err := HTML([]byte(strings.ReplaceAll(lf, "\n", "\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("CRLF source renders differently:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "\r") {
		t.Errorf("the HTML has a carriage return: %q", got)
	}
}

func TestCRLFFrontmatterAndTitle(t *testing.T) {
	src := []byte("---\r\ntitle: Named\r\n---\r\nBody\r\n")
	if got := TitleOf("p.md", src); got != "Named" {
		t.Errorf("title = %q, want Named", got)
	}
}

// A plugin's block body has LF only: a plugin that splits on a blank line
// ("\n\n") sees the same text on Windows.
func TestCRLFPluginBodyIsLF(t *testing.T) {
	var body string
	p := &fakePlugin{m: man("echo", true), block: func(_ plugins.Context, b plugins.Block) (string, error) {
		body = b.Body
		return "<b>x</b>", nil
	}}
	p.m.Blocks = []string{"echo"}
	r := New(newReg(t, p), config.Default(), fakeResolver{})
	render(t, r, ":::echo\r\ncaption\r\n\r\nlegend\r\n:::\r\n")
	if strings.Contains(body, "\r") || !strings.Contains(body, "caption\n\nlegend") {
		t.Errorf("body = %q", body)
	}
}
