---
layout: spec
status: in-progress
wave: 93
depends-on: [engine/templates-blueprints, ui/layout-categories]
owns:
  - "builtins/layouts/recipe/**"
  - "builtins/layouts/recipe_test.go"
  - "builtins/pagetemplates/recipe.yml"
  - "engine/layouts/sections.go"
  - "engine/layouts/sections_test.go"
  - "engine/layouts/duration_test.go"
  - "engine/structure/duration.go"
  - "engine/structure/duration_test.go"
  - "docs/public/zenmd/reference/layouts/recipe.md"
  - "examples/demo/layouts/recipe.md"
target: 0.12.0
branch: claude/project-thread-8ypsut
---
# plugins/recipe-layout

## Purpose

A recipe page gets its own look: the facts a cook needs at the top (servings, times, difficulty), and the
ingredients beside the method. New Page › Recipe starts one with every part in place. It is the first piece of the
cookbook (#67) and works on its own.

## Behaviour

### The layout `recipe`

1. **The header** shows the cover (when set), the title, a row of facts, and the diet and tags as labels. The facts are
   Servings, Prep, Cook, Total, Difficulty and Cuisine, in that order; each is left out when it isn't set.
2. **Total** is `prep` plus `cook`. It shows only when both are set.
3. **Ingredients beside the method.** The h2 section named by the option `ingredients` (default `Ingredients`, any
   case) sits in a column on the left, and the sections after it on the right. What comes before it (the introduction,
   other sections) stays above both, at full width. The page keeps its source order for keyboard and screen readers.
4. **Narrow panes** stack the two, ingredients first. The width that counts is the pane's, not the window's.
5. **No Ingredients section:** the page reads as one column, with nothing lost.
6. **The source** (`source`, text or a markdown link) shows under the recipe.
7. **Print** keeps the two columns and drops the cover to a smaller height, so a normal recipe fits one page.
8. **Structure.** The layout checks the types of its fields, one H1 and alt text on images.

### Durations

9. **A field type `duration`** for layouts and page templates. It reads `20m`, `20 min`, `1h30m`, `1 h 30 min`,
   `2 hours`, and a whole number as minutes. In a template it is a whole number of minutes, 0 when not set. Anything
   else is a page warning and 0, and a structure problem.
10. **A template function `duration`** adds the minutes it is given and writes them: `20 min`, `2 h`, `1 h 30 min`; 0
    gives an empty text.

### Sections

11. **`.Sections`** gives a layout the page's text, without its H1, split at its h2 headings: each has `ID`, `Text` and
    `HTML` (heading included). Text before the first h2 is a first section with no `ID` or `Text`. An h2 inside
    another element (a callout, a block) does not split. The pieces put together are exactly `.Body`.

### The page template `recipe`

12. **New Page › Recipe** (`recipe.yml`, layout `recipe`): fields `title` and `servings` (both required, servings 4),
    `prep`, `cook`, `difficulty` (easy, medium, hard), `cuisine`, `diet`, `tags`, `cover`, `source`. The skeleton has
    an introduction, Ingredients and Method, and passes its own check with no problems.
13. The template asks for an Ingredients section and a Method section with a numbered list, as warnings.

## Architecture

The layout is a template and CSS, with no script, so it is the same in the app, in exported sites and in print. The
duration parser is in `engine/structure`, which `engine/layouts` imports. `.Sections` is general, so other layouts can
use it. The recipe category is `pages` for now; a category of its own can come with the other cookbook parts.

## Interfaces

```go
// engine/structure
func ParseDuration(v any) (minutes int, ok bool)

// engine/layouts
type Section struct {
	ID, Text string
	HTML     template.HTML
}
func (d *Data) Sections() []Section
```

```yaml
layout: recipe
servings: 4
prep: 20m
cook: 1h30m
difficulty: easy
layoutOptions: { ingredients: Ingrediente }
```

No CLI flag: `zenmd new page recipes/soup.md --template recipe --set servings=2` works through the existing command.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2 | facts, their order, left out when missing, total | `builtins/layouts/recipe_test.go: TestRecipeFacts` |
| 3, 5 | columns, option, order, no section | `builtins/layouts/recipe_test.go: TestRecipeColumns` |
| 4, 7 | container query and print rules | `builtins/layouts/recipe_test.go: TestRecipeCSS`, and by eye |
| 6 | source as a link; a script address is not one | `builtins/layouts/recipe_test.go: TestRecipeSource` |
| 8, 13 | structure | `builtins/layouts/recipe_test.go: TestRecipeStructure` |
| 9 | durations | `engine/structure/duration_test.go`, `engine/layouts/duration_test.go` |
| 10 | the function | `engine/layouts/duration_test.go: TestDurationFunc` |
| 11 | sections | `engine/layouts/sections_test.go` |
| 12 | template and skeleton | `builtins/pagetemplates/pagetemplates_test.go: TestRecipeTemplate` |

## UI

Reuses the `spec` layout's facts (small label over a value), and the `post` layout's cover, title and tag labels.
Tokens only, no motion, no controls. The headings and lists are the page's own.

## Security

- Fields are escaped by the template, and the cover goes through the image check: `TestRecipeFacts`.
- `source` is rendered by the page's own markdown pipeline and sanitised: `TestRecipeSource`.

## Notes

- **Out of scope:** scaling servings (the `ingredients` plugin), timers, the recipe list, the shopping list, Cook mode,
  and the cookbook blueprint. They follow in #67.
- **Integration:** `recipe` in `builtins/layouts/layouts.go`, `builtins/pagetemplates/pagetemplates.go`, the
  generated assembly, the layout lists in the docs and the demo.
- **App Store / sandbox:** none.
- **Changelog:** `A recipe layout and page template: servings, times and difficulty at the top, ingredients beside the method; layouts and page templates have a duration field type, and layouts can split a page into its sections (plugins/recipe-layout, #67).`

## Prompt

> Implement `specs/plugins/recipe-layout/spec.md` following the rules in `specs/README.md`. Tests first, committed
> failing. Only edit the owned paths. No new dependencies. Done when the tests in the table pass, `go vet ./...` and
> `go test ./...` pass, and `zenmd check examples/demo` reports nothing new.
