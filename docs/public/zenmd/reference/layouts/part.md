# part

One component of a hardware project: its picture beside the title, a table of
its facts, its pins, how to test it and where it is used. The parts list's cards
link to these pages.

## Turn it on

Write `layout: part` in a page's frontmatter, or map a folder to it with
`layouts: { "docs/wiki/parts/**": part }` in `.zenmd.yml`.

## Fields

| Field | Type | What it does |
|---|---|---|
| `id` | text | The part's id in the parts list. |
| `value` | text | Its value, such as `330 Ω`. |
| `package` | text | Its package, such as `THT, 5 mm`. |
| `refs` | list | Where it sits in the circuit, such as `[D1]`. |
| `qty` | number | How many. |
| `datasheet` | link | An http or https link, shown as Datasheet. |
| `supplier`, `url` | text, link | Where it comes from. |
| `image` | image | Its picture. Without it, the page's picture by name is used. |

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `pins` | text | `Pins` | The section shown right under the head. |
| `test` | text | `Test it` | The section whose steps are shown as numbered blocks. |
| `used` | text | `Where it is used` | The section listing the pages that use it. |
