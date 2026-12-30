---
layout: spec
status: specified
wave: 111
depends-on: [engine/page-query, engine/checkmarks]
owns:
  - "builtins/plugins/measure/**"
  - "engine/measure/**"
target: 0.12.0
branch: feature/plugins-measure
---
# plugins/measure

## Purpose

A test log says what was expected and what was measured. `:::measure` around such a table reads both values, works out
pass or fail when the Result is empty, marks each row, sums them up, and reports failures in Problems and
`zenmd check`, so a hardware project's test log checks itself (#56).

## Behaviour

1. **The block wraps tables.** `:::measure` holds one or more markdown tables (and any text between them). A table
   counts when it has an `Expected` and a `Measured` column; `Result` is optional. The names are matched without case;
   the options `expected=`, `measured=`, `result=` rename them for another language. Other columns are kept as they are.
2. **Values.** `engine/measure` reads a value with an SI prefix and unit: `3.31 V`, `330Ω`, `4 mA`, `16 MB`, `1.2k`,
   `4k7` (4.7 k), `−0.2 V`, `OL` (open: over range). Units it knows: V, A, Ω (also `ohm`), F, H, Hz, W, s, °C, B, and
   none. Prefixes p n µ (also `u`) m k M G.
3. **Expectations.** An Expected cell is a range `3.2 to 3.4 V` or `3.2–3.4 V`, a value with a tolerance
   `330 Ω ±5%` or `5 V ± 0.25 V`, a bound `≥ 3 V`, `> 3 V`, `≤ 10 mA`, `< 10 mA`, `max 10 mA`, `min 3 V`, a bare value
   (`16 MB`, equal), `OL`, or text. Text (`Blinks every second`) cannot be checked by value.
4. **The result.** When the Result cell is empty and both cells are values of the same kind of unit, the block works
   it out: `pass` inside the expectation, `fail` outside. An empty Measured cell is `open`. A text expectation with an
   empty Result stays `open`. A written Result (`pass`, `fail`, `open`, also `ok`, `✓`, `✗`) is kept as the author's
   word; when it disagrees with the values, the row is marked "the values say fail".
5. **The marks.** Each row's Result shows as a `.zen-status` badge: pass, fail (strong), open (muted). A worked-out
   result is shown in italics with the title "worked out from the values".
6. **The summary.** Above the first table: `5 pass · 1 fail · 2 open`, with the fail count strong when it is not 0.
7. **Problems** (structure check), with the line of the row: a fail (warning: `board: 3.3 V rail: measured 3.05 V,
   expected 3.2 to 3.4 V`), a written result the values contradict (warning), units that do not match (warning), an
   Expected that looks like a value but cannot be read (suggestion). An open row is not a problem.
8. **Nothing is written back.** The page's markdown is never changed; the result is shown, not stored.
9. **Without the block** a table is an ordinary table: nothing changes for pages that do not use it.

## Architecture

`engine/measure` parses values and expectations and judges them; it knows no markdown. The plugin
`builtins/plugins/measure/` (id `measure`, category Figures and data) renders the block's body through
`Context.Markdown`, then walks the table HTML (golang.org/x/net/html, already a dependency) to find the columns, judge
each row and add the badges; it implements `PageCheckHook` for item 7 by reading the same tables from the source.
CSS only; no script.

## Interfaces

```go
// engine/measure
type Value struct{ Num float64; Unit string; Open bool } // Open for "OL"
type Expect struct {
    Kind     string  // "range", "min", "max", "equal", "open", "text"
    Lo, Hi   float64 // inclusive; for min or max one side is ±Inf
    Unit     string
    Text     string
}
type Verdict string // "pass", "fail", "open"
func ParseValue(s string) (Value, bool)
func ParseExpect(s string) Expect
func Judge(e Expect, measured string) (Verdict, string) // the reason, for Problems
func ParseResult(s string) (Verdict, bool)               // the author's word
```

```markdown
:::measure
| Date | Test | Expected | Measured | Result |
|---|---|---|---|---|
| 2026-12-30 | board: 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |
| | led resistor | 330 Ω ±5% | 329 Ω | |
| | led | Blinks every second | | open |
:::
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | tables found, renamed columns, other columns kept | `builtins/plugins/measure/measure_test.go: TestTables` |
| 2 | values, prefixes, units, `4k7`, `OL` | `engine/measure/measure_test.go: TestParseValue` |
| 3 | every expectation form | `engine/measure/measure_test.go: TestParseExpect` |
| 4 | worked out, open, kept, disagreeing | `engine/measure/measure_test.go: TestJudge`, `measure_test.go: TestRows` |
| 5 | badges, worked-out style | `measure_test.go: TestRows` |
| 6 | summary | `measure_test.go: TestSummary` |
| 7 | problems with lines | `measure_test.go: TestCheckPage` |
| 8 | nothing written | `measure_test.go: TestRows` (the source is unchanged) |
| 9 | plain tables unchanged | `measure_test.go: TestNoBlock` |

Edge cases: `3,3 V` (a comma decimal: read as 3.3 when no thousands are possible), `3.2 – 3.4V` with odd spaces, mV
measured against a V range, a range written high to low, `±` without a unit, a table with only Expected, an empty
block, 500 rows.

## UI

The reading table as it is, with the `.zen-status` badge of plugins/specs in the Result column and the summary line in
the muted text style above. Black and white tokens only: fail is strong text and a filled badge, open is muted, never a
colour. Print shows the same. No interaction.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Cell text injects HTML | cells come from `Context.Markdown` (sanitised with the page); badges and the summary are escaped text | `TestRows` |
| A huge table slows rendering | 2000 rows per block are judged; the rest are shown as they are, with a warning | `TestTables` |

## Notes

- **Out of scope:** writing results back into the page; charts of measurements over time; marking parts in the
  drawings (rows can name a bom ref later).
- **Integration (lead, at merge):** register `measure` in `builtins/builtins.go`; add it to `plugins:` in
  `apps/zenmark/app-assembly.yml` and regenerate the assembly; a reference page
  `docs/public/zenmd/reference/plugins/measure.md`.
- **App Store / sandbox:** none.
- **Changelog:** `A test log that checks itself: :::measure reads Expected and Measured, works out pass or fail, sums it up and reports failures in Problems and zenmd check (plugins/measure, #56).`

## Prompt

> Implement `specs/plugins/measure/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-measure` on `feature/plugins-measure`, made from `main`. Only the Owns paths. Tests first,
> committed failing. No new dependencies. Use the plugin kit (docs/wiki/PLUGIN-UI.md) and its review list, look at
> `builtins/plugins/specs` for badges and `PageCheckHook`, and check every Security row. Do not edit
> `builtins/builtins.go` or the assembly: list those changes in your report. Done when the tests pass, with
> `go vet ./...` and `go test ./...`. Never launch the app, start servers, push or touch `main`.
