---
layout: spec
status: specified
wave: 111
depends-on: [engine/page-images, engine/page-query]
owns:
  - "builtins/plugins/bom/**"
  - "engine/parts/**"
  - "internal/cli/parts.go"
  - "internal/cli/parts_test.go"
target: 0.12.0
branch: feature/plugins-bom
---
# plugins/bom

## Purpose

A hardware project's parts list lives in one file, `hardware/parts.yml`. `:::bom` shows it as a table with totals, or as
picture cards, one per part, with a switch between the two. `zenmd parts` prints the same list on the command line. It
is the first electronics piece of #56, built and proven in Zenmark first.

## Behaviour

### The parts file

1. **One file, YAML or CSV.** `parts.yml` (or `.yaml`, `.csv`) lists the parts. Each part has `id` (lower case
   `[a-z0-9-]`, unique), `name`, and optionally `refs` (designators such as `R1`, `D1`; unique across the file), `qty`
   (default 1, or the number of refs when there are refs), `value` (`330 Ω`), `group` (`Electronics`, `Enclosure`,
   `Tools`…), `status` (`needed`, `ordered`, `have`; default `needed`), `cost` (a number, per piece), `supplier`,
   `url` (http or https only), `used` (what it is for), `image` and `page`. A top-level `currency:` (`EUR`) and
   `groups:` (the order of the groups) are optional. In CSV the columns have the same names and `refs` is split on
   spaces or `;`.
2. **Problems** are found by `engine/parts` and shown under the structure check in Problems and `zenmd check`, on the
   page with the block: a duplicate id or ref, an unknown status, a qty that is not a whole number of 1 or more, a
   cost that is not a number, a url that is not http(s), a missing file, a file over 1 MB or with more than 2000 parts.
   A part with a problem is still shown when it has an id and a name.

### The block

3. **`:::bom{src=/hardware/parts.yml}`** shows the parts. `src` follows the rule of `Context.ReadFile` (`/` is the
   folder's root, else the page's folder). Without `src` it uses the plugin option `src` from `.zenmd.yml`
   (`plugins: { bom: { src: hardware/parts.yml } }`), then `hardware/parts.yml`.
4. **Table view** (`view=table`, the default): one table per group, in the `groups:` order and then by first use,
   with the columns Status, Part (name, then value), Refs, Qty, Cost and Used for. Status is a read-only `.zen-tick`
   check (`have` ticked) with "ordered" written beside it. A part's name links to its page when it has one. Under each
   group: the count of parts, how many are in hand, and the cost of the parts with a cost (`qty × cost`). Under the
   last group: the totals for the whole list. Cost columns and totals are left out when no part has a cost.
5. **Cards view** (`view=cards`): the parts as picture cards in a grid, by group: the picture, the name, the value,
   the qty as a badge (`× 2`), the refs, and the status as a `.zen-status` badge. A card with a page is a link to it.
   A part with no picture gets the same card with its name in a large type in place of the picture, never a broken
   image.
6. **The switch.** Above the list, a Table | Cards `.zen-choice` switches the view in place; the choice is kept per
   page. `switch=false` hides it. Without scripts (an exported site, print), the view the block names is shown.
7. **Pictures.** A part's picture is its `image` (a path from the parts file's folder), else the first file named
   `<id>.<png|jpg|jpeg|webp|svg>` in the images folder: the option `images` (default `assets/images/parts`, a folder
   of the open folder). Case-blind, as in engine/page-images.
8. **Pages.** A part's page is its `page` (a path from the parts file's folder), else `<pages>/<id>.md` when that file
   exists (option `pages`, default `docs/wiki/parts`). A `page` that does not exist is a warning.
9. **Filters.** `group=Electronics` shows one group; `status=needed` (or `ordered`, `have`, a list with `,`) shows
   those parts only. Totals follow the filter.
10. **Drawings later.** Every row and card carries `data-part="<id>"` and `data-refs="R1 D1"`, so the drawings can
    point at parts later (see Notes).

### The command line

11. `zenmd parts [<file>] [--folder <dir>] [--group G] [--status needed,ordered] [--json | --csv]` prints the parts
    and totals as a table (`--json` gives the parts, the problems and the totals; `--csv` the parts with every column).
    Without a file it reads the `bom` plugin's `src` option of the folder, then `hardware/parts.yml`. It exits 1 when
    the file has problems that are errors (an unreadable file, a duplicate id).

## Architecture

`engine/parts` parses and checks the file and works out totals; it has no HTML. The plugin `builtins/plugins/bom/`
(id `bom`, category Figures and data) renders both views in Go from `engine/parts` (so the list reads without a script)
and implements `PageCheckHook` for item 2. Its script only switches views and keeps the choice
(`ctx.storage`, as the rating plugin does). Pictures are found through `layouts.Images` against the open folder, as
landing cards do. `internal/cli/parts.go` is a new `parts` command calling `engine/parts`.

## Interfaces

