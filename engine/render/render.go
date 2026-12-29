// Package render turns a markdown file into the sanitised HTML page the
// reader shows, running the plugin pipeline described in docs/wiki/PLAN.md:
// frontmatter, source hooks, parse, block/inline hooks, links, HTML hooks,
// sanitise. Sanitising is last and unconditional.
//
// A program that calls render directly instead of going through
// engine/session must keep that guarantee: show only the HTML Render
// returns, never the markdown or a plugin's output on its own, and never
// disable or reorder the sanitising step. session also decides which of a
// folder's own plugins and layouts may run; a bare Renderer trusts the
// registry it is given.
package render

import (
	"bytes"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/workspace"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Resolver resolves links found in a page. *workspace.Workspace satisfies it.
type Resolver interface {
	ResolveLink(from, href string) workspace.Link
}

// Page is a rendered markdown file.
type Page struct {
	Path, Title, HTML string
	Frontmatter       map[string]any
	Assets            plugins.Assets
	Warnings          []string
	Layout            LayoutRef // the layout the page was laid out with
}

// LayoutRef names the layout a page uses: its id and where it comes from
// (builtin, folder or user). "article" and builtin when the page chose none.
type LayoutRef struct{ Name, Source string }

// Renderer renders pages. It holds no mutable state and is safe for
// concurrent use.
type Renderer struct {
	reg   *plugins.Registry
	cfg   *config.Config
	links Resolver

	layouts *layouts.Registry // nil: only the built-in article exists
	site    layouts.Site      // where pages sit in the folder, for template layouts

	dialects *dialects.Registry // the dialects the build has; the folder's config says which are on

	output   string            // what pages are rendered for: "site", "print" or "" (Context.Output)
	export   map[string]string // the export options of that output (Context.Export); nil when output is ""
	readOnly bool              // the app cannot write to the folder (Context.ReadOnly)

	pages     func(glob string) []plugins.PageInfo // the folder's pages for Context.Pages of built-ins (WithPages); nil without a folder
	linkPages func(glob string) []plugins.PageInfo // the Pages func of LinkHooks in Links (WithLinkPages)
	pagesUsed func(page string)                    // told which page called Pages, so it can be shown again when the pages change
}

// WithOutput returns a renderer whose plugin hooks learn what the page is for
// ("site", "print"; "" is the app's reading view) and the export options that
// apply (Context.Output and Context.Export). The map is copied, here and for
// each hook call; with an empty output there are no export options.
func (r *Renderer) WithOutput(output string, export map[string]string) *Renderer {
	c := *r
	c.output, c.export = output, nil
	if output != "" {
		c.export = make(map[string]string, len(export))
		for k, v := range export {
			c.export[k] = v
		}
	}
	return &c
}

// WithReadOnly returns a renderer whose plugin hooks learn that the app cannot
// write to the folder (Context.ReadOnly), so they draw no buttons that would.
func (r *Renderer) WithReadOnly(ro bool) *Renderer {
	c := *r
	c.readOnly = ro
	return &c
}

// WithDialects returns a renderer that reads the markdown dialects of reg (the
// ones the build has) that the folder's config turns on (markdown.dialects). An
// id the build does not have is ignored with a warning. With none turned on
// rendering is what it is without dialects.
func (r *Renderer) WithDialects(reg *dialects.Registry) *Renderer {
	c := *r
	c.dialects = reg
	return &c
}

// WithLayouts returns a renderer that also knows the layouts of reg, and site
// for the navigation data of template layouts (nil for none).
func (r *Renderer) WithLayouts(reg *layouts.Registry, site layouts.Site) *Renderer {
	c := *r
	c.layouts, c.site = reg, site
	return &c
}

// New returns a renderer. reg, cfg and links may be nil: no plugins, the
// default config and only http(s)/mailto links resolving (as external).
func New(reg *plugins.Registry, cfg *config.Config, links Resolver) *Renderer {
	if reg == nil {
		reg = plugins.NewRegistry()
	}
	if cfg == nil {
		cfg = config.Default()
	}
	return &Renderer{reg: reg, cfg: cfg, links: links}
}

func (r *Renderer) resolve(from, href string) workspace.Link {
	if r.links == nil {
		if safeExternal(href) {
			return workspace.Link{Path: href, Kind: "external"}
		}
		return workspace.Link{Kind: "broken"}
	}
	return r.links.ResolveLink(from, href)
}

// parserOptions are shared by rendering and link extraction.
func newMarkdown(extra ...goldmark.Option) goldmark.Markdown {
	opts := append([]goldmark.Option{
		goldmark.WithExtensions(extension.GFM, checkmarks{}, extension.Footnote),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		// Raw HTML passes goldmark and is sanitised at the end.
		goldmark.WithRendererOptions(html.WithUnsafe()),
	}, extra...)
	return goldmark.New(opts...)
}

// lineFeeds is src with Windows line endings (CRLF) turned into LF, so a page
// written on Windows (or checked out with autocrlf) renders to the same HTML as
// the same page with LF: blank-line rules, fenced blocks and the frontmatter
// fence all see "\n". The line numbers do not change.
func lineFeeds(src []byte) []byte {
	if !bytes.Contains(src, []byte("\r\n")) {
		return src
	}
	return bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
}

// Render runs the pipeline on src, the content of the page at path
// (workspace-relative).
func (r *Renderer) Render(pagePath string, src []byte) (Page, error) {
	src = lineFeeds(src)
	// 1 frontmatter and effective config
	meta, body, fmWarn := config.SplitFrontmatter(src)
	fmLen := len(src) - len(body) // the frontmatter's length: where the body starts in the file
	settings := r.cfg.ForPage(meta)
	set, regWarn := r.reg.Enabled(settings.Plugin, frontmatterPluginIDs(meta))

	st := &state{r: r, set: set, path: pagePath, used: map[string]bool{}, live: map[string]bool{}, nonce: newNonce()}
	st.warnings = append(st.warnings, settings.Warnings...)
	if fmWarn != "" {
		st.warnings = append(st.warnings, fmWarn)
	}
	st.warnings = append(st.warnings, regWarn...)
	for _, id := range r.cfg.Dialects() {
		if d := r.dialects.Get(id); d != nil {
			st.dialects = append(st.dialects, d)
		} else {
			st.warnings = append(st.warnings, fmt.Sprintf("dialect %s is not in this build", id))
		}
	}
	st.meta = meta
	st.subs = substitutionsOf(meta)
	var fields map[string]string
	for _, d := range st.dialects {
		if fl, ok := d.(dialects.FieldLister); ok {
			if f, rest := fl.Fields(body); len(f) > 0 {
				fields, body = f, rest
				break
			}
		}
	}

	// 2 source hooks
	for _, p := range set.Plugins() {
		h, ok := plugins.SourceHookOf(p)
		if !ok {
			continue
		}
		id := p.Manifest().ID
		var out []byte
		err := guard(func() (e error) { out, e = h.Source(st.ctx(id), body); return })
		if err != nil {
			st.warn(id, err)
			continue
		}
		body = out
	}

	// 3+4 directives become placeholders, then goldmark parses
	body = st.replaceContainers(body)
	body = st.replaceInlines(body)

	md := st.newMarkdown(goldmark.WithRendererOptions(
		renderer.WithNodeRenderers(util.Prioritized(&nodeRenderer{st: st, r: r, src: src, base: fmLen}, 100)),
	))
	doc := md.Parser().Parse(text.NewReader(body))

	title := pageTitle(st, meta, doc, body, pagePath)
	if n := titleNote(st, meta, doc, body); n != "" {
		st.warnings = append(st.warnings, n)
	}
	if n := r.versionNote(pagePath, meta); n != "" {
		st.warnings = append(st.warnings, n)
	}

	// 4+5 render, with fenced plugin blocks and link rewriting
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, body, doc); err != nil {
		return Page{}, err
	}
	out := st.fill(buf.String())

	// 6 HTML hooks
	for _, p := range set.Plugins() {
		h, ok := plugins.HTMLHookOf(p)
		if !ok {
			continue
		}
		id := p.Manifest().ID
		var res string
		err := guard(func() (e error) { res, e = h.HTML(st.ctx(id), out); return })
		if err != nil {
			st.warn(id, err)
			continue
		}
		if res != out {
			st.used[id] = true // its assets (e.g. CSS) are needed on this page
			st.live[id] = true
		}
		out = res
	}

	// 6b layout
	lay := r.applyLayout(st, pagePath, title, meta, settings, out)
	out = lay.html
	for _, id := range st.denied {
		st.warnings = append(st.warnings, fmt.Sprintf("plugin %q is not allowed (Settings › Plugins)", id))
	}

	// 7 sanitise
	policy := basePolicy
	if lay.template {
		policy = layoutPolicy
	}
	out = addInternalHref(scopedSanitiseWith(out, set.AllowByPlugin(), policy))

	assets := usedAssets(set.Assets(), st.used, st.live)
	assets.CSS = append(assets.CSS, lay.assets.CSS...)
	assets.JS = append(assets.JS, lay.assets.JS...)

	st.closed = true
	return Page{
		Path:        pagePath,
		Title:       title,
		HTML:        out,
		Frontmatter: withFields(meta, fields),
		Assets:      assets,
		Warnings:    st.warnings,
		Layout:      lay.ref,
	}, nil
}

