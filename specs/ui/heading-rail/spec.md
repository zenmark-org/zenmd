---
layout: spec
status: specified
wave: 92
target: "0.11.0 (MINOR: a new way to move through a page; nothing changes for pages)"
branch: feature/ui-heading-rail
depends-on: [ui/nav-panel, app/single-file, ui/shell-polish]
owns:
  - "kit/ui/src/nav/rail.ts (new) + rail.test.ts + rail.css"
  - "kit/ui/src/nav/outline.ts (new: outlineOf and the outline rows, moved from shell/single.ts) + outline.test.ts"
  - "kit/ui/src/nav/sections.ts (new: the current section) + sections.test.ts"
  - "kit/ui/src/shell/single.ts (uses nav/outline.ts)"
  - "the rail's mount in kit/ui/src/nav/index.ts"
  - "examples/demo/features/heading-rail.md (new)"
  - "docs/public/zenmd/how-tos/move-through-a-page.md (new)"
---
# ui/heading-rail

## Purpose

When the sidebar is closed, a thin rail at the window's edge shows the open
page's headings as short horizontal lines, as the Claude app does for a long
conversation. Hovering a line shows its heading, resting on the rail opens the
whole outline, and a click jumps to that section. The line of the section
being read stays marked.

## Behaviour

### When the rail shows

1. **Sidebar closed, page shown.** The rail shows while the sidebar is hidden
   (⌘\, the top bar's sidebar button, or the sidebar's own close) and the
   reader shows a page with **2 or more headings** that have ids (the same
   headings `outlineOf` returns today). It goes as soon as the sidebar opens.
2. **Where it sits.** On the sidebar's side of the window (Settings ›
   Appearance › Navigation: Left or Right), below the top bar, the full height
   of the reading area. It is 24 px wide and takes those 24 px from the reading
   area, so it never covers text. The page column stays centred in what is
   left.
3. **Not shown** on the welcome screen, in the editor window, while Settings,
   Export or a folder search replaces the page, while the page is loading, and
   when the build has no `nav` or no `reader` feature.
4. **One file.** A markdown file opened on its own (app/single-file) gets the
   rail too: there the sidebar is already the outline, so the rail is that
   outline folded.
5. **Off switch.** Settings › Appearance › Navigation gets a switch, "Show
   headings when the sidebar is closed", on by default, kept on this Mac
   (`zen.nav.rail` in local storage, as `zen.navSide`). Off, a closed sidebar
   leaves nothing at the edge, as today.

### The lines

6. **One line per heading**, top to bottom in page order. A line is 2 px
   thick and drawn in `--fg-muted`, with a rounded end.
