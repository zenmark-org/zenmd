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

const sectionPage = "---\ntitle: T\n# not a heading\n---\nIntro text.\n\n# Install\n\nFirst.\n\n```sh\n# a comment, not a heading\n```\n\n## Usage\n\nSecond.\n\n### Deep\n\nDeeper.\n\n## Last\n\nThird.\n"

// Behaviours 73, 80: the section a line is in, from its heading to the line before the next heading of the same or a higher
// level; the text before the first heading is the top of the page; fences and the frontmatter hold no heading.
func TestSectionAt(t *testing.T) {
	ls := splitLines(sectionPage)
	at := func(prefix string) int {
		for i, l := range ls {
			if strings.HasPrefix(l, prefix) {
				return i + 1
			}
		}
		t.Fatalf("no line %q", prefix)
		return 0
	}
	text := func(from, to int) string { s, _ := Lines(sectionPage, from, to); return s }
	// The top of the page: after the frontmatter, before the first heading (the frontmatter's "# not a heading" is none).
	if from, to, title := SectionAt(sectionPage, at("Intro")); title != TopOfPage || from != 1 || strings.TrimSpace(text(from, to)) != "---\ntitle: T\n# not a heading\n---\nIntro text." {
		t.Errorf("top: %d-%d %q %q", from, to, title, text(from, to))
	}
	// A level 2 section holds its level 3 sections and ends before the next level 2.
	from, to, title := SectionAt(sectionPage, at("Second."))
	if title != "Usage" || from != at("## Usage") || to != at("## Last")-2 || !strings.Contains(text(from, to), "Deeper.") || strings.Contains(text(from, to), "Third.") {
		t.Errorf("usage: %d-%d %q", from, to, title)
	}
	// A level 3 section ends at the next heading of a higher level, and the cursor on the heading line is inside it.
	from, to, title = SectionAt(sectionPage, at("### Deep"))
	if title != "Deep" || strings.TrimSpace(text(from, to)) != "### Deep\n\nDeeper." {
		t.Errorf("deep: %d-%d %q", from, to, title)
	}
	// A level 1 section runs to the end of the page; a code fence's comment is not a heading.
	from, to, title = SectionAt(sectionPage, at("# a comment"))
	if title != "Install" || from != at("# Install") || to != len(ls) {
		t.Errorf("install: %d-%d %q", from, to, title)
	}
	// The last section has no blank lines at its end.
	if _, to, _ = SectionAt(sectionPage, at("Third.")); to != at("Third.") {
		t.Errorf("last section ends at %d", to)
	}
	// A page without a heading, and a top of page without text: the whole page.
	if from, to, title = SectionAt("Just text.\n\nMore.\n", 2); from != 1 || to != 3 || title != "" {
		t.Errorf("no headings: %d-%d %q", from, to, title)
	}
	if from, to, title = SectionAt("# H\n\nBody.\n", 1); title != "H" || from != 1 || to != 3 {
		t.Errorf("starts with a heading: %d-%d %q", from, to, title)
	}
	// FindSection: by text, case and spaces ignored, # marks allowed.
	for _, h := range []string{"usage", "  ## Usage ", "UsAgE"} {
		if f, e, err := FindSection(sectionPage, h); err != nil || f != at("## Usage") || e != at("## Last")-2 {
			t.Errorf("FindSection(%q) = %d-%d %v", h, f, e, err)
		}
	}
	for _, h := range []string{"Nowhere", "a comment, not a heading", "not a heading", ""} {
		if _, _, err := FindSection(sectionPage, h); err == nil {
			t.Errorf("FindSection(%q) found a heading", h)
		}
	}
}

// Behaviours 74, 80: replacing lines and inserting after a line keep the rest of the page where it was.
func TestSpliceLines(t *testing.T) {
	page := "# A\n\nOne.\n\n## B\n\nTwo.\n"
	cases := []struct {
		name, got, want string
	}{
		{"replace a line", must(ReplaceLines(page, 3, 3, "Uno.\n")), "# A\n\nUno.\n\n## B\n\nTwo.\n"},
		{"replace several by several", must(ReplaceLines(page, 5, 7, "## C\n\nThree.\n\n\n")), "# A\n\nOne.\n\n## C\n\nThree.\n"},
		{"replace by nothing", must(ReplaceLines(page, 3, 4, "")), "# A\n\n## B\n\nTwo.\n"},
		{"insert after text", must(InsertAfterLine(page, 3, "New.\n")), "# A\n\nOne.\n\nNew.\n\n## B\n\nTwo.\n"},
		{"insert after a blank line", must(InsertAfterLine(page, 4, "New.")), "# A\n\nOne.\n\nNew.\n\n## B\n\nTwo.\n"},
		{"insert at the end", must(InsertAfterLine(page, 7, "End.")), "# A\n\nOne.\n\n## B\n\nTwo.\n\nEnd.\n"},
		{"insert in an empty page", must(InsertAfterLine("", 1, "Hi.\n")), "Hi.\n"},
		{"no final line break stays so", must(ReplaceLines("a\nb", 2, 2, "c\n")), "a\nc"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, c.got, c.want)
		}
	}
	for _, bad := range [][2]int{{0, 1}, {3, 2}, {1, 99}} {
		if _, err := ReplaceLines(page, bad[0], bad[1], "x"); err == nil {
			t.Errorf("lines %v were accepted", bad)
		}
	}
	if _, err := InsertAfterLine(page, 0, "x"); err == nil {
		t.Error("line 0 was accepted")
	}
	if _, err := InsertAfterLine(page, 99, "x"); err == nil {
		t.Error("line 99 was accepted")
	}
}

func must(s string, err error) string {
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return s
}

// Behaviour 77: the line of the check.
func TestCheckText(t *testing.T) {
	if CheckText(nil, 0) != "" {
		t.Error("nothing to say")
	}
	if got := CheckText([]Problem{{Line: 14, Message: "lini: the figure does not compile"}}, 0); got != "1 new problem: line 14: lini: the figure does not compile" {
		t.Errorf("one: %q", got)
	}
	got := CheckText([]Problem{{Line: 3, Message: "a"}, {Line: 9, Message: "b"}}, 2)
	if got != "2 new problems:\n  line 3: a\n  line 9: b\n2 problems fixed" {
		t.Errorf("two: %q", got)
	}
	if got := CheckText(nil, 1); got != "1 problem fixed" {
		t.Errorf("fixed: %q", got)
	}
}
