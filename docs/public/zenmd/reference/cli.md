# The zenmd command

Every `zenmd` command and what it does. `zenmd help` prints the same.

## Commands

| Command | What it does |
|---|---|
| `zenmd [path]` | Open a folder or markdown file in Zenmark (default: the current folder). A file outside a project folder (no `.zenmd.yml` or `.git` above it) opens alone; `--file` forces one file, `--folder` the folder. macOS app only. |
| `zenmd edit [path]` | Open a page in the editor; a new `.md` file is created on save. macOS app only. |
| `zenmd export site [folder]` | Write a static website. See [export options](export-options.md). `--lini auto\|static\|browser` says how [Lini figures](plugins/lini.md) are drawn (with the `lini` add-on, `auto` and `static` write them as SVG images). |
| `zenmd export pdf [folder] [-o file.pdf]` | Write the whole folder as one PDF. macOS app only. |
| `zenmd build [folder]` | The same as `export site`. |
| `zenmd init --blueprint <id> [folder]` | Start a folder from a blueprint. `--title`, `--author` and `--set key=value` answer its questions. |
| `zenmd init --list` | List the blueprints. `--update <id>` updates one; `--dir` prints their folder. |
| `zenmd blueprint list` | List the blueprints. |
| `zenmd blueprint new <id> [--from <id>]` | Write a new blueprint into the blueprints folder. |
| `zenmd templates list` | List the page templates, where each comes from, and its version. |
| `zenmd templates show <id>` | Print a page template's fields, structure and skeleton. |
| `zenmd templates update <id>` | Bring a built-in page template to its newer version. |
| `zenmd templates --dir` | Print the templates folder (`blueprints/`, `pages/`). |
| `zenmd check [folder]` | Check every page against its page template and its layout's structure, as Problems › Structure does. [Details below](#zenmd-check). |
| `zenmd search <text> [folder]` | Find text in every page of the folder, one line per match. [Details below](#zenmd-search). |
| `zenmd tree [folder]` | Print the sidebar's Pages tree, or with `--files` the folder as it is on disk. [Details below](#zenmd-tree). |
| `zenmd plugins [folder]` | List the plugins the folder renders with, grouped by category, with whether each is on and where it comes from. `--json` for the same as JSON. |
| `zenmd glossary add "<Term>"` | Add a term from the term template. `--folder`, `--definition`, `--open`. |
| `zenmd glossary list [folder]` | List the terms A to Z with their definitions. |
| `zenmd version` | Print the version; `--verbose` adds what the build includes, and for an add-on that has one, a status line such as the `lini` tool it will run. |
| `zenmd help` | Show the help. |

## zenmd check

```
zenmd check [folder] [--format text|json] [--severity error|warning|suggestion] [--template <id>] [--no-structure] [--no-links] [--no-spelling] [--no-lini]
```

It reads every page of the folder and checks it against:

1. the page template it follows: `template: <id>` in its frontmatter (`template: false` opts out), else the folder's `templates:` path rule in `.zenmd.yml`;
2. the `structure:` of its layout.

It also lists what the page's render notes, such as a `title:` that an H1 makes useless, and the links and images whose target is missing. Nothing is written.

| Option | What it does |
|---|---|
| `--format text` | One line per problem on stdout (the default). |
| `--format json` | One JSON document: `{ "pages": 12, "problems": [ { "page", "line", "severity", "rule", "message", "fix", "source" } ] }`. |
| `--severity <s>` | The lowest severity shown: `error`, `warning` (the default) or `suggestion`. Errors are always shown. |
| `--template <id>` | Check every page against this page template, whatever the pages and path rules say. |
| `--no-structure` | Do not compare pages with their template or layout (`check.structure: false`). |
| `--no-links` | Do not report links and images whose target is missing from the folder (`check: { links: false }` in `.zenmd.yml`). |
| `--no-spelling` | Do not check spelling and style (`check.spelling: false`). Accepted, and does nothing yet: `zenmd check` does not run Vale. |
| `--no-lini` | Do not report the `lini` tool's errors for Lini figures (`check.lini: false`). |

A flag wins over the `check:` keys of `config.yml` and `.zenmd.yml`.

The text format is fixed, so a script or a CI step can read it:

```
<page>:<line>: <severity>: <message>
```

`<page>` is the path from the folder, `<line>` the line of the page file (1 for a problem of the whole page), and `<severity>` is `error`, `warning` or `suggestion`. A page with no problem prints nothing. The summary (`Checked 12 pages: 1 error, 3 warnings, 0 suggestions`) goes to stderr, so stdout holds the problem lines only.

```
guides/install.md:1: error: Missing section 'Steps'
blog/hello.md:1: error: date is required by the post layout
```

It exits with 1 when any problem is an error, 0 otherwise, and 2 when the command line is wrong (an unknown `--template` is one). Links and images whose target is missing from the folder are warnings, one per link, on the line of the page where they are written:

```
index.md:3: warning: broken link: missing.md is not in this folder
index.md:3: warning: broken image: nope.png is not in this folder
```

Only the file is checked, not the heading after a `#`, and an external link (`https://…`) is never fetched. `--no-links` leaves these out. The same switch is a key of the folder's `.zenmd.yml`, so a build and the app's Problems panel follow it too:

```yaml
check:
  links: false
```

## zenmd search

```sh
zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]
```

It finds `<text>` in every page of the folder and prints one line per match,
`<page>:<line>:<col>: <the line>`, then a count such as `14 matches in 5 pages`.
The text is matched as it is written, never as a pattern, ignoring case and
accents (`cafe` finds `Café`):

- `--case` matches case; accents are still ignored.
- `--word` matches whole words only.
- `--hidden` also searches pages hidden from the sidebar (`nav.hidden`).
- `--json` prints the result as JSON.

At most 500 matches are printed, 50 per page; the last line says when more were
left out. Frontmatter is not searched, and pages over 1 MB are skipped. It exits
with 0 when something was found, 1 when nothing was, and 2 when the command line
is wrong. The app's search (⇧⌘F) gives the same results.

## zenmd tree

```sh
zenmd tree [folder] [--files] [--json] [--nav-folders auto|off]
```

It prints the tree the app's sidebar shows for the folder:

- Without options, the Pages tree that the links build: each page's title, then its path in parentheses, two spaces deeper per level, with the pages no link reaches under "Other pages".
- With `--files`, the folder as it is on disk: its folders (with a trailing `/`), markdown pages and images. A page the Pages tree puts under Other pages ends in `(other)`, and one it hides ends in `(hidden)`. Past 5000 entries the last line says how many more were left out.
- With `--json`, either tree as JSON. A folder group is a node with `"kind": "group"` and no page.
- With `--nav-folders auto|off`, the Pages tree with folder groups (`auto`) or without (`off`) for this run, whatever `nav.folders` says in `.zenmd.yml`. Use `off` to compare with the plain link tree. Any other value exits with 2.

The choice between the two views is the app's, per machine, so there is no `tree:` key in `.zenmd.yml`; the folder's `nav.folders` key is read as it is for the app. It exits with 1 when the folder cannot be opened and 2 when the command line is wrong.

## Options for every command

| Option | What it does |
|---|---|
| `-h`, `--help` | Show the help. |
| `-v`, `--version` | Show the version. |
| `--` | Treat the arguments after it as paths. |

## The command-line build

On Linux, `zenmd` is a command-line-only build with no app
([installation](../getting-started/installation.md#install-zenmd-on-linux)).
`zenmd version` says `(command line)` after the version. Every command works
except the three marked "macOS app only". Those print one line and exit with 1:

- opening a folder or page (`zenmd`, `zenmd <path>`, `zenmd edit`): `the Zenmark app isn't part of this build; zenmd export site <folder> makes a website`;
- `zenmd export pdf`: `export pdf needs the Zenmark app on macOS`.

`zenmd templates --dir` and `zenmd init --dir` print the folder on both builds.
On Linux the settings folder is `$XDG_CONFIG_HOME/zenmark`, or `~/.config/zenmark`
when that isn't set.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | It worked. |
| 1 | It failed: nothing usable was written, or the command needs the app. `zenmd check` also exits with 1 when a page has an error. |
| 2 | The command line is wrong: an unknown option or command. The message ends with a hint. |

> **Missing:** which commands work without the app on macOS, when only the
> `zenmd` link is installed.
