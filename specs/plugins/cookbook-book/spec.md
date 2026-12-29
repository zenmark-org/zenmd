---
layout: spec
status: draft
wave: 108
depends-on: [engine/page-images, plugins/cover-layout, plugins/technique-layout, plugins/timer, plugins/shopping-list, plugins/menu-planner]
owns:
  - "builtins/blueprints/cookbook/**"
  - "builtins/blueprints/cookbook_test.go"
  - "builtins/pagetemplates/recipe.yml"
  - "builtins/pagetemplates/menu.yml"
  - "docs/public/zenmd/how-tos/keep-a-cookbook.md"
  - "engine/index/meta.go"
  - "engine/index/children_test.go"
  - "../zen-worktrees/dashbook/** (a copy of the DASHBook, see Notes)"
target: 0.12.0
branch: feature/plugins-cookbook-book
---
# plugins/cookbook-book

## Purpose

The Cookbook blueprint, version 2: a cookbook that opens like a book. It has a cover with the contents, recipe
categories as picture cards, technique pages with their own look, a glossary, timers in the steps, a shopping list and a
menu planner. The DASHBook (a DASH diet cookbook made with the blueprint) is brought up to the same version.

## Behaviour

### The blueprint (version 2.0.0)

1. **The home** uses the `cover` layout: the cover picture (`assets/images/cover.<ext>` by the page-images rule), the
   title, the tagline, the author (a new question, "Author", optional), and the contents to depth 2.
2. **Recipes** shows a picture card for each category and nothing else: no list of links in the page's text. A category
   page shows a picture card for each recipe.
3. **Pictures by name.** `assets/images/recipes/README.txt` explains the rule: `assets/images/recipes/<Category>.jpeg`
   for a category and its recipes without a picture, `assets/images/recipes/<category>/<recipe>.jpeg` for one recipe.
   The example recipe's pictures follow it (`assets/images/recipes/soups/bean-soup.svg`, its step photos stay beside
   the recipe), and its `cover:` line goes, since the rule finds it.
4. **Techniques** use the `technique` layout and the `technique` template 2.0.0; the example technique has `time:` and
   `equipment:`.
5. **A glossary** section: `glossary/index.md` from `glossary-index`, terms from `term`, as in techdocs and learning.
   With examples, three terms (Simmer, Blanch, Fold), linked from the example recipe and technique where they are used.
6. **Timers.** The `recipe` template (version 1.3.0) lists `plugins: [ingredients, timer]`; the example recipe's steps
   get timers by themselves.
7. **The shopping list.** A top-level page `shopping-list.md` ("Shopping list") with `:::shopping-list`. The `menu`
   template (version 1.1.0) ends its Courses with a `## Shopping list` section holding `:::shopping-list{from=page}`.
8. **The menu planner.** `menus/index.md` holds `:::menu-planner` under a short line, above the cards of the saved menus.
9. **`.zenmd.yml`** maps `techniques/**` to `technique`, `glossary/**` to `term` (its index to `glossary-index`), and
   keeps `**/index.md` first.
10. A fresh cookbook has no errors and no warnings in `zenmd check`, with and without examples. Deleting the examples
    leaves no broken links.
11. **Upgrading.** A cookbook made with blueprint 1.x still opens and checks clean; `zenmd blueprint show cookbook` lists
    what 2.0.0 adds. (No automatic upgrade of existing folders.)

### The DASHBook

12. `cookbooks/dashbook` is updated to the new pieces, keeping all of its text:
    - its home uses `cover` (the cover picture, "DASHBook", the tagline, the contents to depth 2), and keeps its line
      about Build a plate;
    - `recipes/index.md` loses its list of links;
    - the category pictures move from `assets/images/<Category>.jpeg` to `assets/images/recipes/<Category>.jpeg`;
      `cover.jpeg` stays at `assets/images/cover.jpeg`;
    - the techniques get `time:` and `equipment:` where the page says them, and use the `technique` layout;
    - a glossary of the terms the book uses and does not explain (for example DASH, sodium, potassium, a serving, legume,
      pulse, whole grain, saturated fat, fibre, sous vide, al dente, simmer, blanch, sear, deglaze), each from what the
      book's own pages say, with links from the first use in a page;
    - `shopping-list.md`, the planner in `menus/index.md`, and `:::shopping-list{from=page}` in both menus;
    - `.zenmd.yml` and `.zen/templates/` brought to the new template versions.
13. **Categories need no link (engine).** `nav: { children: folder }` on an index also adopts the index page of each
    subfolder that no link places, with that subfolder's own pages under it. So `recipes/index.md` with
    `children: folder` lists every category, and a new category folder with an `index.md` shows on the Recipes page, in
    the sidebar and in the cover's contents without a link or a `nav.parent`. A subfolder page that is not an index is
    not adopted by the folder above. The blueprint's Recipes index uses it, and the DASHBook drops the
    `parent: recipes/index.md` lines its categories have today.
