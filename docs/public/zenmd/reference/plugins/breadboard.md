# breadboard

A breadboard drawn from a layout file: the board, the controller with its pin
names, each part in its holes and each wire, built up one step at a time with the
[steps](steps.md) controls, and the wiring table under it. Off by default: turn it
on with `plugins: { breadboard: {}, steps: {} }`. `zenmd breadboard draw` writes
the same drawing as an SVG file.

## Names

| Name | What it draws |
|---|---|
| `breadboard` | A layout file, with the steps controls and the tables. |

## Written as

```markdown
:::breadboard{src=/hardware/breadboard/led.breadboard.yml}
:::
```

## The layout file

```yaml
board: full                      # or half
controller: { name: "FeatherS3[D]", from: 1, pins: { c: { 6: GND, 9: IO14 } } }
parts:
  R1: { kind: resistor, value: 330 Ω, holes: [b26, b30] }
  D1: { kind: led, colour: red, holes: [c30, c31] }   # the first hole is the long leg
wires:
  "1": { from: a6, to: "B-:6", colour: black, does: Ground to the bottom − rail }
  "2": { from: b9, to: a26, colour: green, does: IO14 to the resistor }
steps:
  - { caption: The controller and its ground wire, show: [board, "1"] }
  - { caption: "The resistor, and IO14 to it", show: [R1, "2"] }
  - { caption: The LED, show: [D1] }
```

Holes are written as on the board: `b8` is row b, column 8, and `T+:24`, `B-:6`
are the rails. Parts are `resistor`, `led`, `button`, `capacitor`, `diode`,
`jumper`, `ic` and `module`. A wire colour starting with `~` is a meter probe, and
`meter: { dial: V⎓, reads: 3.30 V }` draws a multimeter. Every part and wire
belongs to one step.

## Options

| Option | Default | What it does |
|---|---|---|
| `src` | | The layout file. `/` starts at the folder's root. |
| `steps` | `true` | `false` draws the finished board. |
| `table` | `true` | `false` leaves out the wiring and parts tables. |

Problems in the layout, such as a hole off the board, two parts in one hole or a
shorted LED, show in Problems, `zenmd check` and `zenmd breadboard check`.
