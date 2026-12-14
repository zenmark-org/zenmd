# course

A page shown as a step-by-step course. Each second-level heading is a step,
and one step shows at a time. A checklist in a step must be ticked before the
next step opens.

## Turn it on

Write `layout: course` in a page's frontmatter and give it an `id`. The layout
needs the [check](../plugins/check.md) plugin for the checklists. See
[Layouts](index.md#turn-a-layout-on).

## How the page is cut into steps

- The text before the first H2 is the introduction, shown above the steps.
- Each H2 and the text under it is a step. The steps are listed on the left.
- A step with a `:::check` block cannot be finished until every box in it is
  ticked. A step with none can be finished at once.
- **Next** marks the step done and opens the following one. **Skip step**
  moves on without finishing it. **Reset** clears the progress.
- A step after the first one that is neither done nor skipped is locked.
- The header says how many steps are done, such as "2 of 5 steps", and the
  page's sidebar entry shows `2/5`.
- Progress and ticked boxes are saved on this Mac.

## Options

Set it under `layout:` or `layoutOptions:`. The layout declares none, so an
unknown option is not reported.

| Option | Type | Default | What it does |
|---|---|---|---|
| `id` | text | the page's path | The name the progress is saved under. Characters other than letters, digits, `.`, `_` and `-` become `-`, and the name is cut to 64 characters. |

It reads no frontmatter field.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| `layoutOptions.id` is set. | warning |
| At least 2 steps. | warning |
| A `:::check` block in every step but the last, unless the step holds a `:::rating` block. | warning |
| Every `:::quiz` block has its own `id`. | warning |

## Example

````markdown
---
layout: course
layoutOptions: { id: getting-started }
---
# Getting started

Work through the steps in order.

## Open a folder

Choose File, then Open Folder.

:::check
- [ ] I opened a folder
- [ ] I can see its pages
:::

## Read a page

Click a page in the sidebar.
````
