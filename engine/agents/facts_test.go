package agents

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// Behaviour 76: facts as the prompt carries them: the problems with their lines, the pages as "path — title".
func TestFactsText(t *testing.T) {
	f := Facts{
		Problems: []Problem{{Line: 14, Message: "broken link: nope.md is not in this folder"}, {Line: 3, Message: "Teh is misspelt"}},
		Pages:    []PageRef{{Path: "guide/install.md", Title: "Install"}, {Path: "index.md", Title: "Home"}},
	}
	p := f.ProblemsText()
	for _, want := range []string{"line 14: broken link: nope.md is not in this folder", "line 3: Teh is misspelt"} {
		if !strings.Contains(p, want) {
			t.Errorf("problems lack %q:\n%s", want, p)
		}
	}
	if strings.Index(p, "line 3:") > strings.Index(p, "line 14:") {
		t.Errorf("problems are not in line order:\n%s", p)
	}
	pg := f.PagesText(0)
	for _, want := range []string{"guide/install.md — Install", "index.md — Home"} {
		if !strings.Contains(pg, want) {
			t.Errorf("pages lack %q:\n%s", want, pg)
		}
	}
	if (Facts{}).ProblemsText() != "" || (Facts{}).PagesText(0) != "" {
		t.Error("no facts give no text")
	}
	// A message is one line and has no marker-like text of its own beyond what it says.
	if p := (Facts{Problems: []Problem{{Line: 1, Message: "two\nlines"}}}).ProblemsText(); strings.Count(strings.TrimSpace(p), "\n") != 0 {
		t.Errorf("a message with a line break:\n%q", p)
	}
	// A cut at n characters drops whole lines from the end, never half a line.
	var pages []PageRef
	for i := 0; i < 50; i++ {
		pages = append(pages, PageRef{Path: fmt.Sprintf("p%02d.md", i), Title: "Title"})
	}
	cut := Facts{Pages: pages}.PagesText(200)
	if utf8.RuneCountInString(cut) > 200 || !strings.Contains(cut, "p00.md — Title") || strings.Contains(cut, "p49.md") || !strings.HasSuffix(cut, "\n") {
		t.Errorf("a cut page list (%d):\n%s", utf8.RuneCountInString(cut), cut)
	}
}
