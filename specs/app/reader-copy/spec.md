---
layout: spec
status: done
wave: 114
depends-on: [app/ipad-reader, kit/ios]
owns: ["engine/readerfiles/**", "internal/cli/files.go", "internal/cli/files_test.go", "kit/ios/bridge/readerfiles.go", "kit/ios/bridge/readerfiles_test.go", "kit/ios/Sources/ZenmarkKit/Mirror.swift", "kit/ios/Sources/ZenmarkKit/Library.swift", "kit/ios/Sources/ZenmarkKit/PageView.swift", "kit/ios/Sources/ZenmarkKit/Engine.swift", "apps/ios/Tests/**"]
target: Later
branch: feature/app-reader-copy
---
# app/reader-copy

## Purpose

The iPad copies only what a reader can show: pages, the files pages use, and
pictures, with pages first. A folder that also holds code, CAD files, builds or
`node_modules` opens in seconds over a server share, and the copy stays small.

## Behaviour

1. **Folders left out.** The copy skips the folders the engine already leaves out
   of a folder's pages: dot folders (`.git`), `node_modules`, `vendor`, and the
   top-level `exports` folder. The folder's `.zenmd.yml` is still copied.
2. **What a reader needs.** A file is copied when it is one of:
   - a page: `.md`, `.markdown`;
   - data that blocks read: `.yml`, `.yaml`, `.csv`, `.tsv`, `.json`, `.lini`, `.mmd`;
   - a picture: `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.svg`, `.avif`, `.heic`;
   - a document pages link to: `.pdf`;
   - any other file a page refers to (item 3).

   Everything else is left out: `firmware/main.c`, `enclosure/box.FCStd`, a zip.
3. **Files pages refer to.** The engine reads the pages and lists every file in
   the folder they refer to: link and image targets, a block's file attributes
   (`src=`, `file=`, `path=`), a fence's file (` ```lini path/x.lini `), and an
   include. A page that shows `firmware/main.py` in a code block gets that file
   copied though `.py` is not in item 2. References that leave the folder, or
   point at http and other schemes, are ignored.
4. **Same exclusions as publishing.** Paths that match `export.exclude` in
   `.zenmd.yml` are not copied, unless a page refers to them.
5. **Pages first.** The first open of a folder copies in three steps and shows
   the folder after the first:
   1. pages, data and `.zenmd.yml`;
   2. the other files pages refer to;
   3. pictures and documents.

   "Copying… 120 pages" shows during step 1, then the list and the page appear,
   and "Getting pictures… 40" sits at the foot of the list until step 3 is done.
6. **A picture still on its way** shows its alt text in a light box of the
   picture's size when known. When it arrives, it appears in the open page
   without the page reloading or moving.
7. **Updates** run the same steps on changed files only, in the background
   (app/ipad-reader item 10). A file that is no longer needed, because its page
   stopped referring to it or it now matches `export.exclude`, is removed from the
   copy.
8. **The same list on the Mac.** `zenmd files [folder]` prints the files a reader
   needs, one per line, in copy order (step 1, 2, 3), so the rule can be checked
   or used with rsync. `--json` gives `{"pages":[…],"referenced":[…],"pictures":[…],"skipped":N}`.
   `--step 1|2|3` prints one step.

## Architecture

```text
source folder (SMB, Working Copy, iCloud)
  │ Swift: walk with the folder rules of item 1, copy step 1 by extension
  ▼
copy on the iPad ── engine opens it ── bridge "readerFiles" (engine/readerfiles on the copy's pages)
  │ Swift: copy step 2 (the referenced files that exist in the source), then step 3
  ▼
the page list and pages, then pictures as they arrive
```

- `engine/readerfiles` (new, public, no cgo): the rules of items 1 to 4 and the
  reference scan of item 3, on an `fs.FS`. It reuses `engine/workspace`'s folder
  rule (`skipDir`, made reachable as an exported function there only if needed:
  then that one line is an Integration line) and the engine's markdown parser
  for links, images, directives and fences, never a second parser.
- `internal/cli/files.go`: `zenmd files`.
- `kit/ios/bridge/readerfiles.go`: the `readerFiles` call, returning the
  referenced paths for the open session.
- Swift: `Mirror.swift` does the steps; `Library.swift` shows the folder after
  step 1 and the counts; `PageView.swift` swaps in pictures as they arrive (a
  message to the page: for each `img` whose file arrived, set its `src` again).

Added after the first try on a Samba share: while a folder opens, the foot of the list says what it waits for: "Finding the folder…", "Reading the folder… N folders", then "Copying… N pages". A share that gives no answer for 15 seconds, before it has listed a folder, counts as out of reach (after it answered: 2 minutes without a sign), with Try Again; a copy still stuck on the server holds up the next try at most 30 seconds (tests `testStagesShown`, `testSilentFolderTimesOut`, `testStepsInOrder`).

## Interfaces

