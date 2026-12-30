---
nav: { order: 3 }
layoutOptions: { id: how-to-simulate }
---
# Test in the simulator

A simulator runs the real firmware on a simulated board, with simulated parts. No hardware needed.

## Test the logic on your computer

The quickest test needs no simulator: parts of the firmware that are plain code can run on your computer.

:::check
- [ ] The logic tests pass
:::

## Set up the simulator

Many simulators run on a server and upload your firmware to it. Keep the access key in your shell, never in a file of the project, and make sure the firmware holds no passwords.

:::check
- [ ] My firmware holds no passwords
:::

## Run a test

Press the simulated button and check the simulated LED. Print a line in the firmware when something happens, and let the test wait for that line.

:::check
- [ ] My test passes
- [ ] It fails when I break the firmware on purpose
:::

## What it can't tell you

The simulator doesn't know about loose wires, battery life, radio range or wrong resistors. Test the parts on a breadboard for those.
