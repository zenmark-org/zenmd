# technique

A cooking technique: the cover picture, the title and a lead, a line with the
time, the equipment and what it is good for, then the steps as large numbered
blocks and the common mistakes as boxes. It is the sister of the
[recipe](recipe.md) layout.

## Turn it on

Write `layout: technique` in a page's frontmatter, or map a folder to it with
`layouts: { "techniques/**": technique }` in `.zenmd.yml`. New Page with the
**Cooking technique** template starts a page with every part in place.

## Fields

| Field | Type | What it does |
|---|---|---|
| `time` | duration, such as `45m` | How long it takes. |
| `equipment` | list | What you need. |
| `tags` | list | What it is good for. |
| `cover` | image | A picture at the top. Without it, the page's picture by name is used (see [Pictures by name](landing.md#pictures-by-name)). |

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `steps` | text | `Steps` | The heading of the section shown as numbered blocks. |
| `mistakes` | text | `Common mistakes` | The heading of the section shown as boxes. A mistake that starts with bold text gets it as its title. |

Other sections follow as ordinary text. In print a step never breaks across pages.
