package render

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// Links returns the resolved links and images of the page in document order.
func (r *Renderer) Links(pagePath string, src []byte) []workspace.Link {
	_, body, _ := config.SplitFrontmatter(src)
	doc := newMarkdown().Parser().Parse(text.NewReader(body))
	var out []workspace.Link
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			out = append(out, r.resolve(pagePath, string(n.Destination)))
		case *ast.Image:
			out = append(out, r.resolve(pagePath, string(n.Destination)))
		case *ast.AutoLink:
			out = append(out, r.resolve(pagePath, autoLinkURL(n, body)))
		}
		return ast.WalkContinue, nil
	})
	return out
}

// WithLinkPages returns a renderer whose Links gives LinkHooks this Pages func
// (the session's file list while it builds the index).
func (r *Renderer) WithLinkPages(pages func(glob string) []plugins.PageInfo) *Renderer {
	c := *r
	c.linkPages = pages
	return &c
}
