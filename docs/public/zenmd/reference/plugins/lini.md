# lini

Draws [Lini](https://lini.rs/) figures from a `lini` block: a flow, a tree or
mindmap, a sequence, a chart, a floor plan or a circuit, written as text. A
figure follows the light or dark theme. A wrong figure keeps its source
visible, with the compiler's message under it. On by default; the compiler
(about 2 MB) loads only on a page that has a `lini` block. Turn it off with
`plugins: { lini: false }` in `.zenmd.yml` or a page's frontmatter, or in
Settings › Plugins.

## Names

| Name | Written as |
|---|---|
| `lini` | a fence: ```` ```lini ````, or a container: `:::lini` |

## Options

The plugin has no options. A block takes one attribute:

| Attribute | What it does |
|---|---|
| `file` | Draws a figure from a file of the folder instead of the block's text: ```` ```lini {file=figures/a.lini} ````, ```` ```lini figures/a.lini ```` or a `:file:` line. A path that starts with `/` is from the folder's root; any other is from the page's folder. |

An attribute the plugin does not know gives a warning for the page.

## Example

````markdown
```lini
{ direction: row; gap: 40; }
|box#open| "Open folder"
|box#read| "Read a page"
|box#share| "Share it"
open -> read "pick"
read -> share "export"
```
````

More figures are in the demo, and the language is described in
[Lini's own docs](https://lini.rs/docs/).

## Good to know

- The figure is drawn in the page by a compiler that ships with Zenmark (the
  `lini-wasm` package, MIT). A page without scripts shows the source as a code
  block.
- A **portable** site (`zenmd export site --portable`, opened from `file://`)
  cannot load the compiler, because browsers refuse to fetch WebAssembly from
  a file. With `--lini browser` it counts as `auto` there: the `lini` tool draws
  the figures at build time (see Static figures), and the build warns once. Without
  the add-on or the tool the figures stay as source and the build warns once:
  "Lini figures in a portable site need the lini tool". Serve the site to draw
  in the browser.
- A figure's source stays available to screen readers, and the figure is an
  image with a label.
- A figure of more than 200 KB of source is not drawn.

## Static figures

With the `lini` add-on (a build made with `ADDONS=lini`) and the `lini`
command-line tool installed (`cargo install lini`, a 1.x version), `zenmd
export site` draws each figure itself and writes it as an SVG image:

- it works in portable sites, with scripts off, in feeds and in print, and the
  site carries no compiler;
- the image follows the reader's light or dark mode, or the site's, when the
  site is exported with `--scheme light` or `--scheme dark`;
- a click opens it in the image zoom, as any image does;
- the tool is found at `$ZEN_LINI`, then a helper bundled in the app, then on
  `PATH`.

`--lini auto|static|browser` (config key `export.lini`, and Settings › Export ›
Website, where the choice is shown only in a build with the add-on) chooses:
`auto`, the default, makes images when the tool is there and draws in the
reader's browser when it is not, with no warning; `static` makes images and
fails the export, after printing the warnings, when the tool is missing (`the
lini tool was not found`) or a figure does not compile; `browser` always draws
in the reader's browser. A figure the tool cannot compile keeps its source in
`auto`, and the export prints Lini's message.

A site whose figures are all images loads no Lini script and does not carry the
compiler. A page with one figure left to the browser loads it, and the images on
that page stay as they are. Print and PDF use images only with `static`.

With the add-on, `zenmd check` and Problems also list Lini's errors and
warnings with their line numbers in the figure, for example `plugin "lini":
11:18: expected '{' (P001)`. Settings › Add-ons shows which tool will run, such
as `lini 1.1.1 at /usr/local/bin/lini`, and `zenmd version --verbose` shows the
same. The App Store build never includes the add-on. The app itself keeps
drawing in the browser, with zoom and pan.
