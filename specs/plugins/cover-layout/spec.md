---
layout: spec
status: draft
wave: 106
depends-on: [core/layouts, ui/layout-categories]
owns:
  - "builtins/layouts/cover/**"
  - "builtins/layouts/cover_test.go"
  - "engine/layouts/contents.go"
  - "engine/layouts/contents_test.go"
target: 0.12.0
branch: feature/plugins-cover-layout
---
# plugins/cover-layout

## Purpose

A `cover` layout for the first page of a book: the cover picture, the title, a tagline and the author, and under them
the book's table of contents, built from the sidebar. A cookbook, a handbook or a course opens like a book.

## Behaviour

1. **The cover.** On a wide pane the picture stands on the left at its own shape (a portrait cover stays portrait, at
   most 60% of the pane's height), and the title, the tagline and the author on the right, at the bottom. On a narrow
   pane the picture is on top, at full width. Without a picture, the title block takes the whole width.
2. **Fields:** `cover` (image), `tagline`, `author`, `edition` (a short line such as "2027"). Each is left out when it
   isn't set. The page's own text, if any, follows the cover as an introduction (at most 200 words is a suggestion,
   as for `landing`).
3. **The contents.** Under the text is a "Contents" heading and the sidebar's tree below this page: each top-level
   page as a numbered entry (1, 2, 3 …) and its pages under it, indented. Entries are links. The order is the sidebar's.
4. **Depth.** The option `depth` (1 to 3, default 2) says how many levels show. With 3, a cookbook shows Recipes,
   its categories, and each recipe. An entry with more pages below than shown has nothing extra: the reader follows the link.
5. **Leaving out.** The option `contents: false` hides the contents. Pages with `nav: { hidden: true }` are not
   listed, as in the sidebar.
6. **Long contents** go into two columns on wide panes when there are more than 24 entries, with a top-level entry and
   its pages kept in one column.
7. **Print** puts the cover on its own page and the contents on the next, with no links underlined. In an exported
   site the links go to the exported pages.
8. Category `pages`, so it is listed with `landing` in Settings › Layouts.

## Architecture

`engine/layouts/contents.go` adds `(*Data).Contents(depth int) []Entry`, built by calling the site's existing
`Children(path)` for each level (no change to the site interface). Depth is clamped to 1–3, and a tree is cut at 500
entries. `builtins/layouts/cover/` has `layout.yml`, `layout.html` and `cover.css`, in the style of
`builtins/layouts/landing/`. The layout's picture is `.Field "cover"`; once `engine/page-images` is merged the lead
changes it to `.Image` (Integration).

## Interfaces

```go
// engine/layouts
type Entry struct {
    Title, Path string
    Children []Entry
}
func (d *Data) Contents(depth int) []Entry
```

```yaml
# builtins/layouts/cover/layout.yml
id: cover
category: pages
fields:  { cover: image, tagline: string, author: string, edition: string }
options:
  contents: { type: bool, default: true }
  depth:    { type: int, default: 2 }     # 1 to 3
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2 | cover, fields, missing ones | `builtins/layouts/cover_test.go: TestCoverFields` |
| 3, 4 | the tree, numbering, depth 1–3, clamping | `engine/layouts/contents_test.go: TestContentsDepth`, `cover_test.go: TestCoverContents` |
| 5 | `contents: false`, hidden pages | `builtins/layouts/cover_test.go: TestCoverHidden` |
| 6 | two columns over 24 entries | `builtins/layouts/cover_test.go: TestCoverColumns` (the class is set) |
| 7 | print CSS, exported links | `builtins/layouts/cover_test.go: TestCoverExport` |
| 8 | the layout loads, with category `pages` | `builtins/layouts/cover_test.go: TestCoverLoads` (the registration is the lead's) |

Edge cases: a folder with only the home; a cycle-free but 600-entry tree (cut at 500); titles with markup.

## UI

The title block reuses the landing hero's type (title, tagline) and the post layout's cover radius. The contents
reuse the docs sidebar's indentation and the landing text's link style: no new link look. Numbers are the UI font in
the secondary text token. Black and white tokens only; the links have the usual focus ring; the numbered list is an
`<ol>` so a screen reader reads the levels. No motion.

## Security

None new: the layout prints titles and paths the site already has, escaped by the template.

## Notes

- **Out of scope:** page numbers in print, a back cover, a contents block for other layouts.
- **Integration:** register `cover` in `builtins/layouts/layouts.go`; add `cover` to `apps/zenmark/app-assembly.yml`
  and `apps/ios/cookbook/app-assembly.yml` layouts and regenerate the assemblies; after `engine/page-images`, use
  `.Image` for the picture; a line in the docs' layout reference.
- **App Store / sandbox:** none.
- **Changelog:** `A cover layout: a book's first page with its cover picture, title, author and table of contents (plugins/cover-layout).`

## Prompt

> Implement `specs/plugins/cover-layout/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-cover-layout` on `feature/plugins-cover-layout`. Only the Owns paths; the layout list and
> the assemblies are the lead's. Tests first, committed failing. No new dependencies. Model it on
> `builtins/layouts/landing/`, and follow docs/wiki/UI.md and docs/wiki/PLUGIN-UI.md. Done when the tests in the table
> pass, with `go vet ./...` and `go test ./...`. Do not start a preview or the app.
