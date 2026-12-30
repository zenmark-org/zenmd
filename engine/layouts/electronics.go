package layouts

// What the hardware layouts (project, manual) need of a page that a template cannot work out itself
// (specs/plugins/electronics-layouts). The page's HTML is kept byte for byte except where it is changed.

import (
	"html/template"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/zenmark-org/zenmd/engine/config"
)

// Logo is the URL of the folder's logo: (its .zenmd.yml), "" for none or for a file the page may not show.
func (d *Data) Logo() string {
	if d.images == nil || d.resolve == nil {
		return ""
	}
	folder, ok := d.images.fsys.(folderFS)
	if !ok {
		return ""
	}
	logo := config.Load("", folder.root).Logo()
	if logo == "" {
		return ""
	}
	parts := strings.Split(logo, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	u, _ := d.resolve("/" + strings.Join(parts, "/"))
	return u
}

// span is an element of a fragment: src[start:end].
type span struct{ start, end int }

// spans are the elements of src that pick chooses, given the start tag and the names of the elements around
// it (outermost first). Elements inside a chosen one are not looked at.
func spans(src string, pick func(tok html.Token, around []string) bool) []span {
	var out []span
	var open []string
	z := html.NewTokenizer(strings.NewReader(src))
	pos, start, depth := 0, -1, 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		at := pos
		pos += len(z.Raw())
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			tok := z.Token()
			void := tt == html.SelfClosingTagToken || voidElement(tok.DataAtom)
			if start < 0 && pick(tok, open) {
				if void {
					out = append(out, span{at, pos})
				} else {
					start, depth = at, len(open)
				}
			}
			if !void {
				open = append(open, tok.Data)
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			for i := len(open) - 1; i >= 0; i-- {
				if open[i] == string(name) {
					open = open[:i]
					break
				}
			}
			if start >= 0 && len(open) <= depth {
				out = append(out, span{start, pos})
				start = -1
			}
		}
	}
}

// replaceSpans rewrites each span of src with f.
func replaceSpans(src string, at []span, f func(string) string) string {
	var out strings.Builder
	last := 0
	for _, s := range at {
		out.WriteString(src[last:s.start])
		out.WriteString(f(src[s.start:s.end]))
		last = s.end
	}
	out.WriteString(src[last:])
	return out.String()
}

// parseElement is the element a span holds, nil when it is not one.
func parseElement(src string, context atom.Atom) *html.Node {
	nodes, err := html.ParseFragment(strings.NewReader(src), &html.Node{Type: html.ElementNode, Data: context.String(), DataAtom: context})
	if err != nil || len(nodes) == 0 || nodes[0].Type != html.ElementNode {
		return nil
	}
	return nodes[0]
}

// find is the first node at or under n that match accepts.
func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	if match(n) {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, match); f != nil {
			return f
		}
	}
	return nil
}

// MarkDone marks, in h, each item of a top-level list whose first link to a page leads to one with
// status: done: data-done, and the class zl-done, which the page's sanitiser keeps.
func (d *Data) MarkDone(h template.HTML) template.HTML {
	src := string(h)
	items := spans(src, func(tok html.Token, around []string) bool {
		return tok.DataAtom == atom.Li && len(around) == 1 && (around[0] == "ol" || around[0] == "ul")
	})
	return template.HTML(replaceSpans(src, items, func(item string) string {
		li := parseElement(item, atom.Ul)
		if li == nil {
			return item
		}
		a := find(li, func(n *html.Node) bool { return n.DataAtom == atom.A && attr(n, "data-path") != "" })
		if a == nil {
			return item
		}
		status, _ := d.childMeta(attr(a, "data-path"))["status"].(string)
		if !strings.EqualFold(strings.TrimSpace(status), "done") {
			return item
		}
		z := html.NewTokenizer(strings.NewReader(item))
		z.Next()
		n := len(z.Raw())
		tok := z.Token()
		done := html.Attribute{Key: "data-done"}
		if i := slices.IndexFunc(tok.Attr, func(a html.Attribute) bool { return a.Key == "class" }); i >= 0 {
			tok.Attr[i].Val += " zl-done"
			tok.Attr = append(tok.Attr, done)
		} else {
			tok.Attr = append(tok.Attr, done, html.Attribute{Key: "class", Val: "zl-done"})
		}
		return tok.String() + item[n:]
	}))
}

// ---- the cover figure -------------------------------------------------------

// drawings are the plugins whose block is a figure even without an <img> (it is drawn in the browser).
var drawings = map[string]bool{"lini": true, "diagram": true}

// isFigure reports whether a top-level element of a page is a figure: an image (alone in its paragraph,
// linked or not), a <figure> or the block of a figure or diagram plugin.
func isFigure(n *html.Node) bool {
	hasImage := func() bool { return find(n, func(c *html.Node) bool { return c.DataAtom == atom.Img }) != nil }
	switch n.DataAtom {
	case atom.Img:
		return true
	case atom.Figure:
		return hasImage()
	case atom.P:
		c := soleChild(n)
		if c != nil && c.DataAtom == atom.A {
			c = soleChild(c)
		}
		return c != nil && c.DataAtom == atom.Img
	case atom.Div:
		plugin := attr(n, "data-zen-plugin")
		return drawings[plugin] || plugin == "figure" && hasImage()
	}
	return false
}

