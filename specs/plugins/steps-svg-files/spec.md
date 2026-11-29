# plugins/steps-svg-files

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 (MINOR: new options on a built-in) |
| Branch | `feature/plugins-steps-svg-files` |
| Wave | 69 |
| Depends on | plugins/build-steps (merged), plugins/figure (`pageImage`, how an image path resolves), plugins/diagram-files (`/` from the folder's root) |
| Owns | `builtins/plugins/steps/` (`steps.go`, `steps_test.go`, `assets/steps.js`, `assets/steps.test.ts`, `assets/steps.css`, a new `assets/svgclean.js` + its test), `docs/public/zenmd/reference/plugins/steps.md`, the "From an SVG file" section of `examples/demo/plugins/steps.md` and a demo SVG in `examples/demo/plugins/figures/`, this spec |

## Purpose

`steps` steps through a figure drawn in the page (Lini, mermaid). This spec
lets it step through an **SVG file of the folder** as well, with the same
controls and no autoplay, such as the radio's `hardware/perfboard/wiring.svg`.
When the file groups its own steps (`<g class="step">` with a `<title>`), the
block needs no list:

```markdown
:::steps{src=hardware/perfboard/wiring.svg}
:::
```

## Behaviour

### Writing it

1. `steps` takes `src`, the path of an SVG file in the folder, written as the
   figure plugin's `src` is:
   - relative to the page;
   - `/` from the folder's root;
   - only `.svg` files.

   With `src`, the block's body is only the optional step list: no figure
   follows it. MyST writes it as ```` ```{steps} hardware/perfboard/wiring.svg ````.
2. **Steps from the file.** With `src` and no list, the steps are the file's
   step groups, in document order:
   - a step group is a `<g>` with the class `step` or a `data-step`
     attribute;
   - its caption is the text of its first child `<title>`, else its
     `aria-label`, else "Step N".
3. **A list still works.** With `src` and a list, the list's names match the
   file's ids and `data-id`s, as for an inline figure (plugins/build-steps,
   behaviour 2).
4. **Problems:**
   - With neither groups nor a list, the file shows whole, with one warning:
     "steps: the file has no step groups (`<g class="step">`); add some, or a
     list".
   - A file that is missing, not an SVG, or over 5 MB shows the figure
     plugin's "Image not found" box and a warning.

### In the page

5. **Before the script runs** (no scripts, print, a feed), the block shows
   the file as an ordinary image (the `<img>` that `![](src)` gives) and,
   when there is a list, the numbered list.
6. **The script** reads the image's own URL, so the file is found exactly as
   the image was: `/_ws/…` in the app, the copied file in a built site.
   - It fetches the file (same origin only) and checks it is
     `image/svg+xml` or parses as SVG.
   - It cleans it (behaviour 8) and puts it in the page in place of the
     image.
   - It then mounts the controls exactly as for an inline figure: the same
     buttons, keys, slider, label, reduced motion, re-render memory and
     print rule.
   - The first step is shown, nothing plays on its own, and `play` stays an
     opt-in.
7. A fetch or parse that fails leaves the image as it is, without controls,
   and writes one console line.

### Safety of the file

8. **Before the SVG goes into the page**, it is parsed with `DOMParser` and
   cleaned:
   - `script`, `foreignObject`, `iframe`, `object` and `embed` are removed,
     and so are `animate`, `set` and `use` elements that point outside the
     file;
   - every `on*` attribute is removed;
   - `href` and `xlink:href` are kept only for `#` references, and, on
     `<image>`, for `data:image/png|jpeg|gif|webp` (the radio embeds the
     Feather's photo this way);
   - `<style>` elements are removed, because CSS inside an inline SVG would
     style the whole page. Files must use presentation attributes. A
     generated animation such as `wiring-build.svg` loses its CSS here,
     which is wanted;
   - any `style` attribute stays (it applies to one element);
   - ids are kept as they are; the page keeps working when two blocks show
     the same file, because matching is scoped to each block's SVG.

   The cleaner is `assets/svgclean.js`, with a test, and follows Lini's
   `cleanSvg`. The two copies are checked to agree on the shared rules (a
   test, as with the queue copies).
9. **Size and time:**
   - At most 5 MB is fetched.
   - At most 50,000 elements are kept: the file shows as the image beyond
     that.
   - At most 500 step groups.

## Architecture

- **Go** (`steps.go`):
  - takes `src` (or the MyST argument), checks `.svg`;
  - renders the image with the figure plugin's way, `ctx.Markdown("![alt](src)")`, so the path
    resolves and built sites copy the file;
  - emits:

    ```html
    <div class="zen-block zen-steps zen-steps-src">
      <ol class="zen-steps-list">…</ol>     <!-- only with a list -->
      <div class="zen-steps-figure"><img src="…" alt="…"></div>
    </div>
    ```

    The marker is the class `zen-steps-src` (as built: the sanitiser forbids
    `data-zen-*` attributes in an Allow rule, so a data attribute cannot be used). A missing file is found with `ctx.ReadFile` (behaviour 4) before
    rendering.
- **JS** (`steps.js`): when `.zen-steps-figure` holds an `<img>` and the
  block has the marker class, `mount`:
  1. fetches `img.currentSrc || img.src`;
  2. cleans the SVG (`svgclean.js`);
  3. replaces the image with the SVG;
  4. reads the steps from the groups when there is no list;
  5. then runs the existing step machinery unchanged.
- **The radio** (not Zenmark, done by the lead after merge with the user's
  go-ahead):
  - `make_wiring.py` gives each step group a `<title>` (its caption);
  - `DIAGRAM.md` swaps the autoplaying figure for
    `:::steps{src=hardware/perfboard/wiring.svg}`.

## Interfaces

```js
// builtins/plugins/steps/assets/svgclean.js
export function cleanSvgText(text, doc /* : Document */) /* : SVGSVGElement, throws on a parse error */;
// builtins/plugins/steps/assets/steps.js (additions)
export function stepGroups(svg) /* : { el: Element, caption: string }[] */; // g.step / g[data-step], in order
```

```text
:::steps{src=path/to/file.svg}      (or ```{steps} path/to/file.svg)
No CLI flag or config key: src is a block option, like figure's.
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | `src` relative and `/`; `.svg` only; MyST argument | `steps_test.go: TestSrcPaths`, `TestSrcNotSvg`, `TestSrcMyst` |
| 2 | groups by class or `data-step`, captions from `<title>`, `aria-label`, "Step N" | `steps.test.ts: stepGroups` |
| 3 | a list matches ids in a file | `list over a file` |
| 4 | no groups and no list warns; missing file warns with the image box | `TestSrcMissing`; `steps.test.ts: no groups` |
| 5 | the image before scripts, plus the list when there is one | `TestSrcMarkup` |
| 6 | the image's URL is fetched, cleaned, replaced; controls mount; starts paused at step 1 | `loads the file` (a stub `fetch`), `starts paused` |
| 7 | fetch or parse failure keeps the image | `a failed fetch keeps the image` |
| 8 | script, foreignObject, on*, outside hrefs, outside `use`, `<style>` removed; `#` and `data:image` hrefs kept | `svgclean.test.ts` (each rule), `the copies agree` |
| 9 | 5 MB, 50,000 elements, 500 groups | `limits` |
| — | the demo's SVG steps resolve | `TestDemoSvgSteps` |

Edge cases to cover:
- `wiring.svg`-sized files (600 KB, about 1,500 elements, an embedded PNG);
- an SVG with no `viewBox`;
- two blocks showing the same file;
- a file that changes on disk (the next render loads it again);
- a built site (the file copied next to the page);
- portable sites, where `fetch` from `file://` fails: the image stays, and
  the docs say so.

## UI

Unchanged from plugins/build-steps: the same controls, states and keys. The
first state shown is the file's step 1, never playing on its own.

**UI consistency:** the same `steps` block, and the figure plugin's
"Image not found" box for a missing file.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| An SVG file runs script or loads from outside | Fetched same-origin only, parsed as XML, and cleaned: scripts, `foreignObject`, frames, `on*`, outside `href`/`use`/`animate` removed; only `#` and `data:image/*` hrefs kept | `svgclean.test.ts` |
| A file's CSS restyles the page | `<style>` elements are removed | `svgclean.test.ts: style removed` |
| A huge file stalls the page | 5 MB, 50,000 elements, 500 groups; beyond that it stays an image | `limits` |
| A path leaves the folder | The image path resolves through the page pipeline, and the missing check through `ctx.ReadFile`, which keeps reads in the folder | `TestSrcPaths` |

## Notes

- **Out of scope:**
  - other file types (PNG layers);
  - reading KiCad files;
  - keeping a file's own CSS animation (it is removed; the steps take its
    place).
