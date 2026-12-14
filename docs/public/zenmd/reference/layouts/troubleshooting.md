# troubleshooting

One problem and its fix: the problem as the heading, the exact error message
under it as code, and a line with the versions it affects and the one that
fixes it.

## Turn it on

Write `layout: troubleshooting` in a page's frontmatter. See
[Layouts](index.md#turn-a-layout-on).

## Fields

All are optional.

| Field | Type | What it does |
|---|---|---|
| `error` | text | The exact error message, shown as code, so that readers can match it and search finds it. |
| `versions` | text | The versions it happens in, such as `>=0.5.0`. Shown as "Affects …". |
| `fixed-in` | text | The version that fixes it. Shown as "Fixed in …". |

The title is the page's H1, the problem in the reader's words.

## Options

None.

## Sections

The layout checks no sections. The `troubleshooting` page template does, for
the pages that follow it (`template: troubleshooting`, or a `templates:` path
rule):

| Section | What it holds |
|---|---|
| One H1, then a paragraph of at most 60 words | When it happens. |
| Symptoms | A bulleted list. |
| Cause | Why it happens. |
| Solution | A numbered list. |
| Check that it's fixed | Optional. |
| Related | Optional. |

## Example

````markdown
---
layout: troubleshooting
error: "zenmd: no such folder or file"
versions: ">=0.5.0"
---
# zenmd can't find my folder

This happens when you give a relative path from another folder.

## Symptoms

- zenmd says it can't find the folder

## Cause

A relative path is read from the folder your terminal is in.

## Solution

1. Give the full path, or `cd` to the folder first.
````
