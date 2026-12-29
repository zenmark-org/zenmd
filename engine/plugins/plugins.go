// Package plugins defines the zen plugin API (version 1), the registry that
// holds plugins and the parser for the directive syntax. It only defines
// types and lookups; core/render drives the hooks. See docs/wiki/PLUGINS.md.
package plugins

import (
	"context"
	"errors"
	"html"
	"io/fs"
)

// APIVersion is the plugin API version a manifest must declare.
const APIVersion = 1

// Manifest describes a plugin.
type Manifest struct {
	ID          string            // "diagram"; [a-z][a-z0-9-]*
	Version     string            // SemVer of the plugin
	APIVersion  int               // must equal APIVersion
	Description string            //
	Default     bool              // enabled when no config mentions it
	Blocks      []string          // block names it owns: "mermaid", "diagram"
	Inlines     []string          // inline names it owns
	Allow       []AllowRule       // extra sanitiser rules: element + attributes
	Config      map[string]Option // option name -> type, default, description
	Help        Help              // summary and snippets for Settings › Plugins
	Category    string            // one of Categories' ids; "" is "other"
}

// Option describes one plugin option. Type is "string", "bool", "int", "map"
// (string to string, a map[string]string) or "list" (strings, a []string).
// Scope is "" (config, folder and page may set it) or "user": only the global
// config.yml may set it; the same option in .zenmd.yml or frontmatter is
// ignored with a warning.
type Option struct {
	Type        string
	Default     any
	Description string
	Scope       string
}

// ScopeUser marks an option only the user's global config may set.
const ScopeUser = "user"

// MaxStreamOutput is the most bytes one stream may deliver; past it the
// stream is cut and ends with ErrOutputLimit.
const MaxStreamOutput = 4 << 20

// ErrOutputLimit ends a stream that produced more than MaxStreamOutput.
var ErrOutputLimit = errors.New("output limit")

// AllowRule is an extra sanitiser rule: an element and its allowed attributes.
type AllowRule struct {
	Element string
	Attrs   []string
}

// Assets lists CSS and JS files. In AssetProvider.Entry the entries are paths
// inside the plugin's fs.FS; in Set.Assets they are URLs.
type Assets struct{ CSS, JS []string }

// hasHook is implemented by plugins that declare which hooks they really
// provide (external plugins). A plugin without it provides every hook whose
// method it has.
type hasHook interface{ HasHook(name string) bool }

func declares(p Plugin, hook string) bool {
	if h, ok := p.(hasHook); ok {
		return h.HasHook(hook)
	}
	return true
}

// BlockHookOf returns p's block hook when it has one and declares it.
func BlockHookOf(p Plugin) (BlockHook, bool) {
	h, ok := p.(BlockHook)
	return h, ok && declares(p, "block")
}

// InlineHookOf returns p's inline hook when it has one and declares it.
func InlineHookOf(p Plugin) (InlineHook, bool) {
	h, ok := p.(InlineHook)
	return h, ok && declares(p, "inline")
}

// SourceHookOf returns p's source hook when it has one and declares it.
func SourceHookOf(p Plugin) (SourceHook, bool) {
	h, ok := p.(SourceHook)
	return h, ok && declares(p, "source")
}

// HTMLHookOf returns p's html hook when it has one and declares it.
func HTMLHookOf(p Plugin) (HTMLHook, bool) {
	h, ok := p.(HTMLHook)
	return h, ok && declares(p, "html")
}

// ActionHookOf returns p's action hook when it has one and declares it.
func ActionHookOf(p Plugin) (ActionHook, bool) {
	h, ok := p.(ActionHook)
	return h, ok && declares(p, "action")
}

// StreamHookOf returns p's stream hook when it has one and declares it.
func StreamHookOf(p Plugin) (StreamHook, bool) {
	h, ok := p.(StreamHook)
	return h, ok && declares(p, "stream")
}

// ValidName reports whether s is a valid plugin, block, inline or layout name.
func ValidName(s string) bool { return nameRE.MatchString(s) }

// ValidSemVer reports whether s is a valid SemVer version.
func ValidSemVer(s string) bool { return semverRE.MatchString(s) }

