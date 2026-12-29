# Keep a cookbook

Make a folder for your recipes that opens like a book: a cover with the
contents, recipes by category with picture cards, ingredients that scale to the
number of people you cook for, timers, a shopping list and menus.

## Steps

1. Make the folder. In Zenmark, choose **File › New from Blueprint…** (⇧⌘N) and pick **Cookbook**, or run:
   ```sh
   zenmd init --blueprint cookbook ~/Cookbook --title "Our kitchen" --set author="A. Cook"
   ```
   Add `--no-examples` to start without the example pages.
2. Add a recipe: press ⌘N, choose the **Recipe** template and give a path such as `recipes/soups/lentil-soup.md`, or run this inside the folder:
   ```sh
   zenmd new page recipes/soups/lentil-soup.md --template recipe --set prep=15m --set cook=40m
   ```
   It shows on the category's page and in the sidebar by itself. From a photo or a text file, choose **File › New from Photo or File…**: see [Import a recipe](import-a-recipe.md).
3. Write the ingredients inside `:::ingredients`, one per line, amount first. The servings above the list scale them. See [ingredients](../reference/plugins/ingredients.md).
4. Write the steps under `## Method`. A time in a step, such as "simmer for 20 minutes", becomes a [timer](../reference/plugins/timer.md).
5. Plan a meal or a week: on the **Menus** page, tick the recipes and choose **Save as menu page**. See [menu-planner](../reference/plugins/menu-planner.md). The new page lists what to buy.
6. Shop: on a recipe, tick what you have and add the rest. The **Shopping list** page adds it all up.

You can also drop your own markdown files into a category folder. They show as
recipes, and Problems lists what a recipe still lacks, such as the servings.

## Add pictures

Pictures are found by name, so a page needs no line for them:

| File | Picture of |
|---|---|
| `assets/images/cover.jpeg` | the cover of the book |
| `assets/images/recipes/Soups.jpeg` | the Soups category, and its recipes without their own |
| `assets/images/recipes/soups/lentil-soup.jpeg` | one recipe |

For a photo of a step, put it in an `images` folder beside the recipe and add it
under the step, as `![Chopped vegetables](images/lentil-soup-1.jpg)`, indented
like the step's text.

## Add a category

Make a folder in `recipes/` with an `index.md`:

```markdown
---
nav: { children: folder, sort: title }
---
# Preserves
```

It shows on the Recipes page, in the sidebar and in the cover's contents by
itself.

## Techniques and the glossary

A page in `techniques/` has the [technique](../reference/layouts/technique.md)
layout: `time:` and `equipment:` at the top, numbered steps and the common
mistakes. A file in `glossary/` is one term. Link a word to it where a recipe
uses it, such as `[simmer](../../glossary/simmer.md)`.

## A cookbook made earlier

A cookbook made with an older version of the blueprint keeps working. It is not
changed for you. Run `zenmd blueprint show cookbook` to see what the current one
is made of.

## Write recipes in another language

The recipe layout looks for a heading named Ingredients. Name your own in the
recipe's frontmatter, for example `layoutOptions: { ingredients: Ingrediente }`.
The page template asks for Ingredients and Method; change both names under
`structure:` in `.zen/templates/recipe.yml`.
