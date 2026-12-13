package render

import (
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
)

var spaceBetweenTags = regexp.MustCompile(`>\s+<`)

// A block in a list item is drawn inside the item and leaves the list whole.
func TestIndentedBlockStaysInItsListItem(t *testing.T) {
	note := admonitions("note", "note")
	zen := New(newReg(t, note), folderCfg(t, ""), fakeResolver{})
	my := New(newReg(t, note), folderCfg(t, "markdown:\n  dialects: [myst]\n"), fakeResolver{}).WithDialects(commentReg(t, myst.New()))
	for name, c := range map[string]struct {
		r   *Renderer
		src string
	}{
		"bullet":          {zen, "- One\n\n  :::note\n  Body\n  :::\n\n- Two\n"},
		"no blank line":   {zen, "- One\n  :::note\n  Body\n  :::\n- Two\n"},
		"number":          {zen, "10. One\n\n    :::note\n    Body\n    :::\n\n11. Two\n"},
		"myst on, zen":    {my, "- One\n\n  :::note\n  Body\n  :::\n\n- Two\n"},
		"myst fence":      {my, "- One\n\n  ```{note}\n  Body\n  ```\n\n- Two\n"},
		"myst colon":      {my, "1. One\n\n   :::{note}\n   Body\n   :::\n\n2. Two\n"},
		"myst code block": {my, "- One\n\n  ```{code-block} go\n  Body\n  ```\n\n- Two\n"},
	} {
		h := spaceBetweenTags.ReplaceAllString(render(t, c.r, c.src).HTML, "><")
		if n := strings.Count(h, "<ul>") + strings.Count(h, "<ol"); n != 1 {
			t.Errorf("%s: %d lists, want 1\n%s", name, n, h)
		}
		body, end := strings.Index(h, "Body"), strings.Index(h, "</li>")
		if body < 0 || body > end || strings.Contains(h, ":::") || strings.Contains(h, "```") {
			t.Errorf("%s: the block is not inside the first item\n%s", name, h)
		}
		if name != "myst code block" && !strings.Contains(h, "data-zen-plugin") {
			t.Errorf("%s: not drawn by the plugin\n%s", name, h)
		}
	}
}

// Four spaces outside a list are indented code, as everywhere in markdown.
func TestIndentedCodeIsNotABlock(t *testing.T) {
	r := New(newReg(t, admonitions("note", "note")), folderCfg(t, ""), fakeResolver{})
	h := render(t, r, "Text\n\n    :::note\n    Body\n    :::\n").HTML
	contains(t, h, ":::note")
	lacks(t, h, "data-zen-plugin")
}