7. **Length by level.** Relative to the page's highest heading level (`min`,
   as the single-file outline indents): level `min` is 16 px long, each level
   below is 4 px shorter, never shorter than 6 px. Lines start at the edge
   away from the page (the window's edge), so deeper headings look indented
   towards the window edge, as in the Claude app.
8. **Spacing.** Each line sits in a row 10 px tall (its hit area spans the
   rail's full width). The rows start at the top of the rail. When they don't
   fit the rail's height, the rows shrink to 6 px; when they still don't fit,
   the deepest level is left out of the rail, then the next, until they fit
   or only level `min` is left; then the rail shows as many rows as fit and
   scrolls with the wheel. Headings left out still show in the outline (12).
9. **Current section.** The line of the section being read is drawn in
   `--fg` and 2 px longer. The section being read is the last heading whose
   top is above a line 25 % down the reading area; above the first heading it
   is the first. It follows scrolling (one update per animation frame at
   most), clicks, links to `#anchors`, Find and Back/Forward. When the current
   heading was left out of the rail (8), its nearest shown parent is marked.
   It does not add history entries or change the page's anchor.

### Hover and the outline

10. **Hover a line.** Pointing at a line shows a label beside the rail with the
    heading's text (one line, ellipsis past 40 characters, the full text in
    `title`), and draws that line in `--fg`. The label follows the pointer from
    line to line with no delay.
11. **Rest on the rail.** When the pointer stays on the rail for 400 ms, or the
    user clicks the rail between lines, the label gives way to the **outline**:
    a popover beside the rail with every heading in the outline rows the
    single-file sidebar uses (`.zen-nav-row`, 14 px indent a level), the
    current section marked (`aria-current="location"`) and the hovered one
    focused-looking. It lists all headings, including any left out of the
    rail (8). It is at most 320 px wide and 70 % of the window's height, and
    scrolls inside.
12. **In the outline.** Clicking a row jumps to its heading (13) and closes the
    outline. At its foot a quiet button, "Show Sidebar ⌘\\", opens the sidebar
    (and so takes the rail away).
13. **Click jumps.** A click on a line, or on an outline row, scrolls the
    heading to the top of the reading area, as the single-file outline's row
    does (`ctx.navigate(path, id)`, then `scrollIntoView` for the same heading
    again), smoothly unless motion is reduced. The clicked heading becomes
    the current section at once (9).
14. **Closing.** The label and the outline close when the pointer has been off
    both the rail and the outline for 300 ms, on Esc (focus goes back to the
    rail), on a click outside, when the page changes, and when the sidebar
    opens.
15. **Page changes.** A new page, a reload or an edit saved from the editor
    window redraws the lines from the new html, keeping the rail's scroll at
    the top and the current section from the new scroll position.

### Keyboard and screen readers

16. **One tab stop.** The rail is a `nav` landmark, "Page outline", reached by
    Tab after the top bar's controls. Focus lands on the current section's
    line, which shows its label (10).
17. **Keys on the rail.** ↑ and ↓ move between lines (each shows its label),
    Home and End go to the first and last, Enter or Space jumps (13), and →
    (← when the rail is on the right) or ⌥↓ opens the outline with focus on
    the line's row. In the outline, ↑ ↓ Home End move, Enter jumps, Esc
    closes back to the rail.
18. **Labels.** Each line is a button labelled with its heading's text and
    level ("Installation, heading level 2"); the current one has
    `aria-current="location"`. The outline is a list labelled "Outline".

## Architecture

- `kit/ui/src/nav/outline.ts`: `outlineOf(html)` and `outlineRows(items, o)`,
  moved out of `shell/single.ts` so the single-file sidebar and the rail's
  outline draw the same rows (fix the pattern, not the instance). `single.ts`
  keeps its behaviour and imports them.
- `kit/ui/src/nav/sections.ts`: `trackSections(main, ids, onChange)` watches
  the reading area's scroll (passive listener, `requestAnimationFrame`
  throttled) and reports the current heading id (9). Pure helper
  `currentSection(tops, line)` for tests.
- `kit/ui/src/nav/rail.ts`: `mountRail(host, o)` draws the rail, the label
  and the outline, and owns hover, keyboard and the layout rules (7, 8).
  Pure helpers `railLayout(items, height)` (which levels and row height fit)
  and `lineLength(level, min)` for tests.
- The nav feature (`nav/index.ts`) mounts the rail in the frame's page slot
  and drives it from the store (`page`, `path`, `anchor`) and the layout
  (`sidebarVisible()`, the nav side). It already knows both.
- The frame (`shell/layout.ts`) gains one event, `SIDEBAR_STATE` with
  `{ visible }`, fired when the sidebar shows or hides, and one class,
  `zen-frame-rail` on the frame while a rail is shown, which pads the reading
  area by `--rail-width: 24px` on the nav side. Settings' switch joins the
  Navigation row (`navSideRow`). These are shared files: see Integration.

```
store (page, anchor) ──▶ nav feature ──▶ rail.ts ── lines, label, outline
layout (SIDEBAR_STATE) ─┘          │
main scroll ──▶ sections.ts ───────┘  current section
```

## Interfaces

