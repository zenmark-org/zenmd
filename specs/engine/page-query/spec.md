# engine/page-query

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 |
| Branch | `feature/engine-page-query` |
| Wave | 79 |
| Depends on | core/plugins, engine/session, ui/check-settings |
| Owns | `engine/plugins/{plugins.go,pages.go,pages_test.go}`, `engine/render/{plugins.go,pagequery_test.go}` (and two `Renderer` fields in `render.go`), `engine/session/slugs.go` (`slugResolver.Read`, which makes `Context.PageTitle` work in sessions), `engine/session/{pagecheck.go,pagecheck_test.go}`, the call into it from `engine/session/structure.go`, the re-render hook in `engine/session/session.go`, `internal/cli/{check.go,check_test.go}` |

## Purpose

This is groundwork for the spec book (plugins/specs). It lets a built-in plugin
read the folder's other pages and their frontmatter (`Context.Pages`), for
example to draw a status board of every spec. It also lets a built-in report
problems about a page as a whole (`PageCheckHook`), for example a spec whose
paths clash with another spec's. Those problems show in Problems and in
`zenmd check`.

## Behaviour

1. **`Context.Pages(glob)`** returns the pages of the open folder whose
   workspace path matches `glob`. In the glob, `*` and `?` match within one
   folder, `**` matches across folders, and `""` matches every page.
   - The pages come in path order, each with `Path`, `Title` and a fresh copy
     of `Frontmatter`.
   - `Title` follows the same rule as `PageTitle`.
   - Hidden pages (`nav.hidden`) are included.
2. **Limits.** The list stops at 5000 pages (`plugins.MaxPages`). A glob that
   is not valid, or longer than 200 characters, returns nil, and the plugin
   gets a warning on the page.
3. **No new reads.** `Pages` uses the frontmatter the session already parsed
   for the index (`metas` in `reindexLocked`) and the index titles. It never
   reads or renders a page. Without a folder (`render.HTML`, a lone file) it
   is nil.
4. **Built-ins only.** `Pages` is set for built-in Go plugins only: block,
   inline and `CheckPage` hooks while a page renders or is checked. It is nil
   for external, script and folder plugins, and is not part of their protocol.
5. **`PageCheckHook`.** A built-in plugin that implements
   `CheckPage(ctx, frontmatter, src) []Problem` is called once per page:
   - in `zenmd check`, for every page;
   - and wherever the session computes a page's structure problems (Problems ›
     Structure), for that page.

   It is called only when the plugin is enabled for that page, and its
   `Context` has `Path`, `Config`, `Pages`, `PageTitle` and `ReadFile`.
6. **How problems show.** They appear with the structure problems as
   `plugin "<id>": <message>`, with their `Line` (0 means the page as a
   whole) and `Severity` (`error`, `warning`, or `suggestion`; any other
   value counts as `warning`).
   - At most 50 problems per plugin per page; each message is cut to 200
     characters and loses its control characters.
   - With `check.structure: false` (or `zenmd check --no-structure`) the hook
     is not called.
7. **Errors count.** `zenmd check` exits with 1 when a `CheckPage` error is
   found, as for structure errors. The JSON output carries the problems with
   `"check": "structure"` and `"plugin": "<id>"`.
8. **A panic is contained.** It becomes one error problem
   `plugin "<id>": check failed`, and the other plugins and pages still run.
9. **Pages stay current.** The session remembers which pages called `Pages`
   while rendering. When any page's frontmatter changes, or a page is added or
   removed, those pages are re-rendered. The open page updates in the app the
   way it does when its own file changes, and their cached problems are
   recomputed. Other pages are not re-rendered for this.
10. **Exports.** `zenmd export site` and print render with `Pages` set, so a
    board in an exported site is complete.

## Architecture

- **`engine/plugins`.** Adds `PageInfo`, `Problem`, `PageCheckHook`,
  `MaxPages` and the `Pages` field on `Context`, plus `MatchGlob(glob, path)`
  (`pages.go`), which the session and tests share.
- **`engine/render`.** The renderer has a resolver that already gives
  `PageTitle` and `ReadFile`. It gains `pages func(glob string) []PageInfo`,
  which the session sets. It fills `Context.Pages` only when the plugin is a
  built-in (`plugins.Registry` already knows a built-in from an external
  plugin), and marks that the page used it.
- **`engine/session/pagecheck.go`.** Builds the `Pages` view from the index
  and `metas`. Runs `CheckPage` for one page (structure problems) and for all
  pages (`zenmd check`). Tracks the pages that used `Pages` for behaviour 9.
- **`internal/cli/check.go`.** Prints the plugin problems in the structure
  section, and adds them to the JSON output and the exit code.

