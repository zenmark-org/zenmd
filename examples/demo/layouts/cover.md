---
layout: docs
---
# The cover layout

For the first page of a book. It shows the cover picture, the title, a tagline,
the author and an edition line, then the page's text, then the table of
contents: the pages under it in the sidebar, numbered, with their own pages
under them.

```yaml
---
layout: cover
tagline: Recipes for every day
author: The family
cover: images/cover.jpeg
layoutOptions: { depth: 3 }
---
# Our kitchen
```

## Fields and options

- `cover`, `tagline`, `author` and `edition` are each left out when not set.
  Without `cover:`, the page takes `assets/images/cover.jpeg` when there is one.
- `depth` (1 to 3, default 2) says how many levels the contents show, and
  `contents: false` hides them.
- In print, the cover has a page of its own.
