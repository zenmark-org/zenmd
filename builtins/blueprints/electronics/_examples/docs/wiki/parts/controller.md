---
id: controller
package: Module on a board with pins
refs: [U1]
qty: 1
image: ../../public/assets/parts/controller.svg
---
# Controller: {{controller}}

Reads the button and drives the LED.

## Pins

| Pin | Goes to |
|---|---|
| IO14 | R1, then the LED |
| IO17 | The button |
| GND | The ground rail |

## Test it

1. Plug in USB with nothing else wired.
2. Measure the 3.3 V rail: 3.2 to 3.4 V.

## Where it is used

- [Test 1: the board](../../public/how-to/test-parts/board.md)
