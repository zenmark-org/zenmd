# landing

The home page of a folder: a hero with the title, an optional tagline and
cover image, the text, and a card for each page under this one.

## Turn it on

Write `layout: landing` in the frontmatter of the folder's index page. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `tagline` | text | One line under the title. |
| `cover` | image | A picture of the folder, or an `https` address, shown behind the title. |

The title is the page's H1.

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `cards` | `true`/`false` | `true` | Show a card for each page under this one in the sidebar. |

A card shows the page's title and its first paragraph. A release page shows its
date and name instead.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| `tagline` is set. | suggestion |
| At most 200 words on the page. | suggestion |

## Example

````markdown
---
layout: landing
tagline: Everything you need, in one place
---
# My guide

A short welcome. The pages below this one appear as cards.
````
