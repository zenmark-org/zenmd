# kit/pdf-page-setup

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 |
| Branch | `feature/kit-pdf-page-setup` |
| Wave | 82 |
| Depends on | none (issue #39's generated export-options reference is merged) |
| Owns | `engine/pagesetup/**` (new); `kit/desktop/pdf.go`, `pdfnative_darwin.go`, `pdfnative_other.go`, `pdf_test.go`; `apps/zenmark/exportpdf.go` and its test; `apps/zenmark/export-options.json`; `internal/cli/export.go`, `internal/cli/options.go` and their tests; `apps/zenmark/frontend/src/shell/pdfform.ts`, `pdfform.test.ts`, `options.test.ts`; `docs/public/zenmd/reference/export-options.md`; `docs/public/zenmd/how-tos/export-a-pdf.md` |

## Purpose

An exported PDF gets a page size, margins, and a header and footer with the
page number and title. Each one is a `zenmd export pdf` flag and an
`export.pdf.*` config key first, and Settings › Export › PDF shows the same
options. It closes #42.

## Behaviour

### Options

Each option is a row in `apps/zenmark/export-options.json` (the `pdf` list),
so the CLI, the config and the Settings form stay in step (CLAUDE.md, CLI
first).

1. **`--page-size auto|a4|a5|letter|legal`**, key `export.pdf.page-size`.
   - The default, `auto`, is the system's default paper, as today.
   - The sizes are in points: A4 595×842, A5 420×595, Letter 612×792,
     Legal 612×1008.
   - Pages are always portrait.
2. **`--margins <lengths>`**, key `export.pdf.margins`, default `0.5in`, which is
   today's 36 pt.
   - One to four lengths, as in CSS: all sides; top-bottom and left-right; top,
     left-right and bottom; or top, right, bottom and left.
   - The units are `mm`, `cm`, `in` and `pt`. A bare number is an error.
   - Each margin is at least 0. Left plus right must leave at least half the
     paper width, and top plus bottom at least half the paper height. Otherwise
     it is an error that names the margin.
3. **`--header <text>`** and **`--footer <text>`**, keys `export.pdf.header` and
   `export.pdf.footer`. Both default to empty, which means none, as today.
   - The text is one line of plain text, at most 200 characters, with these
     placeholders: `{title}` (the cover title), `{folder}` (the folder name),
     `{page}`, `{pages}` and `{date}` (the export date, as on the cover).
   - An unknown `{name}` is an error that lists the known ones. `{{` writes a
     literal `{`.
   - Control characters are removed.
4. **A header or footer needs room.** It is drawn centred in its margin. When the
   header is set, the top margin must be at least 10 mm; when the footer is set,
   the bottom margin must be at least 10 mm. Otherwise it is an error.
5. **The cover page** (on by default, `export.pdf.cover`) has no header or
   footer. `{page}` still counts the cover, so the first page after it is page 2,
   as the PDF viewer shows it.
6. **Errors** come before any work.
   - The CLI exits with 2 and a usage message naming the flag or key.
   - Settings shows the error under the field, in the form's existing error
     style, and Export stays disabled.
7. `--save-defaults` writes the new options like the existing ones, and
   `--dry-run` shows them.

### Output

8. The PDF's pages have the chosen paper size and margins. The content fits the
   width between the margins, as today.
9. **Header and footer** are drawn after the PDF is written, by a pass that
   copies every page into a new PDF and draws the text.
   - The font is the system UI font, 9 pt, black at 60%.
   - The text is centred, half-way between the paper edge and the content.
   - The new file replaces the old one atomically, so a failure leaves no
     half-written PDF and is reported as the export's error.
10. **No header and no footer** means no second pass, so the file is the same as
    today's.
11. **Print** (⌘P, the system panel) is unchanged. These options are for
    Export › PDF and `zenmd export pdf`.

## Architecture

- **`engine/pagesetup`** (pure Go, no cgo):
  - parses and checks the options;
  - turns lengths into points;
  - expands the placeholders.
  The CLI-only Linux build can use it to check flags even though it cannot write
  PDFs. `internal/cli` and `apps/zenmark` import it.
- **`kit/desktop`:** `SavePDF` takes a `pagesetup.Setup`.
  - `zenNewPrintInfo` gets the paper size and margins.
  - A new native pass, `zenStampPDF`, draws the header and footer:
    `CGPDFDocument` → `CGPDFContext`, drawing each page and then the text with
    CoreText.
  - `pdfnative_other.go` keeps returning its "not available" error.
- **`apps/zenmark/exportpdf.go`:** builds the `Setup` from the export options
  (flags > `.zenmd.yml` > `config.yml`, as the other options do) and passes the
  page count and date.
- **The Settings form** (`pdfform.ts`): one field per new row, built with the
  shared parts in `exportform.ts`:
  - a choice for the page size;
  - text fields for margins, header and footer, with the placeholders listed in
    the field's help.

## Interfaces

```go
package pagesetup

type Setup struct {
    Paper          string     // "auto", "a4", "a5", "letter", "legal"
    Width, Height  float64    // points; 0, 0 for auto
    Margins        [4]float64 // points: top, right, bottom, left
    Header, Footer string     // with placeholders, as given
}

type Vars struct{ Title, Folder, Date string; Page, Pages int }

func Parse(paper, margins, header, footer string) (Setup, error)
func ParseLength(s string) (float64, error) // "20mm" → 56.69
func Expand(text string, v Vars) string
func (s Setup) Default() bool               // true: today's output, no stamping pass
```

```go
package desktop

func SavePDF(w application.Window, path, title string, setup pagesetup.Setup, vars pagesetup.Vars) (pages int, err error)
```

CLI flags: `zenmd export pdf --page-size <size> --margins <lengths> --header <text> --footer <text>`.

Config keys: `export.pdf.page-size`, `export.pdf.margins`, `export.pdf.header`,
`export.pdf.footer`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Paper names and sizes | `engine/pagesetup/pagesetup_test.go: TestPaper` |
| 2 | 1–4 lengths, units, bare number and too-large margins | `engine/pagesetup/pagesetup_test.go: TestMargins` |
| 3 | Placeholders, `{{`, unknown name, length, control chars | `engine/pagesetup/pagesetup_test.go: TestExpand` |
| 4 | Header or footer needs 10 mm | `engine/pagesetup/pagesetup_test.go: TestRoomForText` |
| 1–4 | Rows in export-options.json match the CLI flags and the Settings form | `internal/cli/exportparity_test.go` (existing), `apps/zenmark/frontend/src/shell/options.test.ts` (existing) |
| 6 | CLI errors exit 2 naming the flag; config errors name the key | `internal/cli/export_test.go: TestPDFSetupErrors` |
| 6 | The form shows the error and disables Export | `apps/zenmark/frontend/src/shell/pdfform.test.ts: TestPageSetupFields` |
| 7 | --save-defaults writes the keys | `internal/cli/export_test.go: TestPDFSaveDefaultsPageSetup` |
| 8 | Paper and margins reach the native call | `apps/zenmark/exportpdf_test.go: TestSetupPassed` (with the fake saver) |
| 9, 5 | Stamping: text on every page but the cover; page numbers | `kit/desktop/pdf_test.go: TestStampPDF` (darwin, cgo: a 3-page PDF made with CoreGraphics, stamped, then its text read back with `CGPDFScanner` or by counting the stamped strings) |
| 9 | Atomic replace; a failure keeps the first file | `kit/desktop/pdf_test.go: TestStampFailureKeepsPDF` |
| 10 | Default setup: no second pass | `kit/desktop/pdf_test.go: TestDefaultNoStamp` |
| – | The generated export-options page is in step | `internal/cli/reference_test.go: TestReferencePagesInStep` (existing) |

Edge cases to cover:
- `0` margins, written as `0mm`;
- `{pages}` on a one-page PDF;
- a non-ASCII title, such as `Café`;
- an option set only in `config.yml` and overridden in `.zenmd.yml`.

## UI

- **Settings › Export › PDF** reuses the existing export form, built from the
  shared parts in `exportform.ts`, in the Settings frame's right column. The
  four new rows come after Cover:
  - Page size, a `zen-settings-segment` choice;
  - Margins, a text field with the placeholder `0.5in`;
  - Header and Footer, text fields whose help lists `{title} {folder} {page}
    {pages} {date}`.
- Each field shows its error in the form's existing error style.
- Keyboard and focus follow the existing fields. Tokens only.
- No new pattern.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Header text breaks the native call (format strings, control characters) | The text is expanded in Go, control characters are removed, and it reaches CoreText as a plain `NSString`, never as a format string | `TestExpand`, `TestStampPDF` with `%@ %s` in the text |
| A failure leaves a half-written PDF | The stamped file is written to a temporary file next to the target, then renamed | `TestStampFailureKeepsPDF` |
| Absurd sizes make an endless layout | Margins are capped by 2; text is capped at 200 characters | `TestMargins`, `TestExpand` |

## Notes

- **Out of scope:**
  - landscape pages;
  - different first and following pages, apart from the cover;
  - header and footer for ⌘P Print;
  - per-section headers.
- **Integration (done by the lead at merge):**
  - `engine/config`: read the four `export.pdf.*` keys, if the PDF options are
    read there and not in `internal/cli/export.go` (the subagent says which).
  - `engine/boundary_test.go`: add `engine/pagesetup` to the public packages.
  - `apps/zenmark/headless.go`: pass the setup to `desktop.SavePDF` (line ~233),
    using the same code as `exportpdf.go`.
  - `docs/public/zenmd/reference/configuration.md`: add the four keys.
- **App Store / sandbox:** none. It writes the same file as today.
- **Changelog:** Added: PDF export takes a page size (`--page-size`), margins
  (`--margins`), and a header and footer with `{title}`, `{page}`, `{pages}`,
  `{date}` and `{folder}` (`--header`, `--footer`), as `export.pdf.*` keys and in
  Settings › Export › PDF (#42).

## Prompt

> Implement `specs/kit/pdf-page-setup/spec.md` following the rules in
> `specs/README.md`. Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/kit-pdf-page-setup` on branch
> `feature/kit-pdf-page-setup`, and only on the paths in Owns.
>
> **Context:**
> - Read CLAUDE.md (CLI first) and docs/wiki/UI.md.
> - Read `apps/zenmark/export-options.json` and its two checkers
>   (`internal/cli/exportparity_test.go`,
>   `apps/zenmark/frontend/src/shell/options.test.ts`).
> - Read the existing PDF path: `internal/cli/export.go`,
>   `apps/zenmark/exportpdf.go`, `kit/desktop/pdf.go` and
>   `pdfnative_darwin.go` (`zenNewPrintInfo`).
> - The export-options reference page is generated
>   (`zenmd export options --markdown`, #39): regenerate it between its markers.
> - `apps/zenmark/headless.go` is an integration line, so keep `SavePDF`'s new
>   signature simple for the lead to apply there.
>
> **Rules:**
> - Tests first, committed failing, then the code.
> - No new dependencies or downloads. CoreGraphics and CoreText are system
>   frameworks; add them to the cgo LDFLAGS.
> - Never launch the app, run `task install`, `task package` or `task release`,
>   start servers, push, or touch `main`.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout before the Go tests.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` is green;
> - in `apps/zenmark/frontend`, `npx tsc --noEmit && npx vitest run` passes;
> - the CLI-only build passes:
>   `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/zenmd`.
>
> **Report:**
> - the files changed;
> - the test output;
> - the exact integration lines;
> - a stamped sample PDF's path in the worktree's ignored `bin/`, made by a
>   test helper and not by the app;
> - anything you could not verify, such as how the form looks.
