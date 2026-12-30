---
nav: { order: 1 }
---
# Project

The facts every spec shares. When a decision changes, change it here first.

## Goal

A lamp you turn on and off with one button.

**Not in version 1:** dimming and a battery.

## Hardware

```lini ../public/assets/diagrams/block-diagram.lini
```

| Part | Choice | Why |
|---|---|---|
| Controller | {{controller}} | Wi-Fi and USB on board |
| LED resistor | 330 Ω | About 4 mA, safe for the pin |

## Pin map

This table is the reference. Keep the pinout, the breadboard layouts and the firmware matched to it. Change the numbers to your board's.

:::pinout{title="Controller" part=controller}
| Pin | Name | Side | Use | Kind |
|-----|------|------|-----|------|
| 1 | 3V3 | left | 3.3 V | power |
| 2 | GND | left | Ground | ground |
| 3 | IO14 | right | LED, HIGH is on | gpio |
| 4 | IO17 | right | Button, to ground when pressed | gpio |
:::

Avoid the strapping pins (IO0 and IO3 on an ESP32-S3).

## Power

| State | Expected current | Measured |
|---|---|---|
| On | | |
| Asleep | | |

## Open decisions

- [ ] Battery, or USB only?
