# Timer

A `timer` is a cooking timer in the text. Click it to start it: it keeps
counting while you read on, shows in a small tray at the bottom of the pane,
and chimes when it is done. Several can run at once, and they are kept for
each page on this Mac.

## Syntax

````markdown
Let the dough rest for :timer[20 min].

Bake for :timer[35 min]{label="Bread"}.
````

A duration is written `45s`, `10 min`, `1 h 30 min`, `1h30m` or `1½ hours`. On
a page in the [recipe layout](../layouts/recipe.md), durations in the Method
steps become timers by themselves, with no markup.

## Try it

- Let the dough rest for :timer[20 min].
- Bake the bread for :timer[35 min]{label="Bread"}.
- Boil an egg for :timer[45s]{label="A short one"}.
