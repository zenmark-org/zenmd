# Blueprints (formerly site templates)

When you write pages in Zenmark, four things build on each other, from the top
down. Each one builds only on the one below it:

```text
Blueprint        a named collection of page structures: a folder's sections
  └ Page template  the structure of one kind of page, for one layout, with the plugins it uses
      └ Layout       how the page looks (visual rendering)
          └ Plugin     what a block does (functional)
```

- **Blueprint:** a named collection of page structures.
- **Page template:** the structure of one kind of page, for one layout, with the plugins it uses.
- **Layout:** how a page looks.
- **Plugin:** what a block does.

In prose a page template may be called a "page structure"; its name stays
**page template** (Settings › Templates, `templates:`, `zenmd templates`).
What a blueprint needs, its layouts and plugins, is worked out from the page
templates it uses: Settings › Blueprints shows it under **Made of** and
**Needs**, and `zenmd blueprint show <id>` prints the same (`--json` too).
`zenmd templates show <id>` prints a page template's Layout, Plugins and Used by.
The Settings sections run in the same order: Blueprints, Templates, Layouts,
Plugins. Spec:
[specs/engine/blueprint-hierarchy](../../specs/engine/blueprint-hierarchy/spec.md).

A blueprint is a folder that `zenmd init --blueprint` (or File › New from
Blueprint…, ⇧⌘N) copies into a new or existing folder. Spec:
[specs/core/init](../../specs/core/init/spec.md).

```sh
zenmd init --blueprint techdocs docs  # Technical documentation (Diátaxis)
zenmd init --blueprint learning course # A learning path
zenmd init --blueprint planner plans  # A planner
zenmd init --blueprint cookbook recipes # A cookbook
zenmd blueprint list                  # what is there (zenmd init --list too)
zenmd blueprint new mine --from techdocs  # start your own, in the blueprints folder
zenmd init --dir                      # where the blueprints folder is
zenmd init --update techdocs          # a newer built-in, written next to yours as techdocs.new
```

The old spellings still work: `zenmd init site --techdocs`, `--template <id>`,
`template.yml` and the assembly key `templates:`.

## Path rules skip a folder's home

A path rule such as `"releases/**": release-notes` is for the pages of a folder, not for its home. It does not
apply to the folder's `index.md`, or to the `README.md` that stands in for it: that page is a list page, so a fresh
`releases/index.md` is not asked for a version and a date. A page's own `template:` in its frontmatter still
applies to it. The engine does this (`engine/session/structure.go`), so every blueprint gets it without writing
`template: false` on its index pages. New Page in a folder still starts from the rule's template.

## Where templates live

One folder holds both kinds of template, next to `config.yml`:

```
<zen config dir>/templates/
  blueprints/   one folder per blueprint (techdocs/, learning/, planner/, your own)
  pages/        one file per page template (how-to.yml, term.yml, ..., your own)
```

Move it in the global `config.yml` (a folder's `.zenmd.yml` `templates:` is the
path rules, a different thing):

```yaml
templates:
  dir: ~/Documents/zen templates
```

`zenmd templates --dir` prints it and `zenmd init --dir` prints `blueprints/`.
The built-ins are copied there the first time they are listed, so you can edit
them. Each copy is recorded with its version and a SHA-256 fingerprint in
`.zen-templates.yml`; zen never installs one again after you delete it.

- **Updates:** `zenmd init --update <id>` (a blueprint) and `zenmd templates
  update <id>` (a page template) replace a copy you never edited in place. A copy
  you edited, or one installed before fingerprints, is left alone and the newer
  one is written beside it as `<id>.new` (`<id>.yml.new` for a page template).
  Settings › Blueprints and Settings › Templates have the same **Update** button.
- **Page templates:** `zenmd templates list` and `zenmd templates show <id>`.
  A folder's `.zen/templates/<id>.yml` wins over `templates/pages/<id>.yml`,
  which wins over the built-in one.
