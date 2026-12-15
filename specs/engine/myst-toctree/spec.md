# engine/myst-toctree

| | |
|---|---|
| Status | specified |
| Target version | 0.10.0 |
| Branch | `feature/engine-myst-toctree` |
| Wave | 86 |
| Depends on | plugins/myst-builtins (phase 5a, done: the `xref` built-in and its `toctree`), engine/dialects (done), engine/page-query (done) |
| Owns | `engine/plugins/plugins.go` (the `LinkHook` interface only), `engine/render/links.go` (new; `Renderer.Links` moves here from `render.go`, and `WithLinkPages`), `engine/render/render.go` (removing `Links` only), `engine/render/plugins.go` (the MyST-off note in `replaceContainers` only), `engine/session/toctree.go` (new: `filePages`), `builtins/plugins/xref/**`, `docs/public/zenmd/reference/plugins/xref.md`, `docs/public/zenmd/explanation/the-sidebar.md`, `examples/demo/plugins/xref.md` (+ the tests of all of these) |

## Purpose

The MyST `toctree` example from the MyST docs works the way it does in Sphinx and
Jupyter Book. It renders as a linked list of pages with their titles. Its entries
shape the sidebar: they sit under the page and follow the toctree's order. When
MyST is not turned on for the folder, the page says why the block shows as code,
so it no longer fails silently.

````
```{toctree}
My page name <page1>
page2
```
````

## Today (what already works)

- With `markdown: { dialects: [myst] }` in `.zenmd.yml`, ```` ```{toctree} ```` and `:::{toctree}` (and Zen's `:::toctree`) render through `xref` as a list of links. Titles come from `Context.PageTitle`; `Title <path>` overrides them. `:caption:`, `:name:`, `:class:` and `:hidden:` work.
- An entry that is not a page gives the warning `toctree: x is not a page of this folder` in Problems, `zenmd check` and `zenmd build`.
- Gaps: (a) without MyST on, the fence is a code block with no warning; (b) the entries are not links to the sidebar, so the pages land in **Other pages**; (c) `:glob:`, `:reversed:`, `:numbered:`, `:maxdepth:`, `self` and `/root` paths are not supported.

## Behaviour

1. **Sidebar.** A toctree's entries count as links of the page for the sidebar, in document order with the page's other links. A page listed in a toctree sits under that page, in the toctree's order, by the existing rules (docs/public/zenmd/explanation/the-sidebar.md). `zenmd tree`, the app's sidebar and the site's sidebar all show it.
2. **Hidden.** `:hidden:` still shows nothing in the page, but its entries still count for the sidebar. This is Sphinx's "structure only" toctree.
3. **The hook.** `Renderer.Links` asks each built-in plugin that implements `plugins.LinkHook`, for each of its blocks on the page (`:::` containers and the directives of the folder's dialects). The destinations it returns are resolved like markdown link destinations. Plugins that are not built-in, and disabled plugins, are never asked. A panic in the hook drops that block's links and nothing else.
4. **No MyST, a clear note.** The folder has no dialect on, and a page has a fence whose info string is `{name}`, where `name` is a block of a plugin enabled for the page. The page gets one warning per name: `` ```{toctree} is MyST syntax: turn on MyST with markdown: { dialects: [myst] } in .zenmd.yml, or write :::toctree ``. The fence still renders as code. Other `{…}` fences, such as `{python}`, give no warning.
5. **Root paths.** An entry that starts with `/` is from the folder's root, as in Sphinx. `..` may climb only to the root, and anything that leaves the folder is a warning, as today.
6. **self.** The entry `self` is a link to the page itself, with its title. It is not a sidebar link.
7. **glob.** With `:glob:`, an entry with `*`, `?` or `[` is a pattern relative to the page (or the root, with `/`). It is replaced by the matching pages in path order, without the page itself. An entry without a pattern stays a plain entry. A pattern that matches nothing gives the warning `toctree: x matches no page`. Without `:glob:` a pattern gives a warning, as today. Matches count for the sidebar too.
8. **reversed.** `:reversed:` reverses the list after glob expansion, in the page and in the sidebar.
9. **numbered.** `:numbered:` (with or without a depth) renders an ordered list (`<ol>`) instead of `<ul>`. Section numbers on headings and in the sidebar are out of scope.
10. **maxdepth.** By default and with `:maxdepth: 1` the list holds the entries' titles. With `:maxdepth: N` (N from 2 to 4; a higher number counts as 4) each entry also lists the entries of the toctrees in its own page, nested, down to N levels. These are read through `Context.ReadFile` and parsed by the same code. A page already in the chain is not listed again, so cycles stop. Hidden child toctrees are skipped unless `:includehidden:` is set. Headings of the entries are never listed; the page's own outline covers them. A value that is not a whole number gives a warning and counts as 1.
11. **titlesonly** is accepted and changes nothing, because entries already show titles only. **Unknown options** still warn as today.
12. **Broken entries** keep their warning (Problems, `zenmd check`, `zenmd build`) and are left out of the list and of the sidebar. The block with no entry left warns `toctree has no entries to list`, as today.

