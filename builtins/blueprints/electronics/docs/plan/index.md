---
layout: landing
tagline: What we plan to build, and where each spec stands
nav: { children: folder, order: 2 }
---
# Plan

## How this works

Every piece of work is a spec: one page that says what to build, how it is tested and which files it owns. What the whole build shares, such as the pin map, is on the [project page](project.md).

To write one, use New Page in a folder under `specs/`. Read the [rules](rules.md) first. All specs are in [specs](specs/index.md).

## Status

:::spec-board
:::

## Waves

Specs in one wave can be built at the same time, so they never own the same files.

:::spec-board{by=wave}
:::
