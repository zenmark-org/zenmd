# Site themes

An exported website looks like Zenmark: black and white, with the app's fonts.
`export.theme` gives it a look of its own: a built-in theme, your colours and
fonts, a logo, a favicon, a footer and a stylesheet of your own. Only the
export changes; Zenmark itself stays black and white. A folder without
`export.theme` exports exactly as before.

Set it in the folder's `.zenmd.yml` (or `config.yml` for every folder), or in
Settings › Export › Website › Theme, whose Save as folder defaults writes the
same keys. `zenmd export site --theme <name>` picks the theme for one run.

```yaml
export:
  theme:
    name: docs               # default, paper, docs, mono, or a folder theme
    scheme: auto             # auto (the reader's system), light or dark
    switch: true             # a light/dark switch in the top bar (scheme auto only)
    tokens:                  # light, and dark too unless dark: is given
      accent: "#0b5fff"
      font-body: "Georgia, serif"
    dark:
      accent: "#7aa7ff"
    css: [theme/site.css]    # your stylesheets, loaded last
    logo: images/logo.svg    # beside the site's title in the sidebar, and on the PDF's cover
    favicon: images/icon.png # .png, .svg or .ico
    social: images/card.png  # og:image for link previews
    footer: "© 2026 Ada Lovelace · [Source](https://example.com)"
```

## Tokens

Only these tokens can be set. Each one is the CSS custom property of the same
name (`accent` is `--accent`). A value that is not valid is a warning of the
export, and the theme's or the app's value is kept.

| Token | Kind | What it colours or sets |
|---|---|---|
| `bg`, `bg-subtle` | colour | the page and quiet backgrounds |
| `fg`, `fg-muted` | colour | the text and secondary text |
| `rule` | colour | lines and borders |
| `accent` | colour | links, the current page in the sidebar and primary buttons; the text colour unless set |
| `focus` | colour | the focus ring |
| `btn-bg`, `btn-bg-hover`, `btn-primary-bg`, `btn-primary-fg` | colour | buttons; `btn-primary-bg` follows `accent` unless set |
| `font-body`, `font-ui`, `font-mono` | font list | the reading text, the interface and code |
| `radius` | length | rounded corners: `0`, or px, rem or em |
| `measure` | length | the reading width: ch, rem, em or px |

A colour is a hex colour, a CSS colour name, or a colour function such as
`rgb()`, `hsl()`, `oklch()` or `color-mix()`. A font list is font names,
quoted or not, separated by commas.

## Built-in themes

| Theme | Look |
|---|---|
| `default` | the app's own look |
| `paper` | a warm off-white page and a serif interface |
| `docs` | a blue accent, sans-serif throughout and a wider measure |
| `mono` | a monospace interface |

## Folder themes

A folder theme is a folder `.zen/themes/<name>/` with a `theme.yml`:

```yaml
description: Our brand
tokens:
  accent: "#c00000"
  font-ui: "Brand Sans, sans-serif"
dark:
  accent: "#ff6b6b"
css: [brand.css]
```

Every file of the folder (stylesheets, fonts, images) is copied into the site
under `_zen/theme/`, so a stylesheet can load its fonts with `url(fonts/…)`.
A folder theme is trusted like a folder layout: allow it in Settings › Export ›
Website first. Until then, or after its files change, an export uses `default`
and says why. A stylesheet that loads files from the web is warned about: the
site's security policy blocks them, so copy them into the theme.

## The order of the stylesheets

1. `_zen/zen.css`, then the styles of the plugins and layouts a page uses.
2. The theme's stylesheets, from `css:` of its `theme.yml`.
3. `_zen/theme.css`, the tokens written as custom properties.
4. Your own `css:` from `export.theme`, so your stylesheet always wins.

## Paths, the footer and the PDF

- **Paths:** `logo`, `favicon`, `social` and `css` are paths inside the folder:
  no `..`, no absolute path and no symlink out of it.
- **Footer:** one line of markdown at the bottom of every page. Links and
  emphasis work; HTML is shown as text.
- **PDF:** the PDF and `print.html` use the theme's fonts and its accent for
  headings and links, always on white paper, and show the logo on the cover.
  They do not load `css:`.
