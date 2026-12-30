---
nav: { order: 1 }
---
# Project

The facts every spec shares. When a decision changes, change it here first.

## Goal

What it does, for whom, and the one thing it must do well.

**Not in version 1:** what you decided to leave out.

## Hardware

```lini ../public/assets/diagrams/block-diagram.lini
```

| Part | Choice | Why |
|---|---|---|
| Controller | {{controller}} | |

## Pin map

This table is the reference. Keep the pinout, the breadboard layouts and the firmware matched to it. Change the numbers to your board's.

:::pinout{title="Controller" part=controller}
| Pin | Name | Side | Use | Kind |
|-----|------|------|-----|------|
| 1 | 3V3 | left | 3.3 V | power |
| 2 | GND | left | Ground | ground |
| 3 | 5V | right | | power |
:::

## Power

| State | Expected current | Measured |
|---|---|---|
| On | | |
| Asleep | | |

## Open decisions

- [ ] Battery, or USB only?
