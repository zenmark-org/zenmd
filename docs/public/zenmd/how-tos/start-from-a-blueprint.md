# Start from a blueprint

Make a new docs folder with its sections, first pages and page templates
already in place.

## Steps

1. List the blueprints:
   ```sh
   zenmd blueprint list
   ```
2. Make the folder, answering the blueprint's questions with flags:
   ```sh
   zenmd init --blueprint techdocs ~/Docs/acme --title "Acme" --author "Docs team" --set product=Acme
   ```
3. To start without the example pages, add `--no-examples`. You get the sections and their index pages, and no links to examples:
   ```sh
   zenmd init --blueprint techdocs ~/Docs/acme --no-examples
   ```
   In the dialog, clear **Include example pages**.
4. Open it with `zenmd ~/Docs/acme`, or choose **File › New from Blueprint…** (⇧⌘N) in Zenmark to do the steps above in a dialog.

With the examples on, each example page says so in its first line and has `example: true` in its frontmatter. `zenmd check --severity suggestion` lists the pages that still have it. Replace the page or delete it.

Each section's new pages follow its page template: **New Page** in `how-tos/`
starts as a how-to. The rules are under `templates:` in the folder's
`.zenmd.yml`.

Every blueprint also makes an `assets/` folder for the site's static files:
`images/` (name a screenshot `images/<section>/<page>-<n>.png`), `diagrams/`
(`.svg`, `.mmd`, `.lini`) and `files/` for downloads. Link to them from a page,
for example `![The home page](../assets/images/how-tos/example-task-1.png)`. Give
every image alt text: `zenmd check` warns when it is missing. An export copies
the files your pages use, at the same paths. The notes in the folder are text
files, so they are not pages.


- **"already exists":** the target folder must be empty or new. zenmd never overwrites.
- **"update available" in the list:** your copy of a built-in blueprint is older. `zenmd init --update techdocs` updates it, or writes `techdocs.new` beside it if you edited yours.
