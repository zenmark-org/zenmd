# manual

An owner's manual laid out as a booklet: a cover with the title, the first
paragraph and the first figure, a short contents list, then one numbered section
after another. In print each section starts a page.

## Turn it on

Write `layout: manual` in a page's frontmatter, or map it with
`layouts: { "docs/public/manual/manual.md": manual }` in `.zenmd.yml`.

## What it does with the page

- A figure caption written as `1: light. 2: button.` becomes a numbered legend
  under the figure.
- A two-column table, such as `You do | It does`, is shown as full-width rows with
  the first column strong.
- A table with an empty header row, such as Facts, is shown as a compact box.

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `pages` | yes or no | `true` | In print, start each `##` section on a new page. |
