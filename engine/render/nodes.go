package render

import (
	"bytes"
	"sort"
	"html"
	"net/url"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// nodeRenderer overrides goldmark's rendering of fenced code blocks (plugin
// blocks), links, autolinks and images (link rewriting).
type nodeRenderer struct {
	st *state
	r  *Renderer

	// src is the page file, and base the offset of the body the parser sees in it
	// (the frontmatter comes before). Without src (a container's fragment, which
	// a plugin makes) no broken link is reported.
	src  []byte
	base int
	seen   map[string]bool // broken-link warnings already given
	starts []int           // offsets of the lines of src, once needed
}

func (n *nodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, n.fenced)
	reg.Register(ast.KindLink, n.link)
	reg.Register(ast.KindAutoLink, n.autoLink)
	reg.Register(ast.KindImage, n.image)
}

func (n *nodeRenderer) fenced(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	fb := node.(*ast.FencedCodeBlock)
	var body strings.Builder
	lines := fb.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		body.Write(seg.Value(src))
	}
	lang := string(fb.Language(src))
	if id := n.st.set.Denied("block", lang); lang != "" && id != "" && n.st.set.Block(lang) == nil {
		n.st.deny(id)
	}
	if p := n.st.set.Block(lang); lang != "" && p != nil {
		attrs := map[string]string{}
		info := strings.TrimSpace(string(fb.Info.Segment.Value(src)))
		if rest := strings.TrimSpace(strings.TrimPrefix(info, lang)); strings.HasPrefix(rest, "{") {
			if a, err := plugins.ParseAttrs(rest); err == nil {
				attrs = a
			}
		} else if rest != "" {
			attrs["arg"] = rest
		}
		_, _ = w.WriteString(n.st.block(p, plugins.Block{Name: lang, Body: body.String(), Attrs: attrs, Fenced: true}))
		_ = w.WriteByte('\n')
		return ast.WalkSkipChildren, nil
	}
	_, _ = w.WriteString("<pre><code")
	if lang != "" {
		_, _ = w.WriteString(` class="language-` + html.EscapeString(lang) + `"`)
	}
	_, _ = w.WriteString(">" + html.EscapeString(body.String()) + "</code></pre>\n")
	return ast.WalkSkipChildren, nil
}

// openLink writes the opening <a> tag for href, rewritten per its kind.
func (n *nodeRenderer) openLink(w util.BufWriter, href, title string, node ast.Node) {
	b := &strings.Builder{}
	b.WriteString("<a")
	attr := func(k, v string) { b.WriteString(" " + k + `="` + html.EscapeString(v) + `"`) }
	if strings.HasPrefix(href, "#") {
		attr("href", href)
	} else {
		l := n.r.resolve(n.st.path, href)
		switch l.Kind {
		case "internal":
			attr("href", "#")
			attr("data-zen-link", "internal")
			attr("data-path", l.Path)
			if l.Anchor != "" {
				attr("data-anchor", l.Anchor)
			}
		case "asset":
			attr("href", wsURL(l.Path, l.Version))
		case "download":
			// A file of the folder to save, not to open: /_ws/ serves it as an attachment.
			attr("href", wsURL(l.Path, l.Version))
			b.WriteString(" download")
		case "external":
			if safeExternal(href) {
				attr("href", href)
				attr("data-zen-link", "external")
				attr("rel", "noopener noreferrer")
			} else {
				attr("data-zen-link", "broken")
			}
		default:
			attr("data-zen-link", "broken")
			n.warnBroken("link", href, node)
		}
	}
	if title != "" {
		attr("title", title)
	}
	b.WriteString(">")
	_, _ = w.WriteString(b.String())
}

func (n *nodeRenderer) link(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	l := node.(*ast.Link)
	if entering {
		n.openLink(w, string(l.Destination), string(l.Title), l)
	} else {
		_, _ = w.WriteString("</a>")
	}
	return ast.WalkContinue, nil
}

func (n *nodeRenderer) autoLink(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	l := node.(*ast.AutoLink)
	n.openLink(w, autoLinkURL(l, src), "", l)
	_, _ = w.WriteString(html.EscapeString(string(l.Label(src))) + "</a>")
	return ast.WalkSkipChildren, nil
}

