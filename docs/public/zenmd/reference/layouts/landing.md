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
| `hero-image` | `true`/`false` | `true` | Show the page's picture by name behind the title when it has no `cover:`. |
| `cards-first` | `true`/`false` | `false` | Show the cards above the text, such as a cookbook's saved menus above its menu planner. A plugin block in the text gets the cards' width. |

A card shows the page's picture, its title and its first paragraph. A release page shows its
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

## Pictures by name

A page needs no `cover:` line to have a picture. It takes, in this order:

1. its own `cover:`;
2. `assets/images/<folder>/<page>.<ext>`, such as `assets/images/recipes/soups/lentil-soup.jpeg`; a folder's
   `index.md` takes `assets/images/<folder>.<ext>`, such as `assets/images/recipes/soups.jpeg`, and the home takes
   `assets/images/cover.<ext>`;
3. the picture of its folder, then of the folder above it.

Names match whatever their case (`Soups.jpeg` is the picture of `soups/`), and the extensions are `jpeg`, `jpg`,
`png`, `webp`, `avif` and `svg`. The [recipe](recipe.md), [technique](technique.md) and [cover](cover.md) layouts use
the same rule.
