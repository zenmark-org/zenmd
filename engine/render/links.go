package render

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// Links returns the resolved links and images of the page in document order.
// It also asks the built-in plugins that implement plugins.LinkHook (xref's
// toctree) for the pages their blocks list, so the sidebar can follow them; those
// links come where the block stands, among the markdown links.
func (r *Renderer) Links(pagePath string, src []byte) []workspace.Link {
	meta, body, _ := config.SplitFrontmatter(src)
	hooks := r.hookLinks(pagePath, meta, body)
	if len(hooks) > 0 {
		// the blocks' own bodies are not walked for markdown links: their
		// text is blanked, with the same length so offsets stay
		masked := append([]byte(nil), body...)
		for _, h := range hooks {
			for i := h.start; i < h.end && i < len(masked); i++ {
				if masked[i] != '\n' {
					masked[i] = ' '
				}
			}
		}
		body = masked
	}
	doc := newMarkdown().Parser().Parse(text.NewReader(body))
	var items []linkItem
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Link:
			items = append(items, linkItem{off: nodeOffset(n), links: []workspace.Link{r.resolve(pagePath, string(n.Destination))}})
		case *ast.Image:
			items = append(items, linkItem{off: nodeOffset(n), links: []workspace.Link{r.resolve(pagePath, string(n.Destination))}})
		case *ast.AutoLink:
			items = append(items, linkItem{off: nodeOffset(n), links: []workspace.Link{r.resolve(pagePath, autoLinkURL(n, body))}})
		}
		return ast.WalkContinue, nil
	})
	for _, h := range hooks {
		it := linkItem{off: h.start}
		for _, d := range h.dests {
			it.links = append(it.links, r.resolve(pagePath, d))
		}
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].off < items[j].off })
	var out []workspace.Link
	for _, it := range items {
		out = append(out, it.links...)
	}
	return out
}

// linkItem is the links found at one place of the page's source.
type linkItem struct {
	off   int
	links []workspace.Link
}

// hookSpan is one block of a LinkHook plugin and the destinations it gave.
type hookSpan struct {
	start, end int
	dests      []string
}

// nodeOffset is where a link starts in the source: its first text, else the
// start of the block that holds it.
func nodeOffset(n ast.Node) int {
	for c := n.FirstChild(); c != nil; c = c.FirstChild() {
		if t, ok := c.(*ast.Text); ok {
			return t.Segment.Start
		}
	}
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Type() == ast.TypeBlock && p.Lines() != nil && p.Lines().Len() > 0 {
			return p.Lines().At(0).Start
		}
	}
	return 0
}

// WithLinkPages returns a renderer whose Links gives LinkHooks this Pages func
// (the session's file list while it builds the index).
func (r *Renderer) WithLinkPages(pages func(glob string) []plugins.PageInfo) *Renderer {
	c := *r
	c.linkPages = pages
	return &c
}

// hookLinks asks each enabled built-in LinkHook plugin for its blocks of the
// page, in source order. A block in another plugin's block is found too.
func (r *Renderer) hookLinks(pagePath string, meta map[string]any, body []byte) []hookSpan {
	settings := r.cfg.ForPage(meta)
	set, _ := r.reg.Enabled(settings.Plugin, frontmatterPluginIDs(meta))
	found := false
	for _, p := range set.Plugins() {
		if _, ok := p.(plugins.LinkHook); ok && plugins.IsBuiltin(p) {
			found = true
			break
		}
	}
	if !found {
		return nil
	}
	st := &state{r: r, set: set, path: pagePath, used: map[string]bool{}, live: map[string]bool{}, nonce: newNonce(), titleOnly: true}
	for _, id := range r.cfg.Dialects() {
		if d := r.dialects.Get(id); d != nil {
			st.dialects = append(st.dialects, d)
		}
	}
	if len(st.dialects) == 0 && !bytes.Contains(body, []byte(":::")) {
		return nil
	}
	var out []hookSpan
	st.collectHooks(body, 0, 0, &out)
	return out
}

// collectHooks adds the LinkHook blocks in src, which starts at offset base of
// the page's body, to out.
func (st *state) collectHooks(src []byte, base, depth int, out *[]hookSpan) {
	for _, sp := range st.scanBlocks(src) {
		p := st.set.Block(sp.Name)
		if p == nil {
			continue
		}
		if h, ok := p.(plugins.LinkHook); ok && plugins.IsBuiltin(p) {
			dests := st.blockLinks(p, h, plugins.Block{Name: sp.Name, Body: sp.Body, Attrs: sp.Attrs, Fenced: false})
			*out = append(*out, hookSpan{start: base + sp.Start, end: base + sp.End, dests: dests})
			continue
		}
		if depth >= maxNesting {
			continue
		}
		nl := bytes.IndexByte(src[sp.Start:sp.End], '\n')
		closeAt := bytes.LastIndexByte(src[:sp.End], '\n') + 1
		if nl < 0 || sp.Start+nl+1 > closeAt {
			continue
		}
		from := sp.Start + nl + 1
		st.collectHooks(src[from:closeAt], base+from, depth+1, out)
	}
}

