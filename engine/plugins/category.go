package plugins

// Category is one of the fixed groups a plugin belongs to (Settings › Plugins,
// `zenmd plugins`, the reference docs).
type Category struct{ ID, Label, Description string }

// Categories is the fixed list, in the order the groups are shown. The last is
// "other": external plugins that name no category, or an unknown one.
var Categories = []Category{
	{"text", "Text and notes", "Callouts, asides, quotes and text styles"},
	{"layout", "Layout", "Tabs, dropdowns and cards that arrange content"},
	{"figures", "Figures and data", "Figures, tables, math, diagrams and charts"},
	{"code", "Code", "Code blocks, runnable code and API references"},
	{"links", "Links and reuse", "Includes, cross-references and terms"},
	{"interactive", "Interactive", "Checks, quizzes and ratings the reader answers"},
	{"other", "Other", "Plugins that name no category"},
}

// CategoryOf returns the manifest's category, or "other" when it is empty or
// not in Categories.
func CategoryOf(m Manifest) string {
	for _, c := range Categories {
		if c.ID == m.Category {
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
