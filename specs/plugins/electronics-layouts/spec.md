---
layout: spec
status: done
wave: 111
depends-on: [core/layouts, engine/page-images, ui/layout-categories]
owns:
  - "builtins/layouts/project/**"
  - "builtins/layouts/part/**"
  - "builtins/layouts/manual/**"
  - "builtins/layouts/electronics_test.go"
  - "engine/layouts/electronics.go"
  - "engine/layouts/electronics_test.go"
target: 0.12.0
branch: feature/plugins-electronics-layouts
---
# plugins/electronics-layouts

## Purpose

Three layouts for hardware project folders (#56): `project`, the folder's home with its status, next step and the way
through the build; `part`, one component with its picture, facts and how to test it; and `manual`, an owner's manual
laid out as a booklet, the way the Wi-Fi radio's is. They only use the page's own markdown and frontmatter, so they
work with or without the electronics plugins.

## Behaviour

### `project`

1. **The head.** The title, the first paragraph as the lead, and a line of facts from the frontmatter: **Status**
   (`status:` as a `.zen-status` badge: `planning`, `building`, `testing`, `done`, or any word), **Next step**
   (`next:`, markdown with links) and **Version** (`version:`). Each is left out when not set. The folder's `logo:` (or
   the page's picture, engine/page-images) sits beside the title.
2. **The hero figure.** The first figure, diagram or image before the first `##` is shown full width under the head
   (the block diagram in the template).
3. **The way through.** The ordered list under `## The way through` (option `steps`, for another language) is shown as
   numbered cards in a row (two to four per row by width): the bold lead (`**Plan:**`) as the card's title and the rest
   as its text, with its links. A card whose first link's page has `status: done` gets a tick.
4. **Other sections** (Folders, Commands) follow at the wide reading width, as the `wide` layout does.

### `part`

5. **The head.** The picture (`image:`, else engine/page-images, else none) beside the title and a facts table from the
   frontmatter: Value (`value:`), Package (`package:`), Refs (`refs:`, a list), Qty (`qty:`), Datasheet (`datasheet:`,
   an http(s) link shown as "Datasheet"), Supplier (`supplier:`, `url:`). Each row is left out when not set.
6. **Sections it knows** (option names for another language): `## Pins` (a `:::pinout` or a table) right under the
   head, `## Test it` as numbered blocks like the technique layout's steps, `## Where it is used` as a list of links.
   Other sections follow as text.
7. **The bom id.** `id:` (a bom part id) adds `data-part` to the page, so a later drawing can point at it.

### `manual`

8. **The cover.** The title, the first paragraph and the first figure make a cover: on screen a full-width card, in
   print a page of its own.
9. **Contents.** After the cover, a short list of the `##` sections with their numbers (the booklet's contents). On
   screen it is a row of links; in print each shows its page number when the print engine gives one, else nothing.
10. **Sections as pages.** In print each `##` starts a new page (option `pages=false` turns it off); on screen they are
    numbered blocks with a thin rule between them.
11. **Callout numbers.** A figure's caption that starts with `1: light. 2: button.` is shown as a numbered legend
    under the figure (`1` light, `2` button), one per line.
12. **Tables** of two columns titled like `You do | It does` or `You see | Do this` are shown as full-width rows with
    the first column strong. Any table keeps the table plugin's Expand.
13. **Facts.** A table with an empty header row (as in the template's Facts) is shown as a compact facts box.

### All three

14. Category `pages` in Settings › Layouts; help text with snippets; structure checks: one H1 (suggestion), images
    have alt text. Accessibility reading settings apply (layout pages follow Settings › Accessibility).

## Architecture

Three folders under `builtins/layouts/`, each a `layout.yml`, `layout.html` (Go template with the `Data` methods:
`Field`, `Option`, `Sections`, `Image`, `Body`, `BodyWithoutContents`) and CSS; `project` and `manual` need no script.
The cards of item 3 and the facts of items 5 and 13 are drawn from `.Sections` in the template. The page `status` of
item 3 comes through `childMeta` as for landing cards. New Data methods, if any are needed, are named in the report
and added by the lead (`engine/layouts` is not owned).

## Interfaces

```yaml
# builtins/layouts/project/layout.yml (shape)
id: project
category: pages
fields:
  status:  { type: string }
  next:    { type: string }
  version: { type: string }
options:
  steps: { type: string, default: "The way through" }
```

```yaml
# part
fields: { value, package, refs: {type: list}, qty: {type: number}, datasheet, supplier, url, image: {type: image}, id }
options: { pins: "Pins", test: "Test it", used: "Where it is used" }
# manual
options: { pages: { type: boolean, default: true } }
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–4 | project: head, hero, cards with ticks, sections | `builtins/layouts/electronics_test.go: TestProjectLayout` |
| 5–7 | part: head, facts, known sections, data-part | `electronics_test.go: TestPartLayout` |
| 8–13 | manual: cover, contents, print pages, legend, two-column tables, facts | `electronics_test.go: TestManualLayout` |
| 14 | category, help, structure, the shared layout checks | `builtins/layouts/layouts_test.go` (existing, runs on every layout), `electronics_test.go: TestCategories` |

The template's own pages are the fixtures: its `README.md`, `docs/public/manual/manual.md` and a part page made from
`docs/wiki/bom.md`, copied into testdata.

Edge cases: a project page without `## The way through`; a list item without a bold lead (the card has no title); a
part page with no frontmatter; a manual with no figure (the cover has no picture); a `datasheet:` with `javascript:`
(dropped); a long `next:` (it wraps).

## UI

`project` reuses the landing layout's cards and the `.zen-status` badge; `part` reuses the recipe cover beside the
title and the technique layout's numbered blocks; `manual` reuses the cover layout's first page and the print rules of
ui/print. Black and white tokens only, the reading font and the reading settings. Keyboard: cards are links in reading
order. Reduced motion: no transitions.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Frontmatter injects HTML | Go templates escape every field; `next:` is rendered as markdown through the page's sanitised pipeline | `TestProjectLayout` |
| Links with `javascript:` | `datasheet:` and `url:` must be http(s), else left out | `TestPartLayout` |

## Notes

- **Out of scope:** a full booklet export with exact page numbers (needs the PDF export to report them), a parts page
  inside the manual drawn from the bom (a `:::bom{view=cards}` in the page does it), a `bench-test` layout (test pages
  keep the `course` layout with `:::measure`).
- **Integration (lead, at merge):** the three ids in `builtins/layouts/layouts.go` (embed and `IDs`), the fixed lists in `builtins/builtins_test.go`, `kit/assembly/assembly_test.go` and `TestLayoutNeeds` (`project` needs `specs`), `data-part` on `article` in `engine/render/sanitise.go`, the regenerated assemblies, and reference pages `docs/public/zenmd/reference/layouts/{project,part,manual}.md` with their rows.
- **App Store / sandbox:** none.
- **Changelog:** `Three layouts for hardware projects: project (the home with status, next step and the way through as cards), part (a component with its picture, facts and test) and manual (an owner's booklet) (plugins/electronics-layouts, #56).`

## Prompt

> Implement `specs/plugins/electronics-layouts/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-electronics-layouts` on `feature/plugins-electronics-layouts`, made from `main`. Only the
> Owns paths. Tests first, committed failing. No new dependencies. Read `~/Developer/DIY/_template_project_` (README,
> docs/public/manual, docs/wiki/bom.md) and `~/Developer/DIY/WIFI-Radio/docs/manual` for the look; copy what you need
> into testdata and never edit those folders. Model the layouts on `builtins/layouts/{landing,technique,cover,recipe}`.
> Check every Security row. If you need a new `Data` method in `engine/layouts`, stop and report it. Done when the
> tests pass, with `go vet ./...`, `go test ./...` and the frontend checks of CLAUDE.md. Never launch the app, start
> servers, push or touch `main`.
