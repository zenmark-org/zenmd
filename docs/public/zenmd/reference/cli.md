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
| `zenmd blueprint show <id> [--json]` | Print what a blueprint is made of: its pages, page templates, layouts and plugins. |
| `zenmd blueprint new <id> [--from <id>]` | Write a new blueprint into the blueprints folder. |
| `zenmd blueprint check <id> [--json]` | Build a blueprint into a temporary folder and check it as zenmd check does, then print the notes on how it is made (page layouts instead of page templates, requires: that lacks what is used); exits 1 on errors. |
| `zenmd blueprint save <id> [folder] [--pages all\|none\|<list>]` | Make a blueprint of a folder in use: sections from the links of its home page (index.md, else README.md), their page templates from its .zenmd.yml path rules, its .zen/templates copied; --pages says which pages are kept as starting pages (all, the default; none; or a comma list of paths from the folder); never overwrites a blueprint. |
| `zenmd blueprint add-section <folder> --title <text> [--template <id>]` | Add a section to a folder in use (--folder <name> names its folder, else it comes from the title): its folder and index page, a link in the home page and the path rule in .zenmd.yml, and nothing else. |
| `zenmd templates list [--json]` | List the page templates, grouped by category, where each comes from, and its version. |
| `zenmd templates show <id>` | Print a page template's layout, plugins, the blueprints that use it, fields, structure and skeleton [--json]. |
| `zenmd templates update <id>` | Bring a built-in page template to its newer version (zenmd init --update <id> does it for a blueprint). |
| `zenmd templates --dir` | Print the templates folder (blueprints/, pages/). |
| `zenmd catalog list [--available\|--installed\|--outdated] [--json]` | List the templates with their installed and newest fitting version, source and state (up to date, update, edited, available, needs Zenmark x, deleted; unsigned for a source with no key); --installed lists only what is on this Mac, with no catalog; the others read the catalogs the last check cached. |
| `zenmd catalog search <words>` | Find templates in the cached catalogs whose id, name or description has all the words. |
| `zenmd catalog show <id>` | Print a template's entry: version, source, what it needs, what changed, and the files of the installed copy. |
| `zenmd catalog check` | Fetch the catalogs of the sources that are on (only index.json and its signature, and only now: nothing else asks); a failed check uses the cache; exits 0 when nothing is outdated and 10 when updates exist. |
| `zenmd catalog install <id>[@<version>] [--source <name>] [--force]` | Download a template from a catalog, check its size, SHA-256, archive and manifest against the signed index, and install it with the page templates it names from the same source; a version that needs a later Zenmark is never installed; a lower version or a reinstall needs --force; a template you deleted comes back. |
| `zenmd catalog install <path> [--yes] [--force] [--entry <file.json>]` | Install a blueprint or page template from a local folder or .tar.gz, and the page templates it names beside it; everything is checked before anything is written (archive rules, size, SHA-256 with --entry, manifest); it is not from a signed catalog, so it asks first, or takes --yes; an edited copy is kept and the new version goes to <id>.new. |
| `zenmd catalog update <id>…\|--all [--dry-run]` | Install the newer version of the templates you name or of all: a copy you have not edited is replaced in place, an edited copy is kept and the new version goes to <id>.new, a deleted one stays deleted; --dry-run only says what it would do. |
| `zenmd catalog use-new <id>` | Make <id>.new the template; your copy moves to <id>.old. |
| `zenmd catalog keep-mine <id>` | Delete <id>.new and do not offer that version again (a newer one is offered). |
| `zenmd catalog diff <id>` | List the files that differ between your copy and <id>.new (added, removed, changed), with a line diff for text files. |
| `zenmd catalog sources` | List the catalog sources: name, address, whether signed, on or off, and the last check; official is always there. |
| `zenmd catalog sources add <name> <url> --key <key>\|--unsigned` | Add a source to catalog.sources in config.yml (https only); the key is ed25519:<base64>; a source with no key is used only when added with --unsigned, and its templates are marked Unsigned. |
| `zenmd catalog sources remove\|off\|on <name>` | Remove a source, or turn it off or on; the official source cannot be removed, only turned off. |
| `zenmd catalog pack <folder> -o <dir> [--zen <range>] [--url-prefix <url>]` | For publishers: check a folder (--changes <text> adds the changes line) and write <id>-<version>.tar.gz and its index entry <id>-<version>.json into <dir>. |
| `zenmd catalog index <dir> -o <index.json> [--sign-key-file <file>]` | For publishers (--source <name> names the catalog): build the catalog from the entries in <dir> and sign it (index.json.sig); the private key comes only from the file or the ZEN_CATALOG_KEY variable, never from a flag value. |
| `zenmd new page <path> [--template <id>] [--title <text>] [--set <key=value>]` | Write a new page from a page template: the one named, else the one the folder's path rules give the path (not for index.md or README.md); .md is added, a dot between digits as in v0.2.0 is part of the name; the page's layout, required fields and skeleton come from the template; prints the new page's path and never replaces a file. |
| `zenmd check [folder] [--no-structure] [--no-links] [--no-spelling] [--no-lini]` | Check every page against its page template and its layout's structure, and that its links and images lead to files of the folder; one line per problem, <page>:<line>: <severity>: <message>; exits 1 on errors. |
| `zenmd recipes shopping <file>...` | Print the shopping list of recipes and menus, the same item added up: --servings N, --have <item>, --by item\|recipe, --json. |
| `zenmd recipes menu --title <t> <recipe>[=<course>]...` | Write a menu page that links the recipes, with its shopping list: --servings N, --week, --out, --dry-run. |
| `zenmd recipes menu add <menu.md> <recipe>[=<course>]...` | Add recipes to a menu page under menus/, at the end of its Courses list, changing nothing else; a recipe already there is reported and skipped: --day <Day> for a week menu, --dry-run. |
| `zenmd parts [file] [--folder dir] [--group G] [--status S] [--json\|--csv]` | Print a hardware project's parts list (hardware/parts.yml, or the bom plugin's src) with totals; exits 1 when the file has errors. |
| `zenmd breadboard draw <file>... [-o <dir>] [--pages]` | Draw each breadboard layout as <name>.svg; --pages also rewrites the wiring tables between <!-- breadboard:<path> --> and <!-- /breadboard --> in the folder's pages. |
| `zenmd breadboard check <file>...` | List the problems of breadboard layouts; exits 1 on errors. |
| `zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]` | Find text in every page of the folder, one line per match, <page>:<line>:<col>: <line>; exits 1 when nothing is found. |
| `zenmd tree [folder] [--files] [--json] [--nav-folders auto\|off]` | Print the Pages tree (titles, paths in parentheses), or with --files the folder as it is on disk, with (other) or (hidden) after pages; --json for either. |
| `zenmd files [folder] [--step 1\|2\|3] [--json]` | List the files a reader needs, in the order the iPad copies them: pages and their data, the files pages refer to, then pictures and documents; --step for one of the three; --json for all with the number skipped. |
| `zenmd plugins [folder] [--json]` | List the plugins a folder renders with, grouped by category, with whether each is on and where it comes from. |
| `zenmd layouts [folder] [--json]` | List the layouts a folder can use, grouped by category, with whether each is on and where it comes from. |
| `zenmd plugins guide [folder] [--page <file.md>]` | Print the syntax guide an agent gets for a folder (or for the page): each enabled plugin's blocks, inlines and examples, at most 12,000 characters. |
| `zenmd glossary add "<Term>" [--folder <folder>] [--definition <text>] [--open]` | Add a term: <folder>/<slug>.md from the term template (the folder is found when there is one glossary). |
| `zenmd glossary list [folder]` | List the terms A to Z with their definitions. |
| `zenmd dictionary add <word>… [--global]` | Add words to the dictionary of this folder (dictionary: in .zenmd.yml), or with --global of every folder (config.yml); spelling alerts on them are dropped. |
| `zenmd dictionary remove <word>… [--global]` | Take words out of the dictionary. |
| `zenmd dictionary list [--global] [--json]` | List the words, one per line (both files, or only config.yml with --global); --json prints a JSON list. |
| `zenmd spelling list [--json]` | List the spelling languages: English, the installed ones and the offered ones, and which are on in this folder; --json prints a JSON list. |
| `zenmd spelling install ro` | Download Romanian (0.6 MB), check it, try it with Vale and turn it on for all folders. |
| `zenmd spelling add <file> [--name <name>] [--id <id>]` | Add your own dictionary and turn it on: a .dic with its .aff beside it, or a .txt word list; the id is the file's name (fr_FR.dic is fr). |
| `zenmd spelling remove <id>` | Delete a language and take it out of config.yml; English stays. |
| `zenmd spelling use <id>… [--folder]` | Choose the languages that are on (spelling.languages), for all folders (config.yml) or with --folder for this one (.zenmd.yml). |
| `zenmd ask explain\|fix\|"<question>" [--agent <id>] [--title <text>] [--yes]` | Ask a command-line agent you have installed, or a model server on this Mac (agents: in config.yml), about the text on standard input and print its answer; explain and fix alone are the actions, anything else is a question; the first use asks for permission, which is remembered; --yes sends without asking, once. |
| `zenmd ask "<question>" --page <file.md> [--agent <id>] [--yes]` | Ask the question with that page as context (its first 48,000 characters, never its path) instead of text on standard input; each call stands alone, with no conversation. |
| `zenmd ask edit "<instruction>" [--page <file.md>] [--agent <id>] [--yes]` | Ask an agent to change the text on standard input as the instruction says, as Edit… does in the editor, and print the new text (a leading <think> section and a lone code fence are removed); with --page it changes that file's whole text (at most 48,000 characters, never cut); it never writes the file: redirect the output. |
| `zenmd ask edit "<text>" --page <f.md> --section <h>\|--lines <a-b>` | Change one section of the page (from its heading to the next of the same or a higher level) or its lines a to b, with the syntax of the plugins the page uses and the folder's problems with that part (at most 48,000 characters); prints the new text of that part and never writes the file. |
| `zenmd ask insert "<text>" --page <f.md> --line <n> [--agent <id>] [--yes]` | Ask an agent for new text to go after line n of the page, with the section it is in as context and the same guide and facts; prints the text, shows the problems it would add on standard error, and never writes the file. |
| `zenmd ask edit\|insert … --page <f.md> --diff` | Print the change as a unified diff of the page (--- a/f.md, +++ b/f.md) instead of the whole new page, so that zenmd ask edit … --diff \| git apply works; nothing is printed when nothing changes. |
| `zenmd ask --list` | List the agents and whether their program was found, or whether their server answers. |
| `zenmd import <file>... [--template <id>] [--folder <path>] [--name <file>]` | Turn 1 to 6 photos of a page, or one text file, into a page with your agent and print it; nothing is written; the suggested path and what to check go to standard error; --dish <photo> makes a photo the page's picture (it is not sent), --step <n>=<photo> gives step n a photo chosen with a text file (up to 6 photos, never sent), --agent picks the agent, --yes sends without asking, once. |
| `zenmd import <file>... --save [--keep-original]` | Write the page and its pictures into the folder and print its path; no file is replaced; with no category that fits it exits 1, writes nothing and lists the folders to give to --folder; --keep-original (or import.keep-original) keeps the photo in assets/originals/ and links to it. |
| `zenmd mcp [folder] [--allow-add]` | Serve the folder (the current one by default) to an AI agent through MCP on standard input and output: list_pages, read_page, search, check, glossary and selection; read-only unless --allow-add adds page_templates and add_page, which add new pages and never replace one; opens no port and no window; add it with claude mcp add zenmark -- zenmd mcp '<folder>'. |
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
- `zenmd plugins --json`, `zenmd layouts --json` and `zenmd templates list --json` print the list as JSON.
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

