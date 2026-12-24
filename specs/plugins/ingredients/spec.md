---
layout: spec
status: done
wave: 94
depends-on: [plugins/recipe-layout, ui/plugin-kit]
owns:
  - "builtins/plugins/ingredients/**"
  - "runtime/test/builtin-ingredients.test.ts"
  - "docs/public/zenmd/reference/plugins/ingredients.md"
  - "examples/demo/plugins/ingredients.md"
target: 0.12.0
branch: claude/project-thread-8ypsut
---
# plugins/ingredients

## Purpose

An ingredient list that scales: the reader picks how many people to cook for, and every amount follows. The second piece
of the cookbook (#67).

## Behaviour

### The block

1. **`:::ingredients`** goes around an ordinary markdown list, with `###` groups if wanted. The list keeps the page's own
   look. Above it is a bar with the servings.
2. **The base servings** come from the block's `servings` option, else from the page's `servings:` frontmatter, so a
   recipe says it once. With neither, the list shows as written, without a bar, and the page has a warning. A value that
   is not a whole number from 1 to 999 counts as not given; in the option it is an error in place of the block.
3. **Reading a line.** The amount is what a list item starts with: `200 g`, `200g`, `1.5 l`, `1,5 l`, `1/2`, `1 1/2`,
   `½`, `1½`, and ranges (`2-3`, `2–3`, `2 to 3`). It may be bold. Anything else on the line stays as written.
4. **A second measure** scales too, when the first has a unit and the second follows at once in brackets, after a
   slash or a joining word: `200 g (7 oz) flour`, `1 cup plus 2 tbsp`, `1 lb 4 oz`. In `2 tins (400 g each)` the first has no unit, so only the 2 scales.
5. **Not an amount:** `salt`, `a pinch of salt`, `1-inch piece`, `70% chocolate`, `00 flour`. They stay as written, with
   no warning.
6. **An unclear amount:** `1.500 g` or `1,500 g` can mean two things, and `1/0` nothing. It stays as written, does not
   scale, and the page has a warning that names it.

### Scaling

7. The bar has **−**, the number of servings, **+**, and **Back to 4** once it differs from the recipe. The number goes
   from 1 to 999, and is announced to a screen reader when it changes.
8. **Metric amounts** (g, kg, ml, cl, dl, l) are written as decimals: whole from 100, one decimal from 10, two below.
   A decimal comma stays a comma.
9. **Other amounts** (pieces, spoons, cups) are written with the nearest of ⅛ ¼ ⅓ ½ ⅔ ¾ below 10, and to the nearest half from 10. An
   amount never becomes 0.
10. At the recipe's own servings, every amount reads exactly as it was written.
11. The choice is kept per page, on this Mac or in the browser of an exported site. Several blocks on a page (dough and
    filling) move together.
12. **Print** shows the amounts and the servings as set, without the buttons. Without a script, the list and the
    recipe's servings show.

### The recipe page template

13. The `recipe` template starts with the block around its ingredients (version 1.1.0) and lists the plugin it needs.

## Architecture

Go reads the amounts and marks each with its value, so the page can warn and the command line can use the same reader
later. The script only multiplies and writes. `Context.Frontmatter` is new: the page's frontmatter, for built-in plugins.

## Interfaces

```go
// engine/plugins.Context
Frontmatter map[string]any // the page's own; a copy; built-in plugins only, while a page renders
```

```html
<span class="zi-amount" data-amount="200" data-kind="metric">200</span>
<span class="zi-amount" data-amount="2" data-to="3">2-3</span>
```

Storage: `page-<hash>` holds `{version: 1, page, servings}`; null after Back.

No CLI flag yet: `zenmd recipes scale` in #67 comes with the other recipe commands.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2, 12 | markup, base servings, warnings | `builtins/plugins/ingredients/ingredients_test.go: TestBlock, TestServings` |
| 3, 4, 5, 6 | reading lines | `builtins/plugins/ingredients/ingredients_test.go: TestAmounts, TestUnclearAmounts` |
| 2 | Context.Frontmatter | `engine/render/frontmatter_test.go` |
| 7, 10, 11 | bar, storage, several blocks | `runtime/test/builtin-ingredients.test.ts` |
| 8, 9 | writing amounts | `runtime/test/builtin-ingredients.test.ts` |
| 13 | the template | `builtins/pagetemplates/pagetemplates_test.go: TestRecipeTemplate` |

## UI

The bar is the plugin kit's `.zen-block` with `.zen-btn` and `.zen-btn-quiet`. The list is page text, not a control, so
it stays outside the frame in the page's font, as the content of tabs does. No motion.

## Security

- The markdown goes through the page's own pipeline and is sanitised after the marks are added: `TestBlock`.
- The script sets text only, and ignores a stored value that is not a whole number from 1 to 999: the runtime test.

## Notes

- **Out of scope:** converting between metric and US units, ticking off items, amounts inside the method, oven times.
- **Integration:** the plugin lists in `builtins/builtins.go`, `kit/assembly/generate.go`, the app assembly, the docs and the demo.
- **App Store / sandbox:** none.
- **Changelog:** `:::ingredients scales a recipe: pick the servings and every amount follows; the choice is kept per page (plugins/ingredients, #67).`

## Prompt

> Implement `specs/plugins/ingredients/spec.md` following the rules in `specs/README.md` and docs/wiki/PLUGIN-UI.md.
> Tests first, committed failing. No new dependencies. Done when the tests in the table pass, with `go vet ./...`,
> `go test ./...` and vitest.
