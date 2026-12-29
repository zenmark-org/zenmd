# cover

A book's first page: the cover picture, the title, a tagline, the author and an
edition line, then the page's own text and the table of contents. The contents
are the sidebar's pages under this one, numbered, with their pages under them.
A list in the text whose every item is just a link to one of those pages, which
you write to place and order them in the sidebar, is not shown: the contents
show those links once.

## Turn it on

Write `layout: cover` in the home page's frontmatter. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `cover` | image | The cover picture. Without it, the page takes `assets/images/cover.jpeg` (see [Pictures by name](landing.md#pictures-by-name)). |
| `tagline` | text | One line under the title. |
| `author` | text | Who wrote it. |
| `edition` | text | A short line, such as `2027`. |

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `contents` | `true`/`false` | `true` | Show the table of contents. |
| `depth` | 1 to 3 | `2` | How many levels of the sidebar the contents show. |

Pages hidden from the sidebar are not listed. More than 24 entries go into two
columns on a wide pane. In print the cover has a page of its own.

## Example

```markdown
---
layout: cover
tagline: Recipes for every day
author: The family
layoutOptions: { depth: 3 }
---
# Our kitchen
```
