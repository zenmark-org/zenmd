package app

// CreatePageFrom creates the page name from the page template id (the New Page dialog's Template
// picker; "" lets the folder's path rule decide) and returns its path: the template's layout, its
// required fields with their defaults and its skeleton, with the title (the file name's when empty).
// An existing file is never overwritten.
func (z *Zen) CreatePageFrom(name, template, title string) (string, error) {
	return z.s.CreatePageFrom(name, template, title)
}

// PageTemplateFor is the page template a path rule of the open folder gives the page name, "" for
// none: the dialog preselects it.
func (z *Zen) PageTemplateFor(name string) (string, error) { return z.s.PageTemplateFor(name), nil }
