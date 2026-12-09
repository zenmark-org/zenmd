# specs

The `specs` plugin is the working part of a spec book: a folder of feature
specs, one `spec.md` per feature, that people or agents build in waves. It
draws a board of the specs and checks each spec page for what breaks
parallel work.

## What it owns

| Name | Draws | zen form |
|---|---|---|
| `spec-board` | every spec of the folder, by status or by wave | `:::spec-board` |

It also checks spec pages. Their problems show in Problems and in
`zenmd check`, under the structure check.

## What a spec is

A spec is a page at `<root>/**/spec.md`. `root` is the plugin option `root`,
`specs` by default. Pages under `<root>/_template/` are not specs. A spec's
id is its folder under the root: `specs/engine/search/spec.md` has the id
`engine/search`.

The plugin reads these frontmatter keys. The `spec` layout declares them:

```yaml
status: specified          # draft | specified | in-progress | done
wave: 3                    # specs of one wave are built at the same time
depends-on: [engine/session]
owns: ["engine/index/**", "docs/cli.md"]
target: 0.9.0
```

A spec without `status` is a draft. A spec without `wave` has no wave, and is
not compared with others for overlaps.

## spec-board

| Attribute | Does |
|---|---|
| `by=status` | The default. A column for each status: draft, specified, in progress, done. A card per spec shows its title as a link, its id, wave and target. |
| `by=wave` | A table for each wave in order, and "No wave" last: spec, status, depends on, target. |
| `root` | Another folder than the option's. |

A spec with any other status goes in an "Other" column, and the board's page
has a warning that names it. With no specs the board says so. The board is
plain HTML: it works in exported sites with scripts off, and in print.

## The checks

These run on spec pages only, and each shows on the page it is about, so a
clash between two specs shows on both.

| Problem | Severity |
|---|---|
| A `depends-on` id that is not a spec. | error |
| A dependency in the same wave or a later one, unless it is done. | warning |
| A cycle in `depends-on`. | error, on each spec in it |
| Two specs in one wave, both not done, whose `owns` entries overlap. | error, on both |
| In an in-progress or done spec, a test file named in the Tests table that does not exist. | warning |
| A `wave` that is not a number, or `depends-on` or `owns` that are not lists. | warning |

Two `owns` entries overlap when they name the same path up to their first
`*`, `?`, `[` or `{`, or when one is a folder of the other:
`engine/index/**` and `engine/index/meta.go` overlap.

## Example

```markdown
:::spec-board
:::

:::spec-board{by=wave}
:::
```

The `spec` layout gives each spec its header, with the status badge and links
to its dependencies. New Page › Spec writes a new spec with the sections in
place.
