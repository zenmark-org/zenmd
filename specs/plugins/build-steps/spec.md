# plugins/build-steps

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: a new built-in plugin) |
| Branch | `feature/plugins-build-steps` |
| Wave | 68 |
| Depends on | plugins/lini (figures with `data-id`), plugins/diagram, plugins/diagram-performance (`data-drawn`, the draw queue), plugins/diagrams (the figure view), ui/plugin-kit |
| Owns | `builtins/plugins/steps/` (new: `steps.go`, `steps_test.go`, `assets/steps.js`, `assets/steps.css`, `assets/steps.test.ts`), `docs/public/zenmd/reference/plugins/steps.md` (new), `examples/demo/plugins/steps.md` (new), this spec |

## Purpose

Show how something is built, one part at a time. A `steps` block wraps a
figure and lists its steps, each naming the figure's parts and a caption. The
reader starts with only the first step's parts and steps forward:
- each step's parts animate in, wires drawing along their path and parts
  fading into place;
- the caption says what was added.

It is made for build guides like the radio's perfboard (a Lini drawing whose
parts keep their ids as `data-id`), and it works on any drawn figure whose
parts have ids.

## Behaviour

### Writing it

1. A `steps` container holds a list of steps and then one figure:

   ````markdown
   :::steps
   - board, pcb, st*, sb*: The board and its copper strips
   - feather: FeatherS3[D]
   - dac: PCM5102 DAC
   - c3, c4: The amp's capacitors
   - w*: The wires

   ```lini /hardware/perfboard/perfboard.lini
   ```
   :::
   ````

   - Each list item is one step: part names separated by commas, a colon,
     then the caption, which is inline markdown.
   - The list ends at the first line that isn't a list item. The rest of
     the body is the figure.
   - MyST writes it as ```` ```{steps} ```` with the same body.
2. **Part names** are matched against the figure's `data-id` (Lini) or `id`
   (mermaid, an inline SVG):
   - a name matches exactly;
   - `prefix*` matches every name starting with `prefix`;
   - matching ignores case.

   A name that matches nothing gives one page warning when the figure is
   drawn: `steps: step 3 names "dak", which is not in the figure`.
3. **Parts not in any step** are the background: always shown.
4. **Options** (block attributes):
   - `start` is the step shown first (default `1`; `last` shows the
     finished figure);
   - `play` plays through on its own once visible (default off);
   - `speed` is `slow`, `normal` (default) or `fast`.

   An unknown option warns, as other built-ins do.
5. **Malformed blocks:**
   - A block with no figure, or no steps, shows its content as it is with
     one warning ("steps: needs a list of steps and then a figure").
   - Over 200 steps, the rest are dropped with a warning.

### In the page

6. **Before the figure is drawn,** the step list shows as a numbered list
   (`<ol>`). That is also what a page without scripts, a feed and print get.
7. **Once the figure is drawn** (it has `data-drawn`, or it is an inline SVG
   already), the plugin:
   - finds each step's parts;
   - hides the parts of later steps;
   - shows step `start`;
   - turns the list into the controls (behaviour 9). The numbered list stays
     in the page for screen readers, visually hidden.
8. **Moving between steps:**
   - Forward, the new step's parts animate in with the Web Animations API:
     - lines and paths (`stroke`, no `fill`) draw along their length
       (`stroke-dashoffset`);
     - other shapes fade in and settle from a slight offset;
     - several parts of one step start a little apart (a stagger), so a row
       of parts reads as a sequence.
   - Back, the step's parts fade out quickly.
   - Jumping (first, last, the slider) shows the target state without
     playing every step in between.
   - A step finishes in about 0.8 s at `normal`, and the stagger is spread
     so a step never takes more than 2 s.
9. **The controls,** under the figure, use the plugin kit's quiet buttons
   (`.zen-btn-quiet`):
   - first, back, play or pause, forward, last;
   - "Step 3 of 5 · PCM5102 DAC", with the caption's inline markdown kept;
   - a range slider over the steps.

   **Keyboard:**
   - With focus in the controls, ← and → step, Home and End jump, and Space
     plays or pauses.
   - The figure itself takes ← and → when it has focus. That doesn't clash
     with the zoom view (plugins/diagrams), which pans with the arrows only
     past fit.
10. **Play** steps forward every 2 s (`speed` scales it) and stops at the
    last step. It pauses when:
    - the reader uses a control;
    - the figure scrolls out of view;
    - the window is hidden.
11. **Reduced motion** (`prefers-reduced-motion`, or Settings › Accessibility
    › Reduce motion): steps appear and disappear at once, with no animation.
    Play still steps, at the same pace.
12. **The zoom view.** If the figure has the zoom view (plugins/diagrams),
    the steps keep working in place and in the expanded view. The parts are
    the same SVG elements, moved and not copied.
13. **Print and PDF** show the finished figure (every step) followed by the
    numbered list, so a printed build guide reads in order. The controls are
    hidden.
14. **Re-render** (a save, Reload, a theme change that redraws the figure)
    starts again at the step that was shown, so the reader doesn't lose
    their place.

## Architecture

- **Go** (`builtins/plugins/steps/steps.go`):
  - a `BlockHook` for `steps`;
  - it splits the body into the leading list and the rest, and parses each
    item into ids and a caption;
  - it renders the figure through `ctx.Markdown`;
  - it emits:

    ```html
    <div class="zen-block zen-steps">
      <ol class="zen-steps-list">
        <li><code>board, pcb, st*, sb*</code> The board and its copper strips</li>
        …
      </ol>
      <div class="zen-steps-figure">…the figure's HTML…</div>
    </div>
    ```

    Only elements the sanitiser already allows are used, so no Allow rule is
    needed.
  - Category `figures` (ui/plugin-categories), off by default until it has
    been in a release.
- **The browser** (`assets/steps.js`):
  - `mount` waits for the figure to be drawn: it watches for `data-drawn` or
    an inline `svg` with a `MutationObserver`;
  - it reads the list (the ids from each `<code>`, the caption from the
    rest);
  - it resolves the parts with `[data-id]` or `[id]` selectors built from
    the names, never from raw text;
  - it builds the controls with DOM APIs and `textContent` (the caption's
    inline HTML is moved from the list item, not re-parsed);
  - it animates with `Element.animate()`.

  There's no animation library. `mount` returns a clean-up that cancels the
  animations, stops play and restores every part.
- **Lengths for drawing lines** come from `getTotalLength()` on `path`,
  `line`, `polyline` and `polygon`; other shapes use the fade.

## Interfaces

```go
// builtins/plugins/steps
func New() plugins.Plugin // ID "steps", Blocks ["steps"], Category "figures", Default false
type Step struct{ IDs []string; Caption string } // parsed from one list item
func ParseSteps(body string) (steps []Step, rest string, ok bool)
```

```js
// builtins/plugins/steps/assets/steps.js
export function matchParts(svg, names) /* : Element[] */;      // exact and prefix*, case-insensitive, data-id then id
export function plan(steps, svg) /* : { parts: Element[][], missing: string[][] } */;
export function show(state, target, opts /* { animate, reduced } */) /* : Animation[] */;
export default { mount(wrapper, ctx) /* : Promise<() => void> */ };
```

```text
CLI and config: no flag. Options are per block (start, play, speed). The plugin
is turned on like any built-in: plugins: { steps: {} }.
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the list and the figure are split; captions keep inline markdown; MyST form | `steps_test.go: TestParseSteps`, `TestRenderMarkup`, `TestMystForm` |
| 2 | exact, `prefix*`, case; a missing name warns once | `steps.test.ts: matchParts`, `a missing part warns` |
| 3 | parts in no step stay shown | `background stays` |
| 4 | `start`, `play`, `speed`; unknown option warns | `steps_test.go: TestOptions`, `TestUnknownOption`; `steps.test.ts: start=last` |
| 5 | no figure, no steps, over 200 | `TestMalformed`, `TestTooManySteps` |
| 6 | the numbered list before drawing and without scripts | `TestRenderMarkup` (the `<ol>`), `steps.test.ts: list until drawn` |
| 7 | after drawing: later steps hidden, the start step shown, the controls built | `mounts after data-drawn`, `inline svg at once` |
| 8 | forward animates, back fades, a jump shows the target state | `forward animates` (stubbed `animate`), `back`, `jump` |
| 9 | the controls, the label with the caption, the slider, the keys | `controls`, `keys`, `caption markup moved, never parsed` |
| 10 | play: steps, stops at the end, pauses on use, out of view, hidden | `play` (fake timers, a stub `IntersectionObserver`) |
| 11 | reduced motion: no animation | `reduced motion` |
| 12 | works after the zoom view expands the figure | `with the figure view` (with `installDiagramView`) |
| 13 | print shows everything and the list | `steps.css: print` (CSS text test) |
| 14 | a re-render keeps the step | `keeps the step` |
| — | clean-up cancels and restores | `clean-up` |
| — | the demo page compiles and shows the radio-style perfboard | `builtins/docs_test.go` (reference and demo pages), a demo test that every name in the demo resolves |

