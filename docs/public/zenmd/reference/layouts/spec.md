# spec

A spec page: a header card with its status, wave, target, branch,
dependencies and owned paths, a Copy Prompt button, and the sections a spec
has. The layout comes with the [specs](../plugins/specs.md) plugin, which it
needs.

## Turn it on

Write `layout: spec` in a page's frontmatter. The Spec book blueprint and
New Page › Spec do it for you. See [Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `status` | text | `draft`, `specified`, `in-progress` or `done`. Shown as a badge; without it the badge says Draft. |
| `wave` | whole number | The wave the spec is built in. |
| `depends-on` | list | Ids of the specs this one needs first, such as `engine/page-query`. Each id that is a safe path is a link to its spec page. |
| `owns` | list | The paths only this spec may create or edit, shown as code. |
| `target` | text | The version it ships in, such as `0.9.0`. |
| `branch` | text | The branch it is built on, shown as code. |

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `root` | text | `specs` | The folder the specs are in. Each `depends-on` id links to `<root>/<id>/spec.md`. A value that is not a plain relative path gives `specs`. |

This is the layout's own option, written under `layout:` or `layoutOptions:`.
The [specs](../plugins/specs.md) plugin has a `root` option of its own, for its
board and checks.

## Sections

In this order, each with an H2. A missing one is a warning.

1. Purpose
2. Behaviour
3. Architecture
4. Interfaces
5. Tests, with a table
6. UI
7. Security
8. Notes
9. Prompt

**Copy Prompt** copies the Prompt section, from its heading to the next H2, as
plain text. The button shows only when the page has an H2 named Prompt.

`zenmd check` also warns about a `status` that is not one of the four.

## Example

````markdown
---
layout: spec
status: draft
wave: 1
depends-on: []
owns: ["src/feature/**"]
target: 0.1.0
branch: feature/scope-feature
---
# scope/feature

## Purpose

What the user can do once this exists.

## Behaviour

1. The first testable statement.

## Architecture

Where the code lives.

## Interfaces

The public types, functions and events.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | The first statement | `src/feature/feature_test.go: TestFirst` |

## UI

None.

## Security

None, with a reason.

## Notes

- **Out of scope:** what this leaves out.

## Prompt

> Implement `specs/scope/feature/spec.md`.
````
