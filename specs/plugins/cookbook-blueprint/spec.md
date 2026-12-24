---
layout: spec
status: done
wave: 95
depends-on: [plugins/recipe-layout, plugins/ingredients, engine/blueprint-hierarchy]
owns:
  - "builtins/blueprints/cookbook/**"
  - "builtins/blueprints/cookbook_test.go"
  - "builtins/pagetemplates/technique.yml"
  - "builtins/pagetemplates/menu.yml"
  - "docs/public/zenmd/how-tos/keep-a-cookbook.md"
target: 0.12.0
branch: claude/project-thread-8ypsut
---
# plugins/cookbook-blueprint

## Purpose

New from Blueprint › Cookbook makes a folder ready for your own recipes. It is the third piece of the cookbook (#67),
and works without the timer, recipe list and shopping list that come later.

## Behaviour

1. **The blueprint `cookbook`** asks for a title and whether to include example pages. It makes a home with a card for
   Recipes, Techniques and Menus.
2. **Recipes** has a folder with an index for each category: Breakfast, Starters, Soups, Mains, Sides, Desserts, Baking
   and Drinks. The Recipes page shows a card for each category, and a category shows a card for each of its recipes, by title.
3. **A new recipe needs no link.** A file in a category folder shows on the category's page and in the sidebar.
4. **A recipe without frontmatter**, dropped into `recipes/`, has the recipe layout. New Page in `recipes/` starts from
   the recipe template.
5. **Techniques and menus** use two new page templates: `technique` (what it is for, Steps, Common mistakes) and `menu`
   (Courses with links to recipes, Ahead of time).
6. **The examples** are one recipe, one technique and one menu. Deleting them leaves no broken link. Without them, no
   page mentions them.
7. A fresh cookbook has no errors and no warnings in `zenmd check`, with and without examples.
8. **Section indexes (engine).** An index with an `order:` lists its folder by itself, so the made page has no list of
   links as well. A section's index does not link a page in a subfolder that has an index of its own among the
   section's pages.

## Architecture

It follows the blueprint model: every page comes from a page template, and the needs are worked out. `.zenmd.yml` has
`layouts:` rules for files without frontmatter; `**/index.md` comes first, because a layout rule also applies to an index.

## Interfaces

```sh
zenmd init --blueprint cookbook <folder> --title "Our kitchen" [--no-examples]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2, 6 | the files, the cards, the examples | `builtins/blueprints/cookbook_test.go: TestCookbookPages` |
| 3, 4 | a dropped file | `builtins/blueprints/cookbook_test.go: TestCookbookNewRecipe` |
| 5 | the page templates pass their own check | `builtins/pagetemplates/pagetemplates_test.go: TestCookbookTemplates` |
| 7 | clean | `builtins/blueprints/check_test.go`, `cookbook_test.go: TestCookbookPages` |
| 8 | index links | `engine/sitetemplates/sections_test.go: TestIndexLinksOnlyWhatItMust` |

## UI

None of its own: the Cookbook card in New from Blueprint, and the `landing` layout's cards, as the Planner has.

## Security

None new: a blueprint is text that is copied, and runs nothing.

## Notes

- **Out of scope:** the shopping list, the recipe list with filters, timers, `zenmd recipes`, the Cookbook app. A new category still needs a link on the Recipes page.
- **Integration:** `presets.go`, the page template list, the generated assembly, the docs and the demo.
- **App Store / sandbox:** none.
- **Changelog:** `A Cookbook blueprint (New from Blueprint, zenmd init --blueprint cookbook): recipes by category, techniques and menus, with page templates for each (plugins/cookbook-blueprint, #67).`

## Prompt

> Implement `specs/plugins/cookbook-blueprint/spec.md` following the rules in `specs/README.md`. Tests first. No new
> dependencies. Done when the tests in the table pass, with `go vet ./...` and `go test ./...`.
