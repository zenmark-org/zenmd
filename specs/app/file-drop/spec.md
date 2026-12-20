# app/file-drop

| | |
|---|---|
| Status | specified |
| Target version | 0.11.0 (MINOR: a new way to open; nothing changes for pages) |
| Branch | `feature/app-file-drop` |
| Wave | 90 |
| Depends on | app/single-file (Open With and File › Open… open a folder or one file) |
| Owns | `kit/desktop/filedrop.go` (new) + `filedrop_test.go`, the main window's options and the drop listener in `kit/desktop/run.go`, `kit/ui/src/shell/filedrop.ts` (new) + `filedrop.test.ts` + `filedrop.css` (new), the call in `apps/zenmark/frontend/src/main.ts`, `examples/demo/features/open-a-file.md`, `docs/public/zenmd/how-tos/open-one-file.md` |

## Purpose

Drag a folder or a markdown file from Finder onto the Zenmark window to open
it, the same way File › Open… (⌘O) and Finder's Open With open it.

## Behaviour

1. **Where a drop is taken.** The main window accepts files dragged from the
   system (Finder, the desktop, a Dock stack) anywhere in the window: the
   welcome screen, the sidebar, the page and the panels. Editor windows don't
   take file drops (the system shows its "no drop" cursor there).
2. **A folder** opens as the workspace, as File › Open… opens a folder.
3. **A markdown file** (`.md`, `.markdown`, any case) opens alone, without its
   folder, as File › Open… and Open With open one (app/single-file 2). Open
   Enclosing Folder then opens its project.
4. **Unsaved changes.** Editor windows close first, each asking about unsaved
   changes, as Open With does. If one keeps its changes, nothing opens and the
   current folder stays.
5. **Several items.** The first dropped item that is a folder or a markdown
   file opens, in the order the system gives them. The others are ignored.
6. **Nothing that can open.** When no dropped item is a folder or a markdown
   file (an image, a PDF, a missing path), nothing changes and a warning
   says "Could not open" with "Drop a folder or a markdown file."
7. **While dragging.** While files are dragged over the main window, the
   window shows a drop state: a thin outline inset from the window's edge and
   a centred label "Drop to open". It goes when the drag leaves or the files
   are dropped. It shows nothing for drags inside the page (text in the
   editor, a sidebar row being reordered).
8. **Command line.** Nothing new: `zenmd <path>` already opens a folder or a
   file. The drop calls the same code as Open With (`Options.OpenWith`).

## Architecture

