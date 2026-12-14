# handout

A one-pager on a paper sheet. On screen the page sits on a white sheet with a
header and a footer; File › Print prints the sheet alone, on the
same paper size.

## Turn it on

Write `layout: handout` in a page's frontmatter. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `date` | date, such as `2026-11-17` | Shown in the header, on the right, and in the footer. |
| `author` | text | Shown in the header, on the left. |

The footer also shows the title, on the left.

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `paper` | text | `a4` | The size of the sheet, on screen and in print: `a4` is 210 by 297 mm, `letter` is 8.5 by 11 in. Any other value gives the `a4` sheet. |

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| At most 600 words on the page. | suggestion |
| Alt text on every image. | warning |

`date` and `author` are checked for their type only.

## Example

````markdown
---
layout: { name: handout, paper: letter }
date: 2026-11-17
author: Ada
---
# Workshop handout

## Steps

1. Open the folder.
2. Read the first page.
````
