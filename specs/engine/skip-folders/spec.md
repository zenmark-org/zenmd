# engine/skip-folders

| | |
|---|---|
| Status | specified |
| Target version | next minor (see docs/wiki/VERSIONING.md) |
| Branch | `feature/engine-skip-folders` |
| Wave | 115 |
| Depends on | app/reader-copy |
| Owns | `engine/folderskip/**`, `engine/config/skip.go`, `engine/config/skip_test.go`, `engine/workspace/workspace.go` (the `skipDir` rule only), `engine/watch/watch.go` (`ignoredName` only), `engine/readerfiles/**`, `internal/cli/files.go`, `internal/cli/files_test.go`, `kit/ios/bridge/readerfiles.go`, `kit/ios/bridge/readerfiles_test.go`, `kit/ios/Sources/ZenmarkKit/Mirror.swift`, `apps/ios/Tests/**` |

## Purpose

A hardware or code project with hundreds of build, library and environment folders opens on the iPad in seconds, not minutes. The same folders are left out of the Mac's page scan, search, watcher and exports. One rule in the engine decides which folders are left out, and the user can add their own in `.zenmd.yml`.

Why: the user's WIFI-Radio project has more than 600 folders. The iPad lists each of them over Samba, one round trip each, before it copies a page, and a share that is slow to list a large folder looked unreachable.

## Behaviour

1. **One rule.** `folderskip.Rule.Skip(path, names)` decides whether a folder is left out, with everything in it. `path` is the folder's path from the root and `names` is the list of what is directly in it. The page scan (`engine/workspace`), the watcher (`engine/watch`), `engine/readerfiles`, `zenmd files` and the iPad all use it, so they never disagree.
2. **Folders left out by name** (as today): dot folders, `node_modules`, `vendor`, and the top-level `exports`. Added: `__pycache__`.
3. **Folders left out by what is in them** (generated folders): a folder whose own listing has `CACHEDIR.TAG` (the cache-directory standard that cargo, pip and others write), `pyvenv.cfg` (a Python environment), `CMakeCache.txt` (a CMake or ESP-IDF build) or `CMakeFiles`. The folder's own listing is read, but none of its subfolders are.
4. **The user's own:** a `skip:` key in `.zenmd.yml` lists folder globs from the root (`firmware/build`, `cad/**/backups`, `*-backups`). A glob without a `/` matches a folder name at any depth. A skipped folder is not walked, not shown, not watched, not exported, and never copied to the iPad.
5. **A page that refers into a skipped folder** still gets that one file on the iPad (as `export.exclude` does in app/reader-copy). The folder itself is not walked: the file is fetched by its path.
6. **The iPad decides before it goes down.** The iPad first copies the root `.zenmd.yml` (one read). For each folder it lists, it asks the engine through the bridge whether to go down into each subfolder, giving the folder's own names. The question is answered from the local copy's settings, with no round trip to the share.
7. **Several folders at once.** The iPad lists up to 8 folders of the share at the same time. The count in "Reading the folder… N folders" still goes up one by one.
8. **`zenmd files --folders`** prints the folders the walk visits, grouped by top-level folder with a count, plus the folders left out and why (`name`, `generated: CMakeCache.txt`, `skip: firmware/build`). It shows the user what to add to `skip:`. `zenmd files --skip <glob>` (repeatable) adds globs for one run, the same way the config key does.
9. **Nothing new to set up.** A project with no `skip:` key gets rules 2 and 3.

## Architecture

- `engine/folderskip`: `Rule` (built-in names, markers, user globs), `Load(cfg config.Site)`, `Skip`. No imports outside `engine/config` and the standard library.
- `engine/config/skip.go`: parses the `skip:` key into `Site.Skip []string`, rejecting absolute paths and `..`.
- `engine/workspace` and `engine/watch` call `folderskip` instead of their own `skipDir` and `ignoredName`. The page scan already reads each folder, so markers cost nothing extra.
- `engine/readerfiles` uses the same rule, and its own `SkipDir` copy goes.
- Bridge: `Call(id, "skipFolder", {"path":"a/b","names":[…]})` returns `{"skip":true,"why":"generated: CMakeCache.txt"}`. The rule is loaded once per open from the copy's settings.
- `Mirror.swift`: the walk becomes a queue of folders listed by up to 8 workers inside the one `NSFileCoordinator` read. For each subfolder, it asks `skipFolder` before going down. The Swift copy of the skip rule goes.

## Interfaces

