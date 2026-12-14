# article

The reading view: a narrow serif column. Every page that names no layout of
its own uses it, and it adds nothing around the page.

## Turn it on

It is the default, so a page needs nothing. To give a page back its default
inside a folder that sets another, write `layout: article` in its frontmatter.
See [Layouts](index.md#turn-a-layout-on) for the folder keys.

## Fields and options

None. `article` reads no frontmatter field and has no option.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| One H1. | suggestion |
| Heading levels that do not skip (H2 then H4). | warning |
| Alt text on every image. | warning |

## Example

````markdown
---
layout: article
---
# My page

Text.
````