// substitutionsOf reads the substitutions: mapping of a page's frontmatter:
// key to text, scalars only.
func substitutionsOf(meta map[string]any) map[string]string {
	m, ok := meta["substitutions"].(map[string]any)
	if !ok {
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		switch x := v.(type) {
		case string:
			out[k] = strings.NewReplacer("\r", " ", "\n", " ").Replace(x)
		case int, int64, uint64, float64, bool:
			out[k] = fmt.Sprint(x)
		}
	}
	return out
}

// withFields is the page's frontmatter with the dialect's field list added
// (for Page Info). A field never replaces a frontmatter key, and the fields
// are never read as settings: the renderer used meta for those before.
func withFields(meta map[string]any, fields map[string]string) map[string]any {
	if len(fields) == 0 {
		return meta
	}
	out := make(map[string]any, len(meta)+len(fields))
	for k, v := range fields {
		out[k] = v
	}
	for k, v := range meta {
		out[k] = v
	}
	return out
}

// pageTitle is the one rule for a page's title: the first h1 (plain text);
// else the frontmatter title:, which only a page without an h1 uses; else the
// field the page's layout names with title: in its layout.yml (a release's
// version), as written; else the file name.
func pageTitle(st *state, meta map[string]any, doc ast.Node, body []byte, pagePath string) string {
	if t := st.plain(firstH1(doc, body)); t != "" {
		return t
	}
	if t, ok := meta["title"].(string); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t)
	}
	if t := st.r.layoutTitle(pagePath, meta); t != "" {
		return t
	}
	base := path.Base(pagePath)
	return strings.TrimSuffix(base, path.Ext(base))
}

