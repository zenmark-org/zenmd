package session

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// Helping with a page (ui/selection-menu, phase 2f): the facts an Edit or Insert prompt carries, the plugins whose help is the
// syntax guide, and the check of the page as an answer would leave it. The app and `zenmd ask` both use these, so the
// command line sees what the panel sees. Nothing here writes, and nothing logs the text.

var lineSuffix = regexp.MustCompile(`\s*\(line (\d+)\)\s*$`)

// pageProblems are the problems of a page's text: the page's warnings (a line is read from the "(line n)" a warning ends
// with, else 0), the structure items of Problems, and the spelling and style alerts when the build has a linter. A linter
// that fails is not a failure here: its alerts are left out.
func (s *Session) pageProblems(p, content string) ([]agents.Problem, error) {
	if !isMarkdownPath(p) {
		return nil, s.cleanErr(p, workspace.ErrNotMarkdown)
	}
	page, err := s.Preview(p, content)
	if err != nil {
		return nil, err
	}
	var out []agents.Problem
	for _, w := range page.Warnings {
		line := 0
		if m := lineSuffix.FindStringSubmatch(w); m != nil {
			line, _ = strconv.Atoi(m[1])
			w = strings.TrimSuffix(w, m[0])
		}
		out = append(out, agents.Problem{Line: line, Message: w})
	}
	for _, sp := range page.Structure {
		out = append(out, agents.Problem{Line: sp.Line, Message: sp.Message})
	}
	if l := currentLinter(); l != nil && content != "" {
		if res, err := s.lint(l, p, content); err == nil {
			for _, a := range res.Alerts {
				out = append(out, agents.Problem{Line: a.Line, Message: a.Message})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out, nil
}

// AssistFacts is what an Edit or Insert prompt knows about the page at path whose text is content: the problems whose lines
// fall in the target (the lines from to, 1-based and inclusive; 0 and 0 is the whole page, which also takes the problems
// that have no line), at most agents.MaxProblems, and the folder's pages, nearest folders first, at most agents.MaxPages
// and agents.MaxPageList characters. The page's own path is left out of the list, and no path is absolute.
func (s *Session) AssistFacts(p, content string, from, to int) (agents.Facts, error) {
	probs, err := s.pageProblems(p, content)
	if err != nil {
		return agents.Facts{}, err
	}
	f := agents.Facts{Problems: []agents.Problem{}}
	for _, pr := range probs {
		in := (from == 0 && to == 0) || (pr.Line >= from && pr.Line <= to)
		if in && len(f.Problems) < agents.MaxProblems {
			f.Problems = append(f.Problems, pr)
		}
	}
	f.Pages = agents.FitPages(s.pageList(p), agents.MaxPageList)
	return f, nil
}

// pageList is the folder's pages other than self, nearest folders first (the page's own folder, then the folders one step
// away, and so on), each folder's pages by path.
func (s *Session) pageList(self string) []agents.PageRef {
	s.mu.Lock()
	tree := s.tree
	s.mu.Unlock()
	var pages []agents.PageRef
	var walk func([]NavNode)
	walk = func(ns []NavNode) {
		for _, n := range ns {
			if n.Kind == "page" && !strings.EqualFold(n.Path, self) {
				title := strings.TrimSpace(n.Title)
				if title == "" {
					title = strings.TrimSuffix(path.Base(n.Path), path.Ext(n.Path))
				}
				pages = append(pages, agents.PageRef{Path: n.Path, Title: title})
			}
			walk(n.Children)
		}
	}
	walk(tree)
	dir := func(p string) []string {
		d := path.Dir(p)
		if d == "." || d == "/" {
			return nil
		}
		return strings.Split(d, "/")
	}
	mine := dir(self)
	dist := func(p string) int {
		o := dir(p)
		c := 0
		for c < len(mine) && c < len(o) && mine[c] == o[c] {
			c++
		}
		return (len(mine) - c) + (len(o) - c)
	}
	sort.SliceStable(pages, func(i, j int) bool {
		a, b := pages[i].Path, pages[j].Path
		if da, db := dist(a), dist(b); da != db {
			return da < db
		}
		if fa, fb := strings.ToLower(path.Dir(a)), strings.ToLower(path.Dir(b)); fa != fb {
			return fa < fb
		}
		return strings.ToLower(a) < strings.ToLower(b)
	})
	return pages
}

// AssistPlugins are the plugins that are switched on for the page whose text is content (the folder's settings and the
// page's frontmatter), built-in and external, with the blocks they own and the help Settings › Plugins shows: the material
// of the syntax guide. A plugin with no block and no inline has nothing to add to a page and is left out.
func (s *Session) AssistPlugins(p, content string) []agents.GuidePlugin {
	s.mu.Lock()
	r := s.r
	s.mu.Unlock()
	if r == nil {
		return nil
	}
	var out []agents.GuidePlugin
	for _, pl := range r.PluginSet([]byte(content)).Plugins() {
		m := pl.Manifest()
		if len(m.Blocks) == 0 && len(m.Inlines) == 0 {
			continue
		}
		g := agents.GuidePlugin{ID: m.ID, Blocks: append([]string{}, m.Blocks...), Inlines: append([]string{}, m.Inlines...), Summary: m.Help.Summary}
		for _, sn := range m.Help.Snippets {
			g.Snippets = append(g.Snippets, agents.GuideSnippet{Title: sn.Title, Markdown: sn.Markdown})
		}
		out = append(out, g)
	}
	return out
}

// AssistCheckResult is what the check of an answer found: the problems the answer adds, with their lines in the new text, and
// how many of the page's problems it removes.
type AssistCheckResult struct {
	New   []agents.Problem `json:"new"`
	Fixed int              `json:"fixed"`
}

// AssistCheck runs the page's warnings and the linter on the page as it is (before) and as it would be with an answer in
// place (after), both unsaved text, and compares the problems by their messages, so that a problem whose line only moved is
// the same problem. A message that is more often in after than in before is new; one that is less often is fixed. An error
// (a page that is not markdown, a folder that is not open) means nothing can be said.
func (s *Session) AssistCheck(p, before, after string) (AssistCheckResult, error) {
	was, err := s.pageProblems(p, before)
	if err != nil {
		return AssistCheckResult{}, err
	}
	now, err := s.pageProblems(p, after)
	if err != nil {
		return AssistCheckResult{}, err
	}
	count := map[string]int{}
	for _, pr := range was {
		count[pr.Message]++
	}
	res := AssistCheckResult{New: []agents.Problem{}}
	for _, pr := range now {
		if count[pr.Message] > 0 {
			count[pr.Message]--
			continue
		}
		res.New = append(res.New, pr)
	}
	for _, n := range count {
		res.Fixed += n
	}
	return res, nil
}
