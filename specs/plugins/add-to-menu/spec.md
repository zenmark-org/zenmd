# plugins/add-to-menu

| | |
|---|---|
| Status | done |
| Target version | 0.11.0 |
| Branch | `feature/plugins-add-to-menu` |
| Wave | 109 |
| Depends on | plugins/menu-planner, plugins/cookbook-book |
| Owns | `builtins/plugins/menuplanner/**`, `engine/recipes/menuadd.go`, `engine/recipes/menuadd_test.go`, `engine/recipes/testdata/menuadd/**`, `builtins/layouts/recipe/**`, `internal/cli/recipesmenuadd.go`, `internal/cli/recipesmenuadd_test.go`, `docs/public/zenmd/reference/plugins/menu-planner.md` |

## Purpose

On a recipe page, **Add to menu** puts the recipe into an existing menu, or a new one, without
leaving the page. The planner stays on the Menus page as the way to start a menu from scratch.

## Behaviour

1. The recipe layout shows an **Add to menu** button in its header, after the facts and the tags,
   when its option `add-to-menu` is on (default `true`). The layout renders it as the block
   `:::add-to-menu` through the page's own pipeline (`{{markdown …}}`), so the menu-planner
   plugin draws it and its script loads. With the plugin off, nothing shows.
2. In an exported website, and in any read-only view (also a read-only app, Context.ReadOnly), the
   button is not shown (the block draws nothing that does not work), and the add action refuses.
