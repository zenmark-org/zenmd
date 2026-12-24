---
layout: recipe
servings: 4
prep: 20m
cook: 45m
difficulty: easy
cuisine: Romanian
diet: [vegan]
tags: [soup, winter]
cover: ../images/recipe/bean-soup.svg
source: The Zenmark team
---
# The recipe layout

A bean soup that shows the layout for recipes: the servings and times are at
the top, and the ingredients stay beside the method.

## Ingredients

:::ingredients
- 500 g cooked white beans
- 2 carrots
- 1 onion
- 1 red pepper
- 2 tbsp sunflower oil
- 1.5 l water

### To serve

- a handful of parsley
- pickled red onion
:::

## Method

1. Chop the carrots, the onion and the pepper into small cubes.

   ![Chopped carrots, onion and pepper on a board](../images/recipe/bean-soup-1.svg)

2. Warm the oil in a large pot. Soften the vegetables for 10 minutes.

   ![The vegetables softening in a pot](../images/recipe/bean-soup-2.svg)

3. Add the beans and the water. Simmer for 30 minutes.

   ![The beans simmering in the pot](../images/recipe/bean-soup-3.svg)

4. Mash a few spoons of beans against the side of the pot to thicken the soup.
5. Season with salt. Serve with the parsley and the pickled onion.

Pick another number of servings above the list and the amounts follow; see
[Ingredients](../plugins/ingredients.md).

## How this page is written

The facts are in the frontmatter. The total time is worked out from `prep` and
`cook`, and anything you leave out is not shown:

```yaml
---
layout: recipe
servings: 4
prep: 20m
cook: 45m
difficulty: easy
---
```

`cover` is the photo at the top. A photo of a step is an image written under the
step, indented like its text.

The section named Ingredients goes to the side. For recipes in another
language, name your own heading with
`layoutOptions: { ingredients: Ingrediente }`.
