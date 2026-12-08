# engine/checkmarks

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: `[x]` and `[ ]` render as checks in tables and text; task lists get one drawn style) |
| Branch | `feature/engine-checkmarks` |
| Wave | 77 |
| Depends on | none (engine/render, the runtime page CSS) |
| Owns | `engine/render/checkmarks.go` (new, + `checkmarks_test.go`), the extension line in `engine/render/render.go`, the `input` rules in `engine/render/sanitise.go` (+ its test), the checkbox rules in `runtime/src/css/page.css` (+ `runtime/test/checkmarks-css.test.ts`), `docs/public/zenmd/reference/builtins.md` (the CommonMark and GFM row), `examples/demo/features/markdown.md` (a checks example), this spec |

## Purpose

`[x]` and `[ ]` mean done and not done wherever they are written: in a task
list, in a table cell, or standing alone in a sentence. Zenmark draws them
all as one black-and-white check box, so a feature table or a status line
reads at a glance, on screen, in dark mode and in print.

## Behaviour

### Where a check is made

1. A task-list item (`- [x]`, `- [ ]`, GFM) renders as today, a read-only
   checkbox, now with the class `zen-tick`.
2. In a table cell, `[x]`, `[X]` or `[ ]` that is the whole cell, or that
   starts it (`[x] Done`), renders as the same checkbox.
3. In any other inline text (paragraphs, headings, list items, table
   cells, blockquotes, footnotes), a standalone `[x]`, `[X]` or `[ ]`
   renders as the same checkbox. Standalone means it starts the text or
   follows a space, and it ends the text or is followed by a space or one
   of `. , ; : ! ?` and `)`.
4. It stays as written when it is part of a word (`a[x]`, `[x]s`), inside
   code (inline or a block), in a link's or image's text, in raw HTML, in
   math, or when it is a link: `[x](url)`, `[x][ref]`, or a `[x]` that a
   reference definition `[x]: url` turns into a link (goldmark's own
   parse wins). `\[x\]` stays as text too.
5. Every check is `<input type="checkbox" class="zen-tick" disabled>`,
   with `checked` for `[x]` and `[X]`. Nothing else is emitted: no emoji,
   no image, no script.
6. Search, the page outline, page titles and plain-text excerpts keep the
   source characters (`[x]`), as they do for task lists now.

### How a check looks

7. `.zen-tick` is drawn with CSS only, at 1em of the surrounding text,
   aligned with the text's baseline:
   - checked: a box filled with `--fg`, corner radius half of `--radius`
     (`calc(var(--radius) / 2)`), and a tick in `--bg`;
   - not checked: the same box with a 1.5px `--fg` outline and nothing
     inside;
   - in a task list, the box replaces the bullet, as now.
