# Ingredients

An `ingredients` block goes around a recipe's list of ingredients. Pick how many
people you cook for, and the amounts follow. Your choice is kept on this Mac for
each page.

## Syntax

````markdown
:::ingredients{servings=4}
- 500 g flour
- 300 ml water
:::
````

`servings` says how many the recipe serves as written. A page with `servings:`
in its frontmatter, such as one in the [recipe layout](../layouts/recipe.md),
does not need it.

## Try it

:::ingredients{servings=4}
### Dough

- 500 g flour
- 300 ml water
- 1 1/2 tsp salt

### Topping

- 2-3 tomatoes
- 200 g (7 oz) mozzarella
- a handful of basil
:::

## What scales

The amount a line starts with: `200 g`, `1.5 l`, `1/2`, `1½`, `2-3`, and a
second measure in brackets after a weight or a volume. A line without an amount
stays as written, and so do amounts in the text around the list.

## The shopping list

Tick **I have it** on what you already have, then **Add missing to shopping
list**. A `:::shopping-list` block shows the list for the whole folder, with the
same item from several recipes added up:

:::shopping-list
:::
