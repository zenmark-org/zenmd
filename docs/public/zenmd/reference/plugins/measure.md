# measure

A test log that checks itself. Around one or more tables with an `Expected` and a
`Measured` column, a `measure` block reads both values, works out pass, fail or
open when the Result is empty, marks each row, and sums them up. Failures show in
Problems and in `zenmd check`. The page itself is never changed. Off by default:
turn it on with `plugins: { measure: {} }`.

## Names

| Name | What it draws |
|---|---|
| `measure` | The tables, with a Result badge on each row and a summary. |

## Written as

```markdown
:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |
| LED resistor | 330 Ω ±5% | 329 Ω | |
| LED | Blinks every second | | open |
:::
```

An expected value is a range (`3.2 to 3.4 V`, `3.2–3.4 V`), a value with a
tolerance (`330 Ω ±5%`), a bound (`≥ 3 V`, `< 10 mA`, `max 10 mA`), a value, `OL`,
or text, which is not checked. Values take the prefixes p, n, µ, m, k, M and G,
and `4k7` is 4.7 k. A Result you write yourself is kept, and marked when the
values say otherwise.

## Options

| Option | Default | What it does |
|---|---|---|
| `expected`, `measured`, `result` | `Expected`, `Measured`, `Result` | Other names for the columns, for another language. |
