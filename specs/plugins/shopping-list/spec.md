---
layout: spec
status: draft
wave: 106
depends-on: [plugins/ingredients, engine/page-query]
owns:
  - "builtins/plugins/ingredients/**"
  - "engine/recipes/**"
  - "internal/cli/recipes.go"
  - "internal/cli/recipes_test.go"
target: 0.12.0
branch: feature/plugins-shopping-list
---
# plugins/shopping-list

## Purpose

Tick what you already have in a recipe's ingredients, and send the rest to one shopping list for the folder. The list
adds up the same item from several recipes, and you tick things off in the shop. A menu page gives the list for all its
recipes at once.

## Behaviour

### In a recipe

1. **Have it.** Each line of `:::ingredients` gets a checkbox in front, "I have it". Ticked lines are dimmed. The ticks
   are kept per page, with the servings, and Clear ticks undoes them.
2. **Add the missing ones.** A button under the list, "Add missing to shopping list", adds every line that is not
   ticked, at the servings shown, to the folder's shopping list, with the recipe's title. Pressing it again for the same
   recipe replaces that recipe's lines (no doubles). The button then reads "Added 8 · Open list" with a link to the list
   page, when one exists.
3. **Lines without an amount** (salt, a handful of parsley) are added as written.

### The list

4. **`:::shopping-list`** on any page shows the folder's list. Like items are merged: the same item in the same family
   of units is summed (`120 g lentils` + `80 g lentils` = `200 g lentils`; `1 l` + `500 ml` = `1.5 l`; `2 onions` +
   `1 onion` = `3 onions`). Different families stay as two lines (`2 tbsp oil` and `14 g oil`). Items match by their name
   without amount, case, plural `s` and words in brackets.
5. Each line shows which recipes it is for (in small text). A line can be ticked as bought, and **Remove**, **Clear
   bought** and **Clear all** do what they say (Clear all asks first).
6. **Group by** recipe or by item (a choice at the top, kept). By item is the default.
7. **Copy** puts the list as plain text on the clipboard, one line each, bought ones left out. **Print** prints only the
   list.
8. **From a page.** `:::shopping-list{from=page}` instead lists the ingredients of every recipe the page links to, at
   the servings the page says (`servings:`) or the recipes' own, merged as in rule 4, with the "I have it" ticks of each
   recipe left out. It needs no clicks, so a menu always has its list. Links to pages that are not recipes, or have no
   `:::ingredients`, are skipped; a link to a missing page is a page warning.
9. With no script, and in print, `:::shopping-list{from=page}` shows the merged list as a plain list. `:::shopping-list`
   (the folder's list, which lives in storage) shows a line saying the list is kept in the app or the browser.

### The command line

10. `zenmd recipes shopping <file>...` prints the merged list of the given recipes and menus (a menu stands for the
    recipes it links to) as a markdown list. `--servings N` scales every recipe to N; `--have <item>` (repeatable) leaves
    an item out; `--by recipe` groups by recipe; `--json` gives the lines as JSON.

## Architecture

The parsing already lives in `builtins/plugins/ingredients/amounts.go`. It moves to a new engine package
`engine/recipes` (amounts, scaling, item names, units and merging), and the plugin and the CLI both call it. The
shopping list is a second block of the `ingredients` plugin (`Blocks: ["ingredients", "shopping-list"]`, as `rating`
has `rating-results`), so both blocks share one storage: per-page ticks under `have/<page>`, the folder's list under
`list`. `from=page` is done in Go at render time: the block finds the page's links to `.md` files, reads them with
`Context.ReadFile`, finds their `:::ingredients` blocks and merges, so it works in exports and print. `internal/cli/recipes.go`
adds the `recipes` command with its `shopping` subcommand; plugins/menu-planner adds `menu` to it later.

## Interfaces

```go
// engine/recipes
type Line struct {
    Text   string   // as written
    Amount *Amount  // nil when it has none
    Item   string   // the name used to merge
    From   []string // recipe titles
}
func ParseLine(s string) Line
func Scale(l Line, from, to int) Line
func Merge(lines []Line) []Line
func FromMarkdown(src []byte) (servings int, lines []Line) // the :::ingredients blocks of a page
```

```sh
zenmd recipes shopping <file>... [--servings N] [--have <item>]... [--by item|recipe] [--json]
```

```markdown
:::shopping-list
:::

:::shopping-list{from=page}
:::
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 3 | ticks, kept, cleared | `builtins/plugins/ingredients/assets/shopping.test.ts: have it` |
| 2 | add missing, replace not double | `assets/shopping.test.ts: add missing` |
| 4 | merging by item and unit family | `engine/recipes/merge_test.go: TestMerge` |
| 5–7 | bought, remove, clear, group, copy | `assets/shopping.test.ts: the list` |
| 8, 9 | from=page, skipped and missing links, static output | `builtins/plugins/ingredients/shopping_test.go: TestShoppingFromPage` |
| 10 | the command and its flags | `internal/cli/recipes_test.go: TestRecipesShopping` |
| – | the move of amounts.go keeps every ingredients test passing | the existing `ingredients_test.go` |

Edge cases: `1,5 l` and `1.5 l` merging; `2-3 carrots` + `1 carrot` (a range stays a range: `3–4 carrots`); the same
recipe linked twice from a menu (counted once); 0 recipes (an empty list with a line saying so); a list of 500 lines.

## UI

The "I have it" boxes are the plugin kit's `.zen-choice` checkboxes; the add button is `.zen-btn-quiet`; the list is a
`.zen-block` with the kit's buttons (Copy and Print quiet, Clear all quiet with a confirm). The group choice is the
kit's segmented `.zen-choice`. Bought lines are struck through and dimmed, not coloured. Empty state: "Nothing on the
list. Use Add missing to shopping list in a recipe." UI font at 14px; keyboard reachable; the count is announced.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| `from=page` reads files outside the folder | only through `Context.ReadFile`, which refuses them | `TestShoppingFromPage` (a `../` link) |
| Item text with markup in the list | set as text; static output escaped | `shopping.test.ts: text`, `TestShoppingFromPage` |
| Storage grows without end | at most 1,000 lines; the oldest recipe's lines go first, with a note | `shopping.test.ts: cap` |

## Notes

- **Out of scope:** aisles, prices, sharing the list with another device, a list per menu kept in storage.
- **Integration:** `zenmd recipes` in `docs/public/zenmd/reference/cli.md`; `plugins.ingredients` keys in
  `reference/configuration.md`; a `shopping-list.md` page in the cookbook blueprint (in plugins/cookbook-book). The
  `recipes` command is registered in `internal/cli` (this spec owns `recipes.go`; the lead adds the one line in the root
  command if it is in another file).
- **App Store / sandbox:** none; the clipboard write is a user action.
- **Changelog:** `A shopping list: tick what you have in a recipe, add the rest to one list that adds up like items, and get a menu's list with :::shopping-list{from=page} or zenmd recipes shopping (plugins/shopping-list).`

## Prompt

> Implement `specs/plugins/shopping-list/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-shopping-list` on `feature/plugins-shopping-list`. Only the Owns paths. Tests first,
> committed failing. No new dependencies. Start by moving the amount code to `engine/recipes` with every existing
> ingredients test still passing, and commit that alone. Use the plugin kit (docs/wiki/PLUGIN-UI.md) and its review
> list. The recipes of `/Users/dragosh/Developer/zen-content/cookbooks/dashbook/recipes/` may be read for real cases
> (never changed). Done when the tests pass, with `go vet ./...`, `go test ./...` and the frontend checks of
> CLAUDE.md. Do not start a preview or the app.
