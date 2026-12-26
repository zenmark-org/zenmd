# zen — UI design

Visual reference: [ui/mockup.html](ui/mockup.html) (static, open in a browser;
the buttons at the top right switch between the three views and the theme).
The mockup is the reference for spacing and look; this file is the reference
for behaviour. Implemented by the `ui/*` specs.

## Principles

- **UI consistency (a constraint on every design).** The same kind of thing looks
  and behaves the same everywhere. Before adding a view, reuse the pattern that
  already exists for its kind; a new pattern needs a reason in its spec.
  - **Settings:** every section uses the two-column frame. The left column holds the items, one per row, vertically (Theme, Navigation; Zoom, Motion…). The right column holds the selected item's controls, preview, help and actions. A section with nothing to list shows its empty text, or its failure text, in the left column, where the items would be. Nothing that lists items lives in the right column. A long left column may group its rows under headings (`.zen-settings-list-heading`, as Settings › Plugins does by category). Each heading is a disclosure button with its row count that folds the group; groups start folded except the selected item's, the arrow keys stop on headings and skip folded rows, and a group with no rows has none.
  - **Panels:** every Inspector tab uses the panel's two resizable columns and the same padding and header tools.
  - **Side panels:** a side panel is a column beside the page, on the side away from the sidebar, built on `kit/ui/src/shell/sidepanel.ts` (header with title, tools and ×; a resize edge; 280–560 px, remembered per panel). It is not in the view group: Settings, Export and the Inspector neither close it nor are closed by it. At most one is open. The page keeps 400 px; in a narrower window the panel takes the page's place until it is closed. The Agent panel is the first; a later one reuses the component.
  - **Heading rail:** the sidebar folded, on its side, 24 px (`kit/ui/src/nav/rail.ts`). While the sidebar is closed it shows the page's headings as short lines; its outline popover reuses the single-file outline rows (`outlineRows`).
  - **View buttons:** Settings, Export and the Inspector are one group that spans the sidebar footer and the top bar, so at most one is on and two views never overlap. Turning one on closes the view of the one that was on; clicking the one that is on closes its view. Settings and Export share one view and only move the mark. A new button joins the group through `addViewButton` (kit/ui `layout.ts`), with its `place` ("footer" or "top").
  - **Top bar actions:** Find (a magnifying glass), A− and A+ (a letter A with a minus or a plus: the reading text size, Settings › Accessibility › Text size, 2 px a click within 14–28 px, in every build with the reader), Edit (a pencil), Print (a printer), Agent (a speech bubble, the Agent panel, ⌥⌘A, with `agents`) and the Inspector (a window with a bottom panel and a `>_` prompt) are icon buttons at the right of the top bar, in that order, each only with its feature. They are the footer's icon buttons (size, focus ring and on style: `aria-pressed` for Find, `aria-expanded` for the Inspector). Every icon of the app comes from `kit/ui/src/shell/icons.ts`: 24 viewBox, 16px, stroke `currentColor` 1.5, no fill, round caps.
  - **States:** the same `aria-*` state means the same look everywhere. Active, selected, disabled, empty and error each have one style.
  - **Fix the pattern, not the instance.** When feedback hits one place, change the shared component so that every place that uses it changes together, and add a test that holds the rule for all of them.
- **Black and white.** No hue anywhere in the chrome. Buttons are grayscale.
  Colour only comes from the user's content (images, diagrams) and the three
  lint signal colours (wavy squiggles: red error, amber warning, blue suggestion)
  and the code colours (`--code-*`) used for syntax highlighting in the reader
  and the editor.
- **Editorial.** Body text in a serif; the app and built sites read at 94ch by default (about GitHub's column; Settings › Accessibility › Line width changes the app's);
  chrome in the system sans at small sizes. Generous whitespace, thin rules.
- **Yin and yang.** Light and dark themes are exact inversions of each
  other; the logo mark is the ☯ idea reduced to two shapes. Follows the
  system theme.
- **Quiet chrome.** One toolbar row, no icons without labels on first
  appearance, nothing moves unless the user moved it.

## Tokens (`frontend/src/styles/tokens.css`)

| Token | Light | Dark |
|---|---|---|
| `--bg` | `#ffffff` | `#0b0b0b` |
| `--bg-subtle` (sidebar, code) | `#f5f5f4` | `#161616` |
| `--fg` | `#111111` | `#ededed` |
| `--fg-muted` | `#6b6b6b` | `#9a9a9a` |
| `--rule` | `#e2e2e0` | `#2a2a2a` |
| `--btn-bg` / `--btn-bg-hover` | `#ececeb` / `#dededc` | `#232323` / `#303030` |
| `--btn-primary-bg` / `-fg` | `#111111` / `#ffffff` | `#ededed` / `#0b0b0b` |
| `--focus` | `#111111` | `#ededed` (2px outline, 2px offset) |