```go
package folderskip

type Rule struct{ /* unexported */ }

func Load(site config.Site) Rule
func (r Rule) With(globs ...string) Rule
// Skip reports whether the folder at path (slash-separated, from the root) is left out, given the
// names directly in it. why is "name", "generated: <marker>" or "skip: <glob>".
func (r Rule) Skip(path string, names []string) (skip bool, why string)
```

- Config: `skip: [<glob>, …]` in `.zenmd.yml`.
- CLI: `zenmd files [folder] [--step 1|2|3] [--json] [--folders] [--skip <glob>]…`
- Bridge: `skipFolder` as above.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | page scan, watcher, readerfiles agree | `engine/folderskip/folderskip_test.go: TestOneRuleEverywhere` |
| 2 | built-in names | `TestSkipByName` |
| 3 | markers, each of the four | `TestSkipGenerated` |
| 4 | `skip:` globs, with and without `/`, `**` | `TestSkipGlobs`, `engine/config/skip_test.go: TestSkipKey` |
| 4 | absolute and `..` globs rejected | `TestSkipKeyRejectsOutside` |
| 5 | a referenced file in a skipped folder is copied | `engine/readerfiles: TestReferenceIntoSkipped`, `apps/ios/Tests/MirrorTests: testReferenceIntoSkippedFolder` |
| 6 | the iPad does not list a skipped folder's subfolders | `MirrorTests: testGeneratedFolderNotWalked` (counts listings) |
| 7 | parallel listing gives the same copy as one at a time | `MirrorTests: testParallelListingSameCopy` |
| 8 | `zenmd files --folders` and `--skip` | `internal/cli/files_test.go: TestFilesFolders`, `TestFilesSkipFlag` |
| 9 | no `skip:` key: only rules 2 and 3 | `TestNoSkipKey` |

Edge cases: a marker file in the root folder (the root is never skipped, only a warning); a skipped folder containing a page linked from the sidebar's `nav` (the link shows as missing); glob case on a case-insensitive share; a folder named like a marker file.

## UI

No new view. The page list's foot keeps "Reading the folder… N folders" (app/reader-copy). The Mac's Files view and sidebar no longer show skipped folders. That's the same pattern as dot folders today.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| a `skip:` glob reaching outside the folder | absolute paths and `..` rejected at parse | `TestSkipKeyRejectsOutside` |
| a marker hiding real pages by accident | `zenmd files --folders` names every skipped folder and why | `TestFilesFolders` |
| parallel reads breaking the coordinated read | all listings run inside the one `NSFileCoordinator` block; the copy is compared with a serial run | `testParallelListingSameCopy` |

## Notes

- **Out of scope:** `.gitignore`. Rules 3 and 4 cover the same folders with much less code. Remembering folder listings between opens.
- **Integration (done by the lead at merge):**
  - the `skip` line in the config parser and `docs/public/zenmd` config reference;
  - the `zenmd files` reference row gains `--folders` and `--skip`, then regenerate `cli.md`;
  - `engine/boundary_test.go` adds `engine/folderskip`;
  - the `apps/ios/README.md` line names `skip:`.
- **App Store / sandbox:** none; the reads are the same, just fewer.
- **Changelog:** "Build, cache and environment folders (with CACHEDIR.TAG, pyvenv.cfg or CMakeCache.txt) and folders listed under skip: in .zenmd.yml are left out everywhere: the page scan, search, exports and the iPad copy; the iPad lists folders 8 at a time; zenmd files --folders shows what is walked and what is left out (engine/skip-folders)."

## Prompt

> Implement `specs/engine/skip-folders/spec.md` following the rules in `specs/README.md`, in the worktree `../zen-worktrees/engine-skip-folders`. Context: the iPad's copy (`specs/app/reader-copy/spec.md`, `kit/ios/Sources/ZenmarkKit/Mirror.swift`) lists every folder of a Samba share before it copies a page. In a project with more than 600 folders, that takes minutes. Replace the three copies of the skip rule (engine/workspace `skipDir`, engine/watch `ignoredName`, engine/readerfiles `SkipDir`, plus the Swift `skips`) with one `engine/folderskip` rule that the iPad asks through the bridge. Done when every test in the table passes, `zenmd files --folders` on a fixture with an ESP-IDF-like `build/` (CMakeCache.txt plus 300 subfolders) shows the folder left out, the iPad walk on that fixture lists fewer than 10 folders, and the checks in CLAUDE.md pass.
