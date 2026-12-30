# Layouts

One page for each built-in layout: what it is for, how to turn it on, the
frontmatter fields and options it reads, and the sections it expects.
[Built-in plugins and layouts](../builtins.md) lists them with the plugins.

## General pages

| Layout | For |
|---|---|
| [article](article.md) | The reading view, the default. |
| [cover](cover.md) | A book's first page: the cover picture, title, author and the table of contents. |
| [landing](landing.md) | A folder's home, with cards for its pages. |
| [manual](manual.md) | An owner's manual as a booklet. |
| [part](part.md) | One component: its picture, facts, pins and how to test it. |
| [post](post.md) | Blog posts, with a cover, date, author and tags. |
| [project](project.md) | A project's home: status, next step and the way through as cards. |
| [recipe](recipe.md) | Recipes, with servings and times, and the ingredients beside the method. |
| [technique](technique.md) | Cooking techniques: time and equipment, large numbered steps, and the common mistakes set apart. |
| [wide](wide.md) | The whole pane, for wide tables and diagrams. |

## Technical documentation

| Layout | For |
|---|---|
| [docs](docs.md) | Documentation, with a contents rail and previous and next links. |
| [troubleshooting](troubleshooting.md) | One problem and its fix, with the error message under the title. |

## Reference and glossary

| Layout | For |
|---|---|
| [glossary](glossary.md) | A glossary index, A to Z, built from the term pages. |
| [term](term.md) | One glossary term. |

## Specs and releases

| Layout | For |
|---|---|
| [release](release.md) | One release; its title is its version. |
| [spec](spec.md) | One spec, with a header for its status, wave and dependencies. |

## Presentations and courses

| Layout | For |
|---|---|
| [course](course.md) | Steps with progress, for a course. |
| [handout](handout.md) | A one-pager on a paper sheet. |
| [slides](slides.md) | A page shown as slides. |

## Turn a layout on

A page uses the first of these that names a layout:

1. The page's frontmatter: `layout: docs`.
2. The folder's `layouts:` rules in `.zenmd.yml` (or the global `config.yml`):
   path patterns mapped to layout names, tried in file order, the first match
   wins. `*` matches within one folder level, `**` across folders.
3. The folder's `layout:` key, the default for every page.
4. `article`.

```yaml
layout: docs
layouts:
  "blog/**": post
  "slides/*.md": slides
```

A folder's `layout:` and `layouts:` give a name only. Options are set in a
page's frontmatter, in either of two ways:

```yaml
layout: { name: docs, toc: false }
```

```yaml
layout: docs
layoutOptions: { toc: false }
```

When a page has both, a key of `layoutOptions:` wins. An option value is text,
a number or `true`/`false`. A layout that declares its options warns about any
other option name; a layout that declares none passes the options to its
script.

## Fields and options

A layout reads two kinds of settings:

- Fields are ordinary frontmatter keys, such as `date:` or `tagline:`. A field
  of the wrong type is reported on the page and left empty.
- Options are the layout's own settings, such as `toc`. They go under
  `layout:` or `layoutOptions:` as above.

`zenmd check` compares a page with its layout's structure: the fields it
requires and the sections it expects. Each page lists them. See
[zenmd check](../cli.md#zenmd-check) for the output.
