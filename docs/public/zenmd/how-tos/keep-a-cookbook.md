# Keep a cookbook

Make a folder for your recipes, sorted by category, with ingredients that
scale to the number of people you cook for.

## Steps

1. Make the folder. In Zenmark, choose **File › New from Blueprint…** (⇧⌘N) and pick **Cookbook**, or run:
   ```sh
   zenmd init --blueprint cookbook ~/Cookbook --title "Our kitchen"
   ```
   Add `--no-examples` to start without the example pages.
2. Add a recipe: press ⌘N, choose the **Recipe** template and give a path such as `recipes/soups/bean-soup.md`, or run this inside the folder:
   ```sh
   zenmd new page recipes/soups/bean-soup.md --template recipe --set prep=15m --set cook=40m
   ```
   It shows on the category's page and in the sidebar by itself. From a photo or a text file, choose **File › New from Photo or File…**: see [Import a recipe](import-a-recipe.md).
3. Write the ingredients inside `:::ingredients`, one per line, amount first. The servings above the list scale them. See [ingredients](../reference/plugins/ingredients.md).
4. Add photos. Put them in an `images` folder beside the recipe. The dish goes in the frontmatter, as `cover: images/bean-soup.jpg`. A step's photo goes under the step, as `![Chopped vegetables](images/bean-soup-1.jpg)`, indented like the step's text.
5. Plan a meal: make a page in `menus/` and link each dish to its recipe.

You can also drop your own markdown files into a category folder. They show as
recipes, and Problems lists what a recipe still lacks, such as the servings.

## Add a category

1. Make a folder in `recipes/` with an `index.md`:
   ```markdown
   ---
   nav: { children: folder, sort: title }
   ---
   # Preserves
   ```
2. Link it from `recipes/index.md`: `- [Preserves](preserves/index.md)`.

## Write recipes in another language

The recipe layout looks for a heading named Ingredients. Name your own in the
recipe's frontmatter, for example `layoutOptions: { ingredients: Ingrediente }`.
The page template asks for Ingredients and Method; change both names under
`structure:` in `.zen/templates/recipe.yml`.
