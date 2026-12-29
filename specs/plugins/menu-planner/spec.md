---
layout: spec
status: done
wave: 107
depends-on: [plugins/shopping-list, engine/page-images, engine/page-query]
owns:
  - "builtins/plugins/menuplanner/**"
  - "engine/recipes/menu.go"
  - "engine/recipes/menu_test.go"
  - "internal/cli/recipes_menu.go"
  - "internal/cli/recipes_menu_test.go"
target: 0.12.0
branch: feature/plugins-menu-planner
---
# plugins/menu-planner

## Purpose

Pick recipes and get a menu. `:::menu-planner` shows the folder's recipes as small cards. You tick the ones you want,
put each under a course or a day, and Save makes a new menu page that links them and has its shopping list.

## Behaviour

### Picking

1. **`:::menu-planner`** lists the recipes of the folder (pages under `recipes/`, or the option `from=<folder>`, that
   use the `recipe` layout), grouped by category (their folder), each as a small card: picture (by the rule of
   engine/page-images), title, total time and diet. A filter box narrows the cards by title, tag or diet.
2. **Tick** a card to add it to the menu, untick to take it out. The menu forms on the right on wide panes (below on
   narrow ones): the picked recipes in order, each with its course.
3. **Courses.** A menu is a **Meal** (courses: Breakfast, Starter, Soup, Main, Side, Dessert, Drink, Snack) or a **Week**
   (Monday to Sunday, each with Breakfast, Lunch, Dinner). A picked recipe's course starts from its category when the
   name matches (Soups → Soup, Mains → Main), else Main; a choice beside it changes it. Up and Down move it.
