# zenmd export — static websites and PDF

`zenmd export site` (also `zenmd build`) exports a folder as a static website, and `zenmd export pdf` as one PDF file (see the end of this page). Every page is rendered with
the same Go pipeline as the app (plugins, layouts, sidebar, breadcrumb), then
written as plain HTML with its assets next to it. Spec:
[specs/core/static-build](../../specs/core/static-build/spec.md). User guide:
[examples/showcase/build/index.md](../../examples/showcase/build/index.md).

```sh
zenmd export site [folder] [-o dir] [--hosted] [--drafts|--no-drafts] [--clean] [--print|--no-print] [--scheme auto|light|dark] [--save-defaults [--dry-run]]
```

| Option | Meaning |
|---|---|
| `-o`, `--out` | output folder (default `export.out`, else `<folder>/exports/html`) |
| *(default)* | portable: opens from disk (`file://`) and from any web server. Scripts are embedded in each page and loaded as Blob modules |
| `--hosted` | for a web server only: scripts stay separate files loaded with `import()`, which browsers refuse from `file://` (each block then says so) |
| `--portable` | the default, named explicitly (cannot be combined with `--hosted`) |
| `--drafts`, `--no-drafts` | include pages with `draft: true`, or leave them out even when `export.drafts` is true |
| `--print`, `--no-print` | write `print.html`, the whole site as one printable page (the default), or leave it out |
| `--clean` | empty the output first (only an empty folder or an earlier build, marked `.zen-build`) |
| `--scheme auto\|light\|dark` | the website's colours (`export.theme.scheme`): `auto` follows the reader's system (the default), `light` is black on white, `dark` is white on black. A forced scheme sets `data-theme` on every page's `<html>`; the PDF is always light |
| `--save-defaults` | write the options given into the folder's `.zenmd.yml` under `export:`, then export |
| `--dry-run` | with `--save-defaults`: print the change, write nothing and export nothing |

**Every choice in Settings is a flag.** The options of both exports are listed
once, in `apps/zenmark/export-options.json` (flag, negative flag, config key,
form field, default, help line), and the CLI, its help and the Settings forms
are tested against that file. The app's forms are a view of the command line:
the same names, defaults and folder settings. A flag wins over the folder's
`export:`, which wins over `config.yml`, then the built-in default. `zenmd
export` also prints the config's notices about names that were renamed.

Exit codes: 0 built (warnings on stderr), 1 error, 2 usage.

## In the app

File › Export › Website… (⇧⌘B) or Settings › Export builds the open folder with
the same code: the options above, a progress bar with Cancel, the warnings by
page, then Open in Browser and Show in Finder. "Save as folder defaults" writes
the options to `.zenmd.yml` after showing the change.

## Output

```
exports/html/
  index.html              home page (or a redirect to it)
  print.html              the whole site as one document: cover, contents, every page
  README.html, a/b.html   one file per page, same paths
  img/…                   workspace files the pages use (/_ws/…)
  _zen/zen.css, zen.js    zen's page styles and the static runtime
  _zen/plugins/<id>/…     plugin files the pages use
  _zen/layouts/<id>/…     layout files the pages use
  .zen-build              marker for --clean
```

The build is deterministic: there are no timestamps or absolute paths, so
the same input gives the same bytes.

## Plugins and layouts

- **Render-time plugins** (built-in Go plugins, Tengo plugins, external backends that return HTML) run during the build. Their output is static HTML.
- **Page scripts** use the same contract as in the app (`export default { mount(el, ctx) }`):
  - `ctx.storage` is kept in the reader's `localStorage` under `zen.site.<id>.<plugin|layout>.<id>.<key>`;
  - `ctx.invoke` and `ctx.stream` reject with "runs in the zen app only".
- **Trust is read-only.** Only plugins and layouts already allowed for this folder in the app are used, re-checked by hash. Anything else is left out with a warning. A build never prompts.
- Plugin options with `scope: user` (tokens, keys) are never passed to plugins during a build.

## Security

Every page has a CSP meta tag:
- `default-src 'self'`, with `script-src 'self'` (portable output, the default, adds `file: blob:`);
- `object-src 'none'`;
- `base-uri 'none'`.