```go
// engine/parts
type Status string // "needed", "ordered", "have"
type Part struct {
    ID, Name, Value, Group, Supplier, URL, Used, Image, Page string
    Refs   []string
    Qty    int
    Cost   float64 // 0 with HasCost false
    HasCost bool
    Status Status
    Line   int // in the file, for problems
}
type List struct {
    Currency string
    Groups   []string // in order
    Parts    []Part
}
type Problem struct{ Line int; Severity, Message string }
type Totals struct{ Parts, Pieces, Have int; Cost float64; HasCost bool }
func Parse(name string, data []byte) (List, []Problem)     // by extension: .yml .yaml .csv
func (l List) Filter(group string, status []Status) List
func (l List) Totals() Totals
func (l List) GroupTotals(group string) Totals
func ValidID(id string) bool
const MaxFile = 1 << 20
const MaxParts = 2000
```

```markdown
:::bom{src=/hardware/parts.yml view=cards images=docs/public/assets/parts pages=docs/wiki/parts}
:::
```

```sh
zenmd parts [<file>] [--folder <dir>] [--group G] [--status S[,S]] [--json | --csv]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | YAML and CSV, defaults, qty from refs | `engine/parts/parts_test.go: TestParse` |
| 2 | every problem, a part with a problem still shown | `engine/parts/parts_test.go: TestProblems`, `builtins/plugins/bom/bom_test.go: TestCheckPage` |
| 3 | src, plugin option, default | `builtins/plugins/bom/bom_test.go: TestSource` |
| 4 | groups, columns, links, totals, no cost columns | `bom_test.go: TestTable`, `engine/parts/parts_test.go: TestTotals` |
| 5 | cards, badges, no picture | `bom_test.go: TestCards` |
| 6 | the switch, kept, `switch=false`, no script | `builtins/plugins/bom/assets/bom.test.ts: switch`, `bom_test.go: TestNoSwitch` |
| 7 | image, by id, case-blind, images option | `bom_test.go: TestPictures` |
| 8 | pages, missing page warns | `bom_test.go: TestPages` |
| 9 | group and status filters, totals follow | `engine/parts/parts_test.go: TestFilter`, `bom_test.go: TestFilters` |
| 10 | data-part and data-refs | `bom_test.go: TestTable`, `TestCards` |
| 11 | the command, json, csv, exit code | `internal/cli/parts_test.go: TestParts` |

Edge cases: an empty file (an empty-state line, no totals); a part in no group (a group "Other" last); 2000 parts;
names with `|`, `<`, `*` (escaped); a cost of `0` (counts as a cost); a currency missing (numbers without a sign);
an `image` with `..` that leaves the folder (ignored with a warning); a CSV with a BOM mark and `;` separators.

## UI

Table view reuses the table plugin's look (Expand when it is too wide) and the `.zen-tick` check of engine/checkmarks.
Cards view reuses the landing cards with pictures at the menu planner's small size, and the `.zen-status` badge of
plugins/specs. The switch is a `.zen-choice` in a `.zen-block` header, as the planner's course choices. Empty state:
"No parts yet. Add them to hardware/parts.yml." in the muted text style. Black and white tokens only, the UI font at
14px for the switch and badges, the reading font for the table. Keyboard: the switch is reachable with Tab and arrows;
cards are links in reading order. Reduced motion: no transition between views.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| `src`, `image` or `page` reads outside the folder | `Context.ReadFile` for the file; image and page paths are cleaned and must stay in the folder, no symlink out | `TestSource`, `TestPictures`, `TestPages` |
| A huge or hostile file | 1 MB and 2000 parts limits; YAML aliases off (the decoder refuses anchors past 100 nodes) | `engine/parts/parts_test.go: TestLimits` |
| Names inject HTML or markdown | every text is escaped; no markdown is rendered from the file | `TestTable`, `TestCards` |
| A `url` with `javascript:` | only http and https links are drawn; others are a problem and plain text | `TestProblems` |

## Notes

- **Out of scope:** highlighting a part in the breadboard, schematic or pinout when its card is chosen (the
  `data-part` hooks are there for it); prices from suppliers; ordering; reading KiCad's BOM export (a later `kicad`
  add-on can write `parts.csv`).
- **Integration (lead, at merge):** register `bom` in `builtins/builtins.go`; add `bom` to `plugins:` in
  `apps/zenmark/app-assembly.yml` and run `go run ./kit/assembly/cmd/gen apps/zenmark`; the `parts` case in `internal/cli/cli.go`
  (`runParts`), the command in `internal/cli/reference.go` and `docs/public/zenmd/reference/cli.md`; a plugin reference page
  `docs/public/zenmd/reference/plugins/bom.md`.
- **App Store / sandbox:** reads only inside the open folder.
- **Changelog:** `A parts list for hardware projects: :::bom shows hardware/parts.yml as a table with totals or as picture cards, and zenmd parts prints it (plugins/bom, #56).`

## Prompt

> Implement `specs/plugins/bom/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-bom` on `feature/plugins-bom`, made from `main`. Only the Owns paths. Tests first,
> committed failing. No new dependencies (YAML through the module's existing yaml package). Use the plugin kit
> (docs/wiki/PLUGIN-UI.md) and its review list, and check every Security row. Look at `builtins/plugins/menuplanner`
> for picture cards and `builtins/plugins/specs` for badges and `PageCheckHook`. Do not edit `builtins/builtins.go`,
> the assembly or the CLI reference: list those changes in your report. Done when the tests in the table pass, with
> `go vet ./...`, `go test ./...` and the frontend checks of CLAUDE.md. Never launch the app, start servers, push or
> touch `main`.
