---
nav: { order: 1 }
layoutOptions: { id: how-to-measure }
---
# Measure with a multimeter

Three measurements find most faults: continuity, resistance and voltage.

**Two rules.** Continuity and resistance only with the **power off**. Never measure a voltage with the dial on a current range (A or mA): that is a short circuit.

## Set up the meter

1. Black probe in **COM**. It stays there.
2. Red probe in the jack marked **VΩ**. Not the 10 A jack.
3. Turn the dial to continuity, the **sound waves** symbol.
4. Touch the probe tips together: it beeps.

:::check
- [ ] The meter beeps when the probes touch
:::

## Continuity: are two points connected?

Unplug everything. Touch a probe to each point. It beeps when they are connected.

A push button across the centre gap should beep **only while you press**. If it always beeps, it is turned 90°.

:::check
- [ ] I heard the meter beep on a wire, and stay silent on two unrelated holes
:::

## Resistance: is it the right resistor?

Dial to **Ω**, power off. A 330 Ω resistor reads about **314 to 347 Ω**. "OL" means no connection: push the legs in.

:::check
- [ ] It reads close to the value on the resistor's bands
:::

## Voltage: is there power?

Dial to **V⎓** (DC volts). This one needs power: plug in the board's USB cable. Black probe on ground, red on the rail: the 3.3 V rail reads about **3.3 V**. A minus sign only means the probes are swapped.

:::check
- [ ] It reads 3.2 to 3.4 V
- [ ] The meter is off again
:::

## Where to go next

[All guides](index.md).
