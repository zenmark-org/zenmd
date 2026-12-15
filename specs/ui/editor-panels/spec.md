# ui/editor-panels

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (a layout change of the editor window; no new flag or config key) |
| Branch | `feature/ui-editor-panels` |
| Wave | 88 |
| Depends on | ui/editor, ui/editor-window, ui/inspector, ui/inspector-details, ui/lint, ui/selection-menu (phase 2b, the Agent panel) |
| Owns | `kit/ui/src/editor/` (index.ts, editor.css, toolbar.ts and their tests), `kit/ui/src/lint/console.ts`, `kit/ui/src/lint/console.test.ts`, `kit/ui/src/lint/index.ts`, `kit/ui/src/inspector/index.ts` and `inspector.css` (the Problems tab's details only), `apps/zenmark/frontend/src/shell/shell.ts` (`showEditor` only) |

## Purpose

The editor window shows the source, and one place for everything else. It
opens quiet, with no panels. Problems appear in one place, and the window's
buttons are in the same order as the main window's. Fixes
zenmark-org/zenmd#66.

## Behaviour

What crowds the window today: a 44 px header, a 36 px toolbar, the source
and preview, a full-width Problems console (with the vale add-on), the
Inspector (a second bottom panel whose Problems tab lists the same alerts)
and the Agent panel on the side. Two bottom panels show the same list.

**One place for problems**

1. The editor has no Problems console. Vale alerts, structure problems and
   page warnings are listed only in the Inspector's Problems tab, the one
   bottom panel (docs/wiki/UI.md, Panels). The squiggles in the source stay.
2. The Problems tab's details for a spelling or style alert show everything
   the console showed: the message, the rule, the reason (Vale's
   `description` when it differs from the message), and "Learn more about
   this rule" for an `https://` link only, opened through
   `api.openExternal`. Selecting an alert selects its range in the source,
   as the console did.
3. `renderConsole` and `kit/ui/src/lint/console.ts` are removed, with their
   CSS and tests. Nothing else uses them. The `zen.lint.console.*` keys are
   no longer read.

**A count instead of a panel**

4. The toolbar row ends, at the right, with a quiet count button:
   "No problems", "1 problem" or "3 problems" (errors and warnings;
   suggestions are counted only when there is nothing else, as
   "2 suggestions"), and "Checking…" while the first check runs. Clicking it,
   or pressing Enter or Space on it, opens the Inspector on the Problems tab
   and focuses it. Clicking it while the Inspector is already open on
   Problems closes the Inspector.
5. The count has the toolbar's text style (grayscale, 12 px UI font). An
   error count is in `--fg` with the `●` mark; anything else is
   `--fg-muted`. It updates whenever the Inspector's Problems change. It is
   `aria-live="polite"` and has the `aria-label` "Problems: 3, open in
   Inspector".
6. Settings files (YAML) have no toolbar, Inspector or count, as today.

**Quiet defaults**

7. A new editor window opens with the source only. The Inspector and the
   Agent panel are closed. Split is shown only when it was left on
   (`zen.editor.split`, as today). The Inspector's open state stays per
   window (sessionStorage); opening it in the main window does not open it
   in an editor window, and the other way round.
8. The Agent panel's open state is not remembered across windows. Its width
   is (sidepanel.ts, per id, as today).

**One order of buttons**

9. The editor header's buttons, left to right: the unsaved dot, Split,
   Agent (with the `agents` feature), the Inspector, then Done last. This is
   the main window's top-bar order (Agent before the Inspector). Agent and
   the Inspector use the same icons and the same `aria-expanded` as in the
   main window.

**Room for the source**

10. Split stacks the preview under the source when the editor column, not
    the window, is narrower than 900 px (`STACK_BELOW`). So opening the
    Agent panel in a 1200 px window stacks the split, and closing it
    unstacks it. The editor column's width is measured with a
    ResizeObserver on `.zen-editor-panes`, and the result is applied at most
    once per animation frame.
11. The Inspector spans the editor column only. The Agent panel runs the
    full height beside it, as in the main window. Both can be open; at most
    one bottom panel exists.
12. The side panel's rule stands: the source keeps 400 px. In a narrower
    window the Agent panel takes the editor's place until it is closed
    (sidepanel.ts, unchanged).

**Not done here (weighed in #66)**

- The Agent panel does not take the Inspector's place. One is a side panel
  and the other the bottom panel. UI.md keeps them apart in every window,
  and merging them in the editor alone would break "one pattern across
  windows".
- The formatting toolbar stays visible. It holds the count (behaviour 4),
  and hiding it would hide the shortcuts' tooltips.

## Architecture

- `kit/ui/src/editor/index.ts`:
  - drops `renderConsole`, `problems` and `lintOn`'s console. `lintOn` still
    switches the squiggles.
  - feeds `inspector.setIssues(alerts)` as today.
  - builds the count with `createProblemCount` (new, in `toolbar.ts`) and
    appends it to the toolbar.
  - orders `slots.actions` as dot, Split, the Inspector and Done.
  - computes `stacked()` from the panes' width.
- `kit/ui/src/inspector/index.ts`:
  - `openOn(tab)` opens the panel on a tab and focuses it; it may already
    exist under another name (check `open`/`showTab`), so reuse it if so.
  - adds `onIssues(fn)`, so the count can follow the Problems list with
    errors, warnings, suggestions and `checking`.
  - adds the Vale details to the Problems tab's right column.
- `apps/zenmark/frontend/src/shell/shell.ts` `showEditor` inserts the Agent
  button before `.zen-inspector-toggle` instead of before Done.

## Interfaces

```ts
// kit/ui/src/editor/toolbar.ts
export type ProblemCounts = { errors: number; warnings: number; suggestions: number; checking: boolean };
export function problemCountLabel(c: ProblemCounts): string;   // "No problems" | "1 problem" | "3 problems" | "2 suggestions" | "Checking…"
export function createProblemCount(doc: Document, onActivate: () => void): {
  el: HTMLButtonElement; update(c: ProblemCounts): void;
};

// kit/ui/src/inspector/index.ts (added to Inspector)
openOn(tab: "info" | "problems" | "console" | "build"): void;  // opens, shows the tab, focuses it
onIssues(fn: (c: ProblemCounts) => void): () => void;         // called on every setIssues/page-warning change
readonly tab: string;                                         // the tab shown now

// kit/ui/src/editor/index.ts
export const STACK_BELOW = 900; // now compared with the panes' width
```

There is no new zenmd flag or config key: this is window layout only, not an
engine option.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | no Problems console in the editor; squiggles stay | `kit/ui/src/editor/editor.test.ts: no problems console, squiggles stay` |
| 2 | Vale details (reason, https-only link, select range) in the Problems tab | `kit/ui/src/inspector/inspector.test.ts: spelling details show reason and rule link`, `…: a non-https link is not shown`, `…: selecting an alert selects its range` |
| 3 | console module gone | `kit/ui/src/lint/lint.test.ts: lint exports no renderConsole` (or the existing index test) |
| 4 | count opens and closes the Inspector on Problems, by click and keys | `kit/ui/src/editor/editor.test.ts: problem count opens Problems`, `…: count closes the Inspector when it shows Problems` |
| 4–5 | labels and style | `kit/ui/src/editor/toolbar.test.ts: problemCountLabel` (0, 1, n, suggestions only, checking), `…: an error count carries the mark and aria-label` |
| 6 | settings files have no count | `kit/ui/src/editor/editor.test.ts: settings files have no toolbar count` |
| 7 | a new editor opens with source only; the Inspector is per window | `kit/ui/src/editor/editor.test.ts: opens with panels closed` (sessionStorage set in another window's key does not open it) |
| 8 | Agent panel closed in a new editor window | `apps/zenmark/frontend/src/shell/window.test.ts: editor window opens with the Agent panel closed` |
| 9 | header order | `apps/zenmark/frontend/src/shell/window.test.ts: editor header order is dot, Split, Agent, Inspector, Done` |
| 10 | stacking follows the panes' width | `kit/ui/src/editor/split.test.ts: stacks when the panes are narrower than 900px` (stub ResizeObserver, 1200 px window, 800 px panes) |
| 11 | the Inspector spans the editor column, the Agent panel is beside it | `apps/zenmark/frontend/src/shell/window.test.ts: inspector is inside the editor frame, agent panel beside it` |

Edge cases to cover:

- no vale add-on: the count still shows structure problems and page
  warnings;
- an empty file;
- 0 → n → 0 problems while typing;
- the Inspector closed while the count changes;
- ResizeObserver missing (jsdom): fall back to `window.innerWidth`.

## UI

- **Patterns reused:**
  - the one bottom panel, the Inspector (UI.md, Panels);
  - the side panel (UI.md, Side panels);
  - the top bar's button order and icons (UI.md, Top bar actions);
  - the editor toolbar's grayscale text style.
  
  The count is a toolbar text button, not a new style.
- **States of the count:** checking, none, some, errors.
- **Keyboard:** Tab reaches the count after the last tool. Enter and Space
  open Problems. ⌥⌘I toggles the Inspector, ⇧⌘P Split and ⌥⌘A the Agent
  panel, as today.
- **Accessibility:** `aria-live="polite"` on the count, `aria-expanded` on
  the Inspector and Agent buttons, and a visible focus ring.
- **Tokens:** black and white only (`--fg`, `--fg-muted`, `--rule`), with
  no new colours.
- **Motion:** none added; `prefers-reduced-motion` is unaffected.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A Vale rule's link opens an unsafe URL | Only `https://` links get a button, opened through `api.openExternal` as the console did | `inspector.test.ts: a non-https link is not shown` |
| Alert text injects markup | Messages, descriptions and rules reach the DOM through `textContent` only | `inspector.test.ts: alert text is not parsed as HTML` |

## Notes

- **Out of scope:**
  - moving the Agent panel or merging it with the Inspector;
  - a hide-toolbar option;
  - the main window's layout;
  - the bug where the editor window fails with "No folder is open" when
    `config.yml` is edited with no folder open. That needs its own issue.
- **Integration (done by the lead at merge):**
  - `docs/wiki/UI.md` §3 Editor:
    - the wireframe's last row becomes the Inspector (`│ Inspector (when open) · Problems tab │`), and the toolbar row ends with `3 problems`;
    - the Source bullet becomes "Line numbers, syntax colours and Vale squiggles. Problems are in the Inspector's Problems tab; the toolbar's count opens it.";
    - add the line "A new editor window opens with the source only; header order: dot, Split, Agent, Inspector, Done".
  - `specs/ui/lint/spec.md`: add a note that the console was replaced by the Inspector's Problems tab (ui/editor-panels).
- **App Store / sandbox:** none.
- **Changelog:** under Changed: "The editor window is less crowded: problems
  are listed once, in the Inspector, with a count in the toolbar that opens
  them. A new editor window opens with no panels, the buttons follow the
  main window's order, and Split stacks when the Agent panel leaves too
  little room (#66)."

## Prompt

> Implement `specs/ui/editor-panels/spec.md` following the rules in
> `specs/README.md`, in the worktree `../zen-worktrees/ui-editor-panels` on
> branch `feature/ui-editor-panels`. Read `docs/wiki/UI.md` (Principles,
> Panels, Side panels, Top bar actions, §3 Editor) first.
>
> Context:
> - The editor is `kit/ui/src/editor/index.ts`.
> - The Problems console is `kit/ui/src/lint/console.ts`; take its detail
>   rendering (reason, https link) into the Inspector's Problems tab before
>   deleting it.
> - The Inspector is `kit/ui/src/inspector/index.ts`.
> - The editor window's shell is `showEditor` in
>   `apps/zenmark/frontend/src/shell/shell.ts`. Change only that function
>   there.
>
> Rules:
> - Work only in your owned paths.
> - Write the tests in the table first and commit them failing.
> - No new dependencies and no downloads.
> - Never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`.
> - Commit messages end in `Fixes #66`.
>
> Done when:
> - every behaviour has its passing test;
> - `cd apps/zenmark/frontend && npx tsc --noEmit && npx vitest run`
>   passes;
> - `go vet ./... && go test ./...` passes (after `npx vite build`);
> - the spec's status is `done`.
>
> Report the files changed, the test counts, and anything you could not
> verify, such as how the count looks in the real app.
