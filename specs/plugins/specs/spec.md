# plugins/specs

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 |
| Branch | `feature/plugins-specs` |
| Wave | 80 |
| Depends on | engine/page-query |
| Owns | `builtins/plugins/specs/**` (new) |

## Purpose

The `specs` built-in is the working part of the spec book. A `:::spec-board`
block shows every spec of the folder by status or by wave, read from their
frontmatter, so nobody keeps a status table by hand. Checks catch the
mistakes that break parallel work: two specs in one wave that own the same
paths, a dependency that is missing or not finished first, a cycle, and test
files the spec promises but that don't exist.

## Behaviour

### What a spec is

1. **Spec pages.** A spec is a page at `<root>/**/spec.md`. `root` is the
   plugin option `root` (default `specs`), a workspace folder.
   - Pages under `<root>/_template/` are not specs.
   - A spec's **id** is its folder relative to `root`, so
     `specs/engine/nav-folders/spec.md` has the id `engine/nav-folders`.
2. **Frontmatter.** The plugin reads these keys. The `spec` layout (behaviour
   in plugins/spec-layout) declares their types:

   ```yaml
   status: specified          # draft | specified | in-progress | done
   wave: 3                    # integer; specs of one wave are built at the same time
   depends-on: [engine/session]
   owns: ["engine/index/**", "docs/public/zenmd/reference/cli.md"]
   target: 0.9.0
   branch: feature/engine-nav-folders
   ```

   A missing `status` counts as `draft`. A missing `wave` means "no wave":
   such a spec is not compared for overlaps.

### The board

3. **`:::spec-board`** (attributes `by=status|wave`, default `status`, and
   `root`, which overrides the option) lists the specs. It uses
   `Context.Pages("<root>/**/spec.md")`.
4. **`by=status`** shows four columns in the order draft, specified, in
   progress, done.
   - Each column has a heading with its count, then one card per spec. A card
     shows the title as a link to the spec, the id, and the wave and target.
   - Inside a column, cards are ordered by wave, then id.
   - A spec with an unknown status goes in a fifth column, "Other", and the
     board's page gets a warning naming it.
5. **`by=wave`** shows one section per wave, in ascending order, with "No
   wave" last. Each section is a table: spec (link), status, depends on,
   target.
6. **No script needed.** The board is plain HTML and CSS: it works in
   exported sites with scripts off, and it prints. The columns wrap into
   one column on narrow widths and in print.
7. **Empty.** With no specs, the board shows "No specs under `<root>/`" in
   the muted text style.

### The checks (`CheckPage`, on spec pages only)

8. **Unknown dependency.** Each `depends-on` id that names no spec is an
   error: `depends on "x/y", which is not a spec under specs/`.
9. **Dependency in the wrong wave.** A dependency in the same wave or a later
   one, unless it is `done`, is a warning: `depends on "x/y" (wave 4), which
   is not in an earlier wave`.
10. **Cycle.** A cycle in `depends-on` (`a → b → a`) is an error on every spec
    in it, naming the cycle.
11. **Owns overlap.** Two specs in the same wave that are both not `done`,
    whose `owns` entries overlap, give an error on each, naming the other spec
    and both entries. Two entries **overlap** when:
    - one entry's literal part (up to its first `*`, `?`, `[` or `{`) names
      the same path as the other's literal part; or
    - one literal part is a folder prefix of the other's (`engine/index/**`
      and `engine/index/meta.go`).

    Paths are compared case-sensitively, with `/` separators and no trailing
    `/`.
12. **Missing test files.** In a spec whose status is `in-progress` or
    `done`, every path inside backticks in the Tests section's table that ends
    in a test file name (`_test.go`, `.test.ts`, `.test.js`, `_test.py`, and
    the path before a `:` when the cell is `path: TestName`) must exist in the
    folder (`ReadFile` succeeds). A missing one is a warning on its table row's
    line. Draft and specified specs name tests that don't exist yet, so they
    are not checked.
