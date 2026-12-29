---
layout: spec
status: draft
wave: 106
depends-on: [plugins/recipe-layout, plugins/cookbook-blueprint]
owns:
  - "builtins/layouts/technique/**"
  - "builtins/layouts/technique_test.go"
  - "builtins/pagetemplates/technique.yml"
target: 0.12.0
branch: feature/plugins-technique-layout
---
# plugins/technique-layout

## Purpose

A cooking technique reads like a card from a cooking class, not a docs article: what it is for and what you need at
the top, the steps as large numbered blocks, and the common mistakes set apart. It is the sister of the `recipe`
layout.

## Behaviour

1. **The head.** The cover picture (2:1, as a recipe's), the title, and the first paragraph as a lead in a larger size.
   Under it a line of facts: **Time** (`time:`, a duration), **Equipment** (`equipment:`, a list), **Good for**
   (`tags:`). Each is left out when not set.
2. **Steps.** The ordered list under `## Steps` is shown as numbered blocks: a large number on the left, the text on the
   right, one block per step, with the step's photo (an image under the step, as in recipes) at the width of the text.
   A step's sub-list stays inside its block.
3. **Common mistakes.** The list under `## Common mistakes` is shown as a set of boxes, two to a row on wide panes, each
   with its bold lead (`**Old beans.**`) as the box's title when the item starts with one.
4. **Other sections** (Times, Sources, Why it works) follow as ordinary text, at the reading width. Wide tables keep the
   table plugin's Expand.
5. **No sidebar outline column** of the docs layout: the page is one column, centred, like a recipe.
6. **Callouts** (`:::warning`, `:::tip`) keep their own look, and a callout before the steps sits under the head.
7. **The `technique` page template** (version 2.0.0) uses this layout and adds the fields `time`, `equipment` and
   `cover`. Its skeleton has the lead, Steps and Common mistakes, as now. Pages made from version 1 still pass its check.
8. **Print** fits the head and the steps without breaking a step across pages; the mistake boxes print as a list.
9. Category `pages`, next to `recipe` in Settings › Layouts.

## Architecture

`builtins/layouts/technique/` with `layout.yml`, `layout.html` and `technique.css`, in the style of
`builtins/layouts/recipe/`, using `.Sections` to find Steps and Common mistakes by heading (as the recipe layout finds
Ingredients). The numbered blocks and boxes are CSS on the list the page already has: no change to the markdown. The
heading names are options (`steps: Steps`, `mistakes: Common mistakes`) so another language can use its own.

## Interfaces

```yaml
# builtins/layouts/technique/layout.yml
id: technique
category: pages
fields:
  time:      { type: duration }
  equipment: { type: list }
  cover:     { type: image }
  tags:      { type: list }
options:
  steps:    { type: string, default: "Steps" }
  mistakes: { type: string, default: "Common mistakes" }
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | head, lead, facts, missing ones | `builtins/layouts/technique_test.go: TestTechniqueHead` |
| 2 | numbered steps with photos and sub-lists | `builtins/layouts/technique_test.go: TestTechniqueSteps` |
| 3 | mistake boxes, the bold lead as title | `builtins/layouts/technique_test.go: TestTechniqueMistakes` |
| 4, 6 | other sections and callouts in order | `builtins/layouts/technique_test.go: TestTechniqueOrder` |
| 7 | template 2.0.0, version-1 pages still pass | `builtins/layouts/technique_test.go: TestTechniqueTemplate` |
| 8 | print CSS | `builtins/layouts/technique_test.go: TestTechniquePrint` |
| 9 | the layout loads, category | `builtins/layouts/technique_test.go: TestTechniqueLoads` |

Edge cases: no Steps section (shown as plain text, no error); headings in another case (`## steps`); a Steps list that is
not ordered (shown as written, and the template's check warns as now).

## UI

The head reuses the recipe layout's cover, title and facts line (`.zl-recipe-facts` look). The step numbers use the UI
font at a large size in the primary text token. The mistake boxes reuse the plugin kit's `.zen-block` border and radius.
Black and white tokens only; one column; no motion. The numbers are the `<ol>`'s own, so screen readers read "1 of 7".

## Security

None new: a layout over the page's own sanitised HTML.

## Notes

- **Out of scope:** "Recipes that use this technique" (needs the links of other pages; later), timers in the steps
  (the `timer` plugin may add them; it is not wired here).
- **Integration:** register `technique` in `builtins/layouts/layouts.go`; add it to `apps/zenmark/app-assembly.yml` and
  `apps/ios/cookbook/app-assembly.yml`; the cookbook blueprint's `.zenmd.yml` maps `techniques/**` to it (in
  plugins/cookbook-book); a line in the docs' layout reference.
- **App Store / sandbox:** none.
- **Changelog:** `A technique layout for cooking techniques: a head with time and equipment, the steps as large numbered blocks, and the common mistakes set apart (plugins/technique-layout).`

## Prompt

> Implement `specs/plugins/technique-layout/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-technique-layout` on `feature/plugins-technique-layout`. Only the Owns paths. Tests first,
> committed failing. No new dependencies. Model it on `builtins/layouts/recipe/`; follow docs/wiki/UI.md and
> docs/wiki/PLUGIN-UI.md. For real pages to test against, the techniques of
> `/Users/dragosh/Developer/zen-content/cookbooks/dashbook/techniques/` may be read (never changed; copy what a test
> needs into testdata, without personal data). Done when the tests pass, with `go vet ./...` and `go test ./...`. Do
> not start a preview or the app.