## What works without the app

On macOS the `zenmd` that **Install Command Line Tool…** links into your path
is the binary inside `Zenmark.app` ([installation](../getting-started/installation.md#step-2-put-zenmd-on-your-path)).
A command starts its own process, reads the same settings folder as the app,
and exits. None of them needs Zenmark to be running. Only `zenmd update` looks
for it: when the app is running, it leaves the new version for the app to
install when you quit it. The app has to stay where the link points: the
commands run from inside it.

| Kind | Commands | What they need |
|---|---|---|
| Pure command line | `export site`, `build`, `export options`, `init`, `blueprint`, `templates`, `check`, `search`, `tree`, `plugins`, `layouts`, `glossary list`, `glossary add` without `--open`, `release import`, `help`, `version` | Nothing of the app: no window opens. |
| Opens a window | `zenmd`, `zenmd <path>`, `zenmd edit`, `zenmd glossary add --open` | They start Zenmark and wait until it quits. |
| Needs a window server | `zenmd export pdf` | The PDF is laid out in a hidden window of a background app: no window is shown, there is no Dock icon, and it does not talk to a running Zenmark. It fails with `export pdf needs a logged-in macOS session` when there is no such session. |
| Network | `zenmd update` | Downloads from the release feed. |

## The command-line build

`cmd/zenmd` is a second `zenmd` with no app in it: no Wails, no cgo
(`CGO_ENABLED=0 go build ./cmd/zenmd`, or `task build:cli`). It builds for
Linux, macOS and Windows ([Linux install](../getting-started/installation.md#install-zenmd-on-linux),
[Windows install](../getting-started/installation.md#install-zenmd-on-windows)).
`zenmd version` says `(command line)` after the version. It links no add-ons,
so its `zenmd version` lists none.

Every pure command line command above works in it too. The ones that need
the app print one line and exit with 1, apart from `zenmd update`, which exits
with 2:

- opening a folder or page (`zenmd`, `zenmd <path>`, `zenmd edit`, and `zenmd glossary add --open`, after it has written the term): `the Zenmark app isn't part of this build; zenmd export site <folder> makes a website`;
- `zenmd export pdf`: `export pdf needs the Zenmark app on macOS`;
- `zenmd update`: `zenmd update is part of the Zenmark app; on this system, download a new release from <releases page>`.

`zenmd templates --dir` and `zenmd init --dir` print the folder on both builds.
On Linux the settings folder is `$XDG_CONFIG_HOME/zenmark`, or `~/.config/zenmark`
when that isn't set. On Windows it is `%AppData%\zenmark`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | It worked, or it printed help or the version. |
| 1 | It failed: nothing usable was written, a folder could not be read, or the command needs the app. |
| 2 | The command line is wrong: an unknown option or command, a missing or extra argument, a value an option does not accept, or an id that does not exist. The message ends with a hint. |
| 10 | Only `zenmd update --check`: an update is available. |

A few commands use the codes differently:

| Command | Exit | When |
|---|---|---|
| `zenmd [path]`, `zenmd edit [path]` | 0 | The app ran and was quit. |
| `zenmd [path]`, `zenmd edit [path]` | 2 | The path does not exist or is neither a folder nor a markdown file, more than one path was given, or `--file` was given with a folder. |
| `zenmd export site`, `zenmd build` | 0 | The site was written, even with warnings (they go to stderr). |
| `zenmd export site`, `zenmd build` | 2 | The folder does not exist (`no such folder or file`), or `--dry-run` was given without `--save-defaults`. |
| `zenmd export pdf` | 1 | The folder does not exist or is a file, it has no pages, there is no logged-in macOS session, or it is the command-line build. |
| `zenmd init` | 2 | No blueprint was named (`zenmd init`, or `zenmd init site` alone, which also lists the blueprints), or the blueprint does not exist. |
| `zenmd blueprint`, `zenmd templates` | 2 | The blueprint or page template does not exist. |
| `zenmd check` | 1 | A problem is an error, or the folder does not exist or is a file. Warnings and suggestions alone exit 0. |
| `zenmd check` | 2 | `--format`, `--severity` or `--template` has a value that does not exist. |
| `zenmd search` | 1 | Nothing was found (the `0 matches in 0 pages` line is still printed), or the folder does not exist or is a file. |
| `zenmd search` | 2 | The text is missing, empty or longer than 200 characters. |
| `zenmd tree`, `zenmd plugins`, `zenmd layouts` | 1 | The folder does not exist, is a file or cannot be opened. |
| `zenmd glossary add` | 1 | The term already exists (with `--open`, the existing page is opened instead and it exits 0 when the window closes), the folder has no glossary or several, or `--folder` is outside the project. |
| `zenmd glossary list` | 1 | The folder has no glossary or several, or `--folder` is outside the project. An empty glossary exits 0. |
| `zenmd release import` | 1 | The changelog cannot be read or has no sections, or `--folder` is outside the project. Pages edited by hand are kept, and that exits 0. |
| `zenmd update` | 0 | Zenmark is up to date, the update was installed or left for the running app, or you answered no to the question. |
| `zenmd update` | 10 | `--check` only: an update is available. |
| `zenmd update` | 1 | The check, download, signature check or install failed, or this copy cannot update itself (for example, its folder is not writable). |
| `zenmd update` | 2 | An unknown option or argument, or the command-line build. |

An app built without the `export` feature refuses `export site` and `build`
with exit 2, and one built without `export` or `print` refuses `export pdf`
with exit 2. Zenmark's own build has both.

## zenmd import: pictures

`--no-images` leaves the pictures out. `--dry-run` reads the files with the agent and lists what `--save` would write, with sizes in bytes, and writes nothing.