// layoutTitle is the value of the field the page's layout (resolved as
// Render does) names to title its pages; "" when the layout names none or the
// page does not have the field.
func (r *Renderer) layoutTitle(pagePath string, meta map[string]any) string {
	if r.layouts == nil {
		return ""
	}
	choice := layouts.Resolve(pagePath, meta, r.cfg.ForPage(meta).Layouts())
	l := r.layouts.Get(choice.Name)
	if l == nil || l.Manifest().TitleField == "" {
		return ""
	}
	return layouts.RenderTitle(l.Manifest().TitleField, func(f string) string {
		switch v := meta[f].(type) {
		case string:
			return v
		case int, int64, uint64, float64, bool:
			return fmt.Sprint(v)
		}
		return ""
	})
}

// versionNote is the page warning for a release page whose version is not a
// semantic version; "" for any other page.
func (r *Renderer) versionNote(pagePath string, meta map[string]any) string {
	if r.layouts == nil {
		return ""
	}
	if layouts.Resolve(pagePath, meta, r.cfg.ForPage(meta).Layouts()).Name != "release" || r.layouts.Get("release") == nil {
		return ""
	}
	if v, ok := meta["version"].(string); ok && (plugins.ValidSemVer(strings.TrimSpace(v)) || strings.EqualFold(strings.TrimSpace(v), "unreleased")) {
		return "" // Unreleased: the page of changes not released yet (zenmd release import)
	}
	return "version must be a semantic version such as 0.2.0"
}

