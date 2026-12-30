---
nav: { order: 1 }
layoutOptions: { id: test-board }
---
# Test 1: the board

Checks the controller on its own, and the 3.3 V that powers the rest.

## Get the parts

- {{controller}}, with its header pins soldered ([how to solder](../solder.md))
- 2 jumper wires, a multimeter

:::check
- [ ] I have the parts
- [ ] USB is unplugged
:::

## Wire it

Step through the drawing and place one thing at a time. The board sits across the centre gap with its USB end at column 1.

:::breadboard{src=/hardware/breadboard/board.breadboard.yml}
:::

:::check
- [ ] Every wire is in the hole the table says
:::

## Run the test

Plug in USB and flash the board test.

:::check
- [ ] The test starts and prints its name
:::

## Check what you see

Put the meter on the rails as in the drawing.

:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| 3.3 V rail | 3.2 to 3.4 V | | |
:::

:::check
- [ ] The meter reads 3.2 to 3.4 V
- [ ] I wrote the result in the test log, with the date
:::

## If it fails

| You see | Look at |
|---|---|
| The computer sees no board | The cable: try another, it may only charge |
| 0 V on the rail | Wire 1 or 2 is one hole off |

**Next:** [the LED](led.md).
