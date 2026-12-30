# Built-in plugins and layouts

What every build of zenmd includes. `zenmd version --verbose` lists what a
given build has.

## Plugins

Each plugin has a page with its names, options and an example; the list is in
[Plugins](plugins/index.md).

### Text and notes

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`aside`](plugins/aside.md) | Text set beside the page: sidebars, margin notes and topics. | `:::sidebar` | `sidebar`, `margin`, `topic` |
| [`callout`](plugins/callout.md) | Notes, tips, warnings and version notes, which can fold. | `:::note` | `note`, `tip`, `hint`, `important`, `seealso`, `warning`, `caution`, `attention`, `danger`, `error`, `admonition`, `versionadded`, `versionchanged`, `deprecated` |
| [`quote`](plugins/quote.md) | Epigraphs, pull quotes and highlights. | `:::epigraph` | `epigraph`, `pull-quote`, `highlights` |
| [`text`](plugins/text.md) | Small marks in a line: keys, abbreviations, subscripts and superscripts. | `:kbd[Ctrl+C]` | roles `{kbd}`, `{abbr}`, `{sub}`, `{sup}` |
| [`todo`](plugins/todo.md) | A marked gap still to write; Problems and `zenmd check` list every todo, and exports leave them out unless drafts are on. | `:::todo` | `todo` |

### Layout

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`cards`](plugins/cards.md) | Cards, grids of cards, link buttons and badges. | `:::card` | `card`, `grid`, `grid-item`, `grid-item-card`, `button-link`, `button-ref`, roles `{bdg-…}` |
| [`dropdown`](plugins/dropdown.md) | A section that folds. | `:::dropdown` | `dropdown` |
| [`tabs`](plugins/tabs.md) | Tabs, one panel for each item. | `:::tab-set` | `tab-set`, `tab-item` |

### Figures and data

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`bom`](plugins/bom.md) | A parts list from a file, as a table with totals or as picture cards. Off by default. | a `:::bom` block | `bom` |
| [`breadboard`](plugins/breadboard.md) | Draws a breadboard layout from a file, one step at a time. Off by default. | a `:::breadboard` block | `breadboard` |
| [`diagram`](plugins/diagram.md) | Draws Mermaid diagrams. | a `mermaid` fence | `mermaid` |
| [`figure`](plugins/figure.md) | A picture with a numbered caption, or the picture alone. | `:::figure` | `figure`, `image` |
| [`lini`](plugins/lini.md) | Draws Lini figures. | a `lini` fence | `lini` |
| [`math`](plugins/math.md) | Display and inline equations, drawn with KaTeX. | `:::math`, `$$` | `math`, roles `{math}`, `{eq}` |
| [`measure`](plugins/measure.md) | A test log that works out pass or fail from the expected and measured values. Off by default. | a `:::measure` block | `measure` |
| [`pinout`](plugins/pinout.md) | A module's pins drawn from a table. Off by default. | a `:::pinout` block | `pinout` |
| [`steps`](plugins/steps.md) | Shows a figure being built, one part at a time. Off by default. | a `:::steps` container | `steps` |
| [`table`](plugins/table.md) | A table with a numbered caption, from markdown, a list or CSV. | `:::table` | `table`, `list-table`, `csv-table` |

### Code

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`codeblock`](plugins/codeblock.md) | Colours fenced code, with optional line numbers and wrapping. | a fence with a language, such as `go` | `code-block`, `code` |
| [`openapi`](plugins/openapi.md) | An API reference from an OpenAPI 3 file. | `:::openapi` | `openapi` |
| [`sandbox`](plugins/sandbox.md) | Code you can run, in a container. | `:::sandbox` | `sandbox` |

### Links and reuse

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`include`](plugins/include.md) | Another file of the folder, as markdown or as code. | `:::include` | `include`, `literalinclude` |
| [`specs`](plugins/specs.md) | A board of the folder's specs, and checks for overlapping work. | `:::spec-board` | — |
| [`terms`](plugins/terms.md) | A glossary and links to its terms. | `:::glossary` | `glossary`, role `{term}` |
| [`xref`](plugins/xref.md) | Links to labels, figures, pages and files, and a list of pages. | `:ref[…]` | roles `{ref}`, `{numref}`, `{doc}`, `{download}`, directive `toctree` |

### Interactive

| Plugin | What it does | Written as | MyST names |
|---|---|---|---|
| [`check`](plugins/check.md) | Checklists that remember what you ticked. | `- [ ] item` in `:::check` | `check` |
| [`ingredients`](plugins/ingredients.md) | A recipe's ingredients, scaled to the servings you pick, and the shopping list. | `:::ingredients`, `:::shopping-list` | `ingredients` |
| [`timer`](plugins/timer.md) | Cooking timers that keep running while you read. | `:timer[20 min]` | `timer` |
| [`menu-planner`](plugins/menu-planner.md) | Pick recipes and save a menu page with its shopping list. | `:::menu-planner` | `menu-planner` |
| [`quiz`](plugins/quiz.md) | Questions with answers and feedback. | `:::quiz` | `quiz` |
| [`rating`](plugins/rating.md) | One to five stars (or up to ten), kept on this Mac. | `:::rating` | `rating` |

## Layouts

Each layout has a page with how to turn it on, its fields and options and the
sections it expects; the list is in [Layouts](layouts/index.md).

### General pages

| Layout | For |
|---|---|
| [`article`](layouts/article.md) | The reading view, the default. |
| [`cover`](layouts/cover.md) | A book's first page: the cover picture, title, author and the table of contents. |
| [`landing`](layouts/landing.md) | A folder's home, with cards for its pages. |
| [`manual`](layouts/manual.md) | An owner's manual as a booklet: a cover, contents and a numbered section per page. |
| [`part`](layouts/part.md) | One component: its picture, facts, pins and how to test it. |
| [`post`](layouts/post.md) | Blog posts, with a cover, date, author and tags. |
| [`project`](layouts/project.md) | A hardware project's home: status, next step and the way through as cards. |
| [`recipe`](layouts/recipe.md) | Recipes, with servings and times, and the ingredients beside the method. |
| [`technique`](layouts/technique.md) | Cooking techniques: time and equipment, large numbered steps, and the common mistakes set apart. |
| [`wide`](layouts/wide.md) | The whole pane, for wide tables and diagrams. |

### Technical documentation

| Layout | For |
|---|---|
| [`docs`](layouts/docs.md) | Documentation, with a contents rail and previous and next links. |
| [`troubleshooting`](layouts/troubleshooting.md) | One problem and its fix, with the error message under the title. |

### Reference and glossary

| Layout | For |
|---|---|
| [`glossary`](layouts/glossary.md) | A glossary index, A to Z, built from the term pages. |
| [`term`](layouts/term.md) | One glossary term. |

### Specs and releases

| Layout | For |
|---|---|
| [`release`](layouts/release.md) | One release; its title is its version. |
| [`spec`](layouts/spec.md) | One spec, with its status, wave and dependencies in a header. Comes with the `specs` plugin. |

### Presentations and courses

| Layout | For |
|---|---|
| [`course`](layouts/course.md) | Steps with progress, for a course. |
| [`handout`](layouts/handout.md) | A one-pager on a paper sheet. |
| [`slides`](layouts/slides.md) | A page shown as slides. |

## Dialects

| Dialect | What it adds |
|---|---|
| CommonMark and GFM | Always on: tables, task lists, strikethrough, autolinks. A `[x]` or `[ ]` is drawn as a check in a task list, at the start of a table cell and standing alone in text; in code, links and words it stays as written. |
| `myst` | MyST directives and roles, when a folder turns it on. |
