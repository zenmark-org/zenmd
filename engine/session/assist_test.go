package session

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/lint"
)

// contentLinter finds the text "Teh" on every line that holds it, so a rewrite changes the alerts.
type contentLinter struct{ err error }

func (c contentLinter) Lint(_ context.Context, _, _ string, content []byte) ([]lint.Alert, error) {
	if c.err != nil {
		return nil, c.err
	}
	var out []lint.Alert
	for i, l := range strings.Split(string(content), "\n") {
		if strings.Contains(l, "Teh") {
			out = append(out, lint.Alert{Line: i + 1, Col: 1, EndCol: 4, Severity: "warning", Check: "Vale.Style", Message: "Use 'The'.", Match: "Teh"})
		}
	}
	return out, nil
}

const assistPage = "# Install\n" + // 1
	"\n" + // 2
	"Teh first step, see [missing](nope.md).\n" + // 3
	"\n" + // 4
	"## Other\n" + // 5
	"\n" + // 6
	"Teh other step, see [gone](gone.md).\n" // 7

func assistTree(t *testing.T) string {
	return tree(t, map[string]string{
		"README.md":           "# Home\n\n- [a](guide/install.md)\n- [b](guide/usage.md)\n- [c](guide/deep/more.md)\n- [d](reference/api.md)\n- [e](zeta.md)\n- [f](example.md)\n",
		"guide/install.md":    assistPage,
		"guide/usage.md":      "# Using the tool\n",
		"guide/deep/more.md":  "# More\n",
		"reference/api.md":    "# API\n",
		"zeta.md":             "# Zeta\n",
		"example.md":          "---\nexample: true\n---\n# Example\n",
		"hidden/.private.txt": "no",
	})
}

func problemLines(f agents.Facts) string {
	var parts []string
	for _, p := range f.Problems {
		parts = append(parts, fmt.Sprintf("%d:%s", p.Line, p.Message))
	}
	return strings.Join(parts, "|")
}