## Architecture

- `engine/plugins`: a new optional hook, `LinkHook`, beside `BlockHook`.
- `engine/render/links.go`: `Renderer.Links(pagePath, src)` keeps its result for markdown links and images. It also scans the page's blocks the way `replaceContainers` does (Zen `:::` containers, plus the dialects' spans when the folder has dialects). For each block owned by an enabled built-in plugin that implements `LinkHook`, it calls `BlockLinks` with a `Context` for the page: Path, Config, PageTitle, ReadFile and Pages (from `WithLinkPages`, or else the `WithPages` func). Warn and Markdown are nil. Each destination goes through `r.resolve`, and the results are merged into the markdown links by source offset. A block's own body is not walked for markdown links twice.
- `engine/render/plugins.go`: in `replaceContainers`, when `len(st.dialects) == 0`, it scans for fences whose info string is `{name}`, using the existing fence scanner. A name that `st.set` owns as a block gets the note from Behaviour 4 through `st.note`, once per name.
- `Context.Pages` is not set while the session builds its index, because `WithPages` is applied after it. So the session gives `Links` its own pages func built from the file list it is indexing: `filePages(files)` in `engine/session/toctree.go`, with paths only and titles "". The lead wires this up (Integration).
- `builtins/plugins/xref`: one parser for a toctree body, `parseToctree(ctx, b) []entry`, used by `RenderBlock`, `BlockLinks` and the maxdepth recursion. Each `entry` has a title, a destination and a kind: page, external or self. It handles title forms, `/`, `self`, glob and reversed. `BlockLinks` returns page entries only, and hidden toctrees included.

## Interfaces

```go
// engine/plugins/plugins.go
// LinkHook is implemented by a built-in plugin whose blocks link to pages
// without markdown links (xref's toctree). Renderer.Links calls it for each
// of the plugin's blocks on a page, in document order, to build the sidebar;
// the destinations are resolved like link destinations, relative to the
// page. The Context has Path, Config, PageTitle, ReadFile and Pages; Warn and
// Markdown are nil. It must not render or have side effects.
type LinkHook interface {
	BlockLinks(ctx Context, b Block) []string
}

// engine/render/links.go
func (r *Renderer) Links(pagePath string, src []byte) []workspace.Link // unchanged signature
// WithLinkPages returns a renderer whose Links gives LinkHooks this Pages func
// (the session's file list while it builds the index).
func (r *Renderer) WithLinkPages(pages func(glob string) []plugins.PageInfo) *Renderer

// engine/session/toctree.go
// filePages lists files (workspace paths, .md pages only) matching a glob, in
// path order, with empty titles and frontmatter; at most plugins.MaxPages.
func filePages(files []string) func(glob string) []plugins.PageInfo
```

The toctree syntax and options are the CLI surface: the page source is the input, so no new `zenmd` flag or config key is needed. `zenmd tree`, `zenmd check` and `zenmd build` show the effect.

## Tests

Written first and committed failing.

| # | Behaviour | Test |
|---|---|---|
| 1 | toctree entries become links in order; with the user's example, `zenmd tree` shows page1 and page2 under Home, titled | `engine/render/links_test.go: TestLinksToctree`; `engine/session/toctree_test.go: TestNavFollowsToctree` (index → page1 "Page One", page2 "Page Two", no Other pages) |
| 1 | the order is document order, mixed with markdown links | `TestLinksToctreeOrder` |
| 2 | a hidden toctree renders nothing and still gives links | `xref_test.go: TestToctreeHiddenLinks`; `TestLinksToctreeHidden` |
| 3 | only enabled built-ins are asked; a panic drops that block only; `:::toctree` works without a dialect | `links_test.go: TestLinksHookBuiltinOnly`, `TestLinksHookPanic`, `TestLinksZenContainer` |
| 4 | MyST off: ```` ```{toctree} ```` warns once and stays code; ```` ```{python} ```` does not warn; MyST on: no note | `engine/render/dialects_test.go: TestMystOffNote` |
| 5 | `/guide/start` is from the root; `/../x` warns | `xref_test.go: TestToctreeRootPath` |
| 6 | `self` links to the page and is not a sidebar link | `TestToctreeSelf` |
| 7 | glob expands in path order without the page itself; no match warns; pattern without `:glob:` warns | `TestToctreeGlob`, `TestToctreeGlobNoMatch`; `toctree_test.go: TestFilePages` |
| 8 | reversed | `TestToctreeReversed` |
| 9 | numbered gives `<ol>` | `TestToctreeNumbered` |
| 10 | maxdepth 2 nests child toctrees; a cycle stops; hidden child skipped unless includehidden; bad value warns | `TestToctreeMaxdepth`, `TestToctreeMaxdepthCycle`, `TestToctreeIncludeHidden`, `TestToctreeMaxdepthBad` |
| 11 | titlesonly gives no warning | `TestToctreeTitlesOnly` |
| 12 | a broken entry warns and is not in the page or the sidebar | `TestToctreeBroken`; `TestLinksToctreeBroken` |