14. **A new cookbook looks like the DASHBook.** Everything changed by hand in the DASHBook on 29 Dec 2026 comes with
    every new cookbook, without editing:
    - the home is `layout: cover` with the picture behind the whole page (the layout's default `background: true`);
    - `recipes/index.md` has `nav: { children: folder, sort: title }` and no list of links, so it shows only cards;
    - categories show their picture from `assets/images/recipes/<Category>.jpeg` and need no `nav.parent`;
    - `.zenmd.yml` maps `techniques/**` to the `technique` layout and template;
    - `.zen/templates/` gets `technique` 2.0.0 and `recipe` 1.3.0 with `plugins: [ingredients, timer]`;
    - the glossary, `shopping-list.md` and the menu planner are there.
15. The DASHBook checks clean in `zenmd check` afterwards, and `zenmd export site` builds it with every picture.

## Architecture

Blueprint text and page templates only, plus the how-to. The pieces come from the specs it depends on. The DASHBook is
edited in a copy at `../zen-worktrees/dashbook`, which the lead makes from the user's folder and copies back after
review (the folder is not in git, so the lead keeps a dated backup).

## Interfaces

```sh
zenmd init --blueprint cookbook <folder> --title "Our kitchen" [--set author="…"] [--no-examples]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 2 | cover home, picture cards, no link list | `builtins/blueprints/cookbook_test.go: TestCookbookCover`, `TestCookbookPages` |
| 3 | the image rule's README, the example's pictures | `builtins/blueprints/cookbook_test.go: TestCookbookImages` |
| 4, 9 | technique layout, `.zenmd.yml` rules | `builtins/blueprints/cookbook_test.go: TestCookbookLayouts` |
| 5 | glossary and its links | `builtins/blueprints/cookbook_test.go: TestCookbookGlossary` |
| 6, 7, 8 | templates' plugins, shopping list, planner | `builtins/blueprints/cookbook_test.go: TestCookbookPlugins` |
| 10 | clean, with and without examples | `builtins/blueprints/check_test.go`, `cookbook_test.go: TestCookbookPages` |
| 11 | a 1.x cookbook still checks clean | `builtins/blueprints/cookbook_test.go: TestCookbookV1StillClean` (a testdata copy of a 1.1.0 cookbook) |
| 13 | subfolder indexes adopted, their pages stay under them, other pages not | `engine/index/children_test.go: TestFolderChildrenAdoptSubfolderIndexes` |
| 14 | a fresh cookbook has each item of rule 14 | `builtins/blueprints/cookbook_test.go: TestCookbookLikeDashbook` |
| 12, 15 | the DASHBook | the lead runs `zenmd check` and `zenmd export site` on the copy, and reviews the diff of the copy |

## UI

None of its own: the pieces' layouts and plugins.

## Security

None new: a blueprint is text that is copied, and runs nothing. The DASHBook copy has no personal data added.

## Notes

- **Out of scope:** an automatic upgrade of old cookbooks, nutrition totals, the iOS Cookbook app's screens.
- **Integration:** bump the blueprint version in `presets.go` if listed there; `apps/ios/cookbook/app-assembly.yml` and
  `apps/zenmark/app-assembly.yml` gain `cover`, `technique`, `glossary`, `term`, `timer` and `menu-planner` if the
  earlier merges did not add them; regenerate the assemblies; `examples/demo/features/blueprints.md` mentions the new
  pieces only if the demo's build has them.
- **The DASHBook:** the lead copies `/Users/dragosh/Developer/zen-content/cookbooks/dashbook` to
  `../zen-worktrees/dashbook` before the subagent starts, and after review backs up the original to
  `/Users/dragosh/Developer/zen-content/cookbooks/dashbook-backup-<date>` and copies the copy back, with the user's go-ahead.
- **App Store / sandbox:** none.
- **Changelog:** `Cookbook blueprint 2.0: a cover with the contents, category and recipe picture cards found by name, technique pages, a glossary, timers, a shopping list and a menu planner (plugins/cookbook-book).`

## Prompt

> Implement `specs/plugins/cookbook-book/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-cookbook-book` on `feature/plugins-cookbook-book`, made from `main` after every spec it
> depends on is merged. Only the Owns paths. Tests first, committed failing. No new dependencies. For the DASHBook,
> work only in `../zen-worktrees/dashbook` (a plain copy, not in git: list every file you changed, added or moved in
> your report); never touch `/Users/dragosh/Developer/zen-content`. Glossary definitions come from what the book's own
> pages say, in its plain style; do not invent health claims. Done when the tests pass, with `go vet ./...` and
> `go test ./...`, and `bin/zenmd check` is clean on the copy (build it with `go build -o <scratch>/zenmd ./cmd/zenmd`).
> Do not start a preview or the app.
