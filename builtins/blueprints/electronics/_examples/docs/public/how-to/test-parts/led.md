---
nav: { order: 2 }
layoutOptions: { id: test-led }
---
# Test 2: the LED

Checks the LED, its resistor and pin IO14.

## Get the parts

- LED, 5 mm, red
- Resistor 330 Ω (orange, orange, brown)
- 3 jumper wires

:::check
- [ ] I have the parts
- [ ] USB is unplugged
:::

## Wire it

Step through the drawing and place one thing at a time. The LED works only one way round: the **long leg** is +, on the resistor's side.

:::breadboard{src=/hardware/breadboard/led.breadboard.yml}
:::

:::check
- [ ] Every wire is in the hole the table says
:::

## Run the test

Plug in USB and flash a test that blinks IO14.

:::check
- [ ] The LED blinks
:::

## Check what you see

:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| Resistor, power off | 330 Ω ±5% | | |
| LED | Blinks every second | | open |
:::

:::check
- [ ] I wrote the result in the test log, with the date
:::

## If it fails

| You see | Look at |
|---|---|
| The LED stays dark | Turn the LED round. Then check wires 2 and 3 |
| Very dim | The resistor: [measure it](../measure.md). 33 kΩ looks much like 330 Ω |

**Next:** [the button](button.md). You can leave the LED in place.