Edge cases to cover: the user's exact example; CRLF bodies; a title containing `<` (`a <b> <page>`); entries with `.md` and without; a directive inside a `~~~` fence (not scanned); a toctree nested in another plugin's block (still found); 5000+ glob matches capped; a page that lists itself.

## UI

The rendered list keeps today's `xref` markup (`.zen-block.zx-toctree`, the plugin kit, docs/wiki/PLUGIN-UI.md). With `:numbered:` it is an `<ol>`, and nested levels are nested lists in the same block. The sidebar uses its existing pattern unchanged. The MyST-off note appears where every page warning appears: the reader's warnings strip and Problems. No new view.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A toctree entry or glob reaches outside the folder | `safePath` as today; `/` maps to the root; `ReadFile` and `Pages` already refuse paths outside the folder | `TestToctreeRootPath`, `TestToctreeGlob` (`../*`) |
| maxdepth recursion loops or reads too much | the visited set, depth capped at 4, at most 200 entries per toctree in all, ReadFile's 1 MB limit | `TestToctreeMaxdepthCycle`, `TestToctreeMaxdepthLimit` |
| `Links` (runs for every page while indexing) runs third-party code | built-in plugins only; the hook renders nothing; panics are recovered | `TestLinksHookBuiltinOnly`, `TestLinksHookPanic` |
| A title injects HTML | titles go through markdown escaping and the page sanitiser, as today | `TestToctreeTitleEscaped` |

## Notes

- **Out of scope:** turning MyST on automatically (the dialects spec keeps it opt-in; Behaviour 4 says how); Sphinx's "document not in any toctree" warning; section numbers from `:numbered:`; listing headings of entries; `{doc}` roles feeding the sidebar (the same hook could do it later); `root_doc` from `conf.py`.
- **Integration (done by the lead at merge):**
  - `engine/session/session.go`, where the index is built: before `index.BuildWithOptions`, set `s.r = s.r.WithLinkPages(filePages(files))` after the `render.New(…)` line, so glob entries count for the sidebar on the first build.
  - `docs/wiki/PLUGINS.md`: list `LinkHook` with the other hooks.
  - `specs/plugins/myst-builtins/spec.md`: change "it does not change the sidebar" to point at this spec.
- **App Store / sandbox:** none; it reads only the folder's own files, through the existing guarded readers.
- **Changelog:** `` - MyST `toctree` now shapes the sidebar: listed pages sit under the page in the toctree's order, `:hidden:` toctrees too; it also takes `:glob:`, `:reversed:`, `:numbered:`, `:maxdepth:`, `self` and paths from the folder's root, and a ```{toctree} in a folder without MyST says how to turn it on (engine/myst-toctree). ``

## Prompt

> Implement `specs/engine/myst-toctree/spec.md` following the rules in
> `specs/README.md`, in the worktree `../zen-worktrees/engine-myst-toctree` on
> branch `feature/engine-myst-toctree`. Edit only the spec's Owns paths. Write the
> tests in the Tests table first, see them fail for the right reason, commit
> "Add failing tests for engine/myst-toctree", then implement and commit
> "Implement engine/myst-toctree".
>
> Context: the `xref` built-in (`builtins/plugins/xref/xref.go`) already renders
> `toctree`. Refactor its body parsing into one `parseToctree` used by
> `RenderBlock`, the new `BlockLinks` (the `plugins.LinkHook` you add to
> `engine/plugins/plugins.go`) and the maxdepth recursion. `Renderer.Links` is
> in `engine/render/render.go`: move it to a new `engine/render/links.go` and
> extend it to ask LinkHooks, reusing the span scanning of `replaceContainers`
> / `replaceWithDialects` in `engine/render/plugins.go`. Look at `CheckPage` there
> for how a Context is made without rendering. The sidebar is built in
> `engine/session/session.go` from `s.r.Links`. Do not edit that file: write
> `filePages` in `engine/session/toctree.go`, and in your session test wire the
> renderer the way the Integration line says (the lead adds that line at
> merge). Plugin markup follows docs/wiki/PLUGIN-UI.md. Update the xref reference
> page, a paragraph in the-sidebar.md ("A toctree counts as links"), and the
> demo page.
>
> Rules: no new dependencies or downloads; never launch the app, run task
> install/package/release, start servers, push, or touch main. Another session
> is editing `kit/ui/src/selection`, `engine/agents` and `internal/cli/ask.go`;
> do not touch them. Checks: `go vet ./... && go test ./engine/... ./builtins/...
> ./internal/...`. Run the user's example through
> `go run ./cmd/zenmd tree <folder>` with `markdown: { dialects: [myst] }`.
> Done when every test in the table passes, the example shows page1 and page2
> under Home with their titles, and you report the test output and anything
> unverified.
