# Spec board

A spec book is a folder of feature specs, one `spec.md` each, with their
status, wave, dependencies and owned files in the frontmatter. The board
lists them.

## Syntax

````markdown
:::spec-board
:::

:::spec-board{by=wave}
:::
````

`by=status` shows a column for each status, and `by=wave` a table for each
wave. The specs are the pages at `specs/**/spec.md`; `root=` names another
folder.

## Try it

This demo has no `specs/` folder, so the board says so:

:::spec-board
:::

On a spec page the plugin also checks for unknown or circular dependencies,
and for two specs of one wave that own the same files. The problems show in
Problems.