```go
// engine/readerfiles
type Step int // 1 pages and data, 2 referenced, 3 pictures and documents
type List struct {
    Pages      []string // step 1, folder-relative, slash-separated, sorted
    Referenced []string // step 2: referred to by pages and not already in step 1 or 3
    Pictures   []string // step 3
    Skipped    int      // files left out
}
func Needed(fsys fs.FS, exclude []string) (List, error)       // walks fsys
func References(fsys fs.FS, pages []string) ([]string, error) // item 3 only, for a partial copy
func Wanted(path string) (Step, bool)                          // by name and extension (items 1, 2)
func SkipDir(name string, atRoot bool) bool                    // item 1
```

```text
bridge.Call(id, "readerFiles", "{}") → {"referenced": ["firmware/main.py", …]}
zenmd files [folder] [--step 1|2|3] [--json]
```

## Tests

Written first and committed failing.

| # | Behaviour | Test |
|---|---|---|
| 1 | folders left out, settings kept | `engine/readerfiles/readerfiles_test.go: TestSkipsFolders` |
| 2 | wanted types; others left out | `TestWantedByExtension` |
| 3 | references: links, images, src/file/path attributes, lini fence, include; outside and http ignored | `TestReferences`, `TestReferencesStayInFolder` |
| 4 | export.exclude, unless referenced | `TestExcludeUnlessReferenced` |
| 5 | steps in order, folder shown after step 1 | `apps/ios/Tests/MirrorTests.swift: testStepsInOrder`; `LibraryTests.swift: testFolderShownAfterPages` |
| 6 | picture swapped in without reload | `PageLoadTests.swift: testPictureArrivesWithoutReload` |
| 7 | updates copy changed files, remove unneeded ones | `MirrorTests.swift: testUpdateRemovesUnneeded` |
| 8 | zenmd files, --json, --step | `internal/cli/files_test.go: TestFilesCommand` |
| — | the bridge call | `kit/ios/bridge/readerfiles_test.go: TestReaderFilesCall` |
| — | the Electronics blueprint's example: firmware C files and KiCad left out, parts.yml and breadboards in, a referenced .py in | `TestElectronicsExample` (built with `sitetemplates` into a temp folder) |

Edge cases: a reference with `../` that stays inside the folder; a reference to a
folder (ignored); a URL-encoded path (`my%20file.png`); a picture referenced by a
page and also in step 3 (copied once, in step 3); 5,000 files in `node_modules`
(not visited at all); a symlink that leaves the folder (not followed).

## UI

- **Reuses:** the foot line of the page list from app/ipad-reader ("Updating…"),
  now also "Getting pictures… N"; the start screen's opening state.
- **New:** the light box for a picture on its way, in the page's own image style
  (black and white tokens, the alt text in the caption style).
- **States:** copying pages; folder shown, pictures coming; all copied; a picture
  that failed to copy (stays as the box, with the alt text).
- **Accessibility:** the box keeps the image's alt text for VoiceOver.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| a page refers outside the folder (`../../secret`) and the copy fetches it | references are cleaned and must stay inside the folder; symlinks out are not followed | `TestReferencesStayInFolder` |
| a crafted page lists huge numbers of references | references are de-duplicated and capped at 10,000 per folder, with a warning | `TestReferenceCap` |
| a removed reference leaves a stale private file in the copy | updates remove files no longer needed | `testUpdateRemovesUnneeded` |

## Notes

- **Out of scope:** copying on demand while a page renders; a per-folder include
  list; the Mac app (it reads folders in place).
- **Integration (lead, at merge):**
  - `engine/boundary_test.go`: `engine/readerfiles` in the public package list.
  - `internal/cli/cli.go`: `case flags && first && arg == "files": return runFiles(args[i+1:], cwd, stdout, stderr)`.
  - `internal/cli/reference.go`: the `zenmd files [folder] [--step 1|2|3] [--json]` row; regenerate `docs/public/zenmd/reference/cli.md`.
  - `engine/workspace`: export `SkipDir` if `engine/readerfiles` needs it (one line, plus its use in `skipDir`).
  - `apps/ios/README.md`: one line under "Read a git repository on the iPad": only pages, the files they use and pictures are copied.
- **App Store / sandbox:** none.
- **Changelog:** `Zenmark for iPad copies only what a reader needs, pages first: pages, the files they refer to and pictures, never code, CAD files or node_modules; zenmd files lists them (app/reader-copy).`

## Prompt

> Implement `specs/app/reader-copy/spec.md` following the rules in
> `specs/README.md`, in the worktree you are given. Read `specs/app/ipad-reader/spec.md`,
> `engine/workspace/workspace.go` (skipDir and the scan), the engine's markdown
> parsing used by `engine/render`, `kit/ios/bridge/*.go`, and
> `kit/ios/Sources/ZenmarkKit/{Mirror,Library,PageView,Engine}.swift` with
> `apps/ios/Tests` first. Tests first, committed failing. You may build with
> `apps/ios/build.sh zenmark`, `xcodebuild build` and run `xcodebuild test` on an
> iPad simulator; never `task ios:*`, never a real device. Done when the Go
> checks in CLAUDE.md, `go test -tags appstore ./apps/ios/... ./kit/ios/...` and
> the Swift tests pass, and the report has the Integration lines, timings for the
> Electronics example (first open, all steps) and what only a real iPad can show.