// titleNote is the Problems note for a page that has both an h1 and a title:
// in its frontmatter; "" when it has not. A title: equal to the h1 gets the
// same note worded as a suggestion (the inspector reads the ending).
func titleNote(st *state, meta map[string]any, doc ast.Node, body []byte) string {
	t, ok := meta["title"].(string)
	if !ok || strings.TrimSpace(t) == "" {
		return ""
	}
	h1 := st.plain(firstH1(doc, body))
	if h1 == "" {
		return ""
	}
	if strings.TrimSpace(t) == h1 {
		return "title: is ignored because the page has an H1, and it says the same"
	}
	return fmt.Sprintf("title: is ignored because the page has an H1 (%q)", h1)
}

// PluginSet returns the plugins enabled for the page whose source (with its
// frontmatter) is src, and their effective options, as Render sees them.
func (r *Renderer) PluginSet(src []byte) *plugins.Set {
	src = lineFeeds(src)
	meta, _, _ := config.SplitFrontmatter(src)
	settings := r.cfg.ForPage(meta)
	set, _ := r.reg.Enabled(settings.Plugin, frontmatterPluginIDs(meta))
	return set
}

// Title returns the title Render would give the page without running any
// plugin hook (so indexing never starts an external program).
func (r *Renderer) Title(pagePath string, src []byte) string {
	src = lineFeeds(src)
	meta, body, _ := config.SplitFrontmatter(src)
	settings := r.cfg.ForPage(meta)
	set, _ := r.reg.Enabled(settings.Plugin, frontmatterPluginIDs(meta))
	st := &state{r: r, set: set, path: pagePath, used: map[string]bool{}, live: map[string]bool{}, nonce: newNonce(), titleOnly: true}
	body = st.replaceContainers(body)
	body = st.replaceInlines(body)
	doc := newMarkdown().Parser().Parse(text.NewReader(body))
	return pageTitle(st, meta, doc, body, pagePath)
}

// TitleOf is the title of the page at pagePath with source src by the same
// rule as Render and Title, for callers with no renderer (the glossary
// commands): the first h1, else the frontmatter title:, else the file name. It
// knows no layouts, so it does not take a layout's title: field; callers that
// have a renderer use Renderer.Title.
func TitleOf(pagePath string, src []byte) string {
	return New(nil, nil, nil).Title(pagePath, src)
}

// laidOut is the page after its layout.
type laidOut struct {
	html     string
	ref      LayoutRef
	assets   plugins.Assets
	template bool // a template drew part of the page
}