Edge cases to cover:
- the same part named in two steps (it belongs to the first);
- a step whose names all miss;
- a mermaid diagram (ids, not `data-id`);
- a figure that errors (no controls; the list stays);
- 100 wires in one `w*` step (the stagger stays under 2 s);
- two `steps` blocks on one page.

## UI

**UI consistency:** the plugin kit's frame (`.zen-block`), quiet buttons and
status text (docs/wiki/PLUGIN-UI.md); the range input in the kit's field
style; the figure unchanged. No new colours: tokens only. Motion respects
reduced motion (rule 6).

**States:**
- **Waiting for the figure:** the numbered list.
- **Ready:** the controls.
- **Playing:** the play button shows pause.
- **Error** (the figure failed): the figure's own error and the list.

**Accessibility:**
- The controls are native buttons with labels ("First step", "Previous
  step", "Play", "Next step", "Last step").
- The step label is `aria-live="polite"`.
- The slider has `aria-valuetext` ("Step 3 of 5, PCM5102 DAC").
- The hidden list keeps every step readable.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Page text reaches a selector | Part names are matched by comparing attribute values in JS, never by building selectors from raw text | `matchParts` (names with quotes and brackets) |
| Caption markup | Captions are rendered by the page pipeline and sanitised. The plugin moves those nodes and never uses `innerHTML` | `caption markup moved, never parsed` |
| Runaway animations or timers | At most 200 steps; the stagger is capped; play and animations stop on clean-up, out of view and when hidden | `clean-up`, `play` |

## Notes

- **Out of scope:**
  - stepping SVG image files (`![](board.svg)`, which would need inlining
    and cleaning);
  - KiCad PCBs: KiCad's SVG export groups by layer, not by footprint, so a
    converter that ids each footprint is a later spec;
  - an animation library (the Web Animations API covers drawing, fading and
    staggering);
  - sound or narration.
- **Integration (done by the lead at merge):**
  - `builtins/builtins.go`: register `steps`, `PluginIDs`, the `New`
    switch.
  - `kit/assembly/generate.go` and its test, `apps/zenmark/app-assembly.yml`
    `plugins:`, then regenerate.
  - `engine/boundary_test.go`: the package.
  - `apps/zenmark/frontend/vite.config.ts`: add
    `builtins/plugins/steps/assets/*.test.ts` to the `plugins` project.
  - `docs/public/zenmd/reference/builtins.md`, `examples/demo/plugins/index.md`,
    `docs/wiki/PLUGINS.md`: rows.
  - The demo golden.
- **App Store / sandbox:** none.
- **Changelog (Added):** A `steps` built-in shows how something is built, one
  part at a time: a `steps` block lists steps (part names and a caption)
  around a figure, such as a Lini drawing, and the reader steps through them
  with animated controls; print shows the finished figure and the list
  (plugins/build-steps).

## Prompt

> Implement `specs/plugins/build-steps/spec.md` following the rules in
> `specs/README.md` and docs/wiki/PLUGIN-UI.md (read its checklist). You work
> only in the worktree `/Users/dragosh/Developer/zen-worktrees/plugins-build-steps`
> on branch `feature/plugins-build-steps`, and only in the paths under
> *Owns*.
>
> **Context:**
> - Container plugins that render their body: `builtins/plugins/tabs/` and
>   `builtins/plugins/dropdown/`.
> - Figures and how they are marked drawn: `builtins/plugins/lini/assets/lini.js`
>   and `builtins/plugins/diagram/assets/diagram.js` (`data-drawn`).
> - The figure view: `runtime/src/diagramview/`.
> - A Lini drawing keeps each part's id as `data-id`. For the demo, write a
>   small Lini drawing of a board with ids (`board`, `u1`, `r1`…, `w1`…), in
>   the syntax of `examples/demo/plugins/figures/regulator.lini`, and make
>   sure it compiles with the vendored compiler, as `lini_test.go` does.
> - The registry, assembly and vite project lines are Integration. Report
>   them.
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
> - the plugin's tests pass under vitest (with a throwaway config until the
>   Integration line);
> - your report lists the Integration lines and what is unverified (how the
>   animation looks and feels in the app).
