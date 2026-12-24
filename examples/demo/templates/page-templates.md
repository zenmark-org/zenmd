# Page templates

A **page template** is the structure of one kind of page: a how-to, a
release, a glossary term. It names the layout the page uses and the plugins
it uses, the frontmatter fields it needs, and the text a new page starts
with. It sits between a [blueprint](blueprints.md), which is made of page
templates, and the [layout](../layouts/index.md) and plugins it builds on.

Page templates are YAML files, one `<id>.yml` each, found in three places:
the open folder's `.zen/templates/`, then `templates/pages/` in Zenmark's
settings folder, then the built-in ones. The first one found wins, so a
folder's own copy changes only that folder.

**Settings › Templates** lists them all, with where each comes from, its
fields, its structure and a preview of the page it starts.
**Copy to This Folder** puts a copy in `.zen/templates/` for you to edit.

## A whole file

```yaml
id: how-to                       # the file's name without .yml
name: How-to guide               # shown in Settings and New Page
description: Steps that get the reader to one result
version: 1.0.0                   # SemVer; used to update the built-in ones
layout: docs                     # the layout a new page gets
plugins: [codeblock]             # the plugins its structure uses

fields:                          # the page's frontmatter
  title:   { required: true }
  date:    { type: date, required: true, default: "{{today}}" }
  version: { type: string }

skeleton: |                      # the text a new page starts with
  # {{title}}

  One paragraph that names the task and what the reader will have done.

  ## Steps

  1. The first step
  2. The second step

structure:                       # the shape of the page, top to bottom
  - heading: { level: 1, count: 1 }
  - paragraph: { min: 1, max-words: 60, label: Summary }
  - section:
      heading: Steps
      contains: [ { list: ordered, min-items: 2 } ]
  - section: { heading: Troubleshooting, optional: true }
```

## The keys

| Key | What it does |
|---|---|
| `id` | The template's id, as in `template: how-to`. It is the file's name, so keep them the same. |
| `name` | Its name in Settings › Templates and New Page. |
| `description` | One line under the name. |
| `version` | A version such as `1.0.0`. Zenmark uses it to update the built-in ones. |
| `layout` | The [layout](../layouts/index.md) a new page gets, written to its frontmatter when it differs from the folder's. Without it, the page uses the folder's layout. |
| `plugins` | The plugins the template's structure uses, beside its `layout`: a list of ids such as `[codeblock, quiz]`, written the same way as `requires: plugins:`. Together with the layout's own `requires`, they are what the template needs, and a blueprint that uses it needs the same. A directive or fence in the skeleton (`:::quiz`, a `mermaid` block) belongs here. Settings › Templates shows them under Plugins. |
| `fields` | The frontmatter fields a page of this kind has (see below). |
| `skeleton` | The text a new page starts with. Start it with `# {{title}}`: the H1 is the page's title. |
| `structure` | The shape of the page, top to bottom. Settings › Templates shows it as an outline. |

## `fields`

Each key is a frontmatter field.

| Option | What it does |
|---|---|
| `type` | `string` (the default), `date`, `image`, `list`, `bool` or `number`. |
| `required` | `true` when every page of this kind needs it. |
| `default` | The value a new page starts with. `{{today}}` is today's date. |

New Page writes each field that has a default into the new page's
frontmatter; the others are left for you to add. `title` becomes the page's
H1, never a `title:` field.

## The skeleton's placeholders

| Placeholder | Is replaced with |
|---|---|
| `{{title}}` | the title given in New Page |
| `{{today}}`, `{{date}}` | today's date |
| `{{folder}}` | the folder the page is made in |
| `{{version}}` | the version in the file's name, as in `v0.2.0.md` |
| a blueprint's question, such as `{{product}}` | the answer, when a blueprint writes the page |

A skeleton can hold any plugin block the page should start with, such as a
checklist or a diagram:

````markdown
## Before you start

- [ ] You have an account
- [ ] You have the latest version

```mermaid
flowchart LR
  Start --> Done
```
````

## `structure`

Each line is one part of the page, in order:

| Part | Matches | Options |
|---|---|---|
| `heading` | a heading | `level`, `text`, `count`, `optional` |
| `section` | a heading and what follows, up to the next heading of its level | `heading`, `contains`, `optional`, `repeat` |
| `paragraph` | a paragraph | `min`, `max`, `max-words`, `label` |
| `list` | a list | `ordered`, `unordered` or `task`, `min-items`, `max-items` |
| `code` | a fenced code block | `lang` |
| `table` | a table | `min-rows`, `columns` |
| `image` | an image | `alt: required` |
| `block` | a plugin block, by name | `name`, `min`, `max` |
| `any` | anything | `min`, `max` |
| `end` | the end of the page, or of a `contains` list | none |

Settings › Templates shows the structure so you can see what a page of this
kind should hold. Checking pages against it is coming in a later version.

## Which template a new page starts from

In a folder made from a blueprint, `.zenmd.yml` maps folders to page
templates:

```yaml
templates:
  "how-tos/**": how-to
  "releases/**": release-notes
```

**New Page** in `how-tos/` then starts as a how-to. A rule is for the
entries of a folder, so it does not apply to a folder's `index.md` or
`README.md`. A page can say which template it follows with `template: how-to`
in its frontmatter, or `template: false` to follow none.

## The built-in templates

| Id | For |
|---|---|
| `tutorial`, `how-to`, `reference`, `explanation` | the four kinds of documentation |
| `post` | a blog post or a note, with a date, an author and tags |
| `recipe` | one recipe: servings and times, the ingredients and the numbered steps |
| `technique`, `menu` | the other pages of the Cookbook blueprint: a basic that recipes link to, and the dishes of a meal or a week |
| `lesson` | one course step, with a checklist that unlocks the next |
| `adr` | an architecture decision: Context, Decision, Consequences |
| `meeting` | meeting notes: Goal, Attendees, Agenda, Notes, Decisions and Actions as a task list |
| `course` | a whole course in one file, read one step at a time, with a quiz and checklists (the Learning path blueprint) |
| `roadmap`, `week`, `decision`, `ideas` | the pages of the Planner blueprint: a Gantt chart with milestones, a week's goals and to-do list, one decision, and a parking lot for ideas |
| `authoring` | a short guide for the people who add courses to a learning path |
| `release-notes` | Added, Changed, Fixed |
| `readme` | a folder's home: Summary, Getting started, Contents |

## The Template picker in New Page

<kbd>⌘N</kbd> has a **Template** field. It lists the page templates of the
folder, with **None** first: the built-in ones, the folder's own, and the one a
path rule gives the name you type, which is already chosen. Choosing one sets
the page's layout and starts it from the template's required fields and
skeleton. In a folder whose rule is `release-notes`, the name is suggested as
the next release (`v0.2.0`), and the version comes from it.

## From a terminal

```sh
zenmd templates list            # every page template, where it comes from, its version
zenmd templates show how-to     # its fields, structure and skeleton
zenmd templates update how-to   # bring a built-in one to its newer version
zenmd templates --dir           # the templates folder (blueprints/, pages/)
zenmd new page guides/deploy    # a new page, from the template the folder's rule gives it
zenmd new page notes/use-pg --template adr --title "Use Postgres"
zenmd new page releases/v0.2.0  # version "0.2.0" from the name, today's date
```

`zenmd new page <path>` takes `--template <id>` (or `--template none` for a
plain page), `--title <text>` and `--set key=value` for a field. It writes the
page, prints its path and never replaces a file.

Next: [Blueprints](blueprints.md), the collections of page templates that start a folder.