- **Category:** `category: <id>` groups a page template in Settings › Templates
  and `zenmd templates list`, with the ids of [LAYOUTS.md](LAYOUTS.md#category).
  An installed copy of a built-in one that names none takes the built-in's.
- **Labels:** Settings › Templates and `zenmd templates list` say where a page
  template comes from: **Built-in** (no copy, or an installed copy whose
  fingerprint still matches `.zen-templates.yml`), **Built-in · Edited**
  (`built-in, edited` on the command line: an installed copy you changed, or one
  with no recorded fingerprint), **Custom** (a file you added to
  `templates/pages/`, not in the record) and **This folder** (the open folder's
  `.zen/templates`). **Update available** and **Invalid** are added to these.
- **The old folder:** an earlier build kept blueprints in `templates/sites/`. The
  first use renames it to `templates/blueprints/` (with its record) and notes it
  under Problems. It stays where it is when `blueprints/` already exists, when
  either is a link, or when the templates folder is outside the settings folder.

## A blueprint

```
my-blueprint/
  blueprint.yml
  index.md
  guides/{{date}}-first.md
  .zenmd.yml
```

```yaml
id: my-blueprint
name: My blueprint
description: One line shown on the card
version: 1.0.0
order: 50
ask:
  title: { label: Site title, default: "{{folder}}" }
  author: { label: Author, default: "{{user}}" }
ignore: [".DS_Store"]
```

In `.md`, `.yml`, `.yaml`, `.txt` and `.css` files and in file names,
`{{title}}`, `{{author}}`, `{{date}}`, `{{folder}}` and every `ask:` key are
replaced with their values. This is plain text replacement: nothing in a
blueprint runs. Other files are copied as they are.

An `ask:` default may use `{{folder}}`, `{{date}}` and `{{key}}` of any ask
before it, for example `product: { default: "{{title}}" }`. It follows that
answer: in the dialog live until you edit the field, in `zenmd init` from the
given or defaulted value.

Creating a site never overwrites anything. If one file would clash, nothing is
written and the clashes are listed. A blueprint is limited to 2,000 files and 50 MB.

## Sections

`blueprint.yml` can list `sections:` instead of folders and files. zen builds
them:

```yaml
layout: docs                 # .zenmd.yml layout:
home:                        # index.md: links each section, in order
  title: "{{title}}"
  template: overview         # optional: the home has this page template's structure
  pages:                     # optional: extra root pages, linked from the home
    - { file: faq.md, title: "Questions and answers" }
sections:
  - id: releases
    title: Releases
    folder: releases         # releases/index.md, a landing page with cards
    template: release-notes  # path rule in .zenmd.yml: "releases/**": release-notes
    order: newest-first      # nav: { sort: newest-first } on the index
    pages:                   # starting pages, from the page template's skeleton
      - { file: v0.1.0.md, title: v0.1.0, set: { version: 0.1.0, name: First release } }
      # template: the page follows another page template than the section's (written as template: in its frontmatter);
      # files: blueprint files in the section's folder that are made only with this page (with its when:)
      - { file: api.md, title: API reference, template: api-reference, when: api, files: [openapi.yaml] }
  - id: about
    title: About
    file: about.md           # a file section: one page
templates: [release-notes]   # page templates copied into .zen/templates
files: [CONTRIBUTING.md]     # other files, copied as they are
```

- A folder's home is its `index.md` (any case), with `README.md` as the fallback when there is none; `index.md` wins when both exist. This holds for the root and for every folder. Blueprints write `index.md`.
- `index: { layout: landing, tagline: "..." }`, `{ template: overview }` or `{ layout: glossary }` change the index page.
- An index links the section's starting pages, because the sidebar is built from links. It does not when the section has an `order:` (the index then lists its folder, `nav: { children: folder }`), and it leaves out a page in a subfolder that has its own `index.md` among the pages.
- A starting page with its own `layout:` keeps it and follows no template.
- A starting page can name its own `template:` (a page template id): it is made from that template's skeleton and defaults, and `template: <id>` is written in its frontmatter, so it follows that template and not the section's path rule. The template must be in the blueprint's `templates:`. `layout:` and `template:` together are an error.
- A starting page can list `files:` (blueprint files, relative to the section's folder). They are made only when the page is (its `when:`); a listed file the blueprint does not have is an error. The techdocs blueprint uses both for its API reference: `reference/api.md` (the `api-reference` template) and `reference/openapi.yaml`, made with the `api` ask.
- A starting page can have a `body:`, its text in place of the template's skeleton (placeholders work). The template still gives the frontmatter and checks the page. The cookbook blueprint uses it for its Bean soup example.
- The `release-notes` page template is a release page: layout `release`, the fields `version` (required), `date` (required, today by default) and `name` (optional), and a skeleton of just Added, Changed and Fixed. It has no `title` and no H1: the version is the page's title (see `title:` in docs/wiki/LAYOUTS.md), and the file is named after it, `releases/v0.1.0.md`, titled v0.1.0 (the layout's `title: "v{{version}}"`). The releases index shows each release as a card with its version, date and name.
- The `recipe` page template is one recipe per page, in the `recipe` layout: an introduction, Ingredients, Method (numbered steps) and optional Tips. `title` and `servings` are required; `prep`, `cook`, `difficulty`, `cuisine`, `diet`, `tags`, `cover` and `source` are optional.
- The `technique` page template is a cooking basic that recipes link to: what it is for, Steps, and optional Common mistakes. The `menu` page template is the dishes of a meal or a week: Courses with links to recipes, and optional Ahead of time. Both use the `docs` layout and come with the Cookbook blueprint.
- The `troubleshooting` page template is one problem per page, in the `troubleshooting` layout: the H1 is the problem in the reader's words, then a paragraph on when it happens, Symptoms (a list), Cause, Solution (numbered steps), and optional Check that it's fixed and Related. Its optional fields are `error` (the exact message, shown as code under the title), `versions`, `fixed-in` and `tags`. techdocs has a Troubleshooting section (`troubleshooting/`) between Reference and Releases.
- In skeletons and titles: `{{title}}`, `{{author}}`, `{{today}}`, any `ask:` key and the `set:` fields. `{{sections}}` in a template is a link to every section.
- The built-in page templates are in `builtins/pagetemplates/`. A blueprint's own `.zen/templates/<id>.yml` wins.
- `nav.sort` is written and accepted in frontmatter, but the sidebar does not sort by it yet. Checking pages against their template comes later.

## Getting more templates

Blueprints and page templates can also come from a signed catalog, apart from the app: `zenmd catalog check`, `install`, `update`, `use-new` and `keep-mine`. See docs/wiki/CATALOG.md.