// blockLinks calls the hook of plugin p, with the context of a page that is
// not rendered: no Warn, no Markdown. A panic gives no links.
func (st *state) blockLinks(p plugins.Plugin, h plugins.LinkHook, b plugins.Block) (dests []string) {
	c := st.ctx(p.Manifest().ID)
	c.Warn, c.Markdown = nil, nil
	if st.r.linkPages != nil {
		pages := st.r.linkPages
		c.Pages = func(glob string) []plugins.PageInfo {
			if !plugins.ValidGlob(glob) {
				return nil
			}
			return pages(glob)
		}
	}
	defer func() {
		if recover() != nil {
			dests = nil
		}
	}()
	return h.BlockLinks(c, b)
}

// scanBlocks finds the outermost blocks of enabled plugins in src, in source
// order: `:::` containers and, with dialects on, their directives. It is the
// scan of replaceWithDialects without replacing anything.
func (st *state) scanBlocks(src []byte) []plugins.Span {
	if len(st.dialects) == 0 {
		return outermost(plugins.ScanContainers(src))
	}
	known := func(name string) bool {
		return st.set.Block(name) != nil || st.set.Denied("block", name) != ""
	}
	var ds []dialects.Span
	for _, d := range st.dialects {
		if ks, ok := d.(dialects.KnownScanner); ok {
			ds = append(ds, ks.ScanKnown(src, known)...)
		} else {
			ds = append(ds, d.Scan(src)...)
		}
	}
	masked := src
	changed := false
	for _, sp := range ds {
		first := bytes.TrimLeft(src[sp.Start:], " ")
		ls := bytes.LastIndexByte(src[:sp.End], '\n') + 1
		if len(first) == 0 || first[0] != ':' || ls <= sp.Start {
			continue // not a colon fence
		}
		if !changed {
			masked, changed = append([]byte(nil), src...), true
		}
		for i := ls; i < sp.End; i++ {
			masked[i] = ' '
		}
	}
	var all []plugins.Span
	if bytes.Contains(masked, []byte(":::")) {
		all = plugins.ScanContainers(masked)
		if changed {
			for i := range all {
				all[i].Body = bodyOf(src, all[i])
			}
		}
	}
	for _, d := range ds {
		if d.Code || d.Start == d.End {
			continue
		}
		all = append(all, d.Span)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Start != all[j].Start {
			return all[i].Start < all[j].Start
		}
		return all[i].End > all[j].End // the outer one first
	})
	return outermost(all)
}

// outermost drops the spans nested in an earlier one; spans are in source order.
func outermost(spans []plugins.Span) []plugins.Span {
	var out []plugins.Span
	last := 0
	for _, sp := range spans {
		if sp.Start < last {
			continue
		}
		out = append(out, sp)
		last = sp.End
	}
	return out
}

var mystFenceRE = regexp.MustCompile(`^\{([A-Za-z][A-Za-z0-9:_-]*)\}(?:\s|$)`)

// mystOffNotes warns, once per name, of a fence written as MyST's directive
// (```{name}) for a block of an enabled plugin, on a page of a folder that has
// not turned MyST on: the fence stays code, and the page says why.
func (st *state) mystOffNotes(src []byte) {
	if st.titleOnly || !bytes.Contains(src, []byte("{")) {
		return
	}
	var fenceChar byte
	fenceLen := 0
	for pos := 0; pos < len(src); {
		next := len(src)
		if nl := bytes.IndexByte(src[pos:], '\n'); nl >= 0 {
			next = pos + nl + 1
		}
		line := bytes.TrimRight(src[pos:next], " \t\r\n")
		pos = next
		c, n, rest := codeFence(line)
		if n == 0 {
			continue
		}
		if fenceChar != 0 {
			if c == fenceChar && n >= fenceLen && len(rest) == 0 {
				fenceChar = 0
			}
			continue
		}
		if c == '`' && bytes.Contains(rest, []byte("`")) {
			continue // inline code, not a fence
		}
		fenceChar, fenceLen = c, n
		if m := mystFenceRE.FindSubmatch(rest); m != nil && st.set.Block(string(m[1])) != nil {
			name := string(m[1])
			st.note(fmt.Sprintf("```{%s} is MyST syntax: turn on MyST with markdown: { dialects: [myst] } in .zenmd.yml, or write :::%s", name, name))
		}
	}
}