- **Integration (done by the lead at merge):**
  - the demo golden;
  - the changelog line;
  - the docs row stays (same plugin);
  - the radio changes described above, with the user's go-ahead.
- **App Store / sandbox:** none.
- **Changelog (Added):** `steps` can step through an SVG file of the folder:
  `:::steps{src=board.svg}` uses the file's own step groups (`<g class="step">`
  with a `<title>`) or a list, starts paused and has the same controls; the file
  is cleaned before it joins the page (plugins/steps-svg-files).

## Prompt

> Implement `specs/plugins/steps-svg-files/spec.md` following the rules in
> `specs/README.md` and docs/wiki/PLUGIN-UI.md. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-steps-svg-files` on branch
> `feature/plugins-steps-svg-files`, and only in the paths under *Owns*.
>
> **Context:**
> - `builtins/plugins/steps/` is the plugin to extend.
> - `builtins/plugins/figure/figure.go` (`pageImage`, `safeDest`, the
>   "Image not found" box) is how a `src` becomes an image.
> - `builtins/plugins/lini/assets/lini.js` `cleanSvg` is the cleaner to
>   follow (add the `data:image/*` rule for `<image>` and remove `<style>`).
> - The demo needs a small SVG with `<g class="step"><title>…</title>…</g>`
>   groups (hand-written, a few parts and wires) and a
>   `:::steps{src=figures/…}` section.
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
> - your report lists anything unverified (the real wiring.svg in the app).
