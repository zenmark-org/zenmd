# pinout

A module's pins as a labelled drawing, from a table: the board's outline, each
pin numbered on its side with its name and what this project uses it for, and
the table under it. Pointing at a pin lights its row, and the reverse. Off by
default: turn it on with `plugins: { pinout: {} }`.

## Names

| Name | What it draws |
|---|---|
| `pinout` | The drawing and the pin table. |

## Written as

```markdown
:::pinout{title="FeatherS3[D]" part=feathers3d}
| Pin | Name | Side  | Use    | Kind   |
|-----|------|-------|--------|--------|
| 2   | 3V3  | left  | 3.3 V  | power  |
| 4   | GND  | left  | Ground | ground |
| 7   | IO14 | right | LED    | gpio   |
:::
```

`Side` is `left`, `right`, `top` or `bottom`. `Kind` is `power`, `ground`, `gpio`,
`analog`, `bus`, `control` or `nc`, drawn as a pattern on the pin. Pins with a
`Use` are drawn strong, the others muted.

## Options

| Option | Default | What it does |
|---|---|---|
| `title` | `Pinout` | The name inside the module. |
| `src` | | A `.csv` or `.yml` file with the same columns, in place of the table. |
| `table` | `true` | `false` leaves out the table under the drawing. |
| `used` | `false` | `true` shows only the pins with a use. |
| `part` | | The module's id in the parts list. |
| `pin`, `name`, `side`, `use`, `kind` | | Other names for the columns, for another language. |