```ts
// kit/ui/src/nav/outline.ts
export type OutlineItem = { level: number; text: string; id: string };
export function outlineOf(html: string): OutlineItem[];
export function outlineRows(items: OutlineItem[], o: {
  current?: string; onPick(id: string): void; label?: string;
}): HTMLUListElement;

// kit/ui/src/nav/sections.ts
export function currentSection(tops: { id: string; top: number }[], line: number): string;
export function trackSections(main: HTMLElement, ids: string[], onChange: (id: string) => void): () => void;

// kit/ui/src/nav/rail.ts
export const RAIL_WIDTH = 24;
export const RAIL_KEY = "zen.nav.rail";
export function railEnabled(): boolean;
export function setRailEnabled(on: boolean): void;
export function lineLength(level: number, min: number): number;
export function railLayout(items: OutlineItem[], height: number): {
  rowHeight: 10 | 6; maxLevel: number; scrolls: boolean;
};
export type RailHandle = {
  update(s: { items: OutlineItem[]; current: string; side: "left" | "right" }): void;
  show(on: boolean): void;
  destroy(): void;
};
export function mountRail(host: HTMLElement, o: {
  jump(id: string): void; showSidebar(): void;
}): RailHandle;

// kit/ui/src/shell/layout.ts (Integration)
export const SIDEBAR_STATE = "zen:sidebar-state"; // CustomEvent<{ visible: boolean }>
```

No engine or Go change, and no `zenmd` flag: the rail is a view of the
reader, not an export, build or folder option, so CLI first does not apply.
The switch is a per-Mac view setting like the nav side, not a config key.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Shows only with the sidebar closed and 2+ headings | `kit/ui/src/nav/rail.test.ts: shows when sidebar hidden and two headings` |
| 2 | Sits on the nav side and pads the reading area | `rail.test.ts: follows nav side; frame gets zen-frame-rail` |
| 3 | Hidden on welcome, editor, Settings, search, loading, without nav/reader | `rail.test.ts: hidden states` |
| 4 | One-file windows get the rail | `rail.test.ts: single-file window shows rail` |
| 5 | The switch turns it off and is kept | `rail.test.ts: railEnabled stored in zen.nav.rail` |
| 6–7 | One line per heading, length by level | `rail.test.ts: lineLength`, `draws one line per heading` |
| 8 | Rows shrink, deep levels drop, then scroll | `rail.test.ts: railLayout fits 10px, 6px, drops levels, scrolls` |
| 9 | Current section from scroll; parent when dropped; no history | `kit/ui/src/nav/sections.test.ts: currentSection`, `rail.test.ts: marks parent of dropped heading`, `does not navigate on scroll` |
| 10 | Hover shows the heading label | `rail.test.ts: hover shows label with ellipsis and title` |
| 11 | Rest 400 ms or click opens the outline with every heading | `rail.test.ts: dwell opens outline (fake timers)` |
| 12 | Outline row jumps; Show Sidebar opens the sidebar | `rail.test.ts: outline pick jumps and closes; show sidebar` |
| 13 | A click jumps, also to the same heading again | `rail.test.ts: click jumps via navigate and scrollIntoView` |
| 14 | Closes after 300 ms off, Esc, click outside, page change, sidebar open | `rail.test.ts: closing rules` |
| 15 | Redraws on a new page | `rail.test.ts: redraws on page change` |
| 16–18 | Tab stop, keys, labels, aria-current | `kit/ui/src/nav/rail.keyboard.test.ts` |
| – | The single-file outline is unchanged after the move | `kit/ui/src/shell/single.test.ts` (existing, passes unchanged), `kit/ui/src/nav/outline.test.ts` |

Edge cases to cover: headings with the same text, a heading with no id (left
out), a page of 500 headings, a window shorter than one row per level `min`,
markup inside a heading (text only, never html, in the label and rows), the
nav side switched while the outline is open, reduced motion (no smooth
scroll, no fade).

## UI