// applyLayout puts the page in the layout it chose (frontmatter, then the
// config's patterns, then the config's default, then the article). Problems
// become warnings and the page falls back to the article, which adds nothing.
func (r *Renderer) applyLayout(st *state, pagePath, title string, meta map[string]any, settings config.Settings, out string) laidOut {
	article := laidOut{html: out, ref: LayoutRef{Name: layouts.Default, Source: layouts.SourceBuiltin}}
	choice := layouts.Resolve(pagePath, meta, settings.Layouts())
	st.warnings = append(st.warnings, choice.Warnings...)
	var l *layouts.Layout
	if r.layouts != nil {
		l = r.layouts.Get(choice.Name)
	}
	switch {
	case l == nil && choice.Name == layouts.Default:
		return article
	case l == nil && r.layouts != nil && r.layouts.Problem(choice.Name) != "":
		st.warnings = append(st.warnings, fmt.Sprintf("layout %q is invalid: %s", choice.Name, r.layouts.Problem(choice.Name)))
		return article
	case l == nil && r.layouts != nil && r.layouts.Denied(choice.Name):
		st.warnings = append(st.warnings, fmt.Sprintf("layout %q is not allowed (Settings › Layouts)", choice.Name))
		return article
	case l == nil:
		st.warnings = append(st.warnings, fmt.Sprintf("unknown layout %q", choice.Name))
		return article
	case l.Changed():
		st.warnings = append(st.warnings, fmt.Sprintf("layout %q changed; allow it again (Settings › Layouts)", choice.Name))
		return article
	}
	if l.Manifest().ID == layouts.Default && !l.HasTemplate() && len(l.Manifest().CSS)+len(l.Manifest().JS) == 0 {
		return article
	}
	in := layouts.Input{
		Title: title, Path: pagePath, Content: out, Frontmatter: meta, Options: choice.Options, Site: r.site,
		Markdown: st.markdown,
		LayoutOf: func(p string, m map[string]any) string {
			return layouts.Resolve(p, m, r.cfg.ForPage(m).Layouts()).Name
		},
		Image: func(v string) (string, bool) {
			if lk := r.resolve(pagePath, v); lk.Kind == "asset" {
				return wsURL(lk.Path, lk.Version), true
			}
			if u, err := url.Parse(v); err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != "" {
				return v, true
			}
			return "", false
		},
	}
	if st.titleOnly {
		return article
	}
	var res layouts.Result
	err := guard(func() (e error) { res, e = l.Apply(in); return })
	if err != nil {
		st.warnings = append(st.warnings, fmt.Sprintf("layout %q: %v; using the article layout", choice.Name, err))
		return article
	}
	st.warnings = append(st.warnings, res.Warnings...)
	for _, id := range l.Manifest().Requires {
		st.used[id] = true // the layout relies on its styles (e.g. the specs badge)
	}
	ver := ""
	if r.layouts != nil {
		ver = r.layouts.AssetVersion()
	}
	return laidOut{html: res.HTML, ref: LayoutRef{Name: l.Manifest().ID, Source: l.Source()}, assets: l.URLs(ver), template: l.HasTemplate()}
}

// HTML renders markdown without plugins or a workspace: external links are
// kept, relative ones render as broken. Kept for callers that predate Renderer.
func HTML(src []byte) (string, error) {
	p, err := New(nil, nil, nil).Render("", src)
	return p.HTML, err
}

func frontmatterPluginIDs(meta map[string]any) []string {
	m, ok := meta["plugins"].(map[string]any)
	if !ok {
		return nil
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	return ids
}

// usedAssets keeps the styles of the plugins the page uses and the scripts of
// those it needs scripts of (live).
func usedAssets(all plugins.Assets, used, live map[string]bool) plugins.Assets {
	keep := func(urls []string, by map[string]bool) []string {
		var out []string
		for _, u := range urls {
			rest := strings.TrimPrefix(u, "/_plugins/")
			if id, _, ok := strings.Cut(rest, "/"); ok && by[id] {
				out = append(out, u)
			}
		}
		return out
	}
	return plugins.Assets{CSS: keep(all.CSS, used), JS: keep(all.JS, live)}
}

// guard runs f, turning a panic into an error.
func guard(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return f()
}

// firstH1 returns the text of the first top-level h1.
func firstH1(doc ast.Node, src []byte) string {
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		if h, ok := c.(*ast.Heading); ok && h.Level == 1 {
			return strings.TrimSpace(nodeText(h, src))
		}
	}
	return ""
}

func nodeText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			// Titles are plain text shown via textContent: resolve backslash
			// escapes and entities here instead of leaving \< or &lt; behind.
			v := c.Segment.Value(src)
			if !c.IsRaw() {
				v = util.UnescapePunctuations(v)
				v = util.ResolveNumericReferences(v)
				v = util.ResolveEntityNames(v)
			}
			b.Write(v)
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(c.Value)
		case *checkNode:
			// the title keeps the source characters, as for a task list
			b.WriteString(c.source)
		case *ast.AutoLink:
			b.Write(c.Label(src))
		case *ast.RawHTML:
			// Keep "<T>" in "List<T>" as literal text; the UI escapes it.
			for i := 0; i < c.Segments.Len(); i++ {
				seg := c.Segments.At(i)
				b.Write(seg.Value(src))
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
