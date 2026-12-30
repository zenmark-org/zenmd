---
layout: spec
status: specified
wave: 111
depends-on: [plugins/diagrams]
owns:
  - "builtins/plugins/pinout/**"
target: 0.12.0
branch: feature/plugins-pinout
---
# plugins/pinout

## Purpose

`:::pinout` draws a module's pins as a labelled diagram from a table: the board's outline, each pin numbered on its
side, with its name and what it is used for. Pointing at a pin lights its row in the table, and the reverse. It
replaces the hand-made pin maps of hardware projects (#56).

## Behaviour

1. **The source is a table.** The block's body is a markdown table with the columns `Pin`, `Name`, `Side` and,
   optionally, `Use` (what this project uses it for) and `Kind`. Or `src=pins.yml` / `pins.csv` gives the same columns
   (`Context.ReadFile` rule). The column names are matched without case, and the options `pin=`, `name=`, `side=`,
   `use=`, `kind=` rename them for another language.
2. **Sides.** `Side` is `left`, `right`, `top` or `bottom` (or `l`, `r`, `t`, `b`). Pins keep the table's order along
   their side: top to bottom on the left and right, left to right on the top and bottom. A pin with no side goes on the
   left. Up to 80 pins per side, 200 in all; more are dropped with a warning.
3. **Kinds.** `Kind` is one of `power`, `ground`, `gpio`, `analog`, `bus` (I²C, SPI, UART), `control` (reset, enable),
   `nc` (not connected), or empty. A kind is drawn as a pattern on the pin's mark (filled, outlined, striped, hollow),
   never as a colour, and the legend shows only the kinds the table uses. A word that is not a kind is a warning.
4. **The drawing** is an SVG drawn in Go: the module as a rounded rectangle with `title=` (default: the block's `title`
   or "Pinout") inside, the pins as small squares on its edge with their number, the name outside, and the use beyond
   the name in the muted style. Pins used by this project (a non-empty `Use`) are drawn in the strong style; the
   others are muted. The SVG has a `<title>` and each pin a `<title>` with its number, name and use, so a screen
   reader and a hover both get them.
5. **The table** under the drawing lists the pins (Pin, Name, Use, Kind) with the same order. `table=false` leaves it
   out; `used=true` shows only the pins with a use, in the drawing's strong style and in the table.
6. **Linking pin and row.** Pointing at or focusing a pin outlines its table row and the reverse; Tab moves through the
   pins in drawing order, and Enter on a pin moves focus to its row. Without scripts the drawing and table are static.
7. **Zoom.** The drawing opts into the figure view of plugins/diagrams (`data-zen-zoomable`): corner controls, Expand.
8. **Drawings later.** Each pin carries `data-pin="<number>"` and `data-net="<use>"` and the module `data-part=` from
   the option `part=` (a bom id), so a later schematic can light the same net.
9. **Problems** (structure check): a duplicate pin number on one module, an unknown side or kind, a table with no
   `Pin` or `Name` column, an unreadable `src`.

## Architecture

`builtins/plugins/pinout/` (id `pinout`, category Figures and data). `pinout.go` parses the table (the block body as
markdown table text, split by the same rules as GFM pipe tables; no markdown is rendered from cells except plain
text) or the file, lays the pins out and writes the SVG and table. `assets/pinout.js` links pins and rows;
`assets/pinout.css` holds the layout only. No library.

## Interfaces

```go
// builtins/plugins/pinout
type Pin struct{ Number, Name, Side, Use, Kind string; Line int }
func ParseTable(body string, cols map[string]string) ([]Pin, []plugins.Problem)
func ParseFile(name string, data []byte, cols map[string]string) ([]Pin, []plugins.Problem)
func Draw(title string, pins []Pin, usedOnly bool) string // the SVG
const MaxPins = 200
```

```markdown
:::pinout{title="FeatherS3[D]" part=feathers3d}
| Pin | Name | Side  | Use    | Kind   |
|-----|------|-------|--------|--------|
| 1   | RST  | left  |        | control |
| 2   | 3V3  | left  | 3.3 V  | power  |
| 4   | GND  | left  | Ground | ground |
| 7   | IO14 | right | LED    | gpio   |
| 8   | IO17 | right | Button | gpio   |
:::
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | body table, file, column names, renaming | `builtins/plugins/pinout/pinout_test.go: TestParse` |
| 2 | sides, order, defaults, limits | `pinout_test.go: TestLayout` |
| 3 | kinds as patterns, legend, unknown kind | `pinout_test.go: TestKinds` |
| 4 | the SVG: titles, strong and muted pins | `pinout_test.go: TestDraw` |
| 5 | the table, `table=false`, `used=true` | `pinout_test.go: TestTable` |
| 6 | pin and row linking, keyboard | `builtins/plugins/pinout/assets/pinout.test.ts` |
| 7 | zoomable | `pinout_test.go: TestDraw` |
| 8 | data attributes | `pinout_test.go: TestDraw` |
| 9 | problems | `pinout_test.go: TestCheckPage` |

Edge cases: one pin; 80 pins on a side (the module grows, the text never overlaps); long names (cut with `…` in the
drawing, whole in `<title>` and the table); names with `<`, `&`; dark mode and print; a table with extra columns
(ignored).

## UI

A figure like the Lini and mermaid figures: the same frame, caption and figure view. Black and white tokens only;
kinds are patterns, so print and high contrast read them. The table is a plain reading table. Focus ring on pins as on
links. Reduced motion: no transition on the outline.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Cell text injects SVG or HTML | every text is escaped into SVG text and `<title>`; no markup is copied from the table | `TestDraw` |
| `src` reads outside the folder | `Context.ReadFile` | `TestParse` |
| A huge table freezes the page | 200 pins, cells cut at 120 characters | `TestLayout` |

## Notes

- **Out of scope:** reading pins from `firmware/include/pins.h` or a KiCad symbol; a picture of the real board under
  the drawing; lighting nets in other drawings (the attributes are there for it).
- **Integration (lead, at merge):** register `pinout` in `builtins/builtins.go`; add it to `plugins:` in
  `apps/zenmark/app-assembly.yml` and regenerate the assembly; a reference page
  `docs/public/zenmd/reference/plugins/pinout.md`.
- **App Store / sandbox:** none.
- **Changelog:** `A pinout diagram: :::pinout draws a module's pins from a table, with what each is used for, and lights a pin's row when you point at it (plugins/pinout, #56).`

## Prompt

> Implement `specs/plugins/pinout/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-pinout` on `feature/plugins-pinout`, made from `main`. Only the Owns paths. Tests first,
> committed failing. No new dependencies. Use the plugin kit (docs/wiki/PLUGIN-UI.md) and its review list, look at
> `builtins/plugins/steps` and `runtime/src/diagramview` for figures, and check every Security row. Do not edit
> `builtins/builtins.go` or the assembly: list those changes in your report. Done when the tests pass, with
> `go vet ./...`, `go test ./...` and the frontend checks of CLAUDE.md. Never launch the app, start servers, push or
> touch `main`.
