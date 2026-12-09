# engine/nav-folders

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 |
| Branch | `feature/engine-nav-folders` |
| Wave | 78 |
| Depends on | core/navmeta, ui/sidebar-menu, engine/session |
| Owns | `engine/index/{meta.go,index.go,folders.go,folders_test.go}`, the folder-title expectations in `engine/index/*_test.go`, `engine/config/config.go` (the `nav` key) and `engine/config/navfolders_test.go`, `engine/session/session.go` (`Options.NavFolders`, `reindexLocked`) and `engine/session/navfolders_test.go`, `engine/session/testdata/demo-build.golden`, the expectations in `engine/session/{demo_test.go,nav_test.go}`, `internal/cli/{tree.go,tree_test.go}`, `docs/public/zenmd/reference/{configuration.md,cli.md}`, `docs/public/zenmd/explanation/the-sidebar.md` (a "How the sidebar is built" section) |

## Purpose

When a page links to pages in several folders, the sidebar shows them all as
one flat list under it, and the folders are lost. With this change, pages that
share a subfolder are put in a group named after that folder. If the folder
has an index page, the other pages go under that index page instead. The
link-based tree stays the source of truth. Folders only add structure where
the links give none.

```
before                         after
README                         README
  guides/install.md              Guides
  guides/setup.md                  install
  guides/advanced/tuning.md        setup
  api/users.md                     tuning
  api/orders.md                  Api
                                   users
                                   orders
```

## Behaviour

Terms used below:

- **P** is a page node in the Pages tree.
- **P's folder** is `path.Dir(P.Path)`, or `""` when P is at the top of the folder.
- A **child** of P is one of P's visible child pages after link placement,
  `nav.parent`, `nav.order` and `nav.sort` have been applied.
- A child is **below** P when its path lies in a subfolder of P's folder.
  Its **key** is the first folder name after P's folder. For P = `README.md`,
  `guides/advanced/tuning.md` has the key `guides`.

1. **Grouping.** With `nav.folders: auto` (the default), the children of P that
   are below P and share a key go into one folder group, if there are 2 or more
   of them. A group is a node with Kind `group`, Path set to the folder's
   workspace path (`guides`), and Title `FolderTitle(<key>)`.
2. **Lone pages stay flat.** A key with only one child page makes no group.
   Children in P's own folder, and children outside it (such as `../other/x.md`),
   are never grouped.
3. **Where a group sits.** A group takes the place of its first member in P's
   child order. Inside the group, the members keep their order from P. This
   means `nav.order` and `nav.sort` order the pages inside the group.
4. **Nested folders.** Inside a group, the same rule applies one level down,
   relative to the group's folder. If `guides/advanced/` has 2 or more members,
   they become an `Advanced` group inside `Guides`. A single page there stays
   flat in `Guides`.
5. **The folder's index heads the group.** If one member is the folder's
   `index.md`, or its `README.md` when there is no `index.md` member, and it
   sits directly in that folder, no `group` node is made. That page stands in
   the group's place and the other members become its children. They come
   after the index page's own children, in their order, and their breadcrumbs
   now include the index page. Nested folders (behaviour 4) apply to its new
   children.
6. **Breadcrumbs.** A plain folder group adds no crumb: breadcrumbs list pages
   only. The index page of behaviour 5 is a real parent, so it does add one.
7. **Hidden pages.** Hidden pages, and pages under them, do not count towards
   the threshold of 2 and never appear in a group.
8. **Other pages.** The "Other pages" group keeps its folder groups as today.
   Their titles now come from `FolderTitle` too, so every folder group in the
   sidebar looks the same.
9. **`FolderTitle(name)`.** It strips a leading number prefix
   (`^\d+[-_. ]+`, so `01-intro` gives `intro`), turns `-` and `_` into
   spaces, collapses repeated spaces, trims, and capitalises the first letter.
   The rest is left as it is: `getting-started` gives "Getting started", `API`
   stays "API" and `api` gives "Api". If nothing is left after stripping, it
   returns the raw name.
