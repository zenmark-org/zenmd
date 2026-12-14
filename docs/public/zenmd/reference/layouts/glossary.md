# glossary

The index of a glossary, A to Z. It is built from the term pages beside it, so
its file holds only its frontmatter, its H1 and an optional introduction.

## Turn it on

Write `layout: glossary` in the frontmatter of the glossary's index page,
usually `glossary/index.md`. The terms are the pages of the same folder whose
layout is [term](term.md). See [Layouts](index.md#turn-a-layout-on).

## What it shows

- The title and the number of terms.
- A bar of letters, A to Z and `#`, that stays on top while the page scrolls.
  The left and right arrow keys move along it. A letter with no term is off.
- A filter field. It matches the text of the terms, ignoring case and accents;
  Esc clears it.
- The terms in alphabetical order, grouped by letter, each with its
  abbreviation, aliases and definition.
- A **New Term…** button that starts a new term page in the folder.
- With no terms, a line that says so.

The page reports a term with no definition, two terms with the same title, an
alias that is another term's title, and a `see` entry that is not a term.

## Fields and options

None. `glossary` reads no frontmatter field, has no option and checks no
sections.

## Example

````markdown
---
layout: glossary
---
# Glossary

The words this guide uses.
````
