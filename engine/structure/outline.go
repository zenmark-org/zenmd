package structure

import "strings"

// OutlineItem is one named section (or heading) of a template, and whether the page has it: the checklist of
// the editor's outline strip. Depth is 0 at the top level and grows with `contains:`. Line is the 1-based line of
// the page heading that answers it (the first one, for a repeated section), 0 when missing.
type OutlineItem struct {
	Text     string
	Depth    int
	Present  bool
	Optional bool
	Line     int
	Anchor   string // the id of that heading, "" when missing
}

// Outline lists the sections a template names, in order, with what the page has. It follows the checker's own
// matching (headingMatch, findSection), so a ✓ here is a section that gives no "Missing section" problem.
// The H1 is left out (the title is not a section), and so are elements with no heading to look for.
func Outline(d *Doc, t *Template) []OutlineItem {
	out := []OutlineItem{}
	if d == nil || t == nil {
		return out
	}
	outline(d.nodes, t.Structure, 0, &out)
	return out
}

func outline(nodes []node, elems []Element, depth int, out *[]OutlineItem) {
	for k := range elems {
		e := &elems[k]
		if e.Kind != "section" && e.Kind != "heading" {
			continue
		}
		el := *e
		if el.Kind == "section" && el.Level == 0 {
			el.Level = 2
		}
		if el.Kind == "heading" && (el.Level == 1 || (el.Text == "" && el.re == nil)) {
			continue
		}
		idx := findSection(nodes, 0, &el)
		item := OutlineItem{Text: label(e), Depth: depth, Optional: e.Optional, Present: idx >= 0}
		if idx >= 0 {
			item.Line, item.Anchor = nodes[idx].line, nodes[idx].id
			if e.re != nil {
				item.Text = nodes[idx].text
			}
		}
		*out = append(*out, item)
		if idx >= 0 && el.Kind == "section" && len(e.Contains) > 0 {
			outline(nodes[idx+1:extentEnd(nodes, idx, el.Level)], e.Contains, depth+1, out)
		} else if len(e.Contains) > 0 {
			outlineMissing(e.Contains, depth+1, out)
		}
	}
}

// outlineMissing lists the named sections inside a section the page does not have, all missing.
func outlineMissing(elems []Element, depth int, out *[]OutlineItem) {
	outline(nil, elems, depth, out)
}

func label(e *Element) string {
	if t := plainText(e.Text); t != "" {
		return t
	}
	if e.re != nil {
		return strings.Trim(strings.TrimSuffix(strings.TrimPrefix(e.Text, "/"), "/"), "^$")
	}
	return "Section"
}
