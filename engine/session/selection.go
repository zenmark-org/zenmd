package session

import (
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/index"
)

// SelectionInfo is what the selection menu asks about the text that is selected in a page (ui/selection-menu): in one
// call, so the menu opens at once and fills in what it learns.
type SelectionInfo struct {
	Misspelt   bool     `json:"misspelt"`   // one word, marked by spelling and not in the dictionary
	Term       string   `json:"term"`       // the term's page, "" when there is none
	Glossaries []string `json:"glossaries"` // glossary folders, the nearest to the page first; "" is the top level
}

// maxTermLookup is the longest text looked up as a term (a term is at most 60 characters).
const maxTermLookup = 200

// SelectionInfo answers for text selected in the page path. Misspelt comes from the last lint of the page, so a word
// that spelling has not looked at is not misspelt. Term is the page of the term whose title is equal to the text,
// ignoring case and accents (index.Fold). Glossaries are the glossary folders of the open folder: those above the
// page's folder first, the deepest first, then the others by path. A page opened alone has no glossary.
// Reading is allowed in a read-only app. The text is never logged.
func (s *Session) SelectionInfo(page, text string) (r SelectionInfo, err error) {
	defer s.logFail("SelectionInfo", &err)
	r.Glossaries = []string{}
	s.mu.Lock()
	ws, cfg := s.ws, s.cfg
	s.mu.Unlock()
	if ws == nil {
		return r, errNoWorkspace
	}
	root := ws.Root()
	word := strings.TrimSpace(text)
	if word != "" && !strings.ContainsAny(word, " \t\r\n\u00a0\u2028\u2029") && !cfg.InDictionary(word) {
		r.Misspelt = s.spelling.marked(root, page, word)
	}
	if ws.Single() {
		return r, nil
	}
	g, err := s.glossaryFiles()
	if err != nil {
		return r, err
	}
	folders, err := g.Folders()
	if err != nil {
		return r, err
	}
	r.Glossaries = nearestFirst(folders, path.Dir(page))
	term := strings.Join(strings.Fields(text), " ")
	if term == "" || utf8.RuneCountInString(term) > maxTermLookup {
		return r, nil
	}
	want := index.Fold(term)
	for _, f := range r.Glossaries {
		terms, err := g.List(f)
		if err != nil {
			continue
		}
		for _, t := range terms {
			if index.Fold(t.Title) == want {
				r.Term = t.Path
				return r, nil
			}
		}
	}
	return r, nil
}

// nearestFirst orders glossary folders for a page in dir: the folders that hold dir (or are it), the deepest first,
// then the rest in the order given (by path).
func nearestFirst(folders []string, dir string) []string {
	if dir == "." {
		dir = ""
	}
	var above, other []string
	for _, f := range folders {
		if f == "" || f == dir || strings.HasPrefix(dir, f+"/") {
			above = append(above, f)
		} else {
			other = append(other, f)
		}
	}
	sort.SliceStable(above, func(i, j int) bool { return len(above[i]) > len(above[j]) })
	return append(above, other...)
}
