# menu-planner

Plan a meal or a week from the recipes of the folder. `:::menu-planner` shows
the recipes as small cards, by category, with a filter. Tick the ones you want,
give each a course (or a day and a meal for a week), set the servings, and
**Save as menu page** writes a new page in `menus/` that links them, with a
shopping list. The pick is kept for the page on this Mac until you clear it.

## Names

| Name | What it draws | Written as |
|---|---|---|
| `menu-planner` | The recipe cards and the menu taking shape. | `:::menu-planner` |

## Options

| Option | Default | What it does |
|---|---|---|
| `from` | `recipes` | The folder whose recipes are listed: pages with the [recipe](../layouts/recipe.md) layout. |

## Saving

Save never replaces a page: when `menus/<name>.md` exists, it writes
`<name>-2.md`. The page follows the `menu` template, with `## Courses` and
`:::shopping-list{from=page}`. In an exported website there is no Save;
**Copy as markdown** gives the same page text to paste.

On the command line:

```sh
zenmd recipes menu --title "Sunday lunch" --servings 4 recipes/soups/lentil-soup.md=Starter recipes/mains/chili.md
```

`--week` makes a week menu, `--out` another folder, and `--dry-run` prints the
page instead of writing it.