10. **`nav.folders: off`** in `.zenmd.yml` or the global `config.yml` (the
    folder's file wins) turns off behaviours 1–5. The tree is then the
    link-based tree of 0.8.0, apart from the folder titles of behaviour 8.
11. **A bad value.** Any value other than `auto` or `off`, or a `nav` key that
    is not a mapping, gives a config warning (shown like other config warnings)
    and is treated as `auto`. Any other key under `nav:` gives a warning and is
    ignored.
12. **The flag.** `zenmd tree --nav-folders auto|off` overrides the key for
    that run. A missing or bad value is a usage error (exit 2). `--help` lists
    the flag. `--json` output shows group nodes as `{"kind":"group",…}`.
13. **Reordering inside a group.** `ReorderNav(<group path>, <member paths>)`
    reorders the members of a folder group, writing `nav.order` as today. The
    sidebar's Move Up/Down and drag already pass the group's path as the
    parent (`siblingGroup`). After a reorder, the group stays where it was
    among P's children.
14. **Everything follows the tree.** The app sidebar, the exported site's nav,
    Print Site, folder search order, the Files view's `tree`/`other`/`hidden`
    marks, and `zenmd tree` all show the grouped tree with no change of their
    own. Pages inside a folder group count as `tree`, not `other`.
15. **Live changes.** Editing `nav.folders` in `.zenmd.yml` while the folder is
    open rebuilds the tree and sends `workspace:changed`, as other config
    changes do.
16. **Deterministic.** The same files give the same tree.
    `index.Index.Equal` compares the group nodes, so a tree that does not
    change sends no event.

## Architecture

- **`engine/index`.** `BuildWithMeta` stays the link-only builder, so its
  callers and the apidiff do not change. Behaviour 8 (the titles) applies in
  every builder, because it lives in `insert`. The new `BuildWithOptions` runs
  steps 1–4 of `BuildWithMeta` unchanged: link placement, `nav.parent`,
  ordering and titles. Then, when `Options.Folders` is set, a new pass
  `groupFolders` (`folders.go`) runs on each page's ordered visible children
  before step 5 builds the nodes.
  - For behaviour 5, adopting a member under the index page means setting its
    `par` to the index, so breadcrumbs (step 4) are right. To get that, the
    pass runs between ordering and breadcrumbs, and the group nodes are made
    in step 5.
  - Plain groups are a node-level wrapper only: the members' `par` stays P.
- **`engine/config`.** Reads `nav:` (case `"nav"` in the key switch) into
  `navFolders string`. `NavFolders()` reports it.
- **`engine/session`.** `reindexLocked` calls `index.BuildWithOptions` with
  `Folders` set from `Options.NavFolders`, or from `cfg.NavFolders()` when that
  is empty. `navNodes` already copies groups, and `siblingsOf` already handles
  a group's path.
- **`internal/cli/tree.go`.** Parses `--nav-folders <v>` or
  `--nav-folders=<v>` and passes it to `session.Options.NavFolders`. Other
  commands read the config key only. The setting belongs to the folder, so
  export and print follow `.zenmd.yml`.
- **Nothing to change in `kit/ui` or `engine/site`.** Both already render a
  `group` node at any depth: `kit/ui/src/nav/tree.ts` uses `build(…,"group")`,
  and the site shell uses `<details class="zen-site-group">`. The subagent
  checks this with a tree test fixture and the showcase golden, and does not
  edit those files.

## Interfaces

```go
// engine/index
// Options tune BuildWithOptions. The zero value is BuildWithMeta's tree.
type Options struct {
	// Folders groups a page's linked children by subfolder (nav.folders: auto).
	Folders bool
}

func BuildWithOptions(files []string, home string,
	links func(path string) []string, titles func(path string) string,
	meta func(path string) Meta, o Options) *Index

// FolderTitle is the sidebar title of a folder group: "getting-started" -> "Getting started".
func FolderTitle(name string) string

// engine/config
// NavFolders reports nav.folders: true for auto (the default), false for off.
func (c *Config) NavFolders() bool

// engine/session
type Options struct {
	// …
	NavFolders string // "auto" or "off" overrides nav.folders; "" follows the config
}
```

```yaml
# .zenmd.yml or config.yml
nav:
  folders: auto   # or off
```

```
zenmd tree [folder] [--files] [--json] [--nav-folders auto|off]
```

## Tests

Written first and committed failing.

| # | Behaviour | Test |
|---|---|---|
| 1 | Two or more linked pages from one subfolder form a group with the right Path, Kind and Title | `engine/index/folders_test.go: TestFoldersGroupLinkedPages` |
| 2 | A lone page stays flat; same-folder and outside-folder children are never grouped | `folders_test.go: TestFoldersLoneAndSameFolderStayFlat` |
| 3 | A group sits at its first member's place; `nav.order` orders inside the group; `nav.sort: title` sorts inside it | `folders_test.go: TestFoldersPlacementAndOrder` |
| 4 | Nested subfolders: a subgroup at 2 or more pages, a lone page flat in the parent group | `folders_test.go: TestFoldersNested` |
| 5 | `index.md` (or `README.md`) heads its folder: members become its children after its own, and breadcrumbs include it | `folders_test.go: TestFoldersIndexHeadsGroup`, `TestFoldersReadmeWhenNoIndex` |
| 6 | A plain group adds no crumb | `folders_test.go: TestFoldersBreadcrumbs` |
| 7 | Hidden pages do not count and are not shown | `folders_test.go: TestFoldersHiddenDoNotCount` |
| 8 | Other pages folder groups use `FolderTitle` | `engine/index/index_test.go` (update the expectations), `folders_test.go: TestOtherPagesFolderTitles` |
| 9 | `FolderTitle` table: `getting-started`, `01-intro`, `snake_case`, `API`, `api`, `2024`, `--`, unicode `élan` | `folders_test.go: TestFolderTitle` |
| 10 | `Options{}` gives exactly `BuildWithMeta`'s tree; `nav.folders: off` gives the link tree | `folders_test.go: TestFoldersOffIsLinkTree`, `engine/session/navfolders_test.go: TestNavFoldersOff` |
| 11 | A bad value or unknown key warns and falls back to auto; the folder file wins over the global one | `engine/config/navfolders_test.go: TestNavFoldersKey` |
| 12 | `--nav-folders off` changes the printed tree; a bad or missing value exits 2; `--help` lists it; `--json` shows groups | `internal/cli/tree_test.go: TestTreeNavFolders` |
| 13 | `ReorderNav(groupPath, members)` writes `nav.order`, and the group keeps its place | `navfolders_test.go: TestReorderInsideFolderGroup` |
| 14 | The Files view marks grouped pages `tree`; the site nav shows the group | `navfolders_test.go: TestFileTreeMarksGroupedPages`; the showcase golden (`TestDemoBuildUnchanged -update-golden`, the diff checked by hand) |
| 15 | Editing `nav.folders` while open rebuilds the tree and emits `workspace:changed` | `navfolders_test.go: TestNavFoldersLiveChange` |
| 16 | The same input gives the same tree (run twice, and with shuffled `files`); `Equal` sees a group change | `folders_test.go: TestFoldersDeterministic` |
| S1 | A folder named `<img src=x onerror=alert(1)>` shows as text in the site nav | `navfolders_test.go: TestFolderGroupTitleEscaped` |
| S2 | 2000 pages linked from one page in 200 folders build in well under the open limit | `folders_test.go: TestFoldersLargeFolder` (no timing assert; `-short` skips it) |

Edge cases to cover:

- case-only differences (`Guides/a.md` and `guides/b.md`), which stay two keys as on disk;
- a page that is both an index and a link target from elsewhere;
- `nav.parent` moving a page into P, which then counts for grouping;
- P's own folder is a subfolder (`guides/index.md` linking to `guides/advanced/*`);
- a folder whose name looks like a page (`notes.md/`).

## UI

- **No new view.** The sidebar's Pages tree shows a folder group with the same
  row as the "Other pages" folder groups: a chevron, the title, expand and
  collapse, and the same keyboard (arrow keys, Enter). The site uses its
  existing `zen-site-group` `<details>`.
- **UI consistency:** this reuses the tree's group row, so there is one style
  for every folder group. Behaviour 8 makes the titles consistent too.
- **States:** none new. An empty folder never makes a group, because a group
  needs 2 or more pages.
- **Accessibility:** a group is a `treeitem` with `aria-expanded`, as now.
  A group has no page, so it is not a link.
- **Not in this spec:** a Settings switch for `nav.folders`. A follow-up issue
  adds it to Settings, reusing the Settings › Checks pattern (items on the
  left, All folders and This folder switches on the right).

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A folder name is used as a title, and could inject HTML | Titles stay text: `html/template` in the site shell, `textContent` in `kit/ui`. `FolderTitle` never adds markup. | S1 |
| A huge folder makes grouping slow | One linear pass per page's children, map by key, no re-sorting of the whole tree | S2 |
| Reading outside the folder | Groups come from workspace paths that were already listed. No file access is added. | covered by the existing workspace tests; no new reads |

## Notes

- **Out of scope:**
  - grouping pages outside P's folder;
  - a crumb for plain groups;
  - moving a whole group by drag;
  - a per-folder title override (use an `index.md` with a title, behaviour 5);
  - the Settings switch (a follow-up issue).
- **Integration (done by the lead at merge):** none. The `specs/README.md` row
  and status, and the changelog line.
- **App Store / sandbox:** none.
- **Changelog:**
  - Added: the sidebar groups pages linked from one page by their subfolder,
    under the folder's index page when it has one (`nav.folders: auto|off`,
    `zenmd tree --nav-folders`).
  - Changed: folder groups under Other pages get tidied titles
    ("getting-started" becomes "Getting started").

