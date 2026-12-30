# bom

A hardware project's parts list, from one file. A `bom` block shows the parts of
`hardware/parts.yml` (or `.csv`) as a table by group with totals, or as picture
cards, one per part, with a Table | Cards switch above them. Off by default: turn
it on with `plugins: { bom: {} }` in `.zenmd.yml`. `zenmd parts` prints the same
list on the command line.

## Names

| Name | What it draws |
|---|---|
| `bom` | The parts list, as a table or as cards. |

## Written as

```markdown
:::bom{src=/hardware/parts.yml view=cards}
:::
```

## The parts file

```yaml
currency: EUR
groups: [Electronics, Enclosure]
parts:
  - { id: led-red, name: "LED, 5 mm, red", refs: [D1], value: red, group: Electronics, status: have, cost: 0.10, used: The light }
  - { id: resistor-330, name: Resistor, refs: [R1], value: 330 Ω, group: Electronics, status: needed }
```

Each part has an `id` (lower case letters, digits and `-`) and a `name`, and may
have `refs`, `qty` (default 1, or the number of refs), `value`, `group`, `status`
(`needed`, `ordered` or `have`), `cost` (for one piece), `supplier`, `url`,
`used`, `image` and `page`. A CSV file has the same columns.

## Options

| Option | Default | What it does |
|---|---|---|
| `src` | `hardware/parts.yml` | The parts file. `/` starts at the folder's root. |
| `view` | `table` | `table` or `cards`. |
| `switch` | `true` | `false` hides the Table \| Cards switch. |
| `images` | `assets/images/parts` | The folder of the parts' pictures, named `<id>.png`, `.jpg`, `.webp` or `.svg`. |
| `pages` | `docs/wiki/parts` | The folder of the parts' pages, named `<id>.md`. A card links to its part's page. |
| `group` | | Show one group. |
| `status` | | Show these statuses only, such as `needed,ordered`. |

`src`, `images` and `pages` can also be set for the whole folder under
`plugins: { bom: { … } }`. Problems in the file, such as a duplicate id or ref, an
unknown status or a link that is not http or https, are shown in Problems and by
`zenmd check`.