Type: `--font-body: "New York", "Iowan Old Style", "Palatino", Georgia, serif`
(17px/1.65); `--font-ui: -apple-system, "SF Pro Text", system-ui, sans-serif`
(13px); `--font-mono: "SF Mono", ui-monospace, Menlo, monospace` (0.88em).
Headings: body serif, weight 600, h1 2.1rem with a thin rule below.
Spacing scale 4/8/12/16/24/32/48. Radius 6px. No shadows except the modal.

## Views

### 1. Welcome (no folder open)

```
┌──────────────────────────────────────────────────────────┐
│                                                          │
│                          ☯                               │
│                         zen                              │
│                                                          │
│                  ┌──────────────────┐                    │
│                  │   Open a folder  │   primary button   │
│                  └──────────────────┘                    │
│              or drop a folder here · ⌘O                  │
└──────────────────────────────────────────────────────────┘
```

### 2. Reader (main view)

```
┌────────────┬─────────────────────────────────────────────┐
│ ☯ my-docs  │ README › Guides › Install      [🔍] [✎] [▤] │  top bar 44px
├────────────┼─────────────────────────────────────────────┤
│ README     │                                             │
│ ▾ Guides   │        Install                              │
│   Install ◂│        ─────────────────────────            │
│   Usage    │        Body text in serif, max 68ch,        │
│ ▸ API      │        centred in the pane…                 │
│            │                                             │
│ OTHER PAGES│                                             │
│   notes/a  │                                             │
└────────────┴─────────────────────────────────────────────┘
  sidebar 260px (resizable 200–400, ⌘\ toggles)
  top bar actions, right: Find (⌘F), A− A+ (text size), Edit (⌘E), Agent (⌥⌘A), Inspector (⌥⌘I)
```

- **Sidebar.** A 44px header with the folder's logo (`.zenmd.yml` `logo:`, else the mark), its title (the home page's first heading, else the folder name), Reload (⌘R: fetches the tree and renders the page again, keeping the scroll position and an editor's draft) and a × that closes the folder (both are one ghost header-button style, `.zen-sidebar-btn`); a footer with Settings (⌘,) and Export (⇧⌘B), each only with its feature (the Inspector is in the top bar); Settings › Appearance › Navigation puts the sidebar on the left or the right (ui/nav-panel). The cog opens a Settings page in the main pane (the sidebar stays; Esc or Back returns): the section list (Appearance, Configuration, Reader, Layouts, Plugins, Templates, Export, Developer, each only when its feature is in the build) on the left, and every section in two columns: its items on the left, the selected item's preview, help and actions on the right (ui/settings-layout). Export and the Developer switch work in place. What the build contains is the Inspector's Build tab. Tree of pages; a node with children has
  a disclosure triangle and is itself a page. Current page is marked with a
  filled background (`--btn-bg`) and `aria-current="page"`. "Other pages"
  lists files nothing links to. Arrow keys move, Enter opens, ←/→ collapse/expand.
  Right-click, ⌃-click, the context-menu key or ⇧F10 on a row opens an in-page
  menu (`role="menu"`: Open, Open in Editor, New Page Here…, Move Up/Down, Copy
  Path, Copy Link, Reveal in Finder, Hide from Sidebar; items the host lacks are
  left out). Pages drag within their siblings (a drop line, Esc cancels) and ⌥↑/⌥↓
  move one place; the order is saved as `nav.order` in the pages' frontmatter
  (ui/sidebar-menu). With a folder open, a *Pages | Files* switch (the Settings
  segment control) sits under the header, remembered per folder: Files shows the
  folder as it is on disk in the same tree rows (folders, pages, images, by file
  name, a page's title as the row's tooltip), with a
  muted "other" or "hidden" badge on pages the Pages view puts under Other pages
  or hides; images open in the image view, and there is no Move or drag
  (ui/files-view). A magnifying glass in the header (⇧⌘F, Edit › Search in
  Folder…) turns the sidebar into a search view: a field, Aa / ab / Hidden pages
  toggles and the results grouped by page in the tree's rows; a result opens its
  page at the match in the Find bar, and Esc brings the tree back
  (ui/folder-search).
- **One-file sidebar.** When one markdown file is open alone (`Workspace.single`, specs/app/single-file), the sidebar has no tree: it shows the page's outline in the tree's rows ("No headings" when empty) and a quiet Open Enclosing Folder button (`.zen-sidebar-btn`, ⇧⌘O). New Page, New from Blueprint, Export › Website and This folder's settings are greyed with the tip "Open a folder to use this".
- **Breadcrumb.** `Page.breadcrumb`, each crumb is a link, last one is plain
  text. Collapses the middle to `…` when it does not fit.
- **Page.** Rendered HTML in `<article class="zen-page">`. Internal links
  navigate in place and push history (⌘[ back, ⌘] forward). External links
  call `openExternal` (Go shows "Open https://… in your browser?"). Broken
  links are muted with a dotted underline and do nothing.
- **Selection menu.** Right-click or ⌃-click on text that is already selected, in
  the page or the editor's source, or Edit › Selection Actions… (⇧⌘A), opens the
  sidebar's in-page menu (`nav/menu.ts`) in three groups: Cut (editor), Copy, Copy
  as Quote; Add to This Folder's Dictionary and to My Dictionary (a word the spelling
  check marks), Open Term or New Glossary Term…; Find on This Page, Search in Folder
  (reader). What the build or the host lacks is left out. A word the spelling check marks
  needs no selection first: a right-click selects it and opens the menu. Any other
  right-click with nothing selected, or outside the selection, and any with ⇧ held gives
  the system's menu. A
  status line confirms, with Undo after a dictionary change (ui/selection-menu).
