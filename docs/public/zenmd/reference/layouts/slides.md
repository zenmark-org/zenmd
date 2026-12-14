# slides

A page shown as slides, one at a time, fitted to the pane.

## Turn it on

Write `layout: slides` in a page's frontmatter. See
[Layouts](index.md#turn-a-layout-on).

## How the page is cut into slides

- A line with three dashes (`---`) starts a new slide.
- A page with no such line starts a new slide at each H1 and H2.
- A paragraph that starts with `Note:` is a speaker note. It is not shown on
  the slide.
- The address `#slide-3` opens the third slide.

## Keys

| Key | Does |
|---|---|
| Right arrow, Space, Page Down | Next slide. |
| Left arrow, Page Up | Previous slide. |
| Home, End | First and last slide. |
| `O` | Show or hide all slides. |
| `F` | Show the deck full page. Esc leaves it. |
| `P` | Print. |
| Esc | Close all slides, or leave full page. |

The arrow keys and Space are left alone while the focus is in the sidebar, a
menu, a button or a text field.

## Options

Set them under `layout:` or `layoutOptions:`. The layout declares none, so an
unknown option is not reported.

| Option | Type | Default | What it does |
|---|---|---|---|
| `ratio` | `width:height` or `width/height` | `16:9` | The shape of a slide, such as `"4:3"`. Anything else gives `16:9`. |
| `transition` | `fade` | none | Fade between slides. Any other value does nothing. |

It reads no frontmatter field.

## What `zenmd check` expects

| Rule | Severity |
|---|---|
| At least 2 slides. | suggestion |
| A heading on every slide. | suggestion |
| At most 6 bullets on a slide. | suggestion |

## Example

````markdown
---
layout: slides
layoutOptions: { ratio: "4:3", transition: fade }
---
# First slide

A short opening.

Note: Welcome everyone.

---

## Second slide

- One point
- Another point
````