4. **Servings** for the whole menu (default the folder's most common `servings:`).
5. **The pick is kept** per page, so leaving and coming back keeps a half-made menu. Clear empties it.

### Saving

6. **Save as menu page** asks for a title (default "Menu for <date>") and writes `menus/<slug>.md` from the `menu` page
   template: the H1, `servings:` and `date:`, a `## Courses` list (or a `##` per day for a week) with
   `- **Main:** [Title](../recipes/mains/x.md)` lines, a `## Shopping list` with `:::shopping-list{from=page}`, and
   the template's `## Ahead of time`. It then opens the new page.
7. **Never overwrites.** If `menus/<slug>.md` exists, it writes `<slug>-2.md`, `-3` and so on. The slug is lower case
   ASCII letters, digits and `-`, at most 60 characters.
8. **Read only places:** with no open folder (an exported site), or in a read-only app
   (Context.ReadOnly, where the save action refuses too), Save is not shown, and **Copy as markdown** gives the
   same page text to paste instead.
9. A recipe that has gone (deleted or moved) since it was picked is dropped from the pick with a line saying so.

### The command line

10. `zenmd recipes menu --title "Sunday lunch" [--servings 4] [--week] [--out menus] <recipe>[=<course>]...` writes the
    same page and prints its path. `--dry-run` prints the page instead.

## Architecture

`engine/recipes/menu.go` holds `Menu`, `WriteMenu` and the slug and course rules, used by the plugin's action and by
`internal/cli/recipes_menu.go` (a subcommand of the `recipes` command from plugins/shopping-list). The plugin
`builtins/plugins/menuplanner/` (id `menu-planner`): the block lists the recipes with `Context.Pages`, renders the cards
in Go (so the list shows without a script), and its script does the picking, storage and Save. Save calls the plugin's
Go action `save`, which runs `WriteMenu` under `Context.Workspace`. Opening the new page uses the runtime's link
navigation (a `data-zen-link` click); if there is none, the planner shows a link to it.

## Interfaces

```go
// engine/recipes
type Pick struct{ Path, Title, Course string }
type Menu struct {
    Title    string
    Date     time.Time
    Servings int
    Week     bool
    Picks    []Pick
}
func (m Menu) Markdown(menuDir string) []byte              // links relative to menuDir
func WriteMenu(root, menuDir string, m Menu) (rel string, err error)
func Slug(title string) string
```

```sh
zenmd recipes menu --title <t> [--servings N] [--week] [--out menus] [--dry-run] <recipe>[=<course>]...
```

```markdown
:::menu-planner{from=recipes}
:::
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the cards, groups, pictures, filter | `builtins/plugins/menuplanner/menuplanner_test.go: TestPlannerCards`, `assets/planner.test.ts: filter` |
| 2–5 | pick, courses, order, servings, kept, clear | `assets/planner.test.ts` |
| 6 | the page text: meal and week | `engine/recipes/menu_test.go: TestMenuMarkdown` |
| 6 | the page passes the menu template's check | `engine/recipes/menu_test.go: TestMenuPassesTemplate` |
| 7 | no overwrite, slugs | `engine/recipes/menu_test.go: TestWriteMenuNoOverwrite`, `TestSlug` |
| 8 | no folder: Copy as markdown | `assets/planner.test.ts: read only`, `menuplanner_test.go: TestReadOnlyApp` |
| 9 | a gone recipe | `assets/planner.test.ts: gone` |
| 10 | the command | `internal/cli/recipes_menu_test.go: TestRecipesMenu` |
| – | the save action's checks | `builtins/plugins/menuplanner/menuplanner_test.go: TestSaveAction` |

Edge cases: a title of only symbols (slug `menu`); a title with `[`, `]` or `*` (escaped in the H1 and links); 300
recipes; a recipe in `recipes/` root with no category; a week with an empty day (left out).

## UI

The cards are the landing cards with pictures, at a small size, with a `.zen-choice` checkbox. The menu column reuses
the shopping list's `.zen-block` with the kit's buttons: Save is `.zen-btn-primary`, Copy and Clear are
`.zen-btn-quiet`; course choices are `.zen-field` selects. Empty state: "Tick recipes to start a menu." Black and white
tokens only, UI font at 14px, keyboard reachable (Space ticks a focused card), live count of picked recipes.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| The save action writes outside the folder | the path is `menuDir` + a slug made only of `[a-z0-9-]`; `menuDir` must be a folder inside the workspace with no `..` or symlink out; the file is created with `O_EXCL` | `TestWriteMenuNoOverwrite`, `TestSaveAction` |
| A page asks to overwrite another page | never: new files only | `TestWriteMenuNoOverwrite` |
| Titles inject markdown or HTML | escaped in the H1 and link text; links are relative paths of pages that exist | `TestMenuMarkdown` |
| A page calls `save` in a loop | one save per click; the action takes at most 100 picks and a 200-character title | `TestSaveAction` |

## Notes

- **Out of scope:** "Add to menu" buttons on recipe pages, nutrition totals for the menu, dragging cards.
- **Integration:** register `menu-planner` in `builtins/builtins.go`; add it to `apps/zenmark/app-assembly.yml` and
  `apps/ios/cookbook/app-assembly.yml`; `zenmd recipes menu` in the CLI reference; the cookbook's `menus/index.md` gets
  a planner (in plugins/cookbook-book).
- **App Store / sandbox:** the save writes inside the open folder, which the sandbox already grants.
- **Changelog:** `A menu planner: tick recipes, give each a course or a day, and save a menu page with its shopping list; zenmd recipes menu does the same (plugins/menu-planner).`

## Prompt

> Implement `specs/plugins/menu-planner/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-menu-planner` on `feature/plugins-menu-planner`, made from `main` after
> plugins/shopping-list and engine/page-images are merged. Only the Owns paths. Tests first, committed failing. No new
> dependencies. Use the plugin kit (docs/wiki/PLUGIN-UI.md) and its review list, and check every Security row. Done
> when the tests pass, with `go vet ./...`, `go test ./...` and the frontend checks of CLAUDE.md. Do not start a
> preview or the app.
