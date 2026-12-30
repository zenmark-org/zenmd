---
nav: { order: 4 }
layoutOptions: { id: how-to-solder }
---
# Solder

New to it? Practise on a spare board with a few resistors first.

## Get ready

- Open a window. Wear glasses when you cut leads: the ends fly.
- **Unplug the battery and USB.** Never solder onto a battery's own tabs.
- Iron at about **330 °C** for leaded solder, **360 °C** for lead-free.
- Melt a little solder on the tip and wipe it: a shiny tip passes heat, a black one doesn't.

:::check
- [ ] Fresh air, glasses on, everything unplugged
- [ ] The tip is shiny
:::

## Make one joint

Heat the pad and the pin, not the solder. The whole joint takes 2 to 3 seconds. Hold still for a second while it sets.

:::check
- [ ] I made five joints on a spare board
:::

## Look at your joints

| Joint | Fix |
|---|---|
| Too little | Heat it, add solder |
| Too much, or a bridge | Add flux, soak it up with braid |
| Cold, dull | Add flux, heat it until it flows |

:::check
- [ ] Every joint is a small shiny cone
:::

## Solder the main board

Lowest parts first, so the board lies flat: resistors, then sockets for the controller (push it into them first, so they stand straight), then the connectors to the front panel. The wiring is the same as on the breadboard.

:::check
- [ ] Parts are where they were on the breadboard
- [ ] All leads are cut short
:::

## Check it before power

With the controller out of its sockets, use [continuity](measure.md):

- 3.3 V to ground: **silent**
- Each pin to its neighbour: **silent**
- Each ground point to ground: **beeps**

:::check
- [ ] No shorts
- [ ] All grounds connected
:::

## Power it

Put the controller in and plug in USB. Nothing, or something gets warm? Unplug it and go back one step.
