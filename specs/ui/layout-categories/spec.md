# ui/layout-categories

| | |
|---|---|
| Status | in progress |
| Target version | 0.10.0 (MINOR: a manifest key, a command and grouped lists; nothing changes for pages) |
| Branch | `feature/ui-layout-categories` |
| Wave | 89 |
| Depends on | ui/plugin-categories (the frame's groups), core/layouts, engine/templates-blueprints |
| Owns | `engine/layouts/category.go` (new) + `category_test.go`, the `category` key in `engine/layouts/layout.go` + `manifest_test.go`, `Category` and the sort in `engine/session/layouts.go` + tests, the `category` key and the sort in `engine/sitetemplates/pages.go` + `pages_test.go`, `Category` in `engine/session/pagetemplates.go` + tests, `internal/cli/layouts.go` (new) + `layouts_test.go`, `runTemplates` and the `Init` field it needs in `internal/cli/cli.go` + `cli_test.go`, the `templates list` case in `apps/zenmark/cliset/sitetemplates.go` + `init_test.go`, one `category:` line in each `builtins/layouts/*/layout.yml` and `builtins/pagetemplates/*.yml`, `apps/zenmark/frontend/src/shell/layouthelp.ts` and `templateshelp.ts` (page templates only) + their tests in `apps/zenmark/frontend/src/shell/settings.test.ts`, `apps/zenmark/frontend/src/api/{index,fake,wails}.ts` + `wails.test.ts`, this spec |

## Purpose

Settings › Plugins groups its list by what each plugin is for. Settings ›
Layouts and Settings › Templates are still flat lists of thirteen and ten
names. They get the same headings, so a reader looking for "something to
present" or "a reference page" finds it at a glance.

## Behaviour

### The categories (engine)

1. Layouts and page templates share one fixed list, in this order:

   | id | Shown as | Layouts | Page templates |
   |---|---|---|---|
   | `pages` | General pages | article, landing, post, wide | |
   | `docs` | Technical documentation | docs, troubleshooting | overview, tutorial, how-to, explanation, troubleshooting |
   | `reference` | Reference and glossary | glossary, term | reference, api-reference, term |
   | `project` | Specs and releases | release, spec | release-notes, spec |
   | `present` | Presentations and courses | course, handout, slides | |
   | `other` | Other | (yours that name none) | (yours that name none) |

   The list lives in one place, `layouts.Categories`, with each id, label and
   one-line description.
2. `layout.yml` and a page template's `.yml` take `category: <id>`. Case and
   surrounding spaces are ignored. Every built-in sets it, and a test fails
   for one that does not or that names an unknown id.
3. A missing or unknown category is never an error: the layout or template
   works as before and is listed under Other. For a layout, an unknown one
   shows the line "unknown category "x"; it is listed under Other" in
   Settings.
4. An installed copy of a built-in page template (recorded in
   `.zen-templates.yml`) that names no category takes the built-in's. So the
   copies people have today are grouped without an update, edited or not.
   A category the copy names itself wins.
5. The built-in page templates keep their `version:`. A label is no reason to
   show "Update available" on an edited copy.
6. `Session.Layouts()` sorts by category, then id. `ListPages` keeps which
   source wins for an id, then sorts by category, then name, then id. The app
   and the CLI never sort for themselves. Invalid layouts are under Other.

### Settings (app)

7. Settings › Layouts and Settings › Templates draw a folding heading with a
   count per category, exactly as Settings › Plugins does
   (`SettingsItem.group`). A category with no rows has no heading.
8. The right column shows the category in the existing meta line, beside the
   version and the source.
9. Yours and the folder's sit in their category with their existing note
   ("Your templates", "This folder"), not in a group of their own.
10. File › New Page and Settings › Blueprints are unchanged.

### The CLI (CLI first)

11. `zenmd layouts [folder] [--json]` is new, the twin of `zenmd plugins`: a
    heading per category, then id, status, source and description. `--json`
    prints what Settings shows, with `category` and `categoryLabel`. A folder
    that cannot be opened exits 1, an unknown option 2.
12. `zenmd templates list` prints its present lines under the same headings,
    and gains `--json`. There is no config key: a category is a fact of the
    layout or template, not an option.

### Docs

13. The layout tables in `docs/public/zenmd/reference/builtins.md`,
    `docs/public/zenmd/reference/layouts/index.md` and
    `examples/demo/layouts/index.md` have a heading per category. A test reads
    them and checks every built-in layout is under its own (Integration).

## Architecture

- `engine/layouts/category.go` follows `engine/plugins/category.go`: no
  imports beyond the package. `engine/sitetemplates` and `engine/session`
  import it; `engine/layouts` imports neither, so there is no cycle.
- `engine/layouts/layout.go` decodes strictly (`KnownFields`), so `category`
  must be added to its raw manifest. An older Zenmark refuses a layout that
  has the key; LAYOUTS.md says so.
- `pages.go` decodes loosely: older versions ignore the key.
- `internal/cli/layouts.go` opens a headless session, as `plugins.go` does.
- `wails.ts` maps Go's JSON by hand. A field it does not name is lost in the
  real app and no fake-api test sees it, so behaviours 7 and 8 need a
  `wails.test.ts` row.

## Interfaces

```go
// engine/layouts
type Category struct{ ID, Label, Description string }
var Categories []Category             // pages, docs, reference, project, present, other
func CategoryOf(id string) string     // trimmed, lower case; "other" for "" or anything unknown
func CategoryLabel(id string) string  // "Other" for anything unknown
func CategoryIndex(id string) int     // unknown ids sort with "other"
// Manifest gains:
Category string

// engine/sitetemplates: PageTemplate gains
Category string // a Categories id, resolved (behaviour 4)

// engine/session: LayoutInfo and PageTemplateInfo gain
Category      string `json:"category"`
CategoryLabel string `json:"categoryLabel"`
```

```yaml
category: present   # layout.yml, or templates/pages/<id>.yml
```

```text
zenmd layouts [folder] [--json]
zenmd templates list [--json]
```

```ts
// api/index.ts: LayoutInfo and PageTemplate gain
category: string; categoryLabel: string;
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the list, its order and labels | `engine/layouts/category_test.go: TestCategoriesOrder`, `TestCategoryFallback` |
| 2 | every built-in names a listed category | `builtins/builtins_test.go: TestEveryLayoutAndTemplateHasACategory` (Integration) |
| 2–3 | the key in layout.yml; unknown is a note | `engine/layouts/manifest_test.go: TestManifestCategory`, `TestManifestUnknownCategory` |
| 3–5 | a copy without one takes the built-in's, edited too; its own wins; a custom one is Other; no update is shown | `engine/sitetemplates/pages_test.go: TestPageCategory` |
| 6 | order by category | `engine/session/layouts_test.go: TestLayoutsSortedByCategory`, `pages_test.go: TestListPagesSortedByCategory` |
| 7–9 | headings, meta line, notes kept | `apps/zenmark/frontend/src/shell/settings.test.ts: layouts grouped by category`, `templates grouped by category` |
| 7–8 | the fields survive the real API mapping | `apps/zenmark/frontend/src/api/wails.test.ts` |
| 11 | text, JSON, exit codes | `internal/cli/layouts_test.go: TestLayoutsText`, `TestLayoutsJSON`, `TestLayoutsErrors` |
| 12 | grouped list and JSON | `apps/zenmark/cliset/init_test.go: TestTemplatesListGrouped` |
| 13 | docs follow the categories | `builtins/docs_test.go: TestLayoutDocsGroupedByCategory` (Integration) |

Edge cases to cover: `category: " Present "`; an unreadable page template (it
keeps its error and is under Other, or the built-in's category for a recorded
copy); a folder template that replaces a built-in id and names no category
(Other: it is the folder's own file); no open folder; a build without some
layouts.

## UI

**UI consistency:** the Settings frame and its folding group headings, as in
Settings › Plugins; no new style. The category in the meta line reuses
`.zen-settings-plugin-category`. Keyboard, empty, loading and error states are
the frame's own and do not change.

## Security

A category is a label. It changes no trust decision, template lookup or
script. It is read as data, clamped to the fixed list, and only the engine's
own label is shown; the unknown value in the note is text, never HTML
(`TestManifestUnknownCategory`, with `<b>` in the value). The CLI opens the
folder read-only.

## Notes

- **Out of scope:** groups in New Page; categories for blueprints (four) and
  dialects; filtering.
- **Integration (done by the lead at merge):**
  - `internal/cli/cli.go`: the `layouts` case beside `plugins`;
    `internal/cli/reference.go`: `zenmd layouts`, `--json` on `templates
    list`; the same in `docs/public/zenmd/reference/cli.md`.
  - the two `builtins/*_test.go` tests and the three docs tables of
    behaviour 13.
  - `docs/wiki/LAYOUTS.md` and `TEMPLATES.md`: the key and the list.
  - regenerate the Wails bindings; the demo golden if it changes.
- **App Store / sandbox:** none.
- **Changelog (Added):** Settings › Layouts and Settings › Templates group
  their lists by category, as Plugins does: General pages, Technical
  documentation, Reference and glossary, Specs and releases, Presentations
  and courses. Set your own with `category:`. `zenmd layouts` lists a folder's
  layouts, and `zenmd templates list` takes `--json` (ui/layout-categories).

## Prompt

> Implement `specs/ui/layout-categories/spec.md` following `specs/README.md`,
> only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/ui-layout-categories`, on branch
> `feature/ui-layout-categories`, and only in the paths under *Owns*.
>
> **Context:** this repeats ui/plugin-categories. Copy its shapes:
> `engine/plugins/category.go`, `engine/extplugins/manifest.go` (the note),
> `engine/session/extplugins.go` (the sort), `internal/cli/plugins.go`,
> `apps/zenmark/frontend/src/shell/pluginhelp.ts`. Check whether any other
> reader of a page template's keys (engine/structure) refuses an unknown key.
>
> **Rules:** tests first, committed failing; no new dependencies or
> downloads; never launch the app, run `task install`, `task package` or
> `task release`, start servers, push, or touch `main`; run go commands with a
> throwaway `HOME` and `XDG_CONFIG_HOME`, keeping the real `GOMODCACHE`,
> `GOPATH` and `GOCACHE`.
>
> **Done when:** the tests in the table pass (bar Integration); `go vet ./...
> && go test ./...` and, in `apps/zenmark/frontend`, `npx tsc --noEmit && npx
> vitest run` pass; your report lists the Integration lines and anything
> unverified.
