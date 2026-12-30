---
plugins:
  breadboard: {}
  steps: {}
---
# Breadboard

A `breadboard` block draws a breadboard from a layout file, here
[hardware/led.breadboard.yml](hardware/led.breadboard.yml): the board, the
controller with its pin names, the parts and the wires, built up one step at a
time, with the wiring table under it.

## Syntax

````markdown
:::breadboard{src=hardware/led.breadboard.yml}
:::
````

`zenmd breadboard draw hardware/led.breadboard.yml` writes the same drawing as
an SVG file, for viewers without Zenmark.

## Try it

:::breadboard{src=hardware/led.breadboard.yml}
:::
