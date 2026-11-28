# ui/folder-search

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: a new command and a new sidebar view) |
| Branch | `feature/ui-folder-search` |
| Wave | 67 |
| Depends on | ui/navigation, ui/files-view (the sidebar's views), ui/find (the page's Find bar), core/workspace (the page scan) |
| Owns | `engine/search/` (new: `search.go`, `search_test.go`), `engine/session/search.go` (new) + `search_test.go`, `internal/cli/search.go` (new) + `search_test.go`, `apps/zenmark/search.go` (new) + `search_test.go`, `kit/ui/src/nav/search.ts` (new) + `search.test.ts`, `kit/ui/src/nav/index.ts` and `nav.test.ts` (the search view in the sidebar), `kit/ui/src/nav/nav.css`, the search button in the sidebar header in `kit/ui/src/shell/layout.ts` + `layout.test.ts`, this spec |

## Purpose

Find (⌘F) searches only the page on screen. Search finds text in every page of
the open folder:
- **In the app:** a magnifying glass in the sidebar header, or ⇧⌘F, turns the
  sidebar into a search box with its results grouped by page. A result opens
  its page at the match, with the page's Find bar showing it.
- **On the command line:** `zenmd search` prints the same results.

## Behaviour

### What is searched (engine)

1. **The pages:** the same pages the sidebar's page scan finds (`.md` and
   `.markdown`, with the same folder skip rule: dot folders, `node_modules`,
   `vendor`, the top-level `exports`).
   - The page's markdown text is searched, without its frontmatter.
   - Images, `.lini`, `.mmd` and other files are not searched.
2. **Matching:**
   - The query is plain text, never a pattern.
   - By default it ignores case, and it treats letters with and without
     accents alike, the way Find does (`café` finds `cafe`).
   - `case` makes it match case.
   - `word` matches whole words only.
   - An empty or blank query finds nothing.
   - A query is at most 200 characters.
3. **Results:**
   - Each match is a page path, a 1-based line and column, the line's text
     (cut to 200 characters around the match) and the match's span within
     it.
   - Pages are in the sidebar's order (Pages tree order, then Other pages);
     matches within a page are in line order.
   - Each page's result carries its title, the one the sidebar shows.
4. **Limits:**
   - At most `MaxSearchResults` (500) matches in total, and at most 50 per
     page.
   - Past either limit the result says so: `truncated` with the counts left
     out.
   - A page over 1 MB is skipped and counted in `skipped`.
   - A search is cancelled by the next one, and by its context.
5. **Hidden pages** (`nav.hidden`) are searched only with `hidden`. Their
   results are marked so the view can show it.

### The command (CLI first)

6. `zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]` prints
   one line per match:

   ```text
   guides/install.md:12:4: …the text of the line with the match…
   ```

   - It ends with a count line: `14 matches in 5 pages` and, when cut,
     `(more not shown: refine the search)`.
   - It exits 0 with matches, 1 with none, and 2 on a usage error, like
     `grep`.
   - `--json` prints the `SearchResult` value.
   - There are no config keys: search options are per search, not per folder.

### The sidebar view (app)

7. **The button.** A magnifying glass sits in the sidebar header, before
   Reload, as an icon button of the same `.zen-sidebar-btn` style, with the
   title "Search in Folder ⇧⌘F".
   - It is shown only with a folder open, not in a one-file window.
   - Edit › Search in Folder… (⇧⌘F) does the same (Integration: the menu).
8. **The view.** The button (or ⇧⌘F) replaces the sidebar's tree with the
   search view, under the header:
   - a search field (focused, with its text selected);
   - beneath it, three small toggles: **Aa** (match case), **ab** (whole
     word) and **Hidden pages**, in the Settings segment control's style
     (`aria-pressed` buttons);
   - the results.

   The Pages | Files switch is hidden while the search view is shown. Esc in
   the field, or the button again, closes the view and brings back the tree
   that was shown, with its scroll and focus.
