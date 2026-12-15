# plugins/portable-scripts

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (PATCH-sized fix of portable sites; no new flag) |
| Branch | `feature/plugins-portable-scripts` |
| Wave | 87 |
| Depends on | core/static-build (portable mode, merged), plugins/lini-export and plugins/lini-export-wiring (static Lini figures, merged), plugins/build-steps and plugins/steps-svg-files (`steps`, `svgclean.js`, merged) |
| Owns | `engine/site/portable.go`, the portable script branches of `engine/site/page.go` and `engine/site/print.go`, new `engine/site/portable_imports_test.go`, `runtime/src/static/static.ts` (the portable `importModule`) and `runtime/src/static/static.test.ts`, `builtins/plugins/lini/static.go` and `builtins/plugins/lini/static_test.go` (the portable mode), `builtins/plugins/steps/assets/steps.js`, `steps.test.ts`, `svgclean.js`, `svgclean.test.ts`, `steps.css`, the "Portable sites" lines of `docs/public/zenmd/reference/plugins/lini.md` and `steps.md`, this spec |

## Purpose

A **portable** website (`zenmd export site --portable`, the app's Export ›
Website › Portable) opens from disk, so every plugin script is carried in the
page as text and loaded from a Blob URL. Today a script that imports another
file is left out with "uses imports; not supported in portable mode". Two
built-ins hit this:

- `steps` imports its own helper `svgclean.js`, so step-by-step figures never
  play in a portable site.
- `lini` in browser mode (`export.lini: browser`, which a project sets so that
  `steps` can play its Lini drawings) needs a Web Worker and a `.wasm` file,
  which browsers refuse for a page opened from disk.

After this spec a portable site plays `steps`, Lini drawings included, with no
warnings, as long as the `lini` add-on and tool are there.

## Behaviour

### Scripts that import their own files

