# recipe

A recipe: an optional cover image, the title, a row with the servings, the
times and the difficulty, and the ingredients beside the method. On a narrow
pane the two are stacked, ingredients first. In print they stay side by side.

## Turn it on

Write `layout: recipe` in a page's frontmatter, or map a folder to it with
`layouts: { "recipes/**": recipe }` in `.zenmd.yml`. See
[Layouts](index.md#turn-a-layout-on).

To start a new recipe with every part in place, choose **Recipe** as the
template in New Page, or run
`zenmd new page recipes/bean-soup.md --template recipe`.

## Fields

| Field | Type | What it does |
|---|---|---|
| `servings` | whole number | How many people it serves. |
| `prep` | duration, such as `20m` | The preparation time. |
| `cook` | duration, such as `1h30m` | The cooking time. With `prep` set too, the total is shown. |
| `difficulty` | `easy`, `medium` or `hard` | How hard it is. |
| `cuisine` | text | Where the dish is from. |
| `diet` | list | Diets it fits, such as `vegetarian`, shown as labels. |
| `tags` | list | Other labels, shown after the diets. |
| `cover` | image | A photo of the dish, from the folder or an `https` address, shown above the title. |
| `source` | text or a markdown link | Where the recipe comes from, shown at the end. |

Each part is left out when its field isn't set. A duration is written `20m`,
`20 min`, `1h30m` or `2 hours`; a number alone is minutes. The title is the
page's H1.

## Options

| Option | Type | Default | What it does |
|---|---|---|---|
| `ingredients` | text | `Ingredients` | The heading of the section shown beside the method. Upper and lower case don't matter. |
| `category-cover` | `true`/`false` | `true` | A recipe with no picture of its own shows its category's picture. See [Pictures by name](landing.md#pictures-by-name). |
| `add-to-menu` | `true`/`false` | `true` | An **Add to menu** button under the facts and labels, which puts the recipe into a menu. Needs the [menu-planner](../plugins/menu-planner.md) plugin. |

For recipes in another language, name your own heading:

```yaml
layout: recipe
layoutOptions: { ingredients: Ingrediente }
```

What comes before that section stays above the two columns, and what comes
after it goes beside it. A page without the section reads as one column.

To let the reader change the servings, put the list in an
[ingredients](../plugins/ingredients.md) block. The `recipe` page template
starts with one.

## Photos

`cover` shows the dish above the title, at the recipe's full width and cut to
twice as wide as it is high.

For a photo of a step, write an image inside the step, on its own line and
indented like the step's text:

```markdown
1. Chop the vegetables.

   ![Chopped vegetables on a board](images/bean-soup-1.jpg)

2. Add the beans, and simmer.
```

Photos of steps are all shown at one size, three wide by two high. To show one
at its own shape, use a [figure](../plugins/figure.md) with a `width`.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| Every field has the type in the table above. | warning |
| One H1. | suggestion |
| Alt text on every image. | warning |

A page that follows the `recipe` page template also needs `servings`, an
Ingredients section, and a Method section with a numbered list; each is a
warning.

## Example

````markdown
---
layout: recipe
servings: 4
prep: 15m
cook: 40m
difficulty: easy
tags: [soup]
---
# Bean soup

A thick soup for a cold day.

## Ingredients

- 500 g cooked white beans
- 2 carrots
- 1 onion

## Method

1. Chop the carrots and the onion, and soften them in a little oil.
2. Add the beans and cover with water. Simmer for 30 minutes.
````
