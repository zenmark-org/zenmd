# Export options

Every option of `zenmd export site` and `zenmd export pdf`, its config key
and its default. Settings › Export in Zenmark has the same options; a flag
wins over the folder's `export:` settings, which win over `config.yml`.

<!-- generated: zenmd export options --markdown -->
## Website (`zenmd export site`)

| Flag | Config key | Default | What it does |
|---|---|---|---|
| `-o`, `--out <dir>` | `export.out` | `exports/html` | Output folder (default: exports/html in the folder). |
| `--portable` / `--hosted` | `export.portable` | portable | Portable opens from disk and from any web server (the default); hosted loads scripts as files, for a web server only. |
| `--drafts` / `--no-drafts` | `export.drafts` | off | Include pages with "draft: true". |
| `--clean` | none | off | Empty the output folder first (needs a .zen-build file). |
| `--print` / `--no-print` | none | on | Write print.html, the whole site as one page. |
| `--scheme <auto, light or dark>` | `export.theme.scheme` | auto | The website's colours: auto follows the reader's system, light is black on white, dark is white on black. |
| `--theme <name>` | `export.theme.name` | default | The website's theme: default, paper, docs, mono, or a folder theme in .zen/themes/<name>/ that the app has allowed; colours, fonts, logo, favicon and footer are set under export.theme in .zenmd.yml. |
| `--lini <auto, static or browser>` | `export.lini` | auto | How Lini figures are drawn: auto makes SVG images when the lini add-on and tool are there and leaves them to the browser otherwise, static needs them, browser always draws in the reader's browser. |
| `--save-defaults` | none | off | Write the options given here into the folder's .zenmd.yml under export:, then export. |
| `--dry-run` | none | off | With --save-defaults: show the change, write nothing and export nothing. |

## PDF (`zenmd export pdf`)

| Flag | Config key | Default | What it does |
|---|---|---|---|
| `-o`, `--out <file>` | `export.pdf.out` | `exports/pdf/<folder name>.pdf` | Output file (default: exports/pdf/<folder name>.pdf). |
| `--drafts` / `--no-drafts` | `export.pdf.drafts` | off | Include pages with "draft: true". |
| `--section <page>` / `--all` | none | all | Only this page and the pages under it; --all is the whole folder (the default). |
| `--cover` / `--no-cover` | `export.pdf.cover` | on | The cover and the contents (on by default). |
| `--page-size <auto, a4, a5, letter or legal>` | `export.pdf.page-size` | auto | The paper: auto is the system's default paper, the others are A4, A5, Letter and Legal; pages are always portrait. |
| `--margins <lengths>` | `export.pdf.margins` | 0.5in | The page margins, one to four lengths as in CSS (all sides; top-bottom left-right; top left-right bottom; top right bottom left), in mm, cm, in or pt, such as 20mm or "25mm 20mm". |
| `--header <text>` | `export.pdf.header` |  | One line of text centred above every page but the cover, up to 200 characters; {title}, {folder}, {page}, {pages} and {date} are filled in, {{ writes a {; needs a top margin of 10 mm. |
| `--footer <text>` | `export.pdf.footer` |  | One line of text centred below every page but the cover, like --header; needs a bottom margin of 10 mm. |
| `--open` / `--no-open` | `export.pdf.open` | off in the CLI, on in the app | Open the PDF when it is written (off here, on in the app). |
| `--save-defaults` | none | off | Write the options given here into the folder's .zenmd.yml under export.pdf, then export. |
| `--dry-run` | none | off | With --save-defaults: show the change, write nothing and export nothing. |
<!-- end generated -->

The tables are made by `zenmd export options --markdown`. Do not edit them here:
change the option's help in `internal/cli/options.go`, then run the command and paste
its output between the markers.

With the `lini` add-on and tool, `--lini auto` and `static` write SVG images; `browser`
always draws in the reader's browser. `static` fails the export when it cannot make the
images. See [Lini](plugins/lini.md).

`--save-defaults` and `--dry-run` work the same for the PDF as for the website.

An output path in a folder's `.zenmd.yml` must stay inside the folder.