1. In a portable build, a plugin or layout script whose only imports are
   **static imports of relative files of the same module** (`import { x } from
   "./svgclean.js"`, `import "./a.js"`, `export … from "./b.js"`, the path
   staying inside the module's assets folder and ending in `.js`) is kept: the
   imported files are carried in the page with it, in the same
   `<script type="application/json" data-zen-module="…">` map, recursively.
2. A script with any other import (a bare name, an absolute or `/_plugins/…`
   path, a path leaving the module folder, `import(…)`) is still left out,
   with the warning as today; the whole module is still left out with it.
3. On the page, the runtime loads such a module by turning each file into a
   Blob URL, dependencies first, and rewriting each relative specifier of the
   importing file to its dependency's Blob URL; every Blob URL is revoked once
   the entry module has loaded or failed.
4. A file imported twice (a diamond) gets one Blob URL. An import cycle, or a
   file missing from the map, fails that module only, with the error the
   runtime shows today for a script that is not in the page.
5. Hosted sites, the app and print are unchanged: they load the files by URL
   as now.

### Lini figures in a portable site

6. In a portable build, `export.lini: browser` counts as `auto`: figures are
   drawn by the `lini` tool at build time, because the browser cannot draw
   them from disk. The build warns once (not per page): "lini: browser draws
   in the reader's browser, which a portable site cannot do; Lini figures are
   images made by the lini tool".
7. Without the add-on or the tool, a portable build keeps today's result
   (figures as source, `lini.js` left out), but the per-page warnings become
   one build warning: "Lini figures in a portable site need the lini tool:
   install it with `cargo install lini`; they are shown as source".
8. `export.lini: static` and `auto` are unchanged; hosted builds are
   unchanged (`browser` still draws in the browser there).

### Steps over a static Lini figure

9. `steps` plays a figure that is a static Lini image (`.zen-lini-static img`
   with a `data:image/svg+xml` source): it reads the SVG from the image,
   cleans it with `cleanSvgText` with `<style>` kept, and puts it in a shadow
   root on the figure's placeholder, so the figure's own `<style>` stays inside
   it and the page's styles do not reach it. The `<img>` stays in the page,
   hidden, as the no-script and print fallback.
10. The parts named by `data-id` animate as they do for a figure drawn in the
    browser; the rules of `steps.css` that the parts need are applied inside
    the shadow root too. The figure looks the same as the image before the
    first step is shown (same size, colours and theme).
11. Kept `<style>` text is cleaned: `@import` and every `url(…)` that is not
    a `#fragment` are removed. Everything else `svgclean.js` removes today is
    still removed.
12. Zoom and Expand (plugins/diagrams) on such a figure keep working, or the
    figure is left without them, never broken; the spec's test says which.
13. With reduced motion, print or scripts off, the result is the one today's
    static image gives.

## Architecture

- `engine/site/portable.go`: `usesImports` is replaced by
  `localImports(src []byte) (files []string, ok bool)`: the relative static
  specifiers, `ok` false when any other kind of import is there. A scan, not
  a parser, as today; comments and strings that look like imports are a known
  limit (they can only make a file kept that then fails to load, never run
  code that was not in the module).
- `engine/site/page.go` and `print.go`: the portable branch reads each
  imported file with `readAsset` (same module, cleaned path), recursively, and
  adds it to `modules[module]`. The page's JS list still names only the entry
  files.
- `runtime/src/static/static.ts`: the portable `importModule` builds the Blob
  URLs as in behaviour 3–4 (a small resolver over the module's file map).
- Lini's mode: `engine/session/build.go` gains `"portable": "true"|"false"`
  in `Context.Export` (Integration line); `builtins/plugins/lini/static.go`
  reads it in `modeOf`. The once-per-build warnings use the build's warning
  list, not `ctx.Warn` per page (the subagent finds the existing hook; if none
  fits, it stops and reports).
- `steps.js`: a `drawn`/`figureSvg` step that finds the static image, inlines
  its SVG in a shadow root, and gives the animation code that root's `svg`.

## Interfaces

```go
// engine/site/portable.go
func localImports(src []byte) (files []string, ok bool)
```

```ts
// runtime/src/static/static.ts (internal)
function moduleBlobUrl(files: Record<string, string>, entry: string): { url: string; revoke(): void }
```

```js
// builtins/plugins/steps/assets/svgclean.js
export function cleanSvgText(text, doc = document, opts = { keepStyle: false })
```

No new flag or config key: `export.lini` keeps its values; behaviour 6 is how
`browser` reads in a portable build (documented under `--lini`).

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | relative static imports found; other kinds reject | `engine/site/portable_imports_test.go: TestLocalImports` (table: `from "./a.js"`, `import "./a.js"`, `export * from "./a.js"`, bare name, `/_plugins/x.js`, `../x.js`, `import(u)`) |
| 1 | a portable page carries the imported files, recursively | `engine/site/portable_imports_test.go: TestPortableCarriesImports` |
| 2 | other imports still leave the module out with the warning | `TestPortableRejectsOtherImports` |
| 3–4 | blob URLs, rewriting, diamond, cycle, missing file, revoke | `runtime/src/static/static.test.ts: portable modules with imports` |
| 5 | hosted build unchanged | `TestPortableCarriesImports` (hosted case) |
| 6 | `browser` counts as `auto` in a portable build; one warning | `builtins/plugins/lini/static_test.go: TestPortableBrowserIsStatic`, `engine/site: TestPortableLiniWarnsOnce` |
| 7 | no tool: one build warning, no per-page warnings | `TestPortableLiniWithoutTool` |
| 8 | hosted `browser` unchanged | `TestPortableBrowserIsStatic` (hosted case) |
| 9–10 | steps inlines a static Lini image in a shadow root and plays its parts | `steps.test.ts: plays a static Lini figure` (a fixture SVG captured from `lini` 1.x output, with `<style>` and `data-id`) |
| 11 | style cleaning | `svgclean.test.ts: keepStyle drops @import and outside url()` |
| 12 | zoom on such a figure | `steps.test.ts: a static Lini figure keeps or skips zoom` |
| 13 | reduced motion, print | `steps.test.ts` (existing reduced-motion and print cases, extended) |
| — | the real build | `engine/session: TestPortableStepsAndLini` builds a folder with `export.lini: browser`, a Lini figure and a `:::steps` around it, `--portable`, with a fake static hook: no "uses imports" warning, `steps` and `svgclean.js` in the module map, the figure static |

Edge cases: a module importing itself; `./a.js?x`; `.mjs`; Windows-style
paths in specifiers; a static image with no `data-id` (steps falls back as
today for a figure it cannot step through); a figure with two `<style>`s.

## UI

No new controls. A step-by-step Lini figure in a portable site looks and
plays as it does in a hosted site (plugins/build-steps controls, unchanged).
Reuses the plugin kit and the `steps` controls; reduced motion respected.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A carried file escapes the module folder | specifiers are cleaned and must resolve inside the module's assets folder; `readAsset` is the only reader | `TestLocalImports` (`../`), `TestPortableCarriesImports` |
| A kept `<style>` styles or loads from outside | the SVG sits in a shadow root; `@import` and non-fragment `url()` removed | `svgclean.test.ts: keepStyle…`, `steps.test.ts` (page style unchanged) |
| Inlining brings scripts or handlers back | `cleanSvgText` still removes scripts, `on*`, frames, outside links | existing `svgclean.test.ts` cases with `keepStyle` on |
| Blob URLs left alive | revoked after load or failure | `static.test.ts` revoke case |

## Notes

- **Out of scope:** browser-drawn Lini from disk (Worker and wasm from
  `file://`); bundling third-party imports; changing the Content Security
  Policy (Blob URLs are already allowed for portable scripts).
- **Integration (done by the lead at merge):** in
  `engine/session/build.go`, add `"portable": strconv.FormatBool(o.Portable)`
  (the option's real name) to the `Export` map of the site render context; in
  `engine/plugins/plugins.go` add `"portable"` to the comment listing the
  `Export` keys. `docs/wiki/UI.md`: none.
- **App Store / sandbox:** none (the add-on is already refused there;
  behaviour 7 is what those builds get).
- **Changelog:** "Fixed: portable websites play step-by-step figures: `steps` loads with its helper file, and Lini figures are drawn by the lini tool even with `lini: browser`, which a page opened from disk cannot use (plugins/portable-scripts)."

## Prompt

> Implement `specs/plugins/portable-scripts/spec.md` following the rules in
> `specs/README.md`, in the worktree `../zen-worktrees/plugins-portable-scripts`
> on branch `feature/plugins-portable-scripts`. Context: portable sites carry
> plugin scripts as text in `data-zen-module` JSON and load them from Blob
> URLs (`engine/site/page.go`, `engine/site/portable.go`,
> `runtime/src/static/static.ts`); a script with any import is left out today.
> `steps.js` imports `./svgclean.js`; `lini.js` needs a Worker and wasm, so in
> a portable build Lini must be static (`builtins/plugins/lini/static.go`,
> `renderTool`, `modeOf`). The `lini` tool's SVG has one `<style>` and keeps
> `data-id` on parts; static figures are `<div class="zen-lini
> zen-lini-static"><img src="data:image/svg+xml;base64,…"></div>`.
> Tests first, committed failing. Only the Owns paths; the
> `engine/session/build.go` line is the lead's (use a test-only way to set
> `Export["portable"]` in your tests). No new dependencies, no downloads; do
> not launch the app, run `task install|package|release`, start servers, push
> or touch main. Plugin rules: docs/wiki/PLUGIN-UI.md. Done when every Tests
> row passes, `go vet ./... && go test ./...` and, in
> `apps/zenmark/frontend`, `npx tsc --noEmit && npx vitest run` pass; report
> the files changed, the test summary and what you could not verify (how it
> plays from disk in a real browser).
