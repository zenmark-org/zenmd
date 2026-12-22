package session

import "github.com/zenmark-org/zenmd/engine/structure"

// TemplateWhy is the page template a page follows and why, as Page Info shows it.
//   - Source "frontmatter": the page's own template: ID.
//   - Source "rule": the folder's path rule Rule chose ID.
//   - Source "option": `zenmd check --template` forced ID.
//   - Source "layout": no template; the page is checked against its layout's structure only.
//   - Source "opt-out": template: false.
//   - Source "none": nothing applies (an unknown template id also gives "none"; Problems says so).
//
// Layout is the id of the layout whose structure is checked as well, "" when it has none.
type TemplateWhy struct {
	Source string `json:"source"`
	ID     string `json:"id,omitempty"`
	Rule   string `json:"rule,omitempty"`
	Layout string `json:"layout,omitempty"`
}

// OutlineItem is one named section of the page's template and whether the page has it (engine/structure.Outline).
type OutlineItem struct {
	Text     string `json:"text"`
	Depth    int    `json:"depth"`
	Present  bool   `json:"present"`
	Optional bool   `json:"optional"`
	Line     int    `json:"line"` // 1-based, 0 when missing
	Anchor   string `json:"anchor"`
}

// maxErrorPages caps how many pages StructureErrorPages looks at, so a huge folder stays cheap.
const maxErrorPages = 5000

// StructureErrorPages lists the pages of the open folder with at least one structure *error* (not a warning
// or a suggestion): the sidebar's mark. It checks each page's template and layout structure from its source,
// with no render, and keeps nothing; it stops after maxErrorPages pages.
func (s *Session) StructureErrorPages() ([]string, error) {
	s.mu.Lock()
	if s.ws == nil {
		s.mu.Unlock()
		return nil, errNoWorkspace
	}
	se, ws := s.structEnvLocked(), s.ws
	s.mu.Unlock()
	files, err := ws.Files()
	if err != nil {
		return nil, err
	}
	out := []string{}
	seen := 0
	for _, p := range files {
		if !isMarkdownPath(p) {
			continue
		}
		if seen++; seen > maxErrorPages {
			break
		}
		src, err := ws.Read(p)
		if err != nil {
			continue
		}
		ps, _, _, _ := se.load(p, src)
		for _, sp := range ps {
			if sp.Severity == structure.SevError {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}
