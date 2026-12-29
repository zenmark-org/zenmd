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
| `add-to-menu` | The **Add to menu** button of a recipe page. | `:::add-to-menu` |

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

## Add to menu

Every page with the [recipe](../layouts/recipe.md) layout has an **Add to menu**
button under its facts and labels (the layout option `add-to-menu: false` takes
it away). It opens a box:

- **Menu:** the menus of the folder, the last changed first, and **New menu…**.
  A menu is a page under `menus/` that follows the `menu` page template: its
  frontmatter says `template: menu`, or the folder's `templates:` rule does
  (`"menus/**": menu`, as in the cookbook). A menu without a `## Courses`
  section cannot be chosen.
- **Course**, which starts from the recipe's folder, or **Day** and **Meal**
  for a week menu.
- **New menu…** asks for a title and Meal or Week, and writes the page as Save
  does above. Without the `menu` template rule for `menus/`, the new page is
  not offered again.

**Add** puts one line at the end of the menu's `## Courses` list (under the
day, for a week). Nothing else on the page changes. A recipe the menu already
links is not added again. An exported website has no button.

On the command line:

```sh
zenmd recipes menu add menus/sunday-lunch.md recipes/soups/lentil-soup.md recipes/mains/chili.md=Side
zenmd recipes menu add menus/this-week.md --day friday recipes/mains/chili.md=Dinner
```

`--dry-run` prints the new page and writes nothing.
