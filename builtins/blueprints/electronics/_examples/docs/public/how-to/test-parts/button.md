---
nav: { order: 3 }
layoutOptions: { id: test-button }
---
# Test 3: the button

Checks the button and pin IO17. The chip holds the pin high; pressing connects it to ground.

## Get the parts

- Push button with 4 legs
- 3 jumper wires

:::check
- [ ] I have the parts
- [ ] USB is unplugged
:::

## Wire it

Step through the drawing and place one thing at a time. The button's legs go into rows **e** and **f**, across the centre gap.

:::breadboard{src=/hardware/breadboard/button.breadboard.yml}
:::

:::check
- [ ] Every wire is in the hole the table says
:::

## Run the test

Plug in USB and flash a test that prints the state of IO17. Press and release the button a few times.

:::check
- [ ] One line for each press and each release
:::

## Check what you see

:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| Across the button, pressed, power off | < 2 Ω | | |
| Button | One press, one line | | open |
:::

:::check
- [ ] I wrote the result in the test log, with the date
:::

## If it fails

| You see | Look at |
|---|---|
| It reads pressed all the time | It is turned 90°: take it out and turn it |
| Nothing when you press | Wires 2 and 3, then [continuity](../measure.md) across the button |

A contact bounces, so the firmware must filter it.

**Next:** [all together](together.md).
