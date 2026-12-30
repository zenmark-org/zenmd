---
plugins:
  measure: {}
---
# Test log

A `measure` block reads the Expected and Measured columns of its tables and
works out pass, fail or open when the Result is empty. The summary sits above
the table, and a failure also shows in Problems and in `zenmd check`. The page
itself is never changed.

## Syntax

````markdown
:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |
:::
````

## Try it

:::measure
| Date | Test | Expected | Measured | Result |
|---|---|---|---|---|
| 2026-12-30 | board: 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |
| 2026-12-30 | LED resistor | 330 Ω ±5% | 329 Ω | |
| 2026-12-30 | asleep | < 1 mA | 0.4 mA | |
| | LED | Blinks every second | | open |
:::
