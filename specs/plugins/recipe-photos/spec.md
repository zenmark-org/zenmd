---
layout: spec
status: done
wave: 96
depends-on: [plugins/recipe-layout, plugins/cookbook-blueprint]
owns:
  - "builtins/layouts/recipe/**"
  - "builtins/layouts/recipe_test.go"
  - "builtins/pagetemplates/recipe.yml"
  - "builtins/blueprints/cookbook/**"
  - "builtins/blueprints/cookbook_test.go"
target: 0.12.0
branch: claude/project-thread-8ypsut
---
# plugins/recipe-photos

## Purpose

A recipe shows the dish at the top and a picture under the steps that need one, and a new cookbook shows how, with a
real recipe in place of an empty example.

## Behaviour

1. **The cover** (`cover`) fills the recipe's width at 2:1, cut to fit, so a phone photo keeps the dish in view.
2. **A step's photo** is an ordinary markdown image inside a numbered step. It sits under the step's text at one size
   (3:2, at most 360 px wide), so photos of any shape line up. An image with its own width keeps it.
3. **Without photos** the page looks as before.
4. **Print** keeps both, smaller.
5. **The recipe template** says where the photos go: `cover:` for the dish, and an image under a step.
6. **The cookbook's example** is Bean soup, in Soups: amounts that scale, a cover and three step pictures. The pictures
   are in `recipes/soups/images/`, beside the recipe, and are made only with the examples.
7. **Blueprints (engine):** a starting page can have `body:`, its text in place of its template's skeleton. The template
   still gives the frontmatter, and placeholders work.

## Architecture

The layout has no new markup: the sizes are CSS on images in numbered steps. The pictures are drawings made for
Zenmark, so there is no licence to follow.

## Interfaces

```yaml
pages:
  - file: soups/bean-soup.md
    title: Bean soup
    files: [soups/images/bean-soup.svg]
    set: { cover: images/bean-soup.svg }
    body: |
      # {{title}}
```

No CLI flag: `zenmd new page … --set cover=images/soup.jpg` works through the existing command.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2, 4 | cover and step photos | `builtins/layouts/recipe_test.go: TestRecipePhotos`, and by eye |
| 5 | the template | `builtins/pagetemplates/pagetemplates_test.go: TestRecipeTemplate` |
| 6 | the example and its pictures | `builtins/blueprints/cookbook_test.go: TestCookbookPages`, `TestCookbookExampleRecipe` |
| 7 | `body:` | `engine/sitetemplates/sections_test.go: TestPageBody` |

## UI

The cover and the steps keep the `post` layout's cover style: the same corner radius and background.

## Security

None new: images go through the page's own image check, and an SVG in an image runs no script.

## Notes

- **Out of scope:** photos on the category cards, adding a photo by dropping it on the page, a larger view on click.
- **Integration:** `engine/sitetemplates/sections.go`, the docs and the demo page.
- **App Store / sandbox:** none.
- **Changelog:** `Recipes with pictures: a larger cover, photos under the steps at one size, and a Bean soup example with pictures in new cookbooks; a blueprint's starting page can have its own body (plugins/recipe-photos, #67).`

## Prompt

> Implement `specs/plugins/recipe-photos/spec.md` following the rules in `specs/README.md`. Tests first. No new
> dependencies. Done when the tests in the table pass, with `go vet ./...` and `go test ./...`.
