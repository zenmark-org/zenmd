---
layout: spec
status: specified
wave: 111
depends-on: [plugins/build-steps, plugins/steps-svg-files, plugins/diagrams]
owns:
  - "builtins/plugins/breadboard/**"
  - "engine/breadboard/**"
  - "builtins/plugins/steps/inline.go"
  - "builtins/plugins/steps/inline_test.go"
  - "internal/cli/breadboard.go"
  - "internal/cli/breadboard_test.go"
target: 0.12.0
branch: feature/plugins-breadboard
---
# plugins/breadboard

## Purpose

A breadboard layout is written once, as a small file of parts, holes, wires and steps, and Zenmark draws it: the board,
the controller with its pin names, each part in its holes, each wire, built up one step at a time with the `steps`
controls, and the wiring table under it. It replaces hand-drawn SVGs and the `make_breadboards.py` script of the
hardware template (#56). `zenmd breadboard draw` writes the same SVG and table for GitHub and other viewers.

## Behaviour

### The layout file

1. **`<name>.breadboard.yml`** has `board` (`full`, 830 points, 63 columns; `half`, 400 points, 30 columns; default
   full), an optional `controller`, `parts`, `wires`, `steps` and an optional `meter`.
2. **Holes** are written as on the board: `b8` (row `a`–`j`, column 1–63), and rails `T+:24`, `T-:24`, `B+:6`, `B-:6`
   (top or bottom, plus or minus, column). Row `j` is at the top and column 1 on the left, as in the template.
3. **The controller** is `{ name, from: 1, pins: { c: {3: RST, 4: 3V3, …}, i: {7: VBAT, …} } }`: it sits across the
   centre gap from column `from`, with its pins in rows `c` and `i` (or the rows the file names). A hole on the same
   strip as a pin is that pin (`b9` is on IO14's strip), and the wiring table names it.
4. **Parts** are `R1: { kind: resistor, value: 330 Ω, holes: [b26, b30] }`. Kinds: `resistor`, `led` (first hole is
   the long leg, +), `button` (two or four holes across the gap), `capacitor`, `diode` (first hole is the anode),
   `jumper`, `ic` (`pins: 8`, the first hole is pin 1, placed across the gap), `module` (a box with `holes` and a
   `label`). `colour:` for an LED (`red`, `green`, `yellow`, `blue`, `white`). A part's id is its ref, as in the bom.
5. **Wires** are `"2": { from: b9, to: a26, colour: green, does: IO14 to the resistor }`. A colour starting with `~`
   is a meter probe, drawn dashed, and `from: meter.COM` / `meter.VΩ` starts at the meter's jack.
6. **The meter** is `{ dial: V⎓, reads: 3.30 V }`: a multimeter drawn above the board with its dial and reading.
7. **Steps** are `- { caption: The resistor, and IO14 to it, show: [R1, "2"] }`; `board` and `meter` are names too.
   Every part and wire belongs to exactly one step; one that is in none is added to a last step "The rest", with a
   warning.
8. **Problems** (structure check on the page that uses the file, and `zenmd breadboard check`): a hole that is not on
   the board, two parts in one hole, a wire whose end is a part's hole on the same strip as its other end (it does
   nothing), an id in two steps, an unknown kind or colour, an LED or diode whose legs are on one strip (shorted), a
   file over 256 KB or with over 300 parts and wires.

### The block

9. **`:::breadboard{src=/hardware/breadboard/led.breadboard.yml}`** draws the layout as an inline SVG, only as many
   columns wide as the parts need plus 8 (at least 40 with a meter), as the script does, so it stays large on a page.
10. **Steps.** The SVG has one `<g class="step">` per step with a `<title>` caption, and the block hands it to the
    `steps` runtime the way plugins/steps-svg-files does (a shared Go helper, `steps.InlineSVG`), so it starts paused
    with the same controls (first, back, play, forward, last, slider). `steps=false` draws the finished board.
11. **The wiring table** follows the drawing (`table=false` leaves it out): `#`, From, To, Wire, What it does, with
    holes in bold and the controller pin in brackets (`**b9** (IO14)`), then a parts table: Part, Value, Holes. The
    same tables as the script writes between `generated:wiring` markers.
12. **Zoom.** The figure opts into the figure view (`data-zen-zoomable`).
13. **Without scripts** (an export with scripts off, print) the finished board and the steps as a numbered list are
    shown, as `steps` does.

### The command line

14. `zenmd breadboard draw <file>... [-o <dir>] [--pages]` writes `<name>.svg` beside each file (or in `-o`). With
    `--pages`, every page of the folder that has `<!-- breadboard:<path> -->` … `<!-- /breadboard -->` markers gets the
    wiring table between them replaced; nothing else in the page changes. `zenmd breadboard check <file>...` prints the
    problems and exits 1 when there are any errors.

## Architecture

`engine/breadboard` parses, checks, lays out and draws (SVG text) and makes the wiring tables (markdown); it imports
nothing from the renderer. The plugin `builtins/plugins/breadboard/` (id `breadboard`, category Figures and data)
reads the file with `Context.ReadFile`, draws through `engine/breadboard`, wraps the SVG with `steps.InlineSVG` and
renders the tables through `Context.Markdown`; it needs the `steps` plugin on (a page warning says so when it is
off). `builtins/plugins/steps/inline.go` is a new file: the Go side of what steps does for an SVG file today, for an
SVG already in hand. `internal/cli/breadboard.go` is the `breadboard` command.

## Interfaces

```go
// engine/breadboard
type Layout struct {
    Board      string // "full", "half"
    Controller *Controller
    Parts      map[string]Part
    Wires      map[string]Wire
    Steps      []Step
    Meter      *Meter
}
type Problem struct{ Line int; Severity, Message string }
func Parse(data []byte) (Layout, []Problem)
func (l Layout) Check() []Problem
func (l Layout) SVG() string                 // <g class="step"> per step, with <title>
func (l Layout) WiringMarkdown() string      // the two tables
const MaxFile = 256 << 10
const MaxItems = 300

// builtins/plugins/steps (new file)
func InlineSVG(ctx plugins.Context, svg string, opts map[string]string) (string, error)
```

```yaml
# hardware/breadboard/led.breadboard.yml
board: full
controller: { name: "FeatherS3[D]", from: 1, pins: { c: { 6: GND, 9: IO14 }, i: { 9: 5V } } }
parts:
  R1: { kind: resistor, value: 330 Ω, holes: [b26, b30] }
  D1: { kind: led, colour: red, holes: [c30, c31] }
wires:
  "1": { from: a6, to: "B-:6", colour: black, does: Ground to the bottom − rail }
  "2": { from: b9, to: a26, colour: green, does: IO14 to the resistor }
  "3": { from: a31, to: "B-:31", colour: black, does: LED short leg (−) to ground }
steps:
  - { caption: The controller and its ground wire, show: [board, "1"] }
  - { caption: "The resistor, and IO14 to it", show: [R1, "2"] }
  - { caption: "The LED: long leg in column 30", show: [D1] }
  - { caption: The LED's short leg to ground, show: ["3"] }
```

```sh
zenmd breadboard draw <file>... [-o <dir>] [--pages]
zenmd breadboard check <file>...
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–7 | the file: boards, holes, controller strips, kinds, wires, meter, steps | `engine/breadboard/parse_test.go: TestParse` |
| 8 | every problem | `engine/breadboard/check_test.go: TestCheck` |
| 9 | width from the parts, meter minimum | `engine/breadboard/draw_test.go: TestWidth` |
| 10 | step groups and captions; `steps.InlineSVG` | `draw_test.go: TestSteps`, `builtins/plugins/steps/inline_test.go: TestInlineSVG` |
| 11 | the tables, the same as the template's for led, button, board, together | `engine/breadboard/table_test.go: TestTemplateTables` (testdata from the template's pages) |
| 12, 13 | zoomable; no-script fallback | `builtins/plugins/breadboard/breadboard_test.go: TestBlock` |
| 14 | draw, `--pages` markers only, check exit code | `internal/cli/breadboard_test.go: TestBreadboard` |

Edge cases: a half board with a part in column 40 (a problem); a wire from a rail to a rail; a button across the gap
the wrong way round (all four legs on two strips: a problem, "turned 90°"); a step with nothing in it; a layout with no
controller; `--pages` on a page whose end marker is missing (left alone, with a warning); captions with `<` and `&`.

## UI

A figure like the Lini figures, with the steps controls of plugins/build-steps (the plugin kit's frame and quiet
buttons) and the figure view. The board, holes, rails and parts use black, white and greys (`currentColor` and
`color-mix`), so they follow dark mode and print. **Wire and LED colours are content**, as in a photo: the colour the
file names is drawn as the wire's stroke in the SVG, and each wire also has its number at both ends and its colour
named in the table, so the drawing reads in black and white print and for colour-blind readers. Reduced motion: steps
appear without the draw animation, as `steps` already does.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Text in the file injects SVG | every caption, label and value is escaped; the SVG is built from fixed shapes, never copied | `TestSteps`, `TestBlock` |
| A huge layout freezes the page | 256 KB, 300 items, 63 columns | `TestCheck` |
| `--pages` rewrites a page it should not | only between a matching pair of markers that names this file; the rest of the page is byte for byte the same; atomic save | `TestBreadboard` |
| `src` reads outside the folder | `Context.ReadFile` | `TestBlock` |

## Notes

- **Out of scope:** perfboard and stripboard (front and solder side, strips coloured by net, later), pictures of real
  parts, routing wires around parts, reading a KiCad netlist, the `make drawings` Python script itself (the blueprint
  points at this command instead).
- **Integration (lead, at merge):** register `breadboard` in `builtins/builtins.go`; add it to `plugins:` in
  `apps/zenmark/app-assembly.yml` and regenerate the assembly; the `breadboard` case in `internal/cli/cli.go`
  (`runBreadboard`), the command in `internal/cli/reference.go` and `docs/public/zenmd/reference/cli.md`; a reference
  page `docs/public/zenmd/reference/plugins/breadboard.md`.
- **App Store / sandbox:** `--pages` writes only inside the folder, from the CLI.
- **Changelog:** `Breadboard layouts from a file: :::breadboard draws the board, the controller, parts and wires one step at a time with the wiring table, and zenmd breadboard draw writes the SVG (plugins/breadboard, #56).`

## Prompt

> Implement `specs/plugins/breadboard/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-breadboard` on `feature/plugins-breadboard`, made from `main`. Only the Owns paths: in
> `builtins/plugins/steps` only the new `inline.go` and its test, nothing else of steps. Tests first, committed
> failing. No new dependencies. The model is `~/Developer/DIY/_template_project_/hardware/breadboard/make_breadboards.py`
> and the pages of `docs/public/how-to/test-parts/` there: read them, copy their wiring tables into testdata, and never
> edit that folder. Use the plugin kit (docs/wiki/PLUGIN-UI.md) and its review list, and check every Security row. Do
> not edit `builtins/builtins.go`, the assembly, `internal/cli/cli.go` or the CLI reference: list those changes in your
> report. Done when the tests pass, with `go vet ./...`, `go test ./...` and the frontend checks of CLAUDE.md. Never
> launch the app, start servers, push or touch `main`.