Links are rewritten with an HTML tokenizer: internal links become relative
`.html` links, external links open in a new tab, and broken links stay muted.
Only files inside the folder are copied.

## Configuration

```yaml
# .zenmd.yml or the global config.yml; flags win
export:
  out: exports/html
  id: my-notes          # storage namespace for readers; default: folder name
  editURL: https://github.com/me/notes/edit/main/{path}   # the docs layout's "Edit this page"
  drafts: false
  portable: true        # false = --hosted
  exclude: ["private/**"]
  theme:
    scheme: auto        # auto, light or dark (--scheme)
    name: default       # default, paper, docs, mono or a folder theme (--theme)
    tokens: { accent: "#0b5fff" }   # and dark:, css:, logo:, favicon:, social:, footer:, switch:
```

`export.theme` (engine/export-theme) is documented for theme authors in
docs/public/zenmd/reference/site-themes.md: the tokens, the built-in themes,
`.zen/themes/<id>/theme.yml` and the stylesheet order. The tokens are written
into `_zen/theme.css`; the app itself never reads them.

The key was `build:` before; it is still read, with a note under Problems, and Save as folder defaults renames it.

## What an app is built from

`apps/<app>/app-assembly.yml` lists the app's add-ons, built-in plugins, layouts,
blueprints and theme (specs/kit/assembly; `all` means every built-in of that
kind). `task build|package|run|dev|release APP=zenmark` (the default app) reads
it, checks what each template and layout needs (`requires:` in their
`blueprint.yml` / `layout.yml`), and regenerates `apps/<app>/cliset/assembly_gen.go`
(by hand: `go run ./kit/assembly/cmd/gen apps/<app>`, or `-out <dir>`; `-tags-only` and
`-ids-only` print the add-on tags or the ids).

Add-ons (docs/wiki/ADDONS.md, specs/kit/addons) are compiled in with the tag
`addon_<id>`, and their helpers are bundled only when they are in the build.
`ADDONS=` on the command line overrides the file (`ADDONS=` empty: none); the
release workflow passes the repository variable `ADDONS`, and when it is unset
the file decides. `zenmd version` lists the add-ons; `zenmd version --verbose`
the whole assembly. Settings › This build shows it in the app.

`features:` lists the parts of the app itself that a build keeps (specs/kit/features,
specs/kit/shell-features; a missing key means `all`). A missing feature leaves no menu
item, shortcut, button or Settings section, and its service methods refuse
("this app is built without find"):

| Feature | Brings | Needs |
|---|---|---|
| `reader` | the page view, links, live reload, image zoom | – |
| `nav` | the sidebar, breadcrumbs | `reader` |
| `find` | the find bar, ⌘F | `reader` |
| `editor` | editor windows, New Page, sidebar editing; without it the app is read-only (`ErrReadOnly`) | `reader` |
| `inspector` | the Inspector panel, ⌥⌘I | `reader` |
| `print` | Print Page and Site | `reader` |
| `export` | Export › Website (and PDF with `print`), `zenmd export` | `reader` |
| `newsite` | New from Blueprint | a blueprint |
| `developer` | the Developer panel, Settings › Developer | – |
| `updates` | Settings › Updates, Zenmark › Check for Updates…, `zenmd update`; off in the App Store build | the signed update manifest |

Plugins, layouts, dialects and the `vale` add-on need `reader`. `features: []` is a
bare shell: the window, home, Open/Close Folder and Settings (Appearance, Accessibility), View › Zoom and About. Zenmark is being
rebuilt from a starting shell (`reader, nav, inspector, developer`) one roadmap
step at a time (GitHub Project "Zenmark roadmap").

`dialects:` lists the markdown dialects the app can read (specs/engine/dialects;
missing means none). A folder turns one on in its `.zenmd.yml`.

## Helpers

`resources.yml` lists the helper programs bundled into `Contents/Helpers`
(`build/darwin/resources`; `-validate` checks it). Each entry belongs to an
add-on (`addon:`) and is fetched, checked and bundled only when that add-on is
in the build. `task darwin:fetch:helpers` (run by `task package`) makes them:

- a pinned binary (`sha256:` and `fetch:`) is downloaded from a tarball whose
  sha256 is pinned, and the binary's sha256 is checked (Vale);
- an entry with a `build` block is built from a pinned source tarball (`url`, `sha256`,
  `dir`, `bin`, `targets`, `licenses`; Lini, whose crate is on crates.io and
  has no binaries). The tarball is extracted under `build/darwin/helpers/src/`
  (no member may leave it), then `cargo build --release --locked --target
  <triple> --bin <bin>` runs with no shell and the binary is copied to the
  entry's `path`. `--locked` keeps cargo on the crate's own `Cargo.lock`.
  A stamp file `<path>.built` holds `<tarball sha256> <rust target>`; a
  helper with a matching stamp is not built again, and bundling refuses a
  stale or missing one. The licence files are joined into
  `Resources/licenses/<name>.txt`.

Packaging with the `lini` add-on needs Rust (rustup.rs), and
`rustup target add x86_64-apple-darwin` (or `aarch64-apple-darwin`) for a
universal build. To package without it: `ADDONS=vale task package`. Cargo
also runs the build scripts of the crate's dependencies, at their pinned
versions: the same trust as `cargo install lini`.

## Two zenmd builds

- **The app's zenmd** is the Zenmark binary itself (root `main.go`): the
  command line plus the app, with `app.Launch` and `app.ExportPDF`. macOS only.
- **The command-line zenmd** is `cmd/zenmd`: no Wails, no cgo, for Linux and
  macOS (specs/packaging/linux-cli). Opening a folder and `export pdf` say they
  need the app (`cliset.NoApp`, `cliset.NoPDF`); `zenmd --version` says
  `(command line)`. `task build:cli` builds it as `bin/zenmd-cli`, and
  `task release:cli` (`build/cli/release.sh`) makes
  `dist/zenmd_<v>_linux_{amd64,arm64}.tar.gz` and `SHA256SUMS`, which the
  release workflow's `cli` job attaches to the release.

Both share the same engine code for `export site`, `init` and `templates`:
the generated assembly and those hooks live in `apps/zenmark/cliset`, which
imports nothing from Wails (`TestClisetImports`).

## Developing

The static runtime is `frontend/src/static/` and its own Vite config
(`src/static/vite.static.config.ts`). `npm run build` builds it into
`frontend/dist/static/` after the app bundle, and `main.go` hands
`frontend/dist` to `app.StaticAssets`.

## PDF

`zenmd export pdf [folder] [-o file.pdf] [--drafts|--no-drafts] [--section page|--all] [--cover|--no-cover] [--open|--no-open] [--save-defaults [--dry-run]]` writes the whole folder as one PDF (by default `exports/pdf/<folder name>.pdf`, made when needed; `exports/` is never read as pages):
the print document (cover, contents, every page in sidebar order) laid out by
macOS printing, portrait, with the system's default paper size. It runs without
showing a window, needs macOS and a logged-in session, and prints
`Wrote <file> (<n> pages)`. `--drafts` adds pages with `draft: true`, `--section`
keeps one page and the pages under it (`--all`, the default, is the whole
folder), `--no-cover` leaves out the cover and the contents, and `--open` opens
the file once it is written (off on the command line, on in the app).
`--save-defaults` writes the flags given into `export.pdf` of the folder's
`.zenmd.yml`, the way Save as folder defaults does, and shows the change first
(`--dry-run` shows it and does nothing else).

The folder's defaults are `export.pdf` in `.zenmd.yml` (or `config.yml`); the flags win, and `-o` wins over `out`:

```yaml
export:
  pdf:
    out: exports/pdf/guide.pdf   # relative is inside the folder, absolute is your own choice
    drafts: false
    cover: true
    open: true                   # open the file when done (--open); without it, the app opens it and the command does not
```

In the app, Settings › Export › PDF is a form like the website's (output file,
pages, drafts, cover and contents, open when done, **Export PDF** with no print
panel, **Preview…**, **Save as folder defaults**). File › Export › PDF… (⇧⌘P)
opens the print preview, which starts from the same defaults; its **Export PDF…**
asks where to save. Specs: `specs/app/export/spec.md`, `specs/ui/export-pdf-settings/spec.md`.
