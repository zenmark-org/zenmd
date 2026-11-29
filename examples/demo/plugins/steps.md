---
plugins:
  steps: {}
---

# Build steps

A `steps` block shows how something is built, one part at a time. It lists the
steps, each naming parts of a figure and a caption, and wraps the figure. You
start with the first step's parts and step forward: wires draw along their path
and other parts fade into place, and the caption says what was added.

The plugin is off by default. This page turns it on in its frontmatter:

```yaml
plugins:
  steps: {}
```

## A perfboard, step by step

Use the buttons, the slider or the arrow keys, Home and End. Space plays and
pauses. Parts that no step names (none here) stay on the screen all the time.

:::steps
- board, st*: The perfboard and its copper strips
- u1: The microcontroller
- r1, r2, c1: Two resistors and a capacitor
- d1: The LED
- w*: The wires that join them

```lini /plugins/figures/board-steps.lini
```
:::

Zoom and Expand work on the figure as on any other; the steps carry on in the
expanded view. Print shows the finished figure followed by the numbered list, so
a printed guide reads in order.

## Syntax

````markdown
:::steps
- board, st*: The perfboard and its copper strips
- u1: The microcontroller
- w*: The wires

```lini /plugins/figures/board-steps.lini
```
:::
````

- Each list item is one step: part names separated by commas, a colon, then the
  caption (inline markdown).
- A name matches a part's id exactly. `prefix*` matches every part whose id
  starts with it. Case is ignored. A part named by two steps belongs to the
  first.
- In a Lini drawing the id is the one after the `#`, as in `|sketch#u1|`; a
  mermaid diagram's elements have ids too.
- A name that matches nothing is reported once in the console.

In MyST the block is ```` ```{steps} ````, with the same body.

## Options

| Option | Meaning |
|---|---|
| `start` | The step shown first: a number, or `last` for the finished figure (default 1). |
| `play` | Plays through on its own once the block is on the screen. |
| `speed` | `slow`, `normal` (default) or `fast`: the pace of play and of each step. |

````markdown
:::steps{start=last speed=fast}
- a: The first part
- b: The second part

```lini
|box#a| "A"
|box#b| "B"
```
:::
````

Play pauses when you use a control, when the block scrolls out of view and when
the window is hidden. With Reduce motion on (Settings › Accessibility, or the
system setting) steps appear and disappear at once.