## Prompt

> Implement `specs/engine/nav-folders/spec.md`, following the rules in
> `specs/README.md`. You work in the worktree
> `/Users/dragosh/Developer/zen-worktrees/engine-nav-folders` on branch
> `feature/engine-nav-folders`. Change only the paths in the spec's Owns row.
> If anything else needs a change, stop and say why.
>
> **Context:**
> - The Pages tree is built in `engine/index/meta.go` (`BuildWithMeta`, steps
>   1–5). Pages hang under the first page that links to them, so an index
>   page that links into several folders gets a flat list.
> - "Other pages" already makes folder groups, with `insert` in
>   `engine/index/index.go`.
> - `engine/session/session.go` `reindexLocked` calls the builder.
> - `engine/session/nav.go` `siblingsOf` and `kit/ui/src/nav/siblings.ts`
>   already treat a group's path as the parent for reordering.
> - `internal/cli/tree.go` prints the tree.
>
> **Rules:**
> - Tests first, from the spec's table: commit them failing
>   (`Add failing tests for engine/nav-folders`), then implement
>   (`Implement engine/nav-folders`).
> - Keep `BuildWithMeta`'s signature and behaviour, apart from behaviour 8's
>   titles. Add `BuildWithOptions`.
> - No new dependencies, no downloads, no `go.mod` changes.
> - Never launch the app, never run `task install`, `task package` or
>   `task release`, start no servers, don't push, and don't touch `main` or
>   other worktrees.
> - For Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - The worktree has no frontend `dist`. Copy `apps/zenmark/frontend/dist` and
>   `runtime/dist` from `/Users/dragosh/Developer/zen`, and symlink
>   `apps/zenmark/frontend/node_modules`.
> - Update the showcase golden with
>   `go test ./engine/session -run TestDemoBuildUnchanged -update-golden`.
>   Read the golden diff and report what moved.
> - Update the docs:
>   - add a `nav.folders` row to the folder keys in
>     `docs/public/zenmd/reference/configuration.md`;
>   - add the flag to `zenmd tree` in `reference/cli.md`;
>   - in `explanation/the-sidebar.md`, add a section "How the sidebar is
>     built". It explains the steps in order:
>     1. links from the home page;
>     2. `nav.parent`;
>     3. `nav.order` and `nav.sort`;
>     4. folder groups (the threshold of 2, the index page heading its
>        folder, nested folders, and how titles are tidied);
>     5. hidden pages;
>     6. Other pages.
>
>     Include one before/after tree example (as in the spec's Purpose) and say
>     how to turn grouping off (`nav.folders: off`, `zenmd tree --nav-folders
>     off` to compare). Plain sentences, no marketing; the docs are built with
>     zenmd, so check them with
>     `go run ./cmd/zenmd check docs/public/zenmd` (no new problems) and
>     look at `go run ./cmd/zenmd tree docs/public/zenmd`.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` is green (the known flaky tests rerun
>   alone);
> - `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/zenmd`
>   builds.
>
> **Report:**
> - the files changed;
> - the test output;
> - the golden diff summary;
> - an example `zenmd tree` before and after on `examples/showcase`;
> - anything you could not verify.