// coverFigure is where the first figure of body is.
func coverFigure(body string) (span, bool) {
	for _, s := range spans(body, func(_ html.Token, around []string) bool { return len(around) == 0 }) {
		if n := parseElement(body[s.start:s.end], atom.Div); n != nil && isFigure(n) {
			return s, true
		}
	}
	return span{}, false
}

// CoverFigure is the first figure of Body, for a layout that shows it on a cover; "" for none. Only a
// figure of the page's own flow counts, not one inside a list, table or other block.
func (d *Data) CoverFigure() template.HTML {
	body := string(d.Body())
	s, ok := coverFigure(body)
	if !ok {
		return ""
	}
	return template.HTML(body[s.start:s.end])
}

// BodyWithoutCoverFigure is Body without its CoverFigure.
func (d *Data) BodyWithoutCoverFigure() template.HTML {
	body := string(d.Body())
	if s, ok := coverFigure(body); ok {
		body = body[:s.start] + body[s.end:]
	}
	return template.HTML(body)
}

// SectionsWithoutCoverFigure is Sections of BodyWithoutCoverFigure.
func (d *Data) SectionsWithoutCoverFigure() []Section {
	rest := *d
	rest.Content = d.BodyWithoutCoverFigure()
	return rest.Sections()
}

// ---- callout legends --------------------------------------------------------

// legendMark is a number of a legend: at the start, or after the end of the item before.
var legendMark = regexp.MustCompile(`(?:^\s*|[.;]\s+)([0-9]{1,2}):\s+`)

// Legend rewrites each figure caption of h that reads "1: light. 2: button." as a numbered list. The
// numbers start at 1 and rise; any other caption stays.
func (d *Data) Legend(h template.HTML) template.HTML {
	src := string(h)
	captions := spans(src, func(tok html.Token, _ []string) bool { return tok.DataAtom == atom.Figcaption })
	return template.HTML(replaceSpans(src, captions, legend))
}

func legend(src string) string {
	caption := parseElement(src, atom.Figure)
	if caption == nil {
		return src
	}
	// The figure's own "Figure 1: " stays before the list, its further paragraphs after it.
	var label, extra *html.Node
	var nodes []*html.Node
	for c := caption.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.DataAtom == atom.Span && attr(c, "class") == "zf-label" && c == caption.FirstChild:
			label = c
		case c.DataAtom == atom.Div && attr(c, "class") == "zf-extra":
			extra = c
		default:
			nodes = append(nodes, c)
		}
	}
	if len(nodes) == 0 || nodes[0].Type != html.TextNode {
		return src
	}
	if label != nil {
		nodes[0].Data = strings.TrimPrefix(nodes[0].Data, ":")
	}
	list := &html.Node{Type: html.ElementNode, Data: "ol", DataAtom: atom.Ol, Attr: []html.Attribute{{Key: "class", Val: "zl-legend"}}}
	var item *html.Node
	last := 0
	add := func(text string) {
		if item != nil && text != "" {
			item.AppendChild(&html.Node{Type: html.TextNode, Data: text})
		}
	}
	for i, n := range nodes {
		if n.Type != html.TextNode {
			if item == nil {
				return src
			}
			caption.RemoveChild(n)
			item.AppendChild(n)
			continue
		}
		text, from := n.Data, 0
		for _, m := range legendMark.FindAllStringSubmatchIndex(text, -1) {
			// "^" means the start of the caption, not of a later run of text.
			if i > 0 && m[0] == 0 && strings.TrimSpace(text[:1]) != "" && text[0] != '.' && text[0] != ';' {
				continue
			}
			num, _ := strconv.Atoi(text[m[2]:m[3]])
			if item == nil && (num != 1 || m[0] != 0) || item != nil && num <= last {
				continue
			}
			add(text[from:m[0]])
			item, last, from = &html.Node{Type: html.ElementNode, Data: "li", DataAtom: atom.Li, Attr: []html.Attribute{{Key: "value", Val: strconv.Itoa(num)}}}, num, m[1]
			list.AppendChild(item)
		}
		if item == nil {
			return src
		}
		add(text[from:])
	}
	// The full stop that ends an item is the list's business.
	for li := list.FirstChild; li != nil; li = li.NextSibling {
		if t := li.LastChild; t != nil && t.Type == html.TextNode {
			t.Data = strings.TrimRight(t.Data, " \n.;")
		}
	}
	for caption.FirstChild != nil {
		caption.RemoveChild(caption.FirstChild)
	}
	for _, n := range []*html.Node{label, list, extra} {
		if n != nil {
			caption.AppendChild(n)
		}
	}
	var out strings.Builder
	if html.Render(&out, caption) != nil {
		return src
	}
	return out.String()
}
