# New from Blueprint

A **blueprint** is a ready-made folder to start from: its sections, their
first pages and the rules that shape the pages you add later. Choose
**File › New from Blueprint…** (<kbd>⇧⌘N</kbd>), pick one, answer a few
questions (the title, the author) and pick an empty folder.

| Blueprint | Gives you |
|---|---|
| Technical documentation | An overview home page, Getting started, How-tos, Explanation, Reference, Troubleshooting, Releases and Glossary |
| Learning path | courses with steps, quizzes and checklists, a glossary and a guide to writing a path |
| Planner | a roadmap, weekly plans, decision records, meeting notes and an ideas list |
| Cookbook | a cover, recipes by category with picture cards and timers, techniques, a glossary, a shopping list and a menu planner |

## What a blueprint is made of

Four things build on each other, from the top down, and each builds only on
the one below it:

- A **blueprint** is a named collection of page structures: a folder's
  sections.
- A **page template** is the structure of one kind of page, for one layout,
  with the plugins it uses.
- A **layout** is how a page looks.
- A **plugin** is what a block does.

**Settings › Blueprints** shows the chain for the blueprint you pick.
**Made of** lists its home, each section with its index and its page
template, and its root pages, one row each, as `section → page template → layout`, with the
plugins after it. A page template's name opens it in **Settings › Templates**,
and a layout's name opens it in **Settings › Layouts**. **Needs** lists the
layouts and plugins the blueprint relies on, worked out from its page
templates, and says "Not in this build" for any this copy of Zenmark lacks.

**Settings › Templates** shows the other way up: each page template's layout,
its plugins, and the blueprints that use it. In a terminal,
`zenmd blueprint show techdocs` and `zenmd templates show how-to` print the
same.

## Technical documentation

A fresh folder from this blueprint looks like this:

```text
index.md                  the home page: what the product is and who it's
                          for, key features, and a link to each section
getting-started/          Installation, Your first steps
how-tos/                  one page per task
explanation/              how it works, and why
reference/                facts to look up
troubleshooting/          one problem per page: symptoms, cause, solution
glossary/
  index.md                every term A–Z, built from the term files
  example-term.md         one term per file
releases/                 one page per release, newest first
.zen/templates/           the page templates the sections use
```

Each section has a **page template**: a new page made in `how-tos/` starts
as a how-to, with its sections already in place. The folder's `.zenmd.yml`
says which template each section uses:

```yaml
templates:
  "how-tos/**": how-to
  "glossary/**": term
```

## From a terminal

```sh
zenmd init --blueprint techdocs ~/Docs/my-product
zenmd blueprint list
zenmd blueprint new my-docs --from techdocs   # your own, to edit
```

A blueprint of your own is a folder with a `blueprint.yml` in the blueprints
folder (Settings › Blueprints shows where). It lists its sections, and
Zenmark makes the folders, their first pages and the links between them.
Every key of `blueprint.yml`, and of the page templates a blueprint is made
of, is in the Templates part of this guide.