## Interfaces

```go
// engine/plugins
type PageInfo struct {
	Path, Title string
	Frontmatter map[string]any // a copy; changing it changes nothing
}
type Problem struct {
	Line     int    // 1-based; 0 is the page as a whole
	Severity string // error, warning, suggestion
	Message  string
}
type PageCheckHook interface {
	CheckPage(ctx Context, frontmatter map[string]any, src []byte) []Problem
}
const MaxPages = 5000
func MatchGlob(glob, path string) bool

// Context gains:
//   Pages func(glob string) []PageInfo // built-ins only; nil without a folder
```

The contract is written in docs/wiki/PLUGINS.md (Context, the `Context.Pages` and `PageCheckHook` paragraphs).

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Glob matching (`*`, `?`, `**`, `""`), path order, titles, frontmatter copies, hidden pages included | `engine/plugins/pages_test.go: TestMatchGlob`; `engine/session/pagecheck_test.go: TestPagesList` |
| 2 | The 5000-page cap; a bad or over-long glob gives nil and a warning | `pagecheck_test.go: TestPagesLimits` |
| 3 | No page is read or rendered by `Pages` (a counting workspace) | `pagecheck_test.go: TestPagesReadsNothing` |
| 4 | An external and a script plugin get nil `Pages`; a built-in gets it | `engine/render/pagequery_test.go: TestPagesBuiltinOnly` |
| 5 | `CheckPage` runs per page, only when the plugin is enabled, with the documented `Context` | `pagecheck_test.go: TestCheckPageRuns` |
| 6 | Problems appear with the structure problems: prefix, lines, severities, the 50 cap, cutting, `check.structure: false` | `pagecheck_test.go: TestCheckPageProblems` |
| 7 | `zenmd check` prints them, exits with 1 on an error, and puts them in the JSON | `internal/cli/check_test.go: TestCheckPluginProblems` |
| 8 | A panicking `CheckPage` becomes one error and the rest still run | `pagecheck_test.go: TestCheckPagePanic` |
| 9 | A page that used `Pages` re-renders when another page's frontmatter changes, or a page is added or removed; a page that didn't is untouched | `pagecheck_test.go: TestPagesRerender` |
| 10 | An exported site's block sees every page | `pagecheck_test.go: TestPagesInExport` |

Edge cases to cover:
- frontmatter that does not parse, which gives an empty map;
- case-only path differences;
- a glob starting with `/`, which is stripped;
- `..` in a glob, which matches nothing.

## UI

None. Problems shows the new problems in its existing Structure list, in the
same row style.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A third-party plugin learns about every page of the folder | `Pages` is given to built-ins only | 4 |
| A plugin changes another page's data through the shared maps | Every call gets fresh copies of the frontmatter | 1 (mutate, then call again) |
| A slow glob, or a huge folder | Globs are limited to 200 characters and matched segment by segment in linear time; the list is capped | 2 |
| A crash in a check stops the check run | Panics are recovered per plugin and per page | 8 |

## Notes

- **Out of scope:**
  - `Pages` for external plugins;
  - a query language beyond globs;
  - problems from plugins outside the structure check.
- **Integration (done by the lead at merge):** none. The PLUGINS.md contract
  was written with this spec.
- **App Store / sandbox:** none.
- **Changelog:** Added: built-in plugins can list the folder's pages with their frontmatter and report problems about a page in Problems and `zenmd check` (engine/page-query).

## Prompt

> Implement `specs/engine/page-query/spec.md` following the rules in
> `specs/README.md`. Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/engine-page-query` on branch
> `feature/engine-page-query`, and only on the paths in Owns.
>
> **Context:**
> - The contract is in docs/wiki/PLUGINS.md: the `Context` struct and the
>   `Context.Pages` and `PageCheckHook` paragraphs.
> - `engine/session/session.go` `reindexLocked` already parses every page's
>   frontmatter (`metas`) and builds the index.
> - `engine/render/plugins.go` fills `Context.PageTitle` and `ReadFile`;
>   follow the same pattern for `Pages`.
> - Structure problems are computed in `engine/session/structure.go`.
>   `zenmd check` lives in `internal/cli/check.go`.
>
> **Rules:**
> - Tests first, committed failing, then the implementation.
> - No new dependencies or downloads.
> - Never launch the app, never run `task install`, `task package` or
>   `task release`, start no servers, don't push, and don't touch `main`.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout before running the Go tests.
>
> **Done when:** every test in the table passes, `go vet ./... && go test ./...`
> is green, and the linux/arm64 `CGO_ENABLED=0` build of `./cmd/zenmd` builds.
>
> **Report:** the files changed, the test output, and anything you could not
> verify.
