# release

One release of a product: the version large as the page's heading, the date
and the optional name under it, then the text.

## Turn it on

Write `layout: release` in a page's frontmatter. `zenmd release import`
writes pages in this layout from a Keep a Changelog file. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `version` | text | The version without the `v`, such as `0.1.0`. Required. |
| `date` | date, such as `2026-11-22` | The release date, shown under the title. |
| `name` | text | A name for the release, shown beside the date. |

The page needs no H1: its title is `v` followed by the version, in the page, the
sidebar and the cards of a folder's home page. A page with an H1 uses that
instead. A card for a release page shows the date and the name.

## Options

None.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| `version` is set. | error |
| `date` is a date. | warning |

The layout does not check the sections. The text is usually Added, Changed and
Fixed, which the release notes page template gives.

## Example

````markdown
---
layout: release
version: "0.1.0"
date: 2026-11-22
name: First release
---
## Added

- A new thing

## Fixed

- A bug that is gone
````