8. It follows dark mode through the tokens, keeps its look in print
   (`print-color-adjust: exact`), and stays visible in forced-colors mode
   (the system's `CanvasText` outline and tick).
9. The checkboxes of a `:::check` block in a course page keep the plugin
   kit's choice style (`.zen-choice`, docs/wiki/PLUGIN-UI.md): there they
   can be ticked, and `.zen-tick` rules do not apply under `.zen-choice`.

## Architecture

- `engine/render/checkmarks.go`: a goldmark extension, `checkmarks`.
  - A renderer for `extension/ast.TaskCheckBox` that writes behaviour 5's
    markup (replacing the GFM default renderer, which has no class).
  - An AST transformer that walks inline `Text` nodes outside code, links,
    images, raw HTML and math, finds the standalone tokens of behaviours
    2–4, and splits the text around a new `Check` inline node rendered as
    the GFM task box is.
  - Registered in `render.go` after `extension.GFM`.
- `engine/render/sanitise.go`: `input` also allows `class` matching
  exactly `zen-tick`; `type` is still only `checkbox` in practice (the
  sanitiser drops other inputs today; keep it so).
- `runtime/src/css/page.css`: lines 91–92 become the `.zen-tick` rules
  (`appearance: none`, the box, the tick, print and forced colors), and the
  task-list row rule keeps `list-style: none`.

## Interfaces

```go
// engine/render (unexported)
type checkmarks struct{}                      // goldmark.Extender
var kindCheck = gast.NewNodeKind("Check")     // the inline node of behaviours 2–3
```

```html
<input type="checkbox" class="zen-tick" disabled checked>
<input type="checkbox" class="zen-tick" disabled>
```

```css
.zen-page input.zen-tick { /* behaviour 7–8 */ }
.zen-page input.zen-tick:checked { }
.zen-choice > input.zen-tick { /* the plugin kit's own style wins */ }
```

No flag or config key: like task lists, checks are part of the Markdown
every build reads (docs/public/zenmd/reference/builtins.md, CommonMark and
GFM row).

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | task items get `class="zen-tick"`, checked and not | `engine/render/checkmarks_test.go: TestTaskListTick` |
| 2 | a cell that is or starts with `[x]`, `[X]`, `[ ]` | `TestTableCellChecks` (table) |
| 3 | standalone in paragraphs, headings, quotes, footnotes, before punctuation | `TestInlineChecks` (table) |
| 4 | left alone: in words, code spans and blocks, link text, `[x](u)`, `[x][r]`, a defined `[x]: u`, raw HTML, math, `\[x\]` | `TestNotAChecks` (table) |
| 5 | the exact markup, nothing else | `TestCheckMarkup` |
| 5 | the sanitiser keeps `class="zen-tick"` on input and drops any other class or input type | `engine/render/sanitise_test.go: TestSanitiseTick` |
| 6 | search text and excerpts keep `[x]` | `TestCheckPlainText` (the page's search text) |
| 7–8 | the CSS: appearance none, `--fg`/`--bg`, 1em, print exact, forced colors | `runtime/test/checkmarks-css.test.ts` (read the CSS, as `page-width-css.test.ts` does) |
| 9 | `.zen-choice` boxes are not styled as ticks | `checkmarks-css.test.ts: the plugin kit keeps its choices` |

Edge cases to cover: `[x]` at the very start or end of a paragraph; two
checks in one cell (`[x] [ ]`); a check next to emphasis (`**[x]**`); a
cell with only spaces around `[ ]`; CRLF sources; `[x]` in a heading's
anchor id (the id keeps the text form).

## UI

- One look for every check (docs/wiki/UI.md Principles, one style per
  state): checked is a filled box with a tick, not checked is an outline.
  Pages stay black and white: no emoji, no colour.
- Keyboard: checks are read-only and not in the tab order (`disabled`).
  Screen readers announce a checkbox, checked or not, as for task lists.
- Respects reduced motion (no animation).

## Security

| Risk | Mitigation | Test |
|---|---|---|
| The sanitiser opened to more `input` markup | only `class="zen-tick"` is added, matched exactly; other classes and input types are still dropped | `TestSanitiseTick` |
| Text rewritten where it carries meaning (code, links, raw HTML) | the transformer skips those nodes, and goldmark's own link parsing runs first | `TestNotAChecks` |

## Notes

- **Out of scope:** ticking a check in the reader and writing it back to
  the file (an editor feature); counting table checks in `zenmd check` or
  the structure analysis; `[-]` or other states.
- **Integration (done by the lead at merge):**
  - rebuild `runtime/dist` (`cd runtime && npm run build`) and update the
    demo golden (`go test ./engine/session -run TestDemoBuildUnchanged
    -update-golden`): page.css hashes and the new example change it;
  - `CHANGELOG.md`, `specs/README.md`.
- **App Store / sandbox:** none.
- **Changelog (Added):** `[x]` and `[ ]` now show as checks in table cells
  and standing alone in text, not only in task lists, and every check is
  drawn as one black-and-white box that follows dark mode and prints
  (engine/checkmarks).

## Prompt

> Implement `specs/engine/checkmarks/spec.md` following the rules in
> `specs/README.md`. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/engine-checkmarks` on branch
> `feature/engine-checkmarks`, and only in the paths under *Owns*.
>
> **Context:**
> - Markdown is goldmark with `extension.GFM` (`engine/render/render.go`,
>   about line 129); GFM's task list gives `ast.TaskCheckBox`.
> - The sanitiser is bluemonday in `engine/render/sanitise.go` (line 56
>   allows `type`, `checked`, `disabled` on `input`).
> - The page CSS for task lists is `runtime/src/css/page.css` lines 91–92;
>   `runtime/test/page-width-css.test.ts` shows how to test CSS by reading
>   the file. Tokens are in docs/wiki/UI.md; black and white only.
> - The course layout's `:::check` boxes get `.zen-choice`
>   (`builtins/layouts/course/course.js`, `runtime/src/css/plugin-kit.css`);
>   leave their look alone.
>
> **Rules:**
> - tests first, committed failing;
> - no new dependencies or downloads (`GOPROXY=off`); for the frontend
>   tests, symlink the main checkout's
>   `/Users/dragosh/Developer/zen/apps/zenmark/frontend/node_modules` into
>   the worktree's `apps/zenmark/frontend/` (never commit it), and run
>   `npx vitest run` there; the Go tests need
>   `apps/zenmark/frontend/dist` and `runtime/dist`: copy them from the main
>   checkout (git-ignored, never commit them);
> - do not update the demo golden or rebuild `runtime/dist` (the lead does
>   at merge); `TestDemoBuildUnchanged` may fail for that reason only;
>   say so in your report;
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`.
>
> **Done when:**
> - every test in the table passes, and the edge cases are covered;
> - `go vet ./... && go test ./...` passes (except the demo golden, as
>   above); `npx tsc --noEmit && npx vitest run` passes in
>   `apps/zenmark/frontend`;
> - your report lists the Integration lines and anything unverified (how
>   it looks in the app and in print).