3. The button opens a small box (a popover anchored to the button) with:
   - **Menu:** the menus of the folder, newest first by the page's modified time, and
     **New menu…** last. A menu is a page under `menus/` whose template is `menu` (its
     frontmatter `template: menu` or the folder's path rule). With no menu, New menu… is chosen.
   - **New menu…** shows a Title field (placeholder `Menu for <today>`) and Meal / Week.
   - **Course:** for a meal menu, the courses of `recipes.Courses`, preset by
     `recipes.CourseFor(<the recipe's category folder>)`. For a week menu, Day and Meal.
   - **Add** (`.zen-btn-primary`) and **Cancel** (`.zen-btn-quiet`).
4. Add to an existing meal menu appends one line at the end of its `## Courses` list:
   `- **<Course>:** [<recipe title>](<relative link>)`, the same line `Menu.Markdown` writes.
   For a week menu it appends under `### <Day>`, adding that heading in day order when it is
   missing, as `- **<Meal>:** [<title>](<link>)`.
5. Nothing else in the menu changes: no line is removed, moved or rewritten, the frontmatter
   is kept byte for byte, and the rest of the page is kept as it was.
6. A recipe that the menu already links (any link in `## Courses` that resolves to the same
   page) is not added again; the box says "Already in <menu title>" and writes nothing.
7. New menu… writes a new page as the planner does (`recipes.WriteMenu`, never replacing a
   file: `<name>-2.md`), with the one recipe in it, its servings from the recipe, and its
   shopping list.
8. After saving, the box says "Added to <menu title>" with an **Open** link to the menu.
9. The page is read, changed and written in one call on the Go side. When the file changed on
   disk between reading the menu list and Add (its modified time and size), the change is
   made on the new content; when the new content has no `## Courses` section any more, nothing
   is written and the box says why.
10. A menu without `## Courses` is listed but disabled, with "No Courses section" as its note.
11. The write is atomic (temp file in the same folder, then rename), keeps the file's mode, and
    refuses a target that is not a regular `.md` file under `menus/` inside the folder (no
    symlink out, no `..`).
12. Command line: `zenmd recipes menu add <menu.md> <recipe>[=<course>]... [--day <Day>]
    [--dry-run]`, the same engine code. `--dry-run` prints the new page and writes nothing.
    A recipe already in the menu is reported and skipped; the exit code is 0 unless nothing
    could be added for another reason.
13. The menu planner on the Menus page is unchanged.

## Architecture

- `engine/recipes/menuadd.go`: `AddToMenu` parses the menu with the existing line format, finds
  `## Courses` (and `### <Day>` for a week), appends, and writes atomically. It reuses `linkTo`,
  `within`, `menuFolder`, `Course` and `escapeText` from `menu.go` (same package).
- `builtins/plugins/menuplanner`: a second block `add-to-menu` and two action ops,
  `menus` (the list for the box) and `add` (calls `recipes.AddToMenu`, or `WriteMenu` for a new
  menu). Its script is `assets/addtomenu.js` with its CSS; the plugin's version goes to 0.2.0.
- `builtins/layouts/recipe`: the option and `{{if .Option "add-to-menu"}}{{markdown ":::add-to-menu\n:::"}}{{end}}`
  in the header; layout version 0.4.0. The block carries the page's own path, taken by the
  plugin from its context, never from the payload.
- `internal/cli/recipesmenuadd.go`: `runRecipesMenuAdd`; the dispatch line is an Integration line.

## Interfaces

```go
// engine/recipes
type Added struct {
	Path    string   // the menu, folder-relative
	Added   []string // recipe paths added
	Already []string // recipe paths the menu already had
}
func ListMenus(root, menuDir string) ([]MenuInfo, error)
type MenuInfo struct{ Path, Title string; Week, HasCourses bool; Modified time.Time }
func AddToMenu(root, menuPath string, picks []Pick, day string, dryRun bool) (Added, []byte, error)
```

Plugin action payloads: `{"op":"menus"}` → `{"menus":[{path,title,week,hasCourses}]}`;
`{"op":"add","menu":"menus/x.md","course":"Main","day":""}` or
`{"op":"add","new":{"title":"…","week":false},"course":"Main"}` → `{"path":"menus/x.md","title":"…","already":false}`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Button rendered in the recipe header, off with the option | `builtins/layouts/recipe/recipe_test.go: TestAddToMenuButton` |
| 2 | Not shown read-only / exported | `builtins/plugins/menuplanner/assets/addtomenu.test.ts: hides when read-only`, `menuplanner_test.go: TestReadOnlyApp`, `TestAddToMenuAssetsOnRecipePage` |
| 3 | Menus newest first, New menu… last, course preset | `addtomenu.test.ts: box lists menus`, `menuplanner_test.go: TestActionMenus` |
| 4 | Meal and week lines appended in place | `engine/recipes/menuadd_test.go: TestAddMeal`, `TestAddWeekNewDay` |
| 5 | Rest of the page byte for byte | `menuadd_test.go: TestAddKeepsTheRest` (golden) |
| 6 | Already there | `menuadd_test.go: TestAddAlreadyThere` |
| 7 | New menu never replaces | `menuplanner_test.go: TestActionAddNewMenu` |
| 9 | Changed on disk, Courses gone | `menuadd_test.go: TestAddAfterChange`, `TestAddCoursesGone` |
| 10 | No Courses section listed disabled | `menuadd_test.go: TestListMenus` |
| 11 | Atomic, mode kept, refuses outside/symlink/non-md | `menuadd_test.go: TestAddRefuses`, `TestAddAtomic` |
| 12 | CLI and --dry-run | `internal/cli/recipesmenuadd_test.go: TestRecipesMenuAdd` |
| 1 | The block's script loads on a recipe page (assets of a block rendered by a layout) | `menuplanner_test.go: TestAddToMenuAssetsOnRecipePage` |

Edge cases: a menu with CRLF line ends; a title with `*`, `[` or `]`; `## Courses` as the last
section and in the middle; a week menu whose days are out of order; a recipe in a subfolder of
`recipes/`; a menu path with spaces.

## UI

Reuses the plugin kit (docs/wiki/PLUGIN-UI.md): `.zen-btn` for Add to menu, `.zen-field` for the
fields, `.zen-choice` for Meal / Week, `.zen-btn-primary` / `.zen-btn-quiet`. The box is the same
popover pattern as the shopping list's "have" picker; UI font at 14px, black and white tokens.
States: loading the menus ("Loading menus…"), empty (New menu… only), error (one line, the box
stays open), done ("Added to …" with Open). Keyboard: Enter on the button opens the box and
focuses Menu; Esc closes it and returns focus; Tab order Menu, Title, Meal/Week, Course, Add,
Cancel. `aria-expanded` on the button, `role="dialog"` and a label on the box.
`prefers-reduced-motion`: no animation.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Overwriting or editing a page that is not a menu | Only `.md` under `menus/` with the menu template; regular files only; path checked after EvalSymlinks; no `..` | `TestAddRefuses` |
| Losing the user's text | Append only; frontmatter and the rest kept byte for byte; atomic write | `TestAddKeepsTheRest`, `TestAddAtomic` |
| Writing over a change made meanwhile | Read and write in one call; re-read when the size or time changed | `TestAddAfterChange` |
| A page naming another recipe to add | The recipe path comes from the plugin context, never the payload | `TestActionAddUsesContextPath` |
| Markdown injection through a title | Titles escaped with `escapeText` | `TestAddMeal` (title with `]`) |
| Large payloads | `maxPayload` 64 KB, as the planner | `TestActionAddLimits` |

## Notes

- **Out of scope:** removing a recipe from a menu, reordering, menus outside `menus/`.
- **Integration (done by the lead at merge):**
  - `internal/cli/recipes.go`: in the `menu` branch, `if len(args) > 1 && args[1] == "add" { return runRecipesMenuAdd(args[2:], cwd, stdout, stderr) }`; add the line to `recipesUsage`; `reference.go` entry; regenerate the cli.md section.
  - vite include `"../../../builtins/plugins/menuplanner/assets/*.test.ts"` is already there.
  - `docs/public/zenmd/reference/layouts/recipe.md`: the `add-to-menu` option row.
  - `examples/demo/plugins/menu-planner.md`: one sentence on the recipe button.
  - DASHBook and the cookbook blueprint: nothing (the layout's option defaults on); check the
    DASHBook recipes show the button.
  - Goldens if the demo recipe page changes.
- **App Store / sandbox:** writes only inside the open folder; none.
- **Changelog:** `- Add to menu on recipe pages: put the recipe into a menu, or start a new one, without leaving the page; zenmd recipes menu add does the same (plugins/add-to-menu).`

## Prompt

> Implement `specs/plugins/add-to-menu/spec.md` following the rules in `specs/README.md`.
> Read `specs/plugins/menu-planner/spec.md`, `engine/recipes/menu.go`, `builtins/plugins/menuplanner/`
> (Go, `planner.js`, tests), `builtins/layouts/recipe/`, `engine/layouts/apply.go` (the `Markdown`
> input) and docs/wiki/PLUGIN-UI.md first. Check early that a block rendered by the recipe layout
> loads its script (test 1, assets); if it cannot, stop and report before building the UI.
> Done when every test of the table passes, `go vet ./... && go test ./...` is clean apart from the
> known failures, tsc and vitest pass, and the spec's status is done on the branch.
