---
plugins:
  pinout: {}
---
# Pinout

A `pinout` block draws a module's pins from a table: the board's outline, each
pin on its side with its name and what this project uses it for. Point at a pin,
or Tab to it, and its row in the table lights up.

## Syntax

````markdown
:::pinout{title="ESP32-S3 board"}
| Pin | Name | Side  | Use    | Kind   |
|-----|------|-------|--------|--------|
| 1   | RST  | left  |        | control |
| 2   | 3V3  | left  | 3.3 V  | power  |
| 4   | GND  | left  | Ground | ground |
| 7   | IO14 | right | LED    | gpio   |
| 8   | IO17 | right | Button | gpio   |
:::
````

## Try it

:::pinout{title="ESP32-S3 board"}
| Pin | Name | Side  | Use    | Kind    |
|-----|------|-------|--------|---------|
| 1   | RST  | left  |        | control |
| 2   | 3V3  | left  | 3.3 V  | power   |
| 3   | IO0  | left  |        | gpio    |
| 4   | GND  | left  | Ground | ground  |
| 5   | IO1  | left  |        | analog  |
| 6   | 5V   | right |        | power   |
| 7   | IO14 | right | LED    | gpio    |
| 8   | IO17 | right | Button | gpio    |
| 9   | SDA  | right |        | bus     |
| 10  | SCL  | right |        | bus     |
:::
