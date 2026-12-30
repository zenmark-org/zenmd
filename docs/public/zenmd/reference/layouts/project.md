# project

A hardware project's home: the title with the folder's logo, a lead, a line with
the status, the next step and the version, the first figure at full width (such
as the block diagram), then the way through the build as numbered cards.

## Turn it on

Write `layout: project` in a page's frontmatter, or map the home to it with
`layouts: { "README.md": project }` in `.zenmd.yml`.

## Fields

| Field | Type | What it does |
|---|---|---|
| `status` | text | A status badge: `planning`, `building`, `testing`, `done`, or any word. |
| `next` | markdown | The next step, with links. |
| `version` | text | The version. |

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `steps` | text | `The way through` | The heading of the ordered list shown as cards. An item's bold lead, such as `**Plan:**`, is the card's title. A card whose first link goes to a page with `status: done` gets a tick. |

Other sections follow at the wide reading width.
