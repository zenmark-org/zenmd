# Configuration

The keys of `.zenmd.yml`, a folder's settings file. The same keys work in the
global `config.yml` in Zenmark's settings folder; a folder's file wins over
it, and a page's frontmatter wins over both.

## Folder keys

| Name | Type | Default | What it does |
|---|---|---|---|
| `version` | number | `1` | The file format version. |
| `logo` | path | none | An image in the folder, shown beside its title in the sidebar (`.svg`, `.png`, `.jpg`, `.gif`, `.webp`). |
| `layout` | layout id | `article` | The default layout of every page. |
| `layouts` | map | none | Path rules: which layout the pages that match use, such as `"blog/**": post`. Tried in file order, the first match wins; a page's own `layout:` wins over them, and they win over `layout`. See [Layouts](layouts/index.md#turn-a-layout-on). |
| `plugins.<id>` | `true`, `false` or options | on | Turns a plugin on or off, or sets its options. |
| `check.spelling` | `true`/`false` | `true` | Spelling and style alerts from Vale (a build with the Vale add-on). `plugins.lint: false` is the old way to say the same; `check.spelling` wins when both are given. |
| `check.structure` | `true`/`false` | `true` | The sections a page's template or layout needs. |
| `check.links` | `true`/`false` | `true` | Links and images whose target is missing from the folder. |
| `check.lini` | `true`/`false` | `true` | The errors and warnings of the `lini` tool for Lini figures (a build with the Lini add-on). |
| `nav.folders` | `auto` or `off` | `auto` | Groups the pages one page links to by their subfolder in the sidebar (see [How the sidebar is built](../explanation/the-sidebar.md#how-the-sidebar-is-built)). `off` gives the plain link tree. The folder's `.zenmd.yml` wins over the global `config.yml`; `zenmd tree --nav-folders` overrides it for one run. Any other value is a warning and counts as `auto`. |
| `releases.changelog` | path | `CHANGELOG.md` | The Keep a Changelog file `zenmd release import` reads, relative to the folder. |
| `releases.folder` | path | `releases` | The folder `zenmd release import` writes release pages into. It must be inside the folder. |
| `mcp.add` | `true`/`false` | `false` | Lets `zenmd mcp` add new pages, as `--allow-add` does. Only a folder's `.zenmd.yml` can set it. See [Add pages from an agent](../how-tos/add-pages-from-an-agent.md). |
| `import.keep-original` | `true`/`false` | `false` | Whether New from Photo or File… starts with **Keep the original** on: the prepared photo is saved in `assets/originals/` and linked from `source`. Zenmark writes it to the folder's `.zenmd.yml` when you change the checkbox. See [Import a recipe](../how-tos/import-a-recipe.md). |
| `spelling.languages` | list of language ids | `[en]` | The languages pages are spell checked in, such as `[en, ro]`. A word is right when any of them knows it. The folder's list replaces the global `config.yml` list, and a page's `lang` replaces both. An empty list turns spelling off. A folder with its own `.vale.ini` ignores it. Install languages and change the list with `zenmd spelling`. See [Check spelling in your language](../how-tos/check-spelling-in-your-language.md). |
| `dictionary` | list of words | none | Words the spelling check accepts, such as `[Zenmark, kubectl]`. The folder's list and the global `config.yml` list are added together. A word has no white space and is at most 100 characters. A lower-case word also covers its capitalised form; a word with a capital covers only that spelling. `zenmd dictionary add` and `remove` edit it and keep the file's comments, and so does the selection menu. See [Act on selected text](../how-tos/act-on-selected-text.md). |
| `markdown.dialects` | list | `[]` | Dialects read besides CommonMark and GFM: `myst`, and `comment` (plugin blocks written as HTML comments). |
| `templates` | map | none | Path rules: which page template new pages in a folder start from, such as `"how-tos/**": how-to`. |
| `export` | map | see [export options](export-options.md) | Website and PDF export settings. |
| `export.pdf.page-size` | `auto`, `a4`, `a5`, `letter`, `legal` | `auto` | The PDF's paper; `auto` is the system's default paper. Same as `zenmd export pdf --page-size`. |
| `export.pdf.margins` | 1 to 4 lengths (`mm`, `cm`, `in`, `pt`) | `0.5in` | The PDF's margins, in CSS order. Same as `--margins`. |
| `export.pdf.header` | text | none | One line at the top of each page but the cover, with `{title}`, `{folder}`, `{page}`, `{pages}`, `{date}`. Same as `--header`. |
| `export.pdf.footer` | text | none | The same at the bottom of each page. Same as `--footer`. |
| `agents.default` | agent id | the first by id | The agent the selection menu uses. It must be one of `agents.commands`. Global `config.yml` only: a folder's `.zenmd.yml` cannot set agents. |
| `agents.commands.<id>` | map | none | An agent for Explain, Fix… and Ask… and for the box in the Agent panel. It has exactly one of `preset: claude` (Claude Code with its tools off), `run: [program, arg…]` (a program, started directly, never through a shell, with `env: [NAME, …]` for the environment variables it may see) or `endpoint:` (a model server on this Mac, below). The id has letters, digits, `.`, `_` or `-` and at most 40 characters. Global `config.yml` only. Zenmark asks before the first use of a command. See [Ask an agent about selected text](../how-tos/ask-an-agent.md). |
| `agents.commands.<id>.endpoint` | text | none | The address of a server on this Mac that speaks the OpenAI chat API (`mlx_lm.server`, Ollama, LM Studio, `llama-server`): `http://` with the host `localhost`, `127.0.0.1` or `[::1]`, a port, and no path other than an optional `/v1`; no user, query or fragment. Any other address is ignored with a warning that names the rule. Zenmark connects to a loopback address only, with no proxy and no redirects, and sends no `Authorization` header. `env` does not go with it. For example `endpoint: http://127.0.0.1:8080` for `mlx_lm.server`, or `endpoint: http://localhost:11434` for Ollama. |
| `agents.commands.<id>.model` | text | the server's own | With `endpoint`: the model to ask for, sent as written (for Ollama, a model you have pulled, such as `llama3.2`; for `mlx_lm.server`, the model it was started with). Leave it out to use the model the server was started with. The permission to use the agent covers the id, the address and the model. |
| `agents.commands.<id>.max_tokens` | integer | 8192 | With `endpoint`: the most tokens the model is asked to write, thinking included, sent as `max_tokens`. A whole number from 256 to 131072; another value is ignored with a warning. Without it Zenmark asks for 8192, because a server that is not told caps the answer itself (`mlx_lm.server`: 512), and a reasoning model such as Qwen3 can spend all of that thinking. Does not go with `preset` or `run`. |
| `limits.files` | number | `2000` | Markdown files a folder may have, up to 100000. Global `config.yml` only. |
| `limits.entries` | number | `50000` | Files and folders scanned, up to 5000000. Global `config.yml` only. |
| `limits.openTimeout` | seconds | `30` | How long opening a folder may take, up to 600. Global `config.yml` only. |

A check that is off is not computed and not shown: no Problems rows, no squiggles in the editor, no lines in `zenmd check` or in the warnings of `zenmd export site`. Settings › Checks writes these keys for all folders (`config.yml`) or for one folder (`.zenmd.yml`), keeping the file's comments. A key for an add-on the build lacks is accepted and does nothing, so one `.zenmd.yml` works in every build.

## Page frontmatter

| Name | Type | What it does |
|---|---|---|
| `title` | text | The title, only for a page with no H1, such as slides. Otherwise the H1 is the title. |
| `slug` | words and `/` | A stable address for links: `slug: guides/install`. |
| `layout` | layout id | This page's layout. `layout: { name: docs, toc: false }` gives its options too. |
| `layoutOptions` | map | The layout's options, such as `{ toc: false }`. A key here wins over the same key under `layout:`. |
| `nav.title` | text | The page's name in the sidebar. |
| `nav.order` | number | Its place among its siblings. |
| `nav.parent` | path or slug | The page it sits under, in the place of that page's link to it (before `nav.order`). |
| `nav.hidden` | `true`/`false` | Leave it out of the sidebar. |
| `nav.children` | `folder` | List every page of the folder under this index. |
| `nav.sort` | `title` or `newest-first` | How those children are sorted. |
| `lang` | language id | The language the page is in. It is spell checked in that language and your word lists only; `ro-RO` means `ro`. Exported websites use it too. |
| `draft` | `true`/`false` | Leave it out of exports unless `--drafts` is given. |
| `template` | id or `false` | The page template it follows, or none. |
| `plugins.<id>` | `true`/`false`/options | A plugin for this page only. |

## Example

```yaml
version: 1
layout: docs
plugins:
  codeblock: true
  diagram: { theme: neutral }
markdown:
  dialects: [myst]
templates:
  "how-tos/**": how-to
export:
  out: exports/html
  theme: { scheme: light }
  lini: static   # auto (the default), static or browser: how Lini figures are drawn
```

## Plugin options

A plugin's own options go under its id in `plugins:`, in a page's frontmatter,
in `.zenmd.yml` or in the global `config.yml`:

```yaml
plugins:
  codeblock: { lineNumbers: true }
```

An option that the plugin does not have, or whose value has the wrong type, is
reported on the page and the default stays. Only four built-in plugins have
options of their own:

| Plugin | Option | Type | Default | What it does | Set in |
|---|---|---|---|---|---|
| [`codeblock`](plugins/codeblock.md) | `style` | text | `zen` | The highlight style. Only `zen` is shipped. | any |
| [`codeblock`](plugins/codeblock.md) | `lineNumbers` | `true`/`false` | `false` | A line-number gutter on code blocks. | any |
| [`codeblock`](plugins/codeblock.md) | `wrap` | `true`/`false` | `false` | Wrap long lines at first. The Wrap button changes it for one block. | any |
| [`diagram`](plugins/diagram.md) | `theme` | `neutral`, `dark` or `default` | `neutral` | The Mermaid theme. Any other text draws `neutral`. | any |
| [`sandbox`](plugins/sandbox.md) | `images` | map of keys to image references | none | The image keys a block may name. | global `config.yml` only |
| [`sandbox`](plugins/sandbox.md) | `timeout` | whole number | `30` | Seconds a run may take, 1 to 600. A value outside that gives `30`. | global `config.yml` only |
| [`sandbox`](plugins/sandbox.md) | `network` | `true`/`false` | `false` | Give the container network access. | global `config.yml` only |
| [`sandbox`](plugins/sandbox.md) | `memory` | text | `512M` | The memory limit: digits and an optional `K`, `M` or `G`, such as `1G`. Anything else gives `512M`. | global `config.yml` only |
| [`sandbox`](plugins/sandbox.md) | `cpus` | whole number | `1` | CPUs for the container, 1 to 8. A value outside that gives `1`. | global `config.yml` only |
| [`specs`](plugins/specs.md) | `root` | folder path | `specs` | The folder whose `<root>/**/spec.md` pages are the specs. A path with `*`, `?`, `[`, `{` or `..` gives `specs`. A `:::spec-board` block's own `root` attribute wins. | any |

An option marked "global `config.yml` only" is ignored, with a warning, in a
folder's `.zenmd.yml` or a page's frontmatter. An exported site does not use
it: the export notes it once and leaves it out.

These plugins take no options of their own, besides being on or off with
`plugins.<id>: true` or `false`: `aside`, `callout`, `cards`, `check`,
`dropdown`, `figure`, `include`, `lini`, `math`, `openapi`, `quiz`, `quote`,
`rating`, `steps` (off by default), `table`, `tabs`, `terms`, `text`, `todo`
and `xref`. What a block of these takes, such as `max` for `rating`, is in the
plugin's page.
