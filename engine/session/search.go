package session

import (
	"context"
	"errors"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/search"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

const (
	// MaxSearchResults is the most matches one search returns; past it the result says Truncated.
	MaxSearchResults = 500
	// MaxSearchPerPage is the most matches one page contributes.
	MaxSearchPerPage = 50
	// MaxSearchPage is the largest page a search reads; a bigger one is counted in Skipped.
	MaxSearchPage = 1 << 20
	// searchLineMax is the longest line text of a match, in characters.
	searchLineMax = 200
)

// ErrQueryTooLong is the error of a search text over search.MaxQuery characters.
var ErrQueryTooLong = errors.New("search text is longer than 200 characters")

// SearchOptions narrow a search: Case matches letter case, Word whole words, Hidden also searches the pages
// nav.hidden leaves out of the sidebar.
type SearchOptions struct {
	Case   bool `json:"case"`
	Word   bool `json:"word"`
	Hidden bool `json:"hidden"`
}

// SearchMatch is one match on a page.
type SearchMatch struct {
	Line int    `json:"line"` // 1-based, in the page's file (its frontmatter counts)
	Col  int    `json:"col"`  // 1-based, in characters
	Text string `json:"text"` // the line, cut to 200 characters around the match
	From int    `json:"from"` // the match within Text, UTF-16 units (for the frontend)
	To   int    `json:"to"`
	// Nth is the match's occurrence on the page, from 0, for the page's Find bar. It counts in the markdown
	// source (non-overlapping, same folding), while Find counts in the rendered text: where markup hides or adds
	// text (a link's URL, an image's alt, a plugin's output) the two can differ, so the page side must treat Nth
	// as a hint and select the last match when the page has fewer.
	Nth int `json:"nth"`
}

// SearchPage is a page with matches.
type SearchPage struct {
	Path    string        `json:"path"`
	Title   string        `json:"title"`
	Hidden  bool          `json:"hidden,omitempty"`
	Matches []SearchMatch `json:"matches"`
}

// SearchResult is the answer to a search: the pages with matches in the sidebar's order.
type SearchResult struct {
	Pages     []SearchPage `json:"pages"`
	Total     int          `json:"total"`     // matches returned
	Truncated bool         `json:"truncated"` // more were found than returned
	Skipped   int          `json:"skipped"`   // pages over 1 MB
}

type searchTarget struct {
	path, title string
	hidden      bool
}

// searchTargets lists the pages in the sidebar's order: the Pages tree, then Other pages, as they are in
// s.tree, and then (with hidden) the pages in neither, in path order. Titles are the sidebar's.
func (s *Session) searchTargets(ws *workspace.Workspace, tree []NavNode, hidden bool) ([]searchTarget, error) {
	var out []searchTarget
	seen := map[string]bool{}
	var walk func(ns []NavNode)
	walk = func(ns []NavNode) {
		for _, n := range ns {
			if n.Kind == "page" && !seen[n.Path] {
				seen[n.Path] = true
				title := n.Title
				if title == "" {
					title = path.Base(n.Path)
				}
				out = append(out, searchTarget{path: n.Path, title: title})
			}
			walk(n.Children)
		}
	}
	walk(tree)
	if hidden {
		files, err := ws.FilesContext(s.life, nil)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if !seen[f] {
				seen[f] = true
				out = append(out, searchTarget{path: f, title: path.Base(f), hidden: true})
			}
		}
	}
	return out, nil
}

// Search finds query in the markdown text of the open folder's pages (frontmatter left out): the pages of the
// sidebar's page scan, in its order, and with o.Hidden the hidden ones after them. The text is plain, matched
// per line, ignoring case and accents unless o.Case. It reads every page through Workspace.Read, never renders
// one or runs a plugin, and stops at ctx's end (the caller cancels a search the next one replaces).
// A page over MaxSearchPage is counted in Skipped; a page that cannot be read (renamed meanwhile) is left out.
func (s *Session) Search(ctx context.Context, query string, o SearchOptions) (SearchResult, error) {
	res := SearchResult{Pages: []SearchPage{}}
	s.mu.Lock()
	ws := s.ws
	if ws == nil {
		s.mu.Unlock()
		return res, errNoWorkspace
	}
	tree := append([]NavNode(nil), s.tree...)
	s.mu.Unlock()

	if utf8.RuneCountInString(query) > search.MaxQuery {
		return res, ErrQueryTooLong
	}
	if strings.TrimSpace(query) == "" {
		return res, ctx.Err()
	}
	targets, err := s.searchTargets(ws, tree, o.Hidden)
	if err != nil {
		return res, err
	}
	opts := search.Options{Case: o.Case, Word: o.Word}
	for _, t := range targets {
		if err := ctx.Err(); err != nil {
			return SearchResult{Pages: []SearchPage{}}, err
		}
		data, err := ws.Read(t.path)
		if errors.Is(err, workspace.ErrTooLarge) {
			res.Skipped++
			continue
		}
		if err != nil {
			continue
		}
		if len(data) > MaxSearchPage {
			res.Skipped++
			continue
		}
		body, offset := search.StripFrontmatter(data)
		hits := search.Match(string(body), query, opts)
		if len(hits) == 0 {
			continue
		}
		if res.Total >= MaxSearchResults {
			res.Truncated = true
			break
		}
		text := string(data)
		lines := search.NewLines(text)
		page := SearchPage{Path: t.path, Title: t.title, Hidden: t.hidden}
		for nth, h := range hits {
			if len(page.Matches) == MaxSearchPerPage || res.Total == MaxSearchResults {
				res.Truncated = true
				break
			}
			start, end := h.Start+offset, h.End+offset
			line, col, lineText := lines.At(start)
			ls := start - lineStart(text, start)
			cut, from, to := search.CutLine(lineText, ls, min(end-lineStart(text, start), len(lineText)), searchLineMax)
			page.Matches = append(page.Matches, SearchMatch{Line: line, Col: col, Text: cut, From: from, To: to, Nth: nth})
			res.Total++
		}
		res.Pages = append(res.Pages, page)
	}
	return res, nil
}

// lineStart is the byte offset of the start of the line holding off.
func lineStart(text string, off int) int {
	return strings.LastIndexByte(text[:off], '\n') + 1
}