- **Agents.** With the `agents` feature and an agent in `config.yml` (a program, or a model
  server on this Mac with `endpoint:`), the selection menu adds Explain, Fix… and Ask…. Ask… opens a small dialog for the question. The
  first use of an agent shows what will be sent (`pre.zen-agent-sent`) and asks to
  Allow. The answer streams into the **Agent panel** beside the page (a side panel; it opens
  by itself, newest request first), with Stop, Copy, Try
  Again after a failure, and Replace (editor, Fix only, and only while the text is
  unchanged). The column is oldest at the top, newest at the bottom beside the box. At the
  bottom, a box ("Ask about this page…", ↩ sends, ⇧↩ new line, up to 8 lines) with the Page
  chip above it, a toggle that follows the page shown, holds a conversation whose follow-ups
  remember earlier turns; New Conversation is in the header and on ⌘N inside the panel. Edit… (editor only) asks for new text for
  the selection. In the editor the box has three modes beside Send (the reader has none, and its button reads Ask); the chip row names the agent on its right ("claude ▾", a menu of the agents with the default marked, chosen per window; plain text with one agent) (`.zen-choice` radios, ⌘1–⌘3): Ask, Edit and
  Insert. The target follows the cursor: the selection, else the section at the cursor, else the page; the chip
  reads "Selection: <n> words", "Section: <heading>" or "Page: <title>" (its ▾ menu widens it), and "At line n" in
  Insert. An Edit answer offers "Replace", "Replace Section" or "Replace Page (n lines changed)"; an
  Insert answer "Insert at Line n". A quiet line under the answer lists the problems the change would add
  ("Checking…" while it runs). An empty Ask sends "Explain this page.". An answer is rendered as markdown as it streams (the finished blocks, at most every 250 ms; the block being written stays plain) and once more when it ends
  (`.zen-page.zen-agent-rendered` at the panel's 14px UI font, through `host.preview` and `mountPage`); an Edit shows a
  line diff under a header "Lines 12–18: 3 removed, 4 added" (− struck through in the quiet colour, +, folded
  unchanged lines), whose range selects the lines in the editor, with a Preview toggle; an Insert is shown rendered,
  with a Source toggle. A
  leading reasoning section of any answer is folded as "Thinking". Editor windows have the same panel,
  through `createSidePanelHost`. Settings › Agents uses the Settings frame: agents on the left, details on
  the right, and `emptyDetail` text in the left column when there are none. The right column of every agent, and
  the empty state, ends with the **Connect row** (phase 3): an `h4.zen-plugin-section` "Let an agent read this folder", a hint,
  the setup command for the open folder (`claude mcp add zenmark -- zenmd mcp '<folder>'`, `.zen-agent-command`) and a
  Copy button (`.zen-btn` as the other actions, then a `role=status` line "Copied"); with no folder it says to open one and has no command.
  **Share with Agents** (with `agents`, needing no configured agent) ends the Agent group of the selection menu, in the page
  and the editor; its status line, "Shared with agents", has one button, Stop Sharing, as the dictionary's has Undo.
- **States.** Loading: keep the old page, show a 2px progress line under the
  top bar after 150 ms. Error: message in the page area with a Retry button.
  File changed on disk: page re-renders in place, scroll position kept.

- **New from Photo or File… (File menu, specs/engine/page-import).** The New
  Page dialog's frame, wider (960px): Template, Category and Name on top (Agent too
  when there is more than one), the original on the left (photos page with ‹ ›,
  each marked Recipe text or Dish photo; click to zoom) and the page on the
  right: To check as Inspector problem rows, then the rendered page with a Source
  toggle. The columns stack under 900px. Read, Stop, Try Again, then Save (⌘↩);
  Esc asks before it throws away a page that was read. A photo's first use shows
  the pictures in the Agent panel's permission dialog.