- **Pattern reused.** The outline popover reuses the single-file sidebar's
  outline rows (`.zen-nav-row`, 14 px a level, `aria-current="location"`
  style) through the shared `outlineRows`; the label uses the tooltip look of
  the top bar buttons; the popover uses the existing menu surface (the
  sidebar context menu's background, rule and radius; the modal keeps the only
  shadow). New is only the rail of lines, which has no counterpart: it is the
  sidebar folded, so it takes the sidebar's side and `--bg` (no
  `--bg-subtle` band, so it stays quiet).
- **Tokens.** Lines `--fg-muted`, current and hovered `--fg`; label and
  popover text `--font-ui` 13 px; focus ring `--focus`. Black and white only.
- **Motion.** The label and popover appear without animation; with motion
  allowed, the jump scrolls smoothly. `prefers-reduced-motion` and Settings ›
  Accessibility › Reduce motion turn smooth scrolling off.
- **Increase contrast.** Lines use `--fg` at 60 % instead of `--fg-muted`.
- **Keyboard.** As in 16–17; nothing needs the pointer.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Heading text from the page runs as html in the label or outline | Text is read with `textContent` from an inert `DOMParser` document (as `outlineOf` does today) and written with `textContent` only | `outline.test.ts: heading with markup and script stays text` |
| A page with thousands of headings stalls scrolling | Headings capped at 500 for the rail and outline; scroll work throttled to one per frame and uses cached tops, re-measured on resize | `sections.test.ts: one update per frame`, `rail.test.ts: caps at 500` |

No new network, file or engine access.

## Notes

- **Out of scope:** the rail in exported websites (ui/site-topbar has a
  sidebar toggle; a follow-up can reuse `rail.ts` from the runtime); the
  editor window; showing the folder's page tree (rather than the page's
  outline) in the popover; a preview of the section's text on hover.
- **Integration (done by the lead at merge):** in `kit/ui/src/shell/layout.ts`,
  fire `SIDEBAR_STATE` from the function that sets `nav.hidden`, add the
  `zen-frame-rail` class rule and `--rail-width` padding on the nav side in
  `kit/ui/src/nav/panel.css`, and add the "Show headings when the sidebar is
  closed" switch under `navSideRow` (calls `setRailEnabled`); add a row for
  ui/heading-rail to specs/README.md as done; update docs/wiki/UI.md
  Principles (a line under Side panels: "Heading rail: the sidebar folded, on
  its side, 24 px").
- **App Store / sandbox:** none.
- **Changelog:** Added: with the sidebar closed, a thin rail of lines shows the
  page's headings; hover a line to see its heading, rest on the rail for the
  whole outline, click to jump there (ui/heading-rail).

## Prompt

> Implement `specs/ui/heading-rail/spec.md` following the rules in
> `specs/README.md`. Work only in your worktree
> (`../zen-worktrees/ui-heading-rail`, branch `feature/ui-heading-rail`) and
> only on the paths the spec owns; the layout.ts, panel.css and Settings
> changes are the lead's (Integration), so code against `SIDEBAR_STATE` and
> `zen-frame-rail` as named.
>
> Context: `kit/ui/src/shell/single.ts` already has `outlineOf` and the
> outline rows; move them to `kit/ui/src/nav/outline.ts` first, with the
> existing single-file tests passing unchanged. `kit/ui/src/shell/layout.ts`
> owns sidebar visibility and the nav side; `kit/ui/src/page/index.ts` owns
> the scrolling `main`. Read docs/wiki/UI.md (Principles, tokens) before the
> CSS.
>
> Write the tests in the Tests table first and commit them failing
> (`Add failing tests for ui/heading-rail`), then implement. No new
> dependencies or downloads. Never launch the app, run `task install`,
> `task package` or `task release`, start servers, push, or touch `main`.
>
> Done when `cd apps/zenmark/frontend && npx tsc --noEmit && npx vitest run`
> passes. Report what you built, the test output, anything unverified, and
> the Integration lines.