13. **Bad values.** A `wave` that is not an integer, or `depends-on`/`owns`
    that are not lists of strings, are warnings, and that key is ignored.
    (The layout's field types also catch these; the plugin must not crash.)
14. **One clash, two warnings.** Each check reports on the page it concerns,
    so an overlap shows on both specs. This is what Problems shows on whichever
    spec is open.

### The plugin

15. **Manifest.** Id `specs`, category "Links and reuse", options `root`
    (string, default `specs`). It has help with two snippets: a board by
    status and one by wave. It is a built-in, so it gets `Context.Pages`.

## Architecture

- **`builtins/plugins/specs`:**
  - `specs.go`: the manifest, `RenderBlock` and `CheckPage`.
  - `model.go`: reads the specs from `[]PageInfo` into `[]spec{ID, Path,
    Title, Status, Wave, DependsOn, Owns, Target}`.
  - `checks.go`: the pure check functions.
  - `overlap.go`: owns overlap.
  - `board.go`: HTML through `html/template`.
  - `assets/specs.css`.
- **No script.** The CSS reuses the kit's tokens and the `cards` plugin's card
  look. It defines `.zen-status` and `.zen-status-<state>`: the one status
  badge style, which the spec layout also uses (plugins/spec-layout).
  - In black and white: draft is an outline, specified a dashed outline, in
    progress half-filled, done filled.
- **Not here.** Registration in `builtins/builtins.go` and `PluginIDs`, and
  the line in `apps/zenmark/app-assembly.yml`, are integration lines.

## Interfaces

```go
// builtins/plugins/specs
func New() plugins.Plugin // implements BlockHook, PageCheckHook, AssetProvider

// for tests and the layout spec's docs
func Overlap(a, b string) bool
```

```markdown
:::spec-board
:::

:::spec-board{by=wave root=plans}
:::
```

CSS classes (shared with plugins/spec-layout): `.zen-status`,
`.zen-status-draft`, `.zen-status-specified`, `.zen-status-in-progress`,
`.zen-status-done`, `.zen-status-other`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Spec pages and ids from `root`; `_template` left out; the root option | `builtins/plugins/specs/model_test.go: TestSpecsFromPages` |
| 2 | The frontmatter read; missing status is draft; missing wave | `model_test.go: TestSpecFields` |
| 3–4 | Board by status: columns, counts, order, links, the Other column with a warning | `board_test.go: TestBoardByStatus` |
| 5 | Board by wave: sections, "No wave" last, the table cells | `board_test.go: TestBoardByWave` |
| 6 | No script in the output; the print CSS stacks the columns | `board_test.go: TestBoardStatic`, `assets_test.go: TestPrintCSS` |
| 7 | Empty board text | `board_test.go: TestBoardEmpty` |
| 8 | Unknown dependency is an error | `checks_test.go: TestUnknownDependency` |
| 9 | Dependency in the same or a later wave is a warning, unless done | `checks_test.go: TestDependencyWave` |
| 10 | A cycle is reported on every member | `checks_test.go: TestCycle` |
| 11 | Overlap table: identical, folder prefix, `**`, sibling folders (no overlap), case, a done spec excluded, another wave excluded | `overlap_test.go: TestOverlap`, `checks_test.go: TestOwnsOverlap` |
| 12 | Missing test files: only in-progress and done, row line numbers, `path: Name` cells | `checks_test.go: TestMissingTestFiles` |
| 13 | Bad values warn and never panic (fuzz the frontmatter) | `checks_test.go: TestBadValues`, `FuzzCheckPage` |
| 14 | An overlap shows on both specs | `checks_test.go: TestOverlapBothSides` |
| 15 | Manifest, category, options, help snippets render | `specs_test.go: TestManifest`, `TestHelpSnippets` |
| S1 | A title or id with `<script>` is escaped on the board | `board_test.go: TestBoardEscapes` |
| S2 | 2000 specs: the board and the checks stay linear (no N² overlap on one page) | `checks_test.go: TestManySpecs` (`-short` skips) |

Edge cases to cover:
- a spec with no frontmatter;
- `owns` with a leading `/` or `./`, which is normalised;
- a self-dependency, which is a cycle of one;
- two boards on one page;
- a board on a spec page.

## UI

- **Patterns reused:**
  - each column card is the `cards` plugin's card;
  - the by-wave view uses the `table` plugin's table style;
  - empty and muted text use the kit's muted style;
  - the status badge is one shared class (`.zen-status`), also used by the
    spec layout's header.
- **Tokens.** Black and white tokens only. Status is shown by fill and outline,
  never by colour. Works in dark mode and in forced colours.
- **Accessibility.**
  - Each column is a `<section>` with an `<h3>` holding the name and count.
  - Cards are links with the spec title as their text.
  - The badge has its status as text, never only as a shape.
- **Keyboard:** every link is reachable by Tab, in reading order.
- **Plugin kit:** follows docs/wiki/PLUGIN-UI.md: the UI font at 14px, and no
  buttons of its own.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Titles, ids and frontmatter values inject HTML | `html/template` everywhere; values are text; links are workspace paths made by the plugin, never taken from frontmatter | S1 |
| A huge folder makes the checks slow on every page | Overlap only compares the open spec against specs of its own wave (a map by wave); globs are compared by their literal parts, with no glob expansion | S2 |
| Test-file paths reach outside the folder | Only `ReadFile`, which already refuses paths that leave the folder; existence only, nothing shown | 12 |

## Notes

- **Out of scope:**
  - editing a status from the board (drag between columns);
  - converting this repo's specs, which use a facts table, to frontmatter
    (a follow-up);
  - checking that a Behaviour has a Tests row.
- **Integration (done by the lead at merge):**
  - `builtins/builtins.go`: import `builtins/plugins/specs`, add `specs.New()`
    to the registry list, add `"specs"` to `PluginIDs`, and add a
    `case "specs"` to the constructor switch;
  - `apps/zenmark/app-assembly.yml`: add `specs` to `plugins`, then run
    `go run ./kit/assembly/cmd/gen apps/zenmark`;
  - `docs/wiki/PLUGINS.md`: add a row to the Built-in plugins table.
- **App Store / sandbox:** none.
- **Changelog:** Added: a `specs` built-in: `:::spec-board` shows every spec of the folder by status or wave from their frontmatter, and Problems and `zenmd check` report owns that overlap within a wave, missing or late dependencies, cycles and missing test files (plugins/specs).

## Prompt

> Implement `specs/plugins/specs/spec.md` following the rules in
> `specs/README.md`, and the plugin UI rules in docs/wiki/PLUGIN-UI.md (read
> its review list). Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-specs` on branch
> `feature/plugins-specs`, and only in `builtins/plugins/specs/`.
>
> **Context:**
> - `Context.Pages` and `PageCheckHook` (docs/wiki/PLUGINS.md, from
>   engine/page-query) are merged on main.
> - Look at `builtins/plugins/cards` and `builtins/plugins/table` for the
>   card and table styles to reuse, and at `builtins/plugins/openapi` for a
>   larger built-in with assets and tests.
> - Registration in `builtins/builtins.go` is done by the lead at merge. For
>   tests, construct `specs.New()` directly and build a `plugins.Context` with
>   a fake `Pages` and `ReadFile`.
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
> **Done when:** every test in the table passes and
> `go vet ./... && go test ./...` is green.
>
> **Report:**
> - the files changed;
> - the test output;
> - the exact integration lines;
> - a sample of the board HTML for 4 specs;
> - anything you could not verify.
