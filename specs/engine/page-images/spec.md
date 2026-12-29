---
layout: spec
status: draft
wave: 106
depends-on: [plugins/recipe-photos, core/layouts]
owns:
  - "engine/layouts/apply.go"
  - "engine/layouts/images.go"
  - "engine/layouts/images_test.go"
  - "builtins/layouts/landing/**"
  - "builtins/layouts/recipe/**"
  - "builtins/layouts/landing_images_test.go"
target: 0.12.0
branch: feature/engine-page-images
---
# engine/page-images

## Purpose

A page has a picture without saying so. Put `assets/images/recipes/soups/lentil-tomato-soup.jpeg` next to nothing else,
and the soup's card and its page show it. Put `assets/images/recipes/Soups.jpeg`, and every soup with no picture of
its own uses the category's picture. Landing cards show the picture above the title and the first paragraph.

## Behaviour

### Where a page's picture comes from

1. **The page's own `cover:`** comes first, as now.
2. **A picture by its path.** A page at `<dir>/<name>.md` takes `assets/images/<dir>/<name>.<ext>`. An index page
   `<dir>/index.md` takes `assets/images/<dir>.<ext>`, the folder's picture. So `recipes/soups/index.md` takes
   `assets/images/recipes/soups.jpeg`, and the home `index.md` takes `assets/images/cover.<ext>`.
3. **The folder's picture.** A page with neither takes the picture of its folder (rule 2 for the folder's index),
   then of the folder above it, up to, but not including, the root. So a soup with no picture shows `Soups.jpeg`, and a
   new category with no picture shows the Recipes picture if there is one.
4. **Names match without case**, and the extensions are `jpeg`, `jpg`, `png`, `webp`, `avif` and `svg`, in that order.
   `Soups.jpeg`, `soups.JPG` and `soups.png` all match `soups`. When two files match, the first extension in the list wins,
   then the first name in sorted order, so the choice is always the same.
5. **Only regular files inside the folder** count: a symlink that leads out of the folder, a directory named
   `soups.jpeg` or a file over 20 MB is skipped.
6. A layout gets the picture as `.Image` for its own page and `.Image` on each of `.Children`. Each is the URL the page
   uses for an image, or "" for none. `.Field "cover"` stays what the frontmatter says.

### Cards with pictures

7. **The `landing` layout's cards** show the picture at the top of the card (3:2, cropped to fill, `loading="lazy"`,
   `alt=""` since the title says what it is), then the title and the first paragraph. A card without a picture is the
   card it is now. A row of cards with and without pictures keeps the titles on one line.
8. **The hero** of a landing page uses `.Image`, so a section index shows its folder picture without a `cover:` line.
   A new option `hero-image` (bool, default true) turns this off. The home's hero is unchanged when its layout is not
   `landing`.
9. **The `recipe` layout's cover** uses `.Image`: a recipe with no `cover:` shows its own picture by path, else its
   category's picture. An option `category-cover` (bool, default true) leaves out the category picture, so only a
   recipe's own picture shows.

### Building a site

10. `zenmd export site` and the printed page copy the pictures they show, as they copy any image a page uses. Pictures
    nobody shows are not copied.
11. Looking pictures up is cheap: one listing of each `assets/images` folder per build or render, kept until a file in
    `assets/images` changes. A landing page with 200 cards renders in under 50 ms more than without pictures.

## Architecture

`engine/layouts/images.go` holds the rules: `ImageFor(fsys, pagePath)`, with an index of `assets/images` built once
per site (a map from the lower-case path without extension to the file). `apply.go` adds `Image` to `Child` and an
`Image()` method on `Data`. The site interface the layouts use (`Children(path)`) fills `Child.Image`. The URL is
made the way the renderer makes an image URL in the app (`/_ws/…`) and in an export (relative to the page), so the
copy in rule 10 sees it. The watcher already re-renders on a changed file; the index is dropped when a path under
`assets/images` changes.

## Interfaces

```go
// engine/layouts
type Child struct{ Title, Path, Summary, Image string }
func (d *Data) Image() string
func ImageFor(fsys fs.FS, pagePath string) (file string, ok bool) // workspace-relative image file
```

```yaml
# builtins/layouts/landing/layout.yml
options:
  hero-image: { type: bool, default: true }
# builtins/layouts/recipe/layout.yml
options:
  category-cover: { type: bool, default: true }
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–3 | cover first, then the path, then the folders up | `engine/layouts/images_test.go: TestImageForOrder` |
| 4 | case, extensions, ties | `engine/layouts/images_test.go: TestImageForNames` |
| 5 | symlink out, directory, size | `engine/layouts/images_test.go: TestImageForSkips` |
| 6 | `.Image` and `Child.Image` | `engine/layouts/images_test.go: TestDataImage` |
| 7 | cards with and without pictures | `builtins/layouts/landing_images_test.go: TestLandingCardImages` |
| 8 | the hero, `hero-image: false` | `builtins/layouts/landing_images_test.go: TestLandingHeroImage` |
| 9 | the recipe cover, `category-cover: false` | `builtins/layouts/landing_images_test.go: TestRecipeCoverFallback` |
| 10 | export copies only the shown pictures | `builtins/layouts/landing_images_test.go: TestExportCopiesCardImages` |
| 11 | 200 cards | `engine/layouts/images_test.go: TestImageIndexOnce` (the index is built once; timing is not asserted) |

Edge cases: no `assets/images` folder; `assets/images/recipes` both a folder and `recipes.jpeg`; a page named
`index.md` at the root; names with spaces and accents (`Crème brûlée.jpeg`).

## UI

The cards are the landing layout's cards with a picture on top: the same border, radius, focus ring and hover. The
picture has the post cover's radius at the top corners and no border of its own. Black and white tokens only. On
narrow panes the cards go to one column with the picture at full width. In print the pictures show at a smaller height
(1.5:1) and the cards don't split across pages.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A symlink in `assets/images` points out of the folder | only regular files whose real path stays in the folder | `TestImageForSkips` |
| A huge file slows rendering | skipped over 20 MB; the index lists, it does not read | `TestImageForSkips` |
| A name with markup | the URL is escaped by the template; the alt text is empty | `TestLandingCardImages` |

## Notes

- **Out of scope:** making thumbnails, choosing a picture's crop, pictures in the sidebar.
- **Integration:** docs/public/zenmd reference on layouts (landing and recipe options, the image rule), and a line in
  `docs/wiki/TEMPLATES.md` on the image rule.
- **App Store / sandbox:** none; files are inside the open folder.
- **Changelog:** `Pages find their picture by name: assets/images/<folder>/<page>.jpeg, else the folder's picture, shown on landing cards, landing heroes and recipe covers (engine/page-images).`

## Prompt

> Implement `specs/engine/page-images/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/engine-page-images` on `feature/engine-page-images`. Only the Owns paths. Tests first, committed
> failing. No new dependencies. Read `builtins/layouts/landing/` and `builtins/layouts/recipe/` and how the renderer
> makes image URLs in the app and in exports before you start. Done when the tests in the table pass, with
> `go vet ./...` and `go test ./...`. The lead checks the look; do not start a preview or the app.