- **Go (`kit/desktop`).** `Run` sets `EnableFileDrop: true` on the main window
  when `Options.OpenWith` is set, and listens for
  `events.Common.WindowFilesDropped` on that window. The listener runs
  `handleDrop` in a goroutine with `e.Context().DroppedFiles()`.
  `handleDrop` picks the path with `pickDropped` (folder or markdown file,
  using `os.Stat`), then follows `handleOpenWith`'s steps without its
  `launchArg` check (a drop is never one of the process's own arguments):
  close editors, `o.OpenWith(path)`, emit `o.OpenedEvent`. Editor windows
  keep `EnableFileDrop` false.
- **Wails runtime.** On macOS a native view over the webview takes only file
  drags (`NSFilenamesPboardType`) and hands the paths to
  `window._wails.handlePlatformFileDrop`, which sends them to Go only when
  the point is inside an element with `data-file-drop-target`. While a file
  drag hovers such an element the runtime adds `file-drop-target-active` to it.
- **Frontend (`kit/ui`).** `installFileDrop(root)` marks `root` (the app's
  `document.body`) with `data-file-drop-target` and appends the drop-state
  element. CSS shows it only under `.file-drop-target-active`. The app's
  `main.ts` calls it once at start.

## Interfaces

```go
// kit/desktop/filedrop.go
// pickDropped returns the first path that is a folder or a .md/.markdown file, "" if none.
func pickDropped(files []string, stat func(string) (fs.FileInfo, error)) string
// handleDrop opens what was dropped on the main window (behaviour 2–6).
func handleDrop(files []string, o Options, closeEditors func() bool, emit func(string, any), warn func(title, msg string))
```

```ts
// kit/ui/src/shell/filedrop.ts
/** Marks root as the window's file drop target and adds the "Drop to open" state; returns an uninstall. */
export function installFileDrop(root: HTMLElement): () => void;
export const DROP_TARGET_ATTR = "data-file-drop-target";
export const DROP_ACTIVE_CLASS = "file-drop-target-active";
```

No new event: the window gets `workspace:opened`, as with Open With.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 2 | a folder is picked | `kit/desktop/filedrop_test.go: TestPickDroppedFolder` |
| 3 | `.md`/`.markdown` in any case is picked; `.txt`, `.png` are not | `TestPickDroppedMarkdown` |
| 5 | first openable item wins over earlier non-openable ones | `TestPickDroppedFirstOpenable` |
| 6 | nothing openable or missing paths: "" | `TestPickDroppedNone` |
| 2–3 | handleDrop opens the picked path and emits the payload | `TestHandleDropOpens` |
| 4 | an editor keeps its changes: OpenWith not called, nothing emitted | `TestHandleDropEditorCancels` |
| 6 | nothing openable: warning "Could not open" / "Drop a folder or a markdown file.", editors not asked | `TestHandleDropNothingToOpen` |
| — | OpenWith error: warning with its message | `TestHandleDropOpenError` |
| — | a drop of a path also in os.Args still opens (no launchArg check) | `TestHandleDropIgnoresLaunchArgs` |
| 1, 7 | installFileDrop sets the attribute and adds one hidden, aria-hidden label "Drop to open"; uninstall removes both | `kit/ui/src/shell/filedrop.test.ts` |
| 7 | the label shows only under `.file-drop-target-active`, uses tokens only and has no transition under reduced motion | `filedrop.test.ts` (CSS text checks, as `css.test.ts` does) |

Edge cases: an empty drop list; a symlink to a folder (Stat follows it);
a folder named `notes.md` (a folder, opens as a folder).

## UI

- **Drop state:** a fixed, full-window layer with `pointer-events: none`, an
  inset outline of `1px` dashed `var(--fg)` (or the shell's rule token) and a
  centred label in the UI font at the small chrome size on `var(--bg)`. No
  hue. Hidden (`display: none`) unless the root has `file-drop-target-active`.
  No animation; `prefers-reduced-motion` has nothing to turn off, and no
  transition is added.
- **Accessibility:** the layer is `aria-hidden="true"`; dragging files is a
  pointer action and File › Open… (⌘O) stays the keyboard way.
- **UI consistency:** reuses the shell's tokens and the "one style per state"
  rule; there's no existing drop pattern for whole-window drops. The sidebar's
  reorder line (`.zen-nav-drop`) is for rows and stays as it is.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A drop opens something other than a folder or markdown | `pickDropped` takes only folders and `.md`/`.markdown`; `OpenWith` resolves it through `cli.Resolve` as Open With does | `TestPickDroppedMarkdown`, `TestPickDroppedNone` |
| The page's own content (a plugin script) fakes a drop to make Go open a path | The `FilesDropped` call takes paths from the page. A page script can already call the Wails runtime, so this adds the same reach as Open With: it opens only a folder or markdown file, read-only, closing editors with the usual prompt. Plugin scripts run in the page under the CSP the app already sets; the drop opens nothing that File › Open… couldn't. | `TestHandleDropNothingToOpen` (non-openable paths open nothing) |
| Sandbox (App Store): no access to a dropped path | A file dropped from Finder carries a sandbox extension for the dragged items, as Open With does; Open With's path (`openFileWithAccess`) is reused through `OpenWith` | not testable here; checked in the packaged app |

## Notes

- **Out of scope:** importing (copying) dropped files into the open folder;
  dropping images into the editor; drops on editor windows; several windows.
- **Integration (done by the lead at merge):** none beyond the owned paths.
- **App Store / sandbox:** see Security; no entitlement change.
- **Changelog:** `- Drag a folder or a markdown file onto the Zenmark window to open it, as File › Open… does: a folder opens as the workspace, a file opens alone (app/file-drop).`

## Prompt

> Implement `specs/app/file-drop/spec.md` following the rules in
> `specs/README.md` and CLAUDE.md's subagent rules. Work only in your
> worktree and your owned paths; tests first, committed failing; no new
> dependencies or downloads; never launch the app, run `task install`,
> `task package` or `task release`, start servers, push, or touch `main`.
> Context: `kit/desktop/run.go` already handles Finder's Open With
> (`handleOpenWith`); reuse its steps. Wails v3.1.0's file drop:
> `application.WebviewWindowOptions.EnableFileDrop`,
> `win.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) { e.Context().DroppedFiles() })`,
> and the `data-file-drop-target` attribute / `file-drop-target-active`
> class in the runtime (`@wailsio/runtime` window.ts). Frontend CSS follows
> docs/wiki/UI.md tokens. Done when the tests in the table pass, `go vet
> ./kit/... && go test ./kit/...` and `cd apps/zenmark/frontend && npx tsc
> --noEmit && npx vitest run` pass, and the demo page and how-to mention the
> drop.
