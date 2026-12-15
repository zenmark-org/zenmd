# steps

A `steps` block shows how something is built, one part at a time. It lists
steps, each naming parts of a figure and a caption, and holds the figure. The
reader starts with the first step's parts and steps forward: wires draw along
their path, other parts fade into place, and the caption says what was added.

It works with a Lini drawing (each part's Lini id is kept as `data-id`) and with
any drawn figure whose parts have ids, such as a mermaid diagram. The plugin is
off by default; turn it on with `plugins: { steps: {} }` in a page's
frontmatter or in `.zenmd.yml`.

## Names

| Name | What it draws |
|---|---|
| `steps` | A list of steps, then a figure, with controls under the figure. |

## Written as

Zenmark's container form:

````markdown
:::steps
- board, pcb, st*, sb*: The board and its copper strips
- feather: FeatherS3
- dac: PCM5102 DAC
- w*: The wires

```lini /hardware/perfboard/perfboard.lini
```
:::
````

The MyST form, with the same body:

`````markdown
````{steps}
- board: The board
- feather: FeatherS3

```lini /hardware/perfboard/perfboard.lini
```
````
`````

## The steps

- Each list item is one step: part names separated by commas, a colon, then the
  caption, which is inline markdown.
- The list ends at the first line that is not a list item. The rest of the body
  is the figure.
- A name matches a part's `data-id` (Lini) or `id` (mermaid, an inline SVG)
  exactly, or `prefix*` matches every part whose id starts with the prefix.
  Matching ignores case.
- A part named by two steps belongs to the first. A part in no step is always
  shown.
- A name that matches nothing is reported once in the browser console when the
  figure is drawn.
- A block without steps or without a figure shows its content as written, with
  a warning. More than 200 steps: the rest are dropped, with a warning.

## From an SVG file

`src` steps through an SVG file of the folder instead of a figure drawn in the
page. It is written as the figure plugin's `src` is: relative to the page, or
starting with `/` from the folder's root, and only `.svg` files. The block's
body is then only the optional list of steps; no figure follows it.

````markdown
:::steps{src=hardware/perfboard/wiring.svg}
:::
````

MyST writes it as ` ```{steps} hardware/perfboard/wiring.svg `.

- **Steps from the file.** With no list, the steps are the file's step groups
  in document order: each `<g>` with the class `step` (or a `data-step`
  attribute). Its caption is its first child `<title>`, else its `aria-label`,
  else "Step N".
- **A list still works.** With a list, its names match the ids and `data-id`s in
  the file, as for an inline figure.
- **No groups and no list:** the file shows whole, with one note in the browser
  console, and there are no controls.
- **A missing file**, a file that is not `.svg`, or a file over 5 MB shows the
  figure plugin's "Image not found" box (a file over 5 MB is simply left as an
  image).
- The block starts paused at step 1 and has the same controls, keys, slider and
  print rule. `play` stays an opt-in.
- Before the script runs (no scripts, print, a feed) the file shows as an
  ordinary image, with the numbered list when there is one. The same happens
  when the file cannot be fetched, as in a portable site opened from disk
  (`file://`).

The file is cleaned before it joins the page: scripts, `foreignObject`, frames,
`on*` attributes and links that leave the file are removed, and so are
`<style>` elements, because CSS inside an inline SVG would style the whole
page. Write the file with presentation attributes (`fill`, `stroke`); a `style`
attribute on an element is kept. An `<image>` may keep a `data:image/png`,
`jpeg`, `gif` or `webp` link. Files of up to 5 MB, 50,000 elements and 500 step
groups are loaded; beyond that the file stays an image.

## Options

| Option | Meaning |
|---|---|
| `src` | An SVG file of the folder to step through (see above). |
| `start` | The step shown first: a number (default 1), or `last` for the finished figure. |
| `play` | Plays through on its own once the block is on the screen. |
| `speed` | `slow`, `normal` (default) or `fast`: the pace of play and of each step. |
| `class` | Extra class names. |

Any other option is ignored and shown as a warning in Problems; the block still
renders.

## In the page

- Before the figure is drawn, and without scripts, the steps show as a numbered
  list.
- When the figure is drawn, the parts of later steps are hidden and the controls
  appear under it: first, back, play or pause, forward, last, the step's
  caption and a slider. The numbered list stays for screen readers.
- Left and right arrows step and Home and End jump when focus is in the
  controls or on the figure. Space plays or pauses in the controls.
- Forward, a step's lines and paths draw along their length and other parts
  fade in, one after another; a step takes about 0.8 s and never more than 2 s.
  Back, the parts fade out. Jumping shows the target step at once.
- Play steps every 2 s and stops at the last step. It pauses when you use a
  control, when the block scrolls out of view and when the window is hidden.
- With Reduce motion on (Settings, or the system setting) steps appear and
  disappear at once.
- **Portable sites.** A portable site (`--portable`, opened from disk) plays
  steps too, Lini drawings included: the `lini` tool's images are read into the
  page at the figure's place, with the figure's own style kept inside it. Such a
  figure has no zoom or Expand.
- The figure's zoom and Expand keep working, and so do the steps in the expanded
  view. A save or reload keeps the step you were on.
- Print and PDF show the finished figure followed by the numbered list.
