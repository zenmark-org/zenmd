---
title: Layouts
layout: landing
tagline: The look of a whole page
cover: ../images/zen-mark.svg
nav:
  title: Layouts
---
A **plugin** is a part of a page: a diagram, a checklist. A **layout** is the
look and feel of the whole page: its structure, type and behaviour. A page can
choose one in its frontmatter:

```yaml
---
layout: article
---
```

Every page uses [article](article.md) unless it names another. This build
has these layouts, grouped by what they are for.

## General pages

| Layout | For |
|---|---|
| [article](article.md) | the reading view, the default |
| [cover](cover.md) | a book's first page: the cover picture, title, author and the table of contents |
| [landing](landing.md) | the home page of a folder, with cards for its pages; this page uses it |
| manual | an owner's manual laid out as a booklet |
| part | one component: its picture, facts, pins and how to test it |
| [post](post.md) | blog posts, with a cover, date, author and tags |
| project | a hardware project's home: status, next step and the way through as cards |
| [recipe](recipe.md) | recipes, with servings and times, and the ingredients beside the method |
| [technique](technique.md) | cooking techniques: time and equipment, large numbered steps, and the common mistakes set apart |
| [wide](wide.md) | the whole pane, for wide tables and diagrams |

## Technical documentation

| Layout | For |
|---|---|
| [docs](docs.md) | documentation, with a contents rail and previous and next links |
| troubleshooting | one problem and its fix: the problem as the heading, the exact error message under it, and the versions it affects; Technical documentation's Troubleshooting pages use it |

## Reference and glossary

| Layout | For |
|---|---|
| [glossary](glossary/index.md) | the A to Z index of a folder of terms, built from its pages |
| term | one entry of a glossary: the definition, see also and neighbouring terms; each term in the [glossary](glossary/index.md) uses it |

## Specs and releases

| Layout | For |
|---|---|
| release | one release: the version is the title, with the date and an optional name |
| spec | one spec: a header with its status, wave and dependencies, and the sections a spec has |

## Presentations and courses

| Layout | For |
|---|---|
| [course](course.md) | a page shown as steps, unlocked by checklists |
| [handout](handout.md) | a one-pager on a paper sheet |
| [slides](slides.md) | a page shown as slides, one at a time |

## In Settings

Settings has a **Layouts** section that lists the
layouts with help and snippets to copy; see
[Settings](../configuration/settings.md).
