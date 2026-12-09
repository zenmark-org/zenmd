# Export a PDF

Print a whole folder, or one part of it, as a single PDF with a cover and
contents.

## Steps

1. Export:
   ```sh
   zenmd export pdf ~/Docs/acme
   ```
   The PDF is written to `exports/pdf/acme.pdf`.
2. Only one part: `--section how-tos/index.md` prints that page and the pages under it.
3. Without the cover and contents: `--no-cover`.
4. A page size and margins:
   ```sh
   zenmd export pdf ~/Docs/acme --page-size a4 --margins "25mm 20mm"
   ```
   The sizes are `auto` (the system's paper, the default), `a4`, `a5`, `letter`
   and `legal`. Margins are one to four lengths as in CSS, in `mm`, `cm`, `in` or
   `pt`; the default is `0.5in`.
5. A header and a footer:
   ```sh
   zenmd export pdf ~/Docs/acme --header "{title}" --footer "Page {page} of {pages}"
   ```
   The text is one line, centred in the margin of every page but the cover.
   `{title}`, `{folder}`, `{page}`, `{pages}` and `{date}` are filled in; write
   `{{` for a literal `{`. The top margin must be at least 10 mm for a header,
   and the bottom margin for a footer.
6. Keep them for the folder: add `--save-defaults`, or set `export.pdf.page-size`,
   `export.pdf.margins`, `export.pdf.header` and `export.pdf.footer` in
   `.zenmd.yml`.

In Zenmark: **File › Export › PDF…** (⇧⌘P), or Settings › Export › PDF, which
has the same options. Print (⌘P) does not use them.

## Troubleshooting

- **It only works on a Mac:** the PDF is printed by macOS's web view.
- **A diagram is blank:** a block that isn't ready in time is named in the output; export again.
- **The header or footer is an error:** a placeholder name is unknown, the text is
  longer than 200 characters, or the margin is under 10 mm. The message names the
  flag, or the config key.