// Plugin is the only interface every plugin implements; hooks are optional.
type Plugin interface{ Manifest() Manifest }

// Context is what a hook learns about the page being rendered.
type Context struct {
	Path   string         // workspace-relative path of the page
	Config map[string]any // this plugin's effective options for this page
	// DataDir is the plugin's writable folder (the same place as an external
	// plugin's ZEN_DATA_DIR) and Workspace the open folder's root. Both are
	// set for actions and streams, "" when there is no folder or settings dir.
	// Workspace is also set for block and inline hooks while a page renders
	// (the renderer's resolver supplies it, "" when it has no root); DataDir
	// is not.
	DataDir   string
	Workspace string
	// Warn adds one warning to the page being rendered, shown with the
	// page's other warnings (Problems, and the warning lines of a build)
	// under the plugin's id. At most 20 per plugin per page; each message is
	// cut to 200 characters, control characters are dropped and a message
	// already given is dropped. It is set for block and inline hooks while
	// a page renders, and nil where there is no page.
	Warn func(msg string)
	// Markdown renders markdown through the page's own pipeline (nested
	// plugins included, with a depth limit) and returns HTML that is
	// sanitised with the rest of the page. It is nil where there is no page
	// pipeline to call.
	Markdown func(src string) (string, error)
	// PageTitle gives the title of a page of the open folder: its first H1,
	// else its frontmatter title:, else its file name. path is relative to
	// the page being rendered, the way a link is, and may omit the .md. ok is
	// false when the page is not in the folder (it is missing, or the path
	// leaves the folder). It is set for block and inline hooks while a page
	// renders and is nil when there is no folder.
	PageTitle func(path string) (title string, ok bool)
	// ReadFile reads a text file of the open folder for the page being
	// rendered: a path that starts with "/" is from the folder's root, any
	// other is from the page's folder, and ".." may climb only to the root. It
	// refuses a path that leaves the folder, a symlink whose target is outside
	// it, anything that is not a regular file, a file over 1 MB (MaxReadFile)
	// and a file with a NUL byte. Its messages name the path as the page wrote
	// it. It is set for block and inline hooks while a page renders and is nil
	// without a folder.
	ReadFile func(path string) ([]byte, error)
	// Pages lists the pages of the open folder whose workspace path matches
	// glob ("*" and "?" within a folder, "**" across folders, "" for every
	// page), in path order, each with its title (the rule of PageTitle) and a
	// fresh copy of its frontmatter. Hidden pages are included and the list
	// stops at MaxPages. It reads what the session's index already holds and
	// runs no plugin. A glob that is not valid (see ValidGlob) gives nil and a
	// page warning. It is set for the block, inline and CheckPage hooks of
	// built-in plugins only (see IsBuiltin), and is nil for every other
	// plugin and where there is no folder.
	Pages func(glob string) []PageInfo
	// Output says what the page is rendered for: "site" while zenmd export
	// site (or the app's Export › Website) renders a page, "print" while print
	// or PDF does, and "" in the app's reading view and in zenmd check. It is
	// set for block and inline hooks.
	Output string
	// Export holds the export options that apply to this render, by key
	// without the "export." prefix ("lini": "static", "scheme": "dark", "drafts":
	// "true" when the export includes pages and blocks marked as drafts, "portable":
	// "true" for a website that opens from disk). It is
	// nil when Output is "". It is a copy made for each hook call: a plugin may
	// read it and must not rely on changes to it.
	Export map[string]string
	// Checks says which of the page checks are on (config check:): "spelling", "structure", "links" and
	// "lini". A plugin that finds problems for Problems and zenmd check (the lini tool's errors) keeps quiet
	// when its own is off. It is nil where the page has no config: every check counts as on.
	Checks map[string]bool
	// Frontmatter is the page's own frontmatter, a copy whose keys the hook may change. It is set for the
	// block and inline hooks of built-in plugins only, and nil for every other plugin and without frontmatter.
	Frontmatter map[string]any
	// ReadOnly says the app cannot write to the open folder (a build without the editor): an
	// action hook must not change files under Workspace, and a block hook draws no buttons that
	// would. It is set for block, inline and action hooks.
	ReadOnly bool
}

