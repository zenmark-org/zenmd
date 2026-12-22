package app

// StructureErrors lists the pages of the open folder with structure errors (not warnings or suggestions),
// for the sidebar's error mark. It checks each page's template and layout structure from its source and
// renders nothing.
func (z *Zen) StructureErrors() (r0 []string, err error) {
	defer z.logCall("StructureErrors", &err)
	return z.s.StructureErrorPages()
}