func (n *nodeRenderer) image(w util.BufWriter, src []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	img := node.(*ast.Image)
	alt := nodeText(img, src)
	dest := string(img.Destination)
	srcURL := ""
	if l := n.r.resolve(n.st.path, dest); l.Kind == "asset" {
		srcURL = wsURL(l.Path, l.Version)
	} else if l.Kind == "broken" {
		n.warnBroken("image", dest, img)
	} else if u, err := url.Parse(dest); err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != "" {
		srcURL = dest
	}
	if srcURL == "" {
		_, _ = w.WriteString(html.EscapeString(alt))
		return ast.WalkSkipChildren, nil
	}
	_, _ = w.WriteString(`<img src="` + html.EscapeString(srcURL) + `" alt="` + html.EscapeString(alt) + `"`)
	if len(img.Title) > 0 {
		_, _ = w.WriteString(` title="` + html.EscapeString(string(img.Title)) + `"`)
	}
	_, _ = w.WriteString(">")
	return ast.WalkSkipChildren, nil
}

func autoLinkURL(l *ast.AutoLink, src []byte) string {
	u := string(l.URL(src))
	if l.AutoLinkType == ast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(u), "mailto:") {
		u = "mailto:" + u
	}
	return u
}

// safeExternal reports whether an external href may be kept.
func safeExternal(href string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return true
	}
	return false
}

// wsURL is the URL the app serves workspace file p at. version (the file's
// modification stamp, "" when unknown) goes in the query, so a changed file has
// a new URL and is loaded again; the server ignores the query.
func wsURL(p, version string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	u := "/_ws/" + strings.Join(parts, "/")
	if version != "" {
		u += "?v=" + url.QueryEscape(version)
	}
	return u
}

// warnBroken adds the warning for a link or image (kind) whose target href is
// not in the folder, with the line of the page file: "broken link: x.md is not
// in this folder (line 3)". Nothing without a folder to look in, for a
// plugin's fragment (not the page's own text), for an empty
// href, or when the folder's check.links is off. An external link is never
// looked at, and a link inside code is no node at all.
func (n *nodeRenderer) warnBroken(kind, href string, node ast.Node) {
	if n.src == nil || n.r.links == nil || href == "" || !n.r.cfg.CheckLinks() {
		return
	}
	msg := "broken " + kind + ": " + href + " is not in this folder"
	if line := n.lineOf(href, node); line > 0 {
		msg += " (line " + strconv.Itoa(line) + ")"
	}
	if n.seen[msg] {
		return
	}
	if n.seen == nil {
		n.seen = map[string]bool{}
	}
	n.seen[msg] = true
	n.st.warnings = append(n.st.warnings, msg)
}

// lineOf is the line of the page file the node is on, 0 when unknown. The
// parsed body can differ from the file where a plugin block was replaced, so a
// line that does not hold href is replaced by the first one that does.
func (n *nodeRenderer) lineOf(href string, node ast.Node) int {
	if n.src == nil {
		return 0
	}
	off := -1
	ast.Walk(node, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); ok && entering && off < 0 {
			off = t.Segment.Start
		}
		return ast.WalkContinue, nil
	})
	if off < 0 {
		for p := node.Parent(); p != nil && off < 0; p = p.Parent() {
			if ls := p.Lines(); ls != nil && ls.Len() > 0 {
				off = ls.At(0).Start
			}
		}
	}
	if n.starts == nil {
		n.starts = []int{0}
		for i, c := range n.src {
			if c == '\n' {
				n.starts = append(n.starts, i+1)
			}
		}
	}
	lineAt := func(pos int) int { return sort.SearchInts(n.starts, pos+1) } // 1-based
	h := []byte(href)
	line := 0
	// off is in the body after any replacement (roles, containers), so it can be
	// off the file; then only the search for href below is left.
	if pos := n.base + off; off >= 0 && n.base >= 0 && pos <= len(n.src) {
		line = lineAt(pos)
		if line >= 1 && line <= len(n.starts) {
			end := len(n.src)
			if line < len(n.starts) {
				end = n.starts[line]
			}
			if bytes.Contains(n.src[n.starts[line-1]:end], h) {
				return line
			}
		} else {
			line = 0
		}
	}
	if i := bytes.Index(n.src, h); i >= 0 {
		return lineAt(i)
	}
	return line
}

