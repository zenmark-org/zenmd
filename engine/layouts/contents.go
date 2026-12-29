package layouts

const (
	maxContentsDepth = 3
	maxContents      = 500 // entries of a whole tree
	longContents     = 24  // more entries than this are long
)

// Entry is a page of the contents, with the pages under it.
type Entry struct {
	Title, Path string
	Children    []Entry
}

// Contents is the sidebar's tree below this page, depth levels deep (1 to 3;
// other values are clamped), in the sidebar's order. It stops at 500 entries.
func (d *Data) Contents(depth int) []Entry {
	if d.site == nil {
		return nil
	}
	left := maxContents
	var under func(path string, depth int) []Entry
	under = func(path string, depth int) []Entry {
		var out []Entry
		for _, c := range d.site.Children(path) {
			if left == 0 {
				break
			}
			left--
			e := Entry{Title: c.Title, Path: c.Path}
			if depth > 1 {
				e.Children = under(c.Path, depth-1)
			}
			out = append(out, e)
		}
		return out
	}
	return under(d.Path, min(max(depth, 1), maxContentsDepth))
}

// LongContents reports whether the entries, all levels counted, are more than
// 24, which a layout may set in two columns.
func (d *Data) LongContents(entries []Entry) bool {
	var count func([]Entry) int
	count = func(es []Entry) int {
		n := len(es)
		for _, e := range es {
			n += count(e.Children)
		}
		return n
	}
	return count(entries) > longContents
}