### 3. Editor

The editor opens in its own window (Edit or ⌘E on a page); the main window
keeps reading and follows the unsaved text live.

```
┌──────────────────────────────────────────────────────────┐
│ Install ●                                  [Split] [Done] │
├──────────────────────────────────────────────────────────┤
│ B  I  S  H1 H2  “ ”  •  1.  ☐  </>  🔗  ▦      ● 2 problems │  toolbar 36px
├───────────────────────────┬──────────────────────────────┤
│ 1 # Install               │ Install                      │
│ 2                         │ ───────                      │
│ 3 Run **zen** …           │ Run zen …                    │
│   source (mono, numbered) │ preview (as reader)          │
├───────────────────────────┴──────────────────────────────┤
│ Inspector (when open) · Problems tab                     │  editor column
└──────────────────────────────────────────────────────────┘
```

- **Split.** The `Split` button in the header, or ⇧⌘P, shows a rendered
  preview to the right of the source (below it when the window is narrower
  than 900px). Off by default; hidden for settings files. The choice and the
  divider position are remembered for the editor window.
- **Divider.** A 1px rule like the sidebar's resize edge. Drag it, or focus it
  and press ←/→ (↑/↓ when stacked) to move 5%; Home and End jump to the
  limits. The source keeps 20% to 80% of the space.
- **Preview.** `api.preview()` of the unsaved text, debounced 150 ms; the
  latest answer wins. It mounts like the reader, so plugin colours, diagrams
  and scripts work. Links in the preview do nothing.
- **Scroll sync.** The preview follows the source by proportion.
- **Source.** Line numbers, syntax colours and Vale squiggles. Problems are
  in the Inspector's Problems tab; the toolbar's count opens it.
- **Panels.** A new editor window opens with the source only (Split only when
  it was left on). Header order: dot, Split, Agent, Inspector, Done, as in the
  main window. Split stacks when the editor column, not the window, is
  narrower than 900px, so an open Agent panel can stack it.
- **Toolbar.** Bold ⌘B, italic ⌘I, strikethrough, H1, H2, quote, bullet list,
  numbered list, task, code, link ⌘K, table. Buttons are grayscale text
  glyphs with `aria-label` and a tooltip showing the shortcut. Each wraps the
  selection or toggles the line prefix.
- **Saving.** ⌘S saves. A dot `●` after the title marks unsaved changes.
  `Done` closes the window; with unsaved changes it asks Save / Discard /
  Cancel. If the file changes on disk while dirty, a bar offers
  "Reload from disk" or "Keep mine".

## Platforms

The app looks the same on macOS and Windows (specs/packaging/windows). Only three things differ, and they come
from `host.platform` in one place, `kit/ui/src/shell/platform.ts`; no view has its own Windows variant.

- **Window frame.** The system's: traffic lights on macOS, the Windows caption buttons on Windows.
- **Menu bar.** macOS has the global bar with the Zenmark menu. Windows has the bar in the window: File (with
  Settings… and Exit), Edit, View, Window and Help (Check for Updates…, About). `apps/zenmark/menu.go`,
  `menuSpecForOS`.
- **Shortcut labels.** Written once in the Mac's glyphs ("Export ⇧⌘B"); `keyLabel` shows "Export Ctrl+Shift+B" on
  Windows. `el` and `button` (`shell/dom.ts`) apply it to every text and title, so new labels need nothing; a title
  set by hand goes through `keyLabel`. The keys already accept Ctrl or ⌘ (`shell/keys.ts`).

## Accessibility

Landmarks: `nav` (sidebar), `header` (top bar), `main` (page/editor). All
controls reachable by keyboard with a visible focus ring. Contrast ≥ 7:1 for
text, ≥ 3:1 for rules that carry meaning. Respects `prefers-reduced-motion`,
`prefers-contrast: more` and `prefers-color-scheme`.

Settings › Accessibility (ui/accessibility, in every build) adds per-machine options for every window: Zoom (75–200%, also View › Zoom In/Out/Actual Size, ⌘+ ⌘− ⌘0), Reduce motion and Increase contrast (System or On), and, with the reader, the page's text size, font, line spacing, line width and link underlines. They are attributes on `<html>` (`data-reduce-motion`, `data-contrast`, `data-link-underline`) and the variables `--zen-text-size`, `--zen-text-font`, `--zen-line-height` and `--zen-measure`, in the app's `shell.css` only: built sites, print and PDF keep the document's own look.