// PageInfo is one page of the open folder as Context.Pages gives it.
type PageInfo struct {
	Path, Title string
	Frontmatter map[string]any // a copy; changing it changes nothing
}

// Problem is something a PageCheckHook found about a page. Line is 1-based
// and 0 is the page as a whole; Severity is "error", "warning" or
// "suggestion" (any other value counts as a warning).
type Problem struct {
	Line     int
	Severity string
	Message  string
}

// PageCheckHook is implemented by a built-in plugin that reports problems
// about a page as a whole (such as one spec's paths clashing with another's).
// It runs once per page in zenmd check and wherever the session computes the
// page's structure problems, only when the plugin is enabled for the page, and
// is not called when check.structure is off. src is the whole file, with its
// frontmatter. The Context has Path, Config, Pages, PageTitle and ReadFile.
type PageCheckHook interface {
	CheckPage(ctx Context, frontmatter map[string]any, src []byte) []Problem
}

// ScriptFree is implemented by a plugin that can tell, from the HTML one of
// its block or inline hooks returned, that the page needs none of the plugin's
// scripts for it (a figure drawn already). When every use of the plugin on a
// page says so, the page lists the plugin's stylesheets only.
type ScriptFree interface {
	ScriptFree(html string) bool
}

// Block is a named fenced or container block handed to a BlockHook.
type Block struct {
	Name, Body string
	Attrs      map[string]string
	Fenced     bool
}

// Inline is a named inline directive handed to an InlineHook.
type Inline struct {
	Name, Text string
	Attrs      map[string]string
}

// SourceHook rewrites markdown before parsing.
type SourceHook interface {
	Source(ctx Context, src []byte) ([]byte, error)
}

// BlockHook renders a named fenced or container block.
type BlockHook interface {
	RenderBlock(ctx Context, b Block) (string, error)
}

// InlineHook renders a named inline directive.
type InlineHook interface {
	RenderInline(ctx Context, i Inline) (string, error)
}

// LinkHook is implemented by a built-in plugin whose blocks link to pages
// without markdown links (xref's toctree). Renderer.Links calls it for each
// of the plugin's blocks on a page, in document order, to build the sidebar;
// the destinations are resolved like link destinations, relative to the
// page. The Context has Path, Config, PageTitle, ReadFile and Pages; Warn and
// Markdown are nil. It must not render or have side effects.
type LinkHook interface {
	BlockLinks(ctx Context, b Block) []string
}

// HTMLHook rewrites the final HTML before sanitising.
type HTMLHook interface {
	HTML(ctx Context, html string) (string, error)
}

// ActionHook answers a request from the plugin's frontend (ctx.invoke):
// JSON in, JSON out. A nil answer is "null".
type ActionHook interface {
	Action(ctx Context, payload []byte) ([]byte, error)
}

// StreamHook produces output over time for the plugin's frontend (ctx.stream).
// It calls emit for each chunk, in order, from the calling goroutine, and
// returns when done. It must return soon after c is cancelled (the error is
// then ignored) and must not call emit after it returned. More than
// MaxStreamOutput bytes in total are dropped and end the stream.
type StreamHook interface {
	Stream(c context.Context, ctx Context, payload []byte, emit func(chunk []byte)) error
}

// AssetProvider ships CSS/JS files served at /_plugins/<id>/<file>.
type AssetProvider interface {
	Assets() fs.FS
	Entry() Assets
}

// AssetVersioner is implemented by plugins whose asset URLs carry their own
// version (?v=<AssetVersion>): external plugins use the first 12 hex digits
// of their approved hash, so a changed plugin loads under a new URL. Plugins
// without it use the registry's version (SetAssetVersion, the app version
// for built-ins).
type AssetVersioner interface{ AssetVersion() string }

// ErrorBox returns the HTML shown in place of a block whose hook failed. The
// plugin id and the message are HTML-escaped.
func ErrorBox(pluginID string, err error) string {
	msg := "unknown error"
	if err != nil {
		msg = err.Error()
	}
	return `<div class="zen-plugin-error"><strong>` + html.EscapeString(pluginID) +
		`</strong>: ` + html.EscapeString(msg) + `</div>`
}