// Behaviour 76: only the problems whose lines fall in the target; the page list is paths and titles, nearest folders first.
func TestAssistFacts(t *testing.T) {
	withLinter(t, contentLinter{})
	s, _, _ := checkSession(t, assistTree(t), "", false)

	// The whole page (0, 0): both broken links and both style alerts.
	all, err := s.AssistFacts("guide/install.md", assistPage, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Problems) != 4 {
		t.Fatalf("the whole page: %s", problemLines(all))
	}
	// The first section only (lines 1 to 4): the problems of line 3, and none of line 7.
	first, err := s.AssistFacts("guide/install.md", assistPage, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	got := problemLines(first)
	if len(first.Problems) != 2 || !strings.Contains(got, "3:") || strings.Contains(got, "7:") || !strings.Contains(got, "nope.md") || !strings.Contains(got, "Use 'The'.") {
		t.Errorf("the first section: %s", got)
	}
	for _, p := range first.Problems {
		if p.Line < 1 || p.Line > 4 {
			t.Errorf("a problem outside the target: %+v", p)
		}
	}
	// A selection of one line.
	if one, _ := s.AssistFacts("guide/install.md", assistPage, 7, 7); len(one.Problems) != 2 || !strings.Contains(problemLines(one), "gone.md") {
		t.Errorf("line 7: %s", problemLines(one))
	}
	if none, _ := s.AssistFacts("guide/install.md", assistPage, 5, 6); len(none.Problems) != 0 {
		t.Errorf("a target without problems: %s", problemLines(none))
	}
	// Structure items count too (the example page's suggestion is on line 1).
	ex, err := s.AssistFacts("example.md", "---\nexample: true\n---\n# Example\n", 1, 2)
	if err != nil || len(ex.Problems) != 1 || !strings.Contains(ex.Problems[0].Message, "example page") {
		t.Errorf("a structure item: %v %s", err, problemLines(ex))
	}
	// Problems are in line order, and at most 100.
	var big strings.Builder
	for i := 0; i < 150; i++ {
		fmt.Fprintf(&big, "Teh line %d\n\n", i)
	}
	many, err := s.AssistFacts("guide/install.md", big.String(), 0, 0)
	if err != nil || len(many.Problems) != agents.MaxProblems {
		t.Errorf("the limit: %v %d", err, len(many.Problems))
	}
	for i := 1; i < len(many.Problems); i++ {
		if many.Problems[i].Line < many.Problems[i-1].Line {
			t.Fatal("problems are not in line order")
		}
	}

	// The page list: path and title, not the page itself, nearest folders first, never an absolute path.
	var paths []string
	for _, p := range all.Pages {
		paths = append(paths, p.Path)
		if strings.HasPrefix(p.Path, "/") || p.Title == "" {
			t.Errorf("a page entry: %+v", p)
		}
	}
	want := "guide/usage.md,example.md,README.md,zeta.md,guide/deep/more.md,reference/api.md"
	if strings.Join(paths, ",") != want {
		t.Errorf("pages:\n got %s\nwant %s", strings.Join(paths, ","), want)
	}
	for _, p := range all.Pages {
		if p.Path == "guide/usage.md" && p.Title != "Using the tool" {
			t.Errorf("a title: %+v", p)
		}
	}
	if _, err := s.AssistFacts("notes.txt", "x", 0, 0); err == nil {
		t.Error("a page that is not markdown")
	}
}

// Behaviour 76: at most 400 pages and 16,000 characters of list.
func TestAssistFactsLimits(t *testing.T) {
	files := map[string]string{"README.md": "# Home\n"}
	for i := 0; i < 450; i++ { // nav.title is the title of a page the sidebar lists without a link to it
		files[fmt.Sprintf("p/page-%03d.md", i)] = fmt.Sprintf("---\nnav:\n  title: Title %03d %s\n---\n# Heading\n", i, strings.Repeat("T", 70))
	}
	s, _, _ := checkSession(t, tree(t, files), "", false)
	f, err := s.AssistFacts("README.md", "# Home\n", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Pages) > agents.MaxPages {
		t.Errorf("%d pages", len(f.Pages))
	}
	if n := utf8.RuneCountInString(f.PagesText(0)); n > agents.MaxPageList {
		t.Errorf("the list is %d characters", n)
	}
	if len(f.Pages) < 100 || len(f.Pages) >= 400 {
		t.Errorf("the character limit decides: %d pages", len(f.Pages))
	}
	files = map[string]string{"README.md": "# Home\n"}
	for i := 0; i < 450; i++ {
		files[fmt.Sprintf("p/p%03d.md", i)] = fmt.Sprintf("---\nnav:\n  title: T%03d\n---\n# H\n", i)
	}
	s2, _, _ := checkSession(t, tree(t, files), "", false)
	if f, _ = s2.AssistFacts("README.md", "# Home\n", 0, 0); len(f.Pages) != agents.MaxPages {
		t.Errorf("the page limit: %d", len(f.Pages))
	}
}

// Behaviour 75: the plugins on for the page, with their blocks and help; the page's frontmatter counts.
func TestAssistPlugins(t *testing.T) {
	s, _, _ := checkSession(t, assistTree(t), "", false)
	ids := func(ps []agents.GuidePlugin) string {
		var out []string
		for _, p := range ps {
			out = append(out, p.ID)
		}
		return "," + strings.Join(out, ",") + ","
	}
	base := s.AssistPlugins("guide/install.md", "# Install\n")
	if !strings.Contains(ids(base), ",lini,") || strings.Contains(ids(base), ",steps,") {
		t.Errorf("the defaults: %s", ids(base))
	}
	on := s.AssistPlugins("guide/install.md", "---\nplugins:\n  steps: true\n  lini: false\n---\n# Install\n")
	if !strings.Contains(ids(on), ",steps,") || strings.Contains(ids(on), ",lini,") {
		t.Errorf("the page's own plugins: %s", ids(on))
	}
	for _, p := range on {
		if p.ID == "steps" && (len(p.Blocks) == 0 || p.Summary == "" || len(p.Snippets) == 0) {
			t.Errorf("steps lacks its help: %+v", p)
		}
	}
}

// Behaviour 77: only new problems are listed; one that is gone is counted as fixed; a failure shows nothing.
func TestAssistCheck(t *testing.T) {
	withLinter(t, contentLinter{})
	s, _, _ := checkSession(t, assistTree(t), "", false)

	// Fix the second broken link and the second Teh, add one new broken link: 1 new problem, 2 fixed.
	after := strings.Replace(assistPage, "Teh other step, see [gone](gone.md).", "The other step, see [new](new.md).", 1)
	r, err := s.AssistCheck("guide/install.md", assistPage, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.New) != 1 || !strings.Contains(r.New[0].Message, "new.md") || r.New[0].Line != 7 {
		t.Errorf("new problems: %+v", r.New)
	}
	if r.Fixed != 2 {
		t.Errorf("fixed = %d, want 2 (gone.md and one Teh)", r.Fixed)
	}
	// Nothing changes the problems: no new ones, none fixed; lines that move do not make a problem new.
	moved := "A new first paragraph.\n\n" + assistPage
	if r, err = s.AssistCheck("guide/install.md", assistPage, moved); err != nil || len(r.New) != 0 || r.Fixed != 0 {
		t.Errorf("lines moved: %+v %v", r, err)
	}
	// The same message twice is two problems: one more is new.
	more := assistPage + "\nTeh third step.\n"
	if r, _ = s.AssistCheck("guide/install.md", assistPage, more); len(r.New) != 1 || r.Fixed != 0 {
		t.Errorf("one more: %+v", r)
	}
	// A page that is clean after: everything fixed.
	if r, _ = s.AssistCheck("guide/install.md", assistPage, "# Install\n"); len(r.New) != 0 || r.Fixed != 4 {
		t.Errorf("clean: %+v", r)
	}
	// A failing linter is not a failure of the check: the page's warnings still count.
	withLinter(t, contentLinter{err: fmt.Errorf("vale is broken")})
	if r, err = s.AssistCheck("guide/install.md", assistPage, after); err != nil || len(r.New) != 1 {
		t.Errorf("without lint: %+v %v", r, err)
	}
	// A path that is not a page fails, and says so.
	if _, err = s.AssistCheck("notes.txt", "x", "y"); err == nil {
		t.Error("a check of a page that is not markdown")
	}
}
