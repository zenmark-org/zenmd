---
plugins:
  bom: {}
---
# Parts list

A `bom` block shows a hardware project's parts from one file, here
[hardware/parts.yml](hardware/parts.yml): a table by group with totals, or a
card for each part. The switch above the list changes the view, and the choice
is kept for this page.

## Syntax

````markdown
:::bom{src=hardware/parts.yml}
:::
````

`view=cards` starts with the cards, `status=needed` shows only what is still
to get, and `group=Enclosure` one group. A part's picture is found by its id in
`assets/images/parts/`, and a card links to the part's page when there is one.

## Try it

:::bom{src=hardware/parts.yml}
:::

## What is still needed

:::bom{src=hardware/parts.yml view=cards status=needed,ordered switch=false}
:::
