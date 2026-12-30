---
nav: { order: 4 }
layoutOptions: { id: test-together }
---
# Test 4: all together

The whole circuit on one breadboard, running the real firmware.

## Get the parts

- Everything from tests 1 to 3
- 5 jumper wires

:::check
- [ ] I have the parts
- [ ] USB is unplugged
:::

## Wire it

The parts are in the same holes as before, so you can keep what you built.

:::breadboard{src=/hardware/breadboard/together.breadboard.yml}
:::

The same circuit as a schematic:

```lini ../../assets/diagrams/circuit.lini
```

:::check
- [ ] Every wire is in the hole the table says
:::

## Run the test

Plug in USB and flash the firmware. Press the button.

:::check
- [ ] The LED turns on
:::

## Check what you see

:::measure
| Test | Expected | Measured | Result |
|---|---|---|---|
| Press the button | One press toggles the LED | | open |
| Ten quick presses | Ten toggles | | open |
:::

:::check
- [ ] I wrote the result in the test log, with the date
:::

## If it fails

| You see | Look at |
|---|---|
| Nothing when you press | Do test 3 again |
| The button works, the LED stays dark | Do test 2 again |

**Next:** [solder the main board](../solder.md), or [test in the simulator](../simulate.md).
