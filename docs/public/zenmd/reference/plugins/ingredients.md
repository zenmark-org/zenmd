# ingredients

A list of ingredients that scales: pick the servings, and the amounts follow.
The choice is kept on this Mac for each page, and in the reader's browser in an
exported website. On by default.

## Names

| Name | What it draws | Written as |
|---|---|---|
| `ingredients` | The list, with the servings above it. | `:::ingredients`, or ```` ```{ingredients} ```` in MyST |

## Options

| Option | Default | What it does |
|---|---|---|
| `servings` | the page's `servings:` | How many the recipe serves as written, 1 to 999. |

A [recipe](../layouts/recipe.md) page already has `servings:` in its
frontmatter, so the block needs no option there. With neither, the list shows
without the control, and the page reports it.

## What scales

The amount a line starts with:

| Written | At twice the servings |
|---|---|
| `200 g flour` | 400 g flour |
| `1,5 l water` | 3 l water |
| `1 1/2 cups milk`, `1½ cups milk` | 3 cups milk |
| `2-3 carrots`, `2 to 3 carrots` | 4–6 carrots |
| `200 g (7 oz) flour` | 400 g (14 oz) flour |
| `2 tins (400 g each)` | 4 tins (400 g each) |

A line without an amount, such as `a pinch of salt`, stays as written, and so
does an amount later in a line. The amounts in the method don't scale either,
so refer to an ingredient there by its name.

Metric amounts are written as decimals. Pieces, spoons and cups are rounded to
the nearest common fraction, such as ⅓ or ¾, and to a half from 10 up. The
words don't change, so `1 egg` becomes 2 egg.

`1.500 g` is 1.5 g in one country and 1500 g in another. An amount like that
doesn't scale, and the page reports it. Write `1500 g` or `1.5 g`.

## Print

A printed page shows the amounts and the servings as set, without the buttons.

## Example

````markdown
:::ingredients{servings=4}
### Dough

- 500 g flour
- 300 ml water

### Topping

- 2 tomatoes
- a handful of basil
:::
````
