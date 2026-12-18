package layouts

import "strings"

// Category is one of the fixed groups a layout or a page template belongs to
// (Settings › Layouts, Settings › Templates, `zenmd layouts`, `zenmd templates list`).
type Category struct{ ID, Label, Description string }

// Categories is the fixed list, in the order the groups are shown. The last is
// "other": layouts and page templates that name no category, or an unknown one.
var Categories = []Category{
	{"pages", "General pages", "Articles, landing pages, posts and wide pages"},
	{"docs", "Technical documentation", "Documentation, guides and troubleshooting"},
	{"reference", "Reference and glossary", "Reference pages, API references and glossary terms"},
	{"project", "Specs and releases", "Specifications and release notes"},
	{"present", "Presentations and courses", "Courses, handouts and slides"},
	{"other", "Other", "Layouts and templates that name no category"},
}

// CategoryOf returns id trimmed and in lower case when it is in Categories,
// and "other" for an empty or unknown id.
func CategoryOf(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, c := range Categories {
		if c.ID == id {
			return c.ID
		}
	}
	return "other"
}

// CategoryLabel is the label of a category id; "Other" for anything unknown.
func CategoryLabel(id string) string {
	for _, c := range Categories {
		if c.ID == id {
			return c.Label
		}
	}
	return Categories[len(Categories)-1].Label
}

// CategoryIndex is the position of a category id in Categories; unknown ids
// sort with "other", last.
func CategoryIndex(id string) int {
	for i, c := range Categories {
		if c.ID == id {
			return i
		}
	}
	return len(Categories) - 1
}
