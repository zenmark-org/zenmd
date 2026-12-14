# term

One entry of a glossary: the term large, its abbreviation and aliases, the
definition, the rest of the text, links to related terms, and links to the
terms before and after it in alphabetical order.

## Turn it on

Write `layout: term` in the frontmatter of a page in the glossary's folder.
`zenmd glossary add "<Term>"` and New Term… in the app write such a page. The
[glossary](glossary.md) layout lists the terms. See
[Layouts](index.md#turn-a-layout-on).

## Fields

| Field | Type | What it does |
|---|---|---|
| `title` | text | The term, only for a page with no H1. Otherwise the H1 is the term. |
| `aliases` | list | Other spellings of the term, shown under it as "Also: …". |
| `abbr` | text | An abbreviation, shown under the term. |
| `see` | list | Related terms, written as the files of the term pages, relative to this page's folder, such as `plugin.md`. A name that is not a term of the folder is shown as plain text, and the page reports it. |
| `tags` | list | Optional grouping. The layout does not print it. |

The definition is the first paragraph after the H1. The page reports a term
with no definition and a definition over 60 words.

## Options

None.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| One H1, the term. | warning |
| A definition paragraph of at most 60 words after it. | warning |

## Example

````markdown
---
layout: term
aliases: [idempotence]
see: [side-effect.md]
---
# Idempotent

An operation is idempotent when doing it twice has the same effect as doing it
once.

## Examples

Setting a value is idempotent. Adding one to it is not.
````
