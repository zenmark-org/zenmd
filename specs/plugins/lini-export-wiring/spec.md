# plugins/lini-export-wiring

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: an export flag and config key, two plugin context fields; nothing changes without the add-on) |
| Branch | `feature/plugins-lini-export-wiring` |
| Wave | 74 |
| Depends on | plugins/lini-export (merged: `addons/lini`, the hooks and the three accessors in `builtins/plugins/lini/static.go`), engine/export-cli-parity (`export-options.json`), kit/addons |
| Owns | `engine/plugins/plugins.go` (two `Context` fields), `engine/render/` (passing them, and `sanitise.go`'s data-SVG rule), `engine/session/build.go` and the print/PDF render path in `engine/session/`, `engine/config/` (`export.lini`), `engine/site/` (no compiler for a page whose figures are all static), `builtins/plugins/lini/static.go` (the three accessors), `internal/cli/` (`--lini`, the `zenmd check` test), `apps/zenmark/export-options.json` (the `lini` row), `apps/zenmark/frontend/src/shell/buildsite.ts` (+ test), `kit/addons/` and `addons/lini/` (an add-on status line), the Add-ons row in Settings (`kit/ui/src/host.ts` `AddonInfo`, its renderer and the app API mappers, + tests), `build/darwin/check-channel.sh` (+ its test), docs: `docs/public/zenmd/reference/cli.md`, `export-options.md`, `configuration.md`, `plugins/lini.md`, `docs/wiki/PLUGINS.md` (the `Context` fields), this spec |

## Purpose

plugins/lini-export added the `lini` add-on and its hooks, but nothing turns
them on: every build still draws Lini figures in the browser. This spec
connects them, so that with the add-on and the `lini` tool, `zenmd export
site` writes figures as SVG images and `--lini auto|static|browser` chooses,
from the command line, `.zenmd.yml` and Settings alike.

## Behaviour

### The render knows what it is for

1. `plugins.Context` gains two fields, set for block and inline hooks:
   - `Output string`: `"site"` while `zenmd export site` (or the app's
     Export › Website) renders a page, `"print"` while print or PDF does,
     `""` in the app's reading view and in `zenmd check`.
   - `Export map[string]string`: the export options that apply to this
     render, by key without the `export.` prefix (`"lini": "static"`,
     `"scheme": "dark"`). `nil` when `Output` is `""`. Plugins read it; they
     never write it (a copy per render).
2. The app's page cache never holds a page rendered for a site or print: the
   build and the PDF export render through their own headless session (as
   the build does today), which carries `Output` and `Export`. A test proves
   the reading view still has browser figures after an export.
3. `builtins/plugins/lini/static.go`'s accessors read the context:
   `outputOf` is `ctx.Output`, `schemeOf` is `ctx.Export["scheme"]`, `modeOf`
   is `ctx.Export["lini"]` (`""` counts as `auto`). The temporary
   INTEGRATION comment goes.

### The option (CLI first)

4. `zenmd export site --lini auto|static|browser` and the config key
   `export.lini` (default `auto`), as one row of
   `apps/zenmark/export-options.json` (`"field": "lini"`, `"values"`), so
   the existing tests keep the CLI, the config and both Settings forms in
   step. An unknown value is an error naming the three, as `--scheme` does.
   `--save-defaults` writes it like the others.
5. `auto` makes static figures when the add-on and the tool are there, else
   browser figures, with no warning for a missing tool. `static` fails the
   export with `the lini tool was not found` when it cannot make them, and a
   figure that does not compile fails the export (exit 1) after printing its
   warnings. `browser` never runs the tool for figures (the check in
   behaviour 9 still may).
6. Print and PDF make static figures only with `static` (as lini-export
   behaviour 4 says); `auto` keeps print as today.
7. Settings › Export › Website shows a **Lini figures** choice (Automatic,
   As images, In the browser) only when the build's add-ons include `lini`.
   Without the add-on the row is absent, and the form sends no `lini` value.

### A site without the compiler

8. The sanitiser keeps `<img src="data:image/svg+xml;base64,…">`: exactly
   that prefix, on `img` only, nowhere else (`a href`, `source`, `object`,
   CSS stay as they are). Other `data:` types stay refused.
9. A page whose Lini figures are all static does not load `lini.js`, and a
   site where no page needs it does not copy the compiler (`lini_wasm*`).
   A page with one browser figure among static ones still loads it, and the
   static ones are left alone (lini-export behaviour, already in `lini.js`).
10. `zenmd check`, with the add-on, lists Lini's errors with their lines
    (`page.md:14: warning: lini: 3:7: expected '{' (P001)`); this is already
    wired by the hooks and needs only a test here.

### The add-on in Settings

11. `kit/addons.Addon` gains an optional `Status func() string`. Settings ›
    Add-ons (and `zenmd version --verbose`) shows it under the add-on's
    summary. `lini` answers `lini 1.1.1 at /path` or the install hint
    `lini not found: install it with cargo install lini`. Vale may answer
    the same way; it is not required to.
12. The App Store channel refuses the `lini` add-on:
    `CHANNEL=appstore` with `lini` in `ADDONS` fails in
    `build/darwin/check-channel.sh` with "the lini add-on runs a program and
    is not allowed in the App Store build".

## Architecture

- `engine/render`: `Renderer.WithOutput(output string, export map[string]string) *Renderer`;
  `state.ctx` copies them into each `plugins.Context` (a fresh map copy per
  render).
- `engine/session`: `Options` gains `Output` and `Export`; a session passes
  them to its renderer. `build.go` sets `Output: "site"` and `Export` from
  the resolved build options (`lini`, `scheme`); the PDF path sets
  `"print"`. The reading session sets neither.
- `engine/config`: `Build()` reads `export.lini` (validated) next to
  `export.theme.scheme`.
- `engine/site`: when deciding a page's plugin assets, a Lini plugin whose
  every block on the page is static adds none. The simplest route: the
  static HTML has no `data-zen-plugin="lini"` mount marker (or the plugin
  reports "no assets" for the page); the builder then skips `lini.js` and,
  when no page needs it, the compiler files.
- `internal/cli`: the flag comes from `export-options.json`, as every export
  flag does; nothing hand-written beyond what the table drives.
- Frontend: `buildsite.ts` draws the row from the same table, gated on
  `build.addons` containing `lini`.

## Interfaces

```go
// engine/plugins
type Context struct {
    // …existing fields…
    Output string            // "site" | "print" | "" (the app, zenmd check)
    Export map[string]string // export options of this render, "lini", "scheme"…; nil when Output is ""
}

// engine/render
func (r *Renderer) WithOutput(output string, export map[string]string) *Renderer

// engine/session
type Options struct {
    // …existing fields…
    Output string
    Export map[string]string
}

// kit/addons
type Addon struct {
    ID, Name, Summary string
    Status func() string // optional: one line for Settings › Add-ons and version --verbose
}
```

```text
zenmd export site [--lini auto|static|browser]     config: export.lini (auto)
```

```ts
// kit/ui/src/host.ts
export type AddonInfo = { id: string; name: string; summary: string; status?: string };
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | `Output` and `Export` reach a block hook; `nil`/`""` in the app | `engine/render/output_test.go: TestContextOutput`, `TestContextExportIsACopy` |
| 2 | the reading view keeps browser figures after an export | `engine/session/build_test.go: TestBuildDoesNotTouchPageCache` |
| 3 | the accessors read the context | `builtins/plugins/lini/static_test.go: TestAccessorsReadContext` |
| 4 | flag, key, table row, bad value, save-defaults | `internal/cli/options_test.go` (existing, table-driven), `internal/cli/export_test.go: TestLiniFlag`, `TestLiniBadValue`; `engine/config: TestExportLini` |
| 5 | auto / static / browser with a fake hook | `engine/session/build_test.go: TestLiniAuto`, `TestLiniStaticNoTool`, `TestLiniStaticCompileError`, `TestLiniBrowser` |
| 6 | print only with static | `TestLiniPrint` |
| 7 | the Website form row, only with the add-on | `apps/zenmark/frontend/src/shell/buildsite.test.ts: lini choice with the add-on`, `no lini choice without it`; `options.test.ts` (existing) |
| 8 | data-SVG in `img` only | `engine/render/sanitise_test.go: TestDataSVGImage`, `TestDataSVGElsewhereRefused`, `TestOtherDataImageRefused` |
| 9 | no compiler for all-static pages; kept for mixed | `engine/site: TestStaticSiteHasNoCompiler`, `TestMixedPageKeepsCompiler` |
| 10 | check lists Lini errors | `internal/cli/check_test.go: TestCheckLiniErrors` (fake hook installed in the test) |
| 11 | add-on status line | `kit/addons: TestStatus`; `addons/lini: TestStatusLine` (tag `addon_lini`); the Settings add-ons test |
| 12 | App Store refuses lini | `build/darwin` channel script test (as the existing channel tests) |

Tests in untagged packages install a fake static/check hook with
`lini.SetStatic` / `lini.SetCheck` (and remove it in `t.Cleanup`), so no
test needs the tool or the `addon_lini` tag.

Edge cases to cover:
- `export.lini: static` in `.zenmd.yml` with `--lini browser` on the command line (the flag wins);
- a page with a static figure and a figure from a file;
- `--scheme dark` reaches the hook as `Theme: "dark"`;
- a static compile in a page that is also in `print.html` (two outputs, one cache);
- `Export` mutated by a plugin does not leak into the next page.

## UI

- Settings › Export › Website: one more radio row, built by the existing
  `exportform.ts` radio helper from `export-options.json`, in the table's
  order. Label "Lini figures", choices "Automatic", "As images", "In the
  browser"; help text from the table's `help`.
- Settings › Add-ons: the status line under the summary, muted, as a note.
- **UI consistency:** the export form's existing radio rows (as Colours /
  `--scheme`), and the Settings frame's item note. No new pattern.
- States: unchanged; without the add-on the row is absent, not disabled.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A `data:` URL smuggles script | only `image/svg+xml;base64` on `img src`; an SVG as an image never runs script or loads resources; other types and places stay refused | `TestDataSVGImage`, `TestDataSVGElsewhereRefused`, `TestOtherDataImageRefused` |
| A plugin changes the export options for later pages | `Export` is a fresh copy per render | `TestContextExportIsACopy` |
| A site render leaks into the app's view | site and print render in their own headless session | `TestBuildDoesNotTouchPageCache` |
| The App Store build runs programs | the channel script refuses the add-on | the channel test |
| The wrong tool | the status line shows the path and version of the tool that will run | `TestStatusLine` |

## Notes

- **Out of scope:** bundling a `lini` helper in the app (`resources.yml`);
  static figures in the app's reading view; Vale's status line beyond the
  optional hook.
- **Integration (done by the lead at merge):** none expected beyond the
  changelog and `specs/README.md`; anything else the branch needs outside
  Owns goes in the report.
- **App Store / sandbox:** the add-on is refused there (behaviour 12).
- **Changelog (Added):** With the `lini` add-on and the `lini` tool
  installed, `zenmd export site` writes Lini figures as SVG images (portable
  sites, scripts off, print), and `zenmd check` and Problems show Lini's
  errors with their lines. `--lini auto|static|browser`, `export.lini` and
  Settings › Export › Website choose (plugins/lini-export,
  plugins/lini-export-wiring).

## Prompt

> Implement `specs/plugins/lini-export-wiring/spec.md` following the rules
> in `specs/README.md`. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-lini-export-wiring` on
> branch `feature/plugins-lini-export-wiring`, and only in the paths under
> *Owns*.
>
> **Context:**
> - Read `specs/plugins/lini-export/spec.md` first: the add-on and the hooks
>   exist (`addons/lini/`, `builtins/plugins/lini/static.go`). This spec
>   only connects them.
> - `engine/session/build.go` already renders a site through its own
>   headless session; carry `Output`/`Export` on that session.
> - `--scheme` is the model for a choice option: its row in
>   `apps/zenmark/export-options.json`, its config key, its CLI parsing and
>   its radio row in Settings. Follow it exactly.
> - Use a fake hook (`lini.SetStatic`, `lini.SetCheck`) in tests; never
>   need the real tool or the `addon_lini` tag outside `addons/lini`.
> - UI follows docs/wiki/UI.md: black-and-white tokens, keyboard reachable,
>   the existing form helpers.
>
> **Rules:**
> - tests first, committed failing;
> - no new dependencies or downloads (`GOPROXY=off`);
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`;
> - `go test ./...` needs `apps/zenmark/frontend/dist`; symlink it and
>   `node_modules` from the main checkout, never commit them.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` passes, with no tags, with
>   `-tags addon_vale` and with `-tags addon_lini`;
> - `npx tsc --noEmit && npx vitest run` passes in `apps/zenmark/frontend`;
> - your report lists anything outside Owns you needed, the changelog line,
>   and what is unverified (the real tool, the look in the app).
