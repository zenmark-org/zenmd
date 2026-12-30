---
nav:
---
# Plugins

Plugins add renderers to Zenmark. The built-in ones run when a page is
rendered, and their output is cleaned like everything else, so the content of a
page can never inject scripts into it.

## Text and notes

| Plugin | Does | On by default |
|---|---|---|
| [aside](aside.md) | sidebar, margin and topic beside the text | yes |
| [callout](callout.md) | notes, tips, warnings and version notes | yes |
| [quote](quote.md) | epigraph, pull quote and highlights | yes |
| [text](text.md) | key caps, abbreviations, subscript and superscript | yes |
| [todo](todo.md) | a gap still to write, listed in Problems and zenmd check | yes |

## Layout

| Plugin | Does | On by default |
|---|---|---|
| [cards](cards.md) | cards, grids, link buttons and badges | yes |
| [dropdown](dropdown.md) | a title that opens and closes its text | yes |
| [tabs](tabs.md) | tab sets whose tabs can stay in step | yes |

## Figures and data

| Plugin | Does | On by default |
|---|---|---|
| [bom](bom.md) | a parts list as a table with totals or as picture cards | no |
| [breadboard](breadboard.md) | a breadboard layout from a file, one step at a time | no |
| [diagram](diagram.md) | draws mermaid diagrams | yes |
| [figure](figure.md) | a picture with a numbered caption | yes |
| [lini](lini.md) | draws Lini figures | yes |
| [math](math.md) | TeX math: equations, inline math, links to equations | yes |
| [measure](measure.md) | a test log that works out pass or fail | no |
| [pinout](pinout.md) | a module's pins drawn from a table | no |
| [steps](steps.md) | shows a figure being built, one part at a time | no |
| [table](table.md) | a table with a numbered caption | yes |

## Code

| Plugin | Does | On by default |
|---|---|---|
| [codeblock](codeblock.md) | colours code blocks, adds Copy and Wrap buttons | yes |
| [openapi](openapi.md) | an API reference from an OpenAPI 3 file | yes |
| [sandbox](sandbox.md) | runs a code block in a container | yes, after setup |

## Links and reuse

| Plugin | Does | On by default |
|---|---|---|
| [include](include.md) | include and literalinclude: files of the folder in a page | yes |
| [specs](specs.md) | a board of the folder's specs, and checks for overlapping work | yes |
| [terms](terms.md) | glossary and links to its terms | yes |
| [xref](xref.md) | cross-references: ref, numref, doc, download, toctree | yes |

## Interactive

| Plugin | Does | On by default |
|---|---|---|
| [check](check.md) | a checklist block | yes |
| [ingredients](ingredients.md) | a recipe's ingredients, scaled to the servings you pick, and the shopping list | yes |
| [timer](timer.md) | cooking timers that keep running while you read | yes |
| [menu-planner](menu-planner.md) | pick recipes and save a menu page with its shopping list | yes |
| [quiz](quiz.md) | questions with saved answers and scores | yes |
| [rating](rating.md) | star ratings kept on this Mac | yes |

Settings has a **Plugins** section that lists them with help and snippets to
copy into a page; see [Settings](../configuration/settings.md).

Turn one off, or set its options, in frontmatter or `.zenmd.yml`:

```yaml
plugins:
  codeblock: true
  diagram: { theme: neutral }   # a mapping turns it on with options
  check: false                  # false turns it off
```

A plugin is a part of a page. The look of a whole page is a
[layout](../layouts/index.md).
