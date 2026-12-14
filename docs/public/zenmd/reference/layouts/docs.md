# docs

A documentation page: the text in a reading column, an "On this page" rail on
the right, and Previous and Next links at the end.

## Turn it on

Write `layout: docs` in a page's frontmatter, or `layout: docs` in
`.zenmd.yml` to give it to every page of the folder. See
[Layouts](index.md#turn-a-layout-on).

## What it shows

- The rail lists the second and third level headings of the page. A page with
  none has no rail.
- The links at the end follow the sidebar order: the page before and the page
  after this one.
- An "Edit this page" link sits above them.

## Options

Set them under `layout:` or `layoutOptions:`. An option the layout does not
know is ignored, and the page reports it.

| Option | Type | Default | What it does |
|---|---|---|---|
| `toc` | `true`/`false` | `true` | Show the "On this page" rail. |
| `edit` | `true`/`false` | `true` | Show the "Edit this page" link. |

It reads no frontmatter field.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| One H1. | suggestion |
| A paragraph after the H1, as a summary. | suggestion |
| An H2 on a page over 800 words. | suggestion |
| Heading levels that do not skip. | warning |

## Example

````markdown
---
layout: { name: docs, toc: false }
---
# Install

One paragraph that says what this page covers.

## Download

Text.
````
