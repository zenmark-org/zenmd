# post

A blog post or a note: an optional cover image, the title, a line with the
date, the author and the reading time, the text, the tags, and Previous and
Next links.

## Turn it on

Write `layout: post` in a page's frontmatter, or map a folder to it with
`layouts: { "blog/**": post }` in `.zenmd.yml`. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `date` | date, such as `2026-11-17` | The publication date. Required. |
| `author` | text | Who wrote it. Required. |
| `cover` | image | A picture of the folder, or an `https` address, shown above the title. |
| `tags` | list | Tags shown under the text. |

The title is the page's H1. A cover that is not an image of the folder or an
`https` address is reported on the page and left out.

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `reading` | `true`/`false` | `true` | Show the reading time: the words divided by 200, rounded up, at least 1 minute. |

Previous and Next follow the sidebar order.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| `date` is set and is a date. | error |
| `author` is set. | warning |
| One H1. | suggestion |
| A paragraph of at most 60 words after the H1, as a summary. | warning |
| Alt text on every image. | warning |

## Example

````markdown
---
layout: post
date: 2026-11-17
author: Ada
cover: images/cover.png
tags: [notes, zen]
---
# My first post

A short summary of the post.
````