9. **Live results.** Typing searches 200 ms after the last key.
   - A newer search cancels the older one.
   - The field keeps the last query per folder (`zen.search.query:<root>`),
     so ⇧⌘F later shows it again, selected.
10. **The results** reuse the sidebar tree's rows (`renderTree`):
    - each page is a group row (title, and its path as the row's tooltip),
      expanded, with the match count as the tree's badge;
    - each match is a row under it, showing the line with the match in bold
      (a `<mark>`, built with `textContent` and DOM nodes, never HTML);
    - ↑/↓, ←/→ and Home/End work as in the tree; Enter or a click opens the
      match;
    - a hidden page's group says "hidden" in its badge, as the Files view
      does.
11. **Opening a match:**
    - The app opens the page; if it is already open, it stays.
    - It opens the page's Find bar with the query, and selects that match:
      its occurrence on the page, counted from the line and column.
    - ⌘G and ⇧⌘G then step through the page's other matches, as usual.
    - The focus stays in the results, so ↓ and Enter open the next one; Esc
      in the results goes back to the field.
12. **States:**
    - **Empty field:** the muted line "Search the pages of this folder".
    - **Searching:** "Searching…", shown only after 300 ms.
    - **No matches:** "No matches".
    - **Cut short:** a last muted line, "More matches not shown: refine the
      search".
    - **Error:** the existing sidebar status line (`role="alert"`).

    The counts line ("14 matches in 5 pages") sits under the toggles and is
    `aria-live="polite"`.
13. **Staying current.** On `workspace:changed` (a save, the watcher, Reload),
    a shown search runs again and keeps the selected row when it still
    exists.
14. **Read-only builds:** the same. Search changes nothing.

## Architecture

- **`engine/search`** is pure and has no I/O:
  - `Match(text, query string, o Options) []Hit` folds case and accents
    (NFD, then the combining marks dropped, the same as Find's
    `findInText`) and checks word boundaries for `word`;
  - `Lines` maps byte offsets to line, column and the cut line text;
  - `StripFrontmatter` drops the frontmatter.

  It is tested on its own.
- **`engine/session/search.go`** is `Session.Search(ctx, q, o)`:
  - under the session lock it takes the page list in tree order (`s.tree`
    flattened, then Other pages) and the titles;
  - it releases the lock, then reads each page through `Workspace.Read`,
    checking `ctx` between pages;
  - it stops at the limits.

  It never renders a page and never runs a plugin.
- **`internal/cli/search.go`** follows `check.go`: a headless session, the
  flags, print, exit code.
- **`apps/zenmark/search.go`** is the binding
  `(z *Zen) Search(query string, o SearchOptions) (SearchResult, error)`. It
  cancels the previous in-flight search through a per-app context.
- **`kit/ui/src/nav/search.ts`:**
  - the view (field, toggles, results through `renderTree`);
  - the debounce and stale-answer guard (a request id);
  - the mapping from results to tree rows;
  - the `<mark>` row decoration.

  `nav/index.ts` holds a third sidebar state, `search`, next to `pages` and
  `files`.
- **Opening a match** calls `ctx.navigate(path)`, then the page feature's
  Find, through a new context call `ctx.findOnPage(query, nth, opts)`
  (Integration: `kit/ui/src/shell/types.ts`, wired in `kit/ui/src/page/index.ts`
  to `find.open(query)` and stepping `next()` to the nth match).

## Interfaces

```go
// engine/search
type Options struct{ Case, Word bool }
type Hit struct{ Start, End int } // byte offsets in the text
func Match(text, query string, o Options) []Hit
func StripFrontmatter(src []byte) (body []byte, offset int)

// engine/session
const MaxSearchResults = 500
type SearchOptions struct {
    Case   bool `json:"case"`
    Word   bool `json:"word"`
    Hidden bool `json:"hidden"`
}
type SearchMatch struct {
    Line, Col int    `json:"line"`, `json:"col"` // 1-based, in the page's file
    Text      string `json:"text"`              // the line, cut to 200 characters around the match
    From, To  int    `json:"from"`, `json:"to"` // the match within Text (UTF-16 units, for the frontend)
    Nth       int    `json:"nth"`               // its occurrence on the page, from 0, for the Find bar
}
type SearchPage struct {
    Path, Title string        `json:"path"`, `json:"title"`
    Hidden      bool          `json:"hidden,omitempty"`
    Matches     []SearchMatch `json:"matches"`
}
type SearchResult struct {
    Pages     []SearchPage `json:"pages"`
    Total     int          `json:"total"`     // matches returned
    Truncated bool         `json:"truncated"` // more were found than returned
    Skipped   int          `json:"skipped"`   // pages over 1 MB
}
func (s *Session) Search(ctx context.Context, query string, o SearchOptions) (SearchResult, error)

// apps/zenmark
func (z *Zen) Search(query string, o session.SearchOptions) (session.SearchResult, error)
```

```text
zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]
```

```ts
// kit/ui/src/host.ts (Integration): Api gains
search?(query: string, o: { case: boolean; word: boolean; hidden: boolean }): Promise<SearchResult>;
// kit/ui/src/shell/types.ts (Integration): Ctx gains
findOnPage?(query: string, nth: number, o: { case: boolean; word: boolean }): void;
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | pages only, same skip rule, frontmatter left out | `engine/session/search_test.go: TestSearchPagesOnly`, `TestSearchSkipsFrontmatter` |
| 2 | plain text, case and accent folding, `case`, `word`, empty, 200 characters | `engine/search/search_test.go: TestMatchFolding`, `TestMatchCase`, `TestMatchWord`, `TestMatchLiteral` (`.*` is text), `TestMatchEmpty` |
| 3 | line, column, cut line, span; tree order; titles | `TestSearchOrderAndTitles`, `engine/search: TestLines`, `TestCutLine` (UTF-8, a match near both ends) |
| 4 | 500 total, 50 per page, `truncated`, a 1 MB page skipped, cancel | `TestSearchLimits`, `TestSearchSkipsLarge`, `TestSearchCancel` |
| 5 | hidden pages only with `hidden`, marked | `TestSearchHidden` |
| 6 | the CLI lines, count line, exit 0/1/2, `--json` | `internal/cli/search_test.go: TestSearchText`, `TestSearchNone`, `TestSearchUsage`, `TestSearchJSON` |
| 7 | the header button, only with a folder | `kit/ui/src/shell/layout.test.ts: search button`, `nav.test.ts: no search in one-file mode` |
| 8 | the view replaces the tree, toggles, Esc brings the tree back | `kit/ui/src/nav/search.test.ts: opens and closes`, `toggles`, `restores the tree` |
| 9 | 200 ms debounce, stale answers dropped, last query per folder | `debounce`, `a newer search wins`, `query remembered per folder` |
| 10 | rows through `renderTree`, counts, `<mark>` as text, keys | `rows and counts`, `the match is marked, never HTML`, `keys` |
| 11 | Enter opens the page and asks Find for the nth match; focus stays | `opens a match` (with a fake `findOnPage`) |
| 12 | empty, searching, none, cut, error states | `states` |
| 13 | rerun on `workspace:changed` | `stays current` |
| — | the binding | `apps/zenmark/search_test.go: TestSearchBinding` |

Edge cases to cover:
- a match spanning a line break, which is not found: matches are per line;
- CRLF files;
- a query with `<script>`;
- non-ASCII text (`É` and `é`);
- a 5,000-page folder within a second (a benchmark, not a pass/fail limit);
- a page renamed while searching;
- the same match twice on one line.

## UI

**UI consistency:**
- The search view is a third state of the sidebar, beside Pages and Files,
  under the same header.
- Results use the tree's rows, badges, keys and focus (`renderTree`).
- The toggles use the Settings segment control's look; the button is the
  header's `.zen-sidebar-btn`.
- The states use the left column's muted empty text, and errors the
  sidebar status line.
- Opening a match reuses the page's Find bar.

There is no new control style. Tokens only. No animation.

**Keyboard:**
- ⇧⌘F opens the view, or focuses its field.
- In the field: ↓ goes to the first result and Esc closes the view.
- In the results: the tree's keys, Enter opens, and Esc goes back to the
  field.

**Accessibility:**
- The field is labelled "Search in folder".
- The results are a `tree` labelled "Search results".
- The count is `aria-live="polite"`.
- The marked text is plain text inside a `<mark>`.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A search reads files outside the folder | Only the page scan's list is read, through `Workspace.Read`, which keeps reads inside the root | `TestSearchPagesOnly` |
| A huge folder or a pathological query stalls the app | The 500 and 50 caps, the 1 MB page limit, cancel on the next search, no patterns (plain text only, so no catastrophic backtracking) | `TestSearchLimits`, `TestSearchCancel`, `TestMatchLiteral` |
| Page text injects markup in the results | Rows are built with `textContent` and a `<mark>` element, never `innerHTML` | `the match is marked, never HTML` |
| Searching leaks text into logs | The query and lines are never logged; only counts and timings at debug level | review |

## Notes

- **Out of scope:**
  - regular expressions;
  - replace across the folder;
  - searching the rendered text (with plugin output) or other file types;
  - a search index;
  - searching built sites (a later spec could ship a small index with
    `zenmd export site`).
- **Integration (done by the lead at merge):**
  - `internal/cli/cli.go`: the `search` case next to `check`, and the help
    text.
  - `kit/ui/src/host.ts` and the app's `api/{index,fake,wails}.ts`: `search`.
    The fake searches its sample sources.
  - `kit/ui/src/shell/types.ts`: `findOnPage`, wired in
    `kit/ui/src/page/index.ts` to the page's Find.
  - `apps/zenmark/menu.go`: Edit › Search in Folder… (⇧⌘F), with its event,
    enabled with a folder open (the menu-state rules).
  - Regenerate the Wails bindings.
  - `docs/wiki/UI.md` "Sidebar": one sentence on the search view.
  - `docs/public/zenmd/reference/cli.md`: `zenmd search`.
- **App Store / sandbox:** none. It reads the folder already open.
- **Changelog (Added):** Search in the folder: a magnifying glass in the
  sidebar header (⇧⌘F) finds text in every page, with results grouped by
  page; a result opens the page at the match in its Find bar. `zenmd search`
  prints the same results (ui/folder-search).

## Prompt

> Implement `specs/ui/folder-search/spec.md` following the rules in
> `specs/README.md`. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/ui-folder-search` on branch
> `feature/ui-folder-search`, and only in the paths under *Owns*.
>
> **Context:**
> - The page scan and `Workspace.Read` are in `engine/workspace/workspace.go`.
> - The tree and titles a session holds are in `engine/session` (see
>   `files.go` from ui/files-view for walking `s.tree`).
> - Find's text matching (`findInText`, case and accent folding) is in
>   `kit/ui/src/find/index.ts`; match it in Go.
> - The sidebar's views (Pages, Files) are in `kit/ui/src/nav/index.ts` with
>   `renderTree` in `tree.ts`.
> - The header is in `kit/ui/src/shell/layout.ts` (`zen-sidebar-btn`).
> - The CLI command follows `internal/cli/check.go`; its dispatch line in
>   `cli.go` is Integration.
>
> **Rules:**
> - tests first, committed failing;
> - no new dependencies or downloads (`GOPROXY=off`);
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` passes;
> - `cd apps/zenmark/frontend && npx tsc --noEmit && npx vitest run` passes;
> - your report lists the Integration lines and anything unverified (how the
>   view looks in the app, ⇧⌘F through the real menu).
