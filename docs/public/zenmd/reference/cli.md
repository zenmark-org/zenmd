# The zenmd command

Every `zenmd` command and what it does. `zenmd help` prints the same, and `zenmd help --markdown` prints the tables below.

<!-- generated: zenmd help --markdown -->
## Commands

| Command | What it does |
|---|---|
| `zenmd [path]` | Open a folder or markdown file in Zenmark (default: the current folder); a file outside a project folder (no .zenmd.yml or .git above it) opens alone; macOS app only. |
| `zenmd edit [path]` | Open a page in the editor; a new .md file is created on save; macOS app only. |
| `zenmd export site [folder]` | Write a static website (zenmd export options lists its options). |
| `zenmd export pdf [folder] [-o file.pdf]` | Write the whole folder as one PDF file; macOS app only. |
| `zenmd export options [--markdown]` | List the export options with their config keys and defaults; --markdown prints them as markdown tables. |
| `zenmd build [folder]` | Same as export site. |
| `zenmd init --blueprint <id> [folder]` | Start a folder from a blueprint (zenmd init site --techdocs works too). |
| `zenmd init --list` | List the blueprints; --update <id> updates one; --dir prints their folder. |
| `zenmd blueprint list` | List the blueprints. |
| `zenmd blueprint new <id> [--from <id>]` | Write a new blueprint into the blueprints folder. |
| `zenmd templates list` | List the page templates, where each comes from, and its version. |
| `zenmd templates show <id>` | Print a page template's fields, structure and skeleton. |
| `zenmd templates update <id>` | Bring a built-in page template to its newer version (zenmd init --update <id> does it for a blueprint). |
| `zenmd templates --dir` | Print the templates folder (blueprints/, pages/). |
| `zenmd check [folder] [--no-structure] [--no-links] [--no-spelling] [--no-lini]` | Check every page against its page template and its layout's structure, and that its links and images lead to files of the folder; one line per problem, <page>:<line>: <severity>: <message>; exits 1 on errors. |
| `zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]` | Find text in every page of the folder, one line per match, <page>:<line>:<col>: <line>; exits 1 when nothing is found. |
| `zenmd tree [folder] [--files] [--json] [--nav-folders auto\|off]` | Print the Pages tree (titles, paths in parentheses), or with --files the folder as it is on disk, with (other) or (hidden) after pages; --json for either. |
| `zenmd plugins [folder] [--json]` | List the plugins a folder renders with, grouped by category, with whether each is on and where it comes from. |
| `zenmd glossary add "<Term>" [--folder <folder>] [--definition <text>] [--open]` | Add a term: <folder>/<slug>.md from the term template (the folder is found when there is one glossary). |
| `zenmd glossary list [folder]` | List the terms A to Z with their definitions. |
| `zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]` | Write a release page for each version of a Keep a Changelog file (releases.changelog, default CHANGELOG.md) into releases.folder (default releases), and a draft for the unreleased changes; pages edited by hand are kept. |
| `zenmd update [--check] [--yes]` | Check for a new version of Zenmark; --check only reports (exit 0 up to date, 10 an update is available, 1 an error); without it, download, check and install it, or tell the running app to install it when it quits; --yes skips the question; macOS app only. |
| `zenmd help [--markdown]` | Show this help; --markdown prints the commands and options as a markdown reference. |
| `zenmd version [--verbose]` | Show the version; --verbose adds what the build includes. |

## Options for every command

| Option | What it does |
|---|---|
| `-h`, `--help` | Show this help. |
| `-v`, `--version` | Show the version. |
| `--` | Treat the following arguments as paths. |

## Opening

| Option | What it does |
|---|---|
| `--file` | Open one markdown file on its own, without its folder (the default for a file with no .zenmd.yml or .git in a folder above it); with a folder it is an error. |
| `--folder` | Open the file's project folder at that page, even when no folder above it has a marker. |

## Check options

| Option | What it does |
|---|---|
| `--format <f>` | Text (the default) is one line per problem on stdout; json is one JSON document. |
| `--severity <s>` | The lowest to show: error, warning (the default) or suggestion; errors are always shown. |
| `--template <id>` | Check every page against this page template, whatever the pages and path rules say. |
| `--no-structure` | Do not compare pages with their template or layout (check.structure: false). |
| `--no-links` | Do not report links and images whose target is missing from the folder (check.links: false). |
| `--no-spelling` | Do not check spelling and style (check.spelling: false); accepted, and does nothing yet. |
| `--no-lini` | Do not report the lini tool's errors for Lini figures (check.lini: false). |

## Init options

| Option | What it does |
|---|---|
| `--blueprint <id>` | The blueprint (--template <id> and --<id> work too). |
| `--title <text>` | The site title. |
| `--author <text>` | The author. |
| `--set <key=value>` | Answer a question of the blueprint. |
| `--no-examples` | Do not make the blueprint's example pages (the same as --set examples=false); only a blueprint with an examples question has any. |
| `--list` | List the blueprints. |
| `--update <id>` | Update a blueprint. |
| `--dir` | Print the blueprints folder. |

The export options are in the export options reference, and `zenmd export options` lists them.
<!-- end generated -->

The table and the option lists above are made by `zenmd help --markdown`.
Do not edit them here: change the command's help in `internal/cli/reference.go`, then
run the command and paste its output between the markers.

### Notes on the commands

- `zenmd export site` takes `--lini auto|static|browser` to say how [Lini figures](plugins/lini.md) are drawn. With the `lini` add-on, `auto` and `static` write them as SVG images. See [export options](export-options.md).
- `zenmd init --blueprint <id>` takes `--title`, `--author` and `--set key=value` to answer the blueprint's questions. `--no-examples` is the same as `--set examples=false`: the blueprint makes its sections and their index pages, but no example pages.
- `zenmd glossary add` takes `--folder`, `--definition` and `--open`.
- `zenmd plugins --json` prints the list as JSON.
- `zenmd version --verbose` adds a status line for an add-on that has one, such as the `lini` tool it will run.

## zenmd check

```
zenmd check [folder] [--format text|json] [--severity error|warning|suggestion] [--template <id>] [--no-structure] [--no-links] [--no-spelling] [--no-lini]
```

It reads every page of the folder and checks it against:

1. the page template it follows: `template: <id>` in its frontmatter (`template: false` opts out), else the folder's `templates:` path rule in `.zenmd.yml`;
2. the `structure:` of its layout.

It also lists what the page's render notes, such as a `title:` that an H1 makes useless, and the links and images whose target is missing. Nothing is written.

`--format json` prints one JSON document: `{ "pages": 12, "problems": [ { "page", "line", "severity", "rule", "message", "fix", "source" } ] }`. The options are in the table above.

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
