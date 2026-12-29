package layouts

import (
	"html/template"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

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

// BodyWithoutContents is Body without the lists that only repeat the contents: a list at the top level
// of the text whose every item is one link to a page among the entries, at any level, and nothing else.
// Such a list is often written to place and order the pages under this one in the sidebar; a layout that
// shows the contents itself (cover) inserts this, so the links show once. Any other list stays.
func (d *Data) BodyWithoutContents(entries []Entry) template.HTML {
	body := string(d.Body())
	if len(entries) == 0 {
		return template.HTML(body)
	}
	in := map[string]bool{}
	var walk func([]Entry)
	walk = func(es []Entry) {
		for _, e := range es {
			in[e.Path] = true
			walk(e.Children)
		}
	}
	walk(entries)

	// Copy the body, leaving out each top-level list that only repeats the contents, and the line it ends.
	var out strings.Builder
	z := html.NewTokenizer(strings.NewReader(body))
	depth, at, start, from := 0, 0, -1, 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		end := at + len(z.Raw())
		name, _ := z.TagName()
		tag := atom.Lookup(name)
		switch {
		case tt == html.StartTagToken && !voidElement(tag):
			if depth == 0 && (tag == atom.Ul || tag == atom.Ol) {
				start = at
			}
			depth++
		case tt == html.EndTagToken && depth > 0:
			depth--
			if depth == 0 && start >= 0 {
				if onlyContentsLinks(body[start:end], in) {
					out.WriteString(body[from:start])
					from = end
					if strings.HasPrefix(body[end:], "\n") {
						from++
					}
				}
				start = -1
			}
		}
		at = end
	}
	out.WriteString(body[min(from, len(body)):])
	return template.HTML(out.String())
}

// onlyContentsLinks reports whether a list's every item is one internal link to a page in the set, alone
// (or alone in a paragraph, as a loose list has it), with no nested list.
func onlyContentsLinks(list string, in map[string]bool) bool {
	nodes, err := html.ParseFragment(strings.NewReader(list), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil || len(nodes) != 1 {
		return false
	}
	items := 0
	for li := nodes[0].FirstChild; li != nil; li = li.NextSibling {
		if blank(li) {
			continue
		}
		if li.DataAtom != atom.Li {
			return false
		}
		a := soleChild(li)
		if a != nil && a.DataAtom == atom.P {
			a = soleChild(a)
		}
		if a == nil || a.DataAtom != atom.A || !in[attr(a, "data-path")] {
			return false
		}
		items++
	}
	return items > 0
}

// soleChild is a node's only element child when the rest is white space, else nil.
func soleChild(n *html.Node) *html.Node {
	var only *html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if blank(c) {
			continue
		}
		if c.Type != html.ElementNode || only != nil {
			return nil
		}
		only = c
	}
	return only
}

func blank(n *html.Node) bool { return n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" }

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// voidElement: an element with no end tag.
func voidElement(a atom.Atom) bool {
	switch a {
	case atom.Area, atom.Base, atom.Br, atom.Col, atom.Embed, atom.Hr, atom.Img, atom.Input, atom.Link, atom.Meta, atom.Source, atom.Track, atom.Wbr:
		return true
	}
	return false
}
