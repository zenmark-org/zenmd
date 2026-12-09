# engine/release-import

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 |
| Branch | `feature/engine-release-import` |
| Wave | 82 |
| Depends on | none (issue #39's generated CLI reference is merged) |
| Owns | `engine/releases/**` (new), `internal/cli/release.go` and `internal/cli/release_test.go` (new), `docs/public/zenmd/how-tos/publish-release-notes.md` (new) |

## Purpose

`zenmd release import` turns a Keep a Changelog file into release pages: one
page per version and one for the unreleased changes. Run again, it updates the
pages it made and never touches a page someone edited. It closes #38.

## Behaviour

### Reading the changelog

1. **Sections.** A section starts at a level-2 heading of the form
   `## [x.y.z] - YYYY-MM-DD` or `## x.y.z - YYYY-MM-DD`. Brackets are optional,
   and the date is ISO.
   - `## [Unreleased]` (any case) is the unreleased section.
   - Other level-2 headings, and everything before the first section, are
     ignored.
2. **A version** must be semver (`1.2.3`, optionally with `-alpha.1`-style
   pre-release text).
   - A section whose version is not semver, or that has no valid date, is skipped.
     Each skip is a warning that names the line.
   - Two sections with the same version: the first wins, and the second is a
     warning.
3. **The body** of a section is everything up to the next level-2 heading.
   - Its `### Added`, `### Changed`, `### Fixed`, `### Removed`,
     `### Deprecated` and `### Security` headings become `## …` headings on the
     page. Any other `###` heading also moves up one level.
   - Text before the first `###` heading becomes the page's opening paragraph.
   - Link reference definitions at the end of the file (`[0.8.0]: https://…`)
     are not copied.
4. **Links** inside the body are copied as written. Relative links that worked
   from the changelog's folder are rewritten to work from the page's folder.

### Writing pages

5. **One page per version:** `<folder>/v<version>.md`, with this frontmatter:
   `layout: release`, `version: "<version>"`, `date: <date>`, and
   `generated: zenmd release import`.
   - The body comes from 3.
   - The page has no H1, because the release layout's title is the version
     (the H1 is the title; see docs/wiki/PLAN.md).
   - The page passes the `release-notes` page template with no problems.
6. **The unreleased page:** `<folder>/unreleased.md`, with `version: Unreleased`,
   no date, `draft: true` and `generated: zenmd release import`.
   - Exports leave it out unless drafts are included.
   - When the Unreleased section is empty or missing, the page is not written. A
     generated `unreleased.md` left from an earlier run is removed.
7. **Hand-edited pages are kept.** A generated page stores `source-hash`, the
   SHA-256 of the body it was written with.
   - On the next run, a page is rewritten only when it still has `generated:`
     and its current body has that hash. That means nobody edited it.
   - A page without `generated:`, or an edited one, is left alone. The run
     reports it as "kept (edited by hand)".
   - `--force` rewrites edited generated pages, but never pages without
     `generated:`.
8. **The index.** If `<folder>/index.md` contains the markers
   `<!-- generated: zenmd release import -->` … `<!-- end generated -->`, the
   list between them is rewritten.
   - Each version is listed, newest first by semver, as
     `- [v1.2.3](v1.2.3.md): <date>`.
   - Unreleased comes first if its page exists.
   - Without markers, the index is not touched, and the run says how to add them.
9. **A dry run.** `--dry-run` prints what would be written, kept and removed,
   and writes nothing.
10. **Report.** The run prints one line per page: `wrote`, `updated`,
    `unchanged`, `kept (edited by hand)` or `removed`. It ends with a count.
    - Warnings go to stderr.
    - The exit code is 0, or 1 when the changelog cannot be read or has no
      sections.
11. **Atomic writes.** Each file is written with `internal/atomicfile`. A failure
    leaves the old file.

### Options (CLI first)

12. `zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]`,
    run in a workspace folder (the current folder, or the folder that holds
    `.zenmd.yml`).
    - `changelog` defaults to the config key `releases.changelog`, then
      `CHANGELOG.md`.
    - `--folder` defaults to `releases.folder`, then `releases`.
13. **Config keys** in `.zenmd.yml`:
    `releases: { changelog: CHANGELOG.md, folder: releases }`. Both are paths
    relative to the workspace. Unknown keys under `releases:` are page-config
    warnings, as for other keys.
14. The command is in `zenmd help`, so the generated CLI reference
    (`zenmd help --markdown`, #39) lists it.

## Architecture

- **`engine/releases`** (pure, no I/O but `fs.FS` reads):
  - `Parse(src []byte) (Changelog, []Warning)`.
  - `Page(r Release, relFix func(string) string) []byte`.
  - `Plan(cl Changelog, existing map[string][]byte, force bool) []Action`.
  - `IndexList(cl Changelog, hasUnreleased bool) string`.
  - Semver comparison is a small local helper. There is no new dependency.
- **`internal/cli/release.go`:** parses the flags, finds the workspace and its
  config (`engine/config`), reads the files, runs `Plan`, writes with
  `internal/atomicfile`, and prints the report.
- **Config:** the `releases:` key is read through `engine/config`. Adding the
  key to the config schema is an integration line, because `engine/config/config.go`
  is shared.
- The app gets no UI in this spec. A menu item or a Settings action can come
  later, and would call the same `engine/releases` code.

## Interfaces

```go
package releases

type Release struct {
    Version string // "1.2.3", or "Unreleased"
    Date    string // "2026-11-25"; "" for Unreleased
    Intro   string // markdown before the first ### heading
    Body    string // markdown with ### lifted to ##
    Line    int    // line of the ## heading in the changelog
}

type Changelog struct {
    Unreleased *Release
    Releases   []Release // in file order
}

type Warning struct{ Line int; Message string }

type ActionKind string // "write", "update", "unchanged", "keep", "remove"

type Action struct {
    Kind ActionKind
    Path string // relative to the folder, e.g. "v1.2.3.md"
    Data []byte // for write and update
    Why  string // for keep: "edited by hand" or "not generated"
}

func Parse(src []byte) (Changelog, []Warning)
func Page(r Release, relFix func(link string) string) []byte
func Plan(cl Changelog, existing map[string][]byte, force bool) []Action
func IndexList(cl Changelog, hasUnreleased bool) string
func UpdateIndex(index []byte, list string) (out []byte, ok bool) // ok=false: no markers
```

CLI: `zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]`.
Config: `releases.changelog`, `releases.folder`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Section headings, with and without brackets; Unreleased | `engine/releases/parse_test.go: TestParseSections` |
| 2 | Bad version, missing date and duplicates give warnings | `engine/releases/parse_test.go: TestParseWarnings` |
| 3 | ### lifted to ##, intro kept, link definitions dropped | `engine/releases/parse_test.go: TestParseBody` |
| 4 | Relative links rewritten for the page's folder | `engine/releases/page_test.go: TestRelativeLinks` |
| 5 | Page frontmatter, no H1, passes the release-notes template | `engine/releases/page_test.go: TestPageShape`, `internal/cli/release_test.go: TestImportedPagesCheckClean` |
| 6 | Unreleased page is a draft; removed when the section empties | `engine/releases/plan_test.go: TestUnreleased` |
| 7 | Edited and non-generated pages kept; --force | `engine/releases/plan_test.go: TestKeepsEdited` |
| 8 | Index list between markers, newest first; no markers left alone | `engine/releases/index_test.go: TestIndexList` |
| 9 | --dry-run writes nothing | `internal/cli/release_test.go: TestDryRun` |
| 10 | Report lines and exit codes | `internal/cli/release_test.go: TestReport` |
| 11 | Atomic writes | `internal/cli/release_test.go: TestWriteFailureKeepsOld` |
| 12–13 | Defaults from config, flags win | `internal/cli/release_test.go: TestDefaults` |
| 14 | Listed in help | `internal/cli/release_test.go: TestInHelp` |
| – | This repository's own CHANGELOG.md imports with no warnings | `internal/cli/release_test.go: TestOwnChangelog` |

Edge cases to cover:
- CRLF line endings;
- a `##` heading inside a fenced code block, which is not a section;
- an empty changelog;
- a version with pre-release text;
- a page whose frontmatter was edited but whose body was not, which counts as
  not edited, since only the body is hashed;
- a folder path that leaves the workspace, which is refused.

## UI

None. This is a command-line feature. Exported release pages use the existing
`release` layout.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A version or `--folder` writes outside the workspace (`../`) | Versions must match semver before they become file names; `--folder` and `releases.folder` must stay inside the workspace after `filepath.Clean` and symlink resolution | `TestFolderOutsideRefused`, `TestParseWarnings` |
| A hand-written page is overwritten | Rewrite only `generated:` pages whose body hash matches; `--force` never touches pages without `generated:` | `TestKeepsEdited` |
| Markup in the changelog | It is the user's own markdown; pages render through the normal sanitiser | covered by render tests |

## Notes

- **Out of scope:**
  - an app menu item;
  - other changelog formats;
  - writing `CHANGELOG.md` from pages;
  - Git tags.
- **Integration (done by the lead at merge):**
  - `internal/cli/cli.go`: send `release` to `runRelease` in `Run`.
  - `internal/cli/reference.go`: add the command row
    `zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]`,
    then paste `zenmd help --markdown` between the markers in
    `docs/public/zenmd/reference/cli.md`.
  - `engine/config/config.go`: add the `releases:` key (`changelog`, `folder`)
    and its getters.
  - `docs/public/zenmd/reference/configuration.md`: add a `releases:` row.
  - `docs/public/zenmd/how-tos/index.md`: add a link to
    `publish-release-notes.md`.
  - `engine/boundary_test.go`: add `engine/releases` to the public engine
    packages.
- **Optional, after merge:**
  - give `docs/public/zenmd/releases/index.md` the markers;
  - run the command on this repository. The existing hand-written pages are
    kept, and new versions get pages.
- **App Store / sandbox:** none. This is CLI only.
- **Changelog:** Added: `zenmd release import` writes a release page for each
  version in CHANGELOG.md and an unreleased draft, keeps pages edited by hand,
  and updates the releases index between markers; `releases.changelog` and
  `releases.folder` set the defaults (#38).

## Prompt

> Implement `specs/engine/release-import/spec.md` following the rules in
> `specs/README.md`. Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/engine-release-import` on branch
> `feature/engine-release-import`, and only on the paths in Owns.
>
> **Context:**
> - Read CLAUDE.md, the release layout (`builtins/layouts/release/`) and the
>   `release-notes` page template (`builtins/pagetemplates/release-notes.yml`).
> - See how other commands are written in `internal/cli` (e.g. `check.go`,
>   `glossary.go`): config lookup, workspace discovery and the report style.
> - `internal/atomicfile` writes files.
> - The CLI dispatch in `cli.go`, the command row in `reference.go`, and the
>   `releases:` key in `engine/config` are integration lines for the lead.
>   Until they land, test `runRelease` directly and pass the config values in.
>   Say in your report exactly what you need.
> - This repository's `CHANGELOG.md` is a real example to test against
>   (`TestOwnChangelog`).
>
> **Rules:**
> - Tests first, committed failing, then the code.
> - No new dependencies or downloads.
> - Never launch the app, run `task install`, `task package` or `task release`,
>   start servers, push, or touch `main`.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout before the Go tests.
> - Write the how-to in plain, short sentences.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` is green;
> - the CLI-only build passes:
>   `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/zenmd`.
>
> **Report:**
> - the files changed;
> - the test output;
> - the exact integration lines;
> - the output of a real run on a copy of this repository's CHANGELOG.md;
> - anything you could not verify.
