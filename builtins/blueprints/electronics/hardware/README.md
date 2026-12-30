# Hardware

| Path | What |
|---|---|
| `parts.yml` | The parts list: `zenmd parts` prints it, `:::bom` shows it |
| `breadboard/*.breadboard.yml` | One breadboard layout each, shown by `:::breadboard` |

## Change a breadboard layout

Edit the `.breadboard.yml` file: its parts, its wires and its **steps** (which of them appear together, and the caption). Check it with `zenmd breadboard check`, then `make drawings` writes the SVG files. Never edit a drawn SVG by hand.

The controller's pin names in a layout are the columns it covers: change them to your board's.
