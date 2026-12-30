# {{title}}

A hardware project: parts, a breadboard, firmware, a box and the docs that go with them. The home is [README.md](README.md). The controller is: {{controller}}.

`zenmd` is the tool for this folder. Use it to check, find and list things instead of guessing.

## Where things are

- **Goal, pin map, decisions:** [docs/plan/project.md](docs/plan/project.md). The source of truth: update it when a decision changes.
- **Specs:** `docs/plan/specs/<area>/<name>/spec.md`, one for each piece of work; the board is [docs/plan/index.md](docs/plan/index.md). Before you build one, read [docs/plan/rules.md](docs/plan/rules.md).
- **Parts:** `hardware/parts.yml`, shown on [docs/wiki/bom.md](docs/wiki/bom.md), one page each in `docs/wiki/parts/`. **Measured results:** [docs/wiki/test-log.md](docs/wiki/test-log.md). **Ideas for later:** [docs/wiki/upgrades.md](docs/wiki/upgrades.md).
- **Guides:** `docs/public/how-to/`. **Pictures and diagrams:** `docs/public/assets/` only.
- **Breadboards:** [hardware/README.md](hardware/README.md). **Firmware:** [firmware/README.md](firmware/README.md). **Box:** [enclosure/README.md](enclosure/README.md). **Picture scripts:** [renders/README.md](renders/README.md).

Run `make` for the commands. Inside a sandbox, also read [AGENTS.md](AGENTS.md).

## Rules

- **Pins** are in one place: the pin map on the project page, and the firmware's pin header once there is one. The pinout, the breadboard layouts and the schematic must match it.
- **Links** stay inside this folder. Pages in `docs/public/` link only to pages in `docs/public/`, so it can be published alone; name other files as `code`, without a link.
- **Parts lists** say what a part is and what it does. Never where it was bought: no shops, order numbers or product links.
- **Every docs folder** has an `index.md` with `layout: landing` and a `tagline`. It shows a card for each page in the folder, `nav: { order: 2 }` in a page sets its place. Link each landing page from the one above it: Zenmark builds the sidebar and the cards from links. Folders that hold only files, and a spec's own folder, need none.
- **Keep it short.** One page per subject, one idea per step. Cut what a builder doesn't need.
- **Test log:** record only what was really measured, with the date. Never fill in a value nobody read from a meter.

## zenmd

| Task | Command |
|---|---|
| Check the docs, links and blocks before saying it is done | `zenmd check .` and `zenmd check docs/public` |
| See the sidebar the reader gets, after adding or moving pages | `zenmd tree .` |
| Learn the syntax of the blocks on a page before editing it | `zenmd plugins guide --page <file>` |
| List layouts and page templates, and start a page from one | `zenmd layouts`, `zenmd templates list`, `zenmd templates show <id>` |
| Find where something is written | `zenmd search <text>` |
| The parts and their totals | `zenmd parts [--status needed]` |
| Redraw breadboards after changing a layout file | `zenmd breadboard check hardware/breadboard/*.breadboard.yml`, then `make drawings` |
| Build the website or the PDF | `make site`, `make pdf` |

Run `zenmd check .` after every change.

## Blocks

| Block | What it does here |
|---|---|
| `:::bom` | The parts list from `hardware/parts.yml`, as a table or as picture cards |
| `:::pinout` | A module's pins as a labelled drawing, from a table |
| `:::measure` | A table with Expected and Measured columns that works out pass, fail or open |
| `:::breadboard` | A breadboard drawn from a `.breadboard.yml` file, one step at a time |
| `:::steps` | A drawing built up one part at a time |
| `lini` fence | A diagram from a `.lini` file, written as ` ```lini path/to/file.lini ` with no body |
| `:::check` | A checklist the reader ticks |
| `:::figure` | A picture with a caption and a numbered legend |
| `:::spec-board` | The specs by status, or with `{by=wave}` by wave |

Never edit a drawn SVG by hand: change the `.breadboard.yml` or the Lini file and draw it again.

## How-to pages

They use Zenmark's `course` layout: every H2 is a step, and the reader ticks its checklist to open the next.

- Give the page an id: `layoutOptions: { id: my-page }`.
- End every step but the last with a `:::check` block.
- One thing to do per step, and what you should see when it worked.

## Pictures

- **Part pictures** go in `docs/public/assets/parts/<bom id>.png` (or `.svg`, `.jpg`, `.webp`). The parts list's cards find them by that name; a PNG wins over an SVG. A part page names its picture in `image:`, so point it at the new file after a render.
- **Page pictures** are found by the page-images rule: `assets/images/<folder>/<page>.png` mirrors the page's path, else write the image in the page.
- **Diagrams** are Lini files in `docs/public/assets/diagrams/`, never written inline in a page.

## Realistic pictures with Blender

Blender 4 or later (checked with 5.3) makes realistic pictures from small Python scripts.

- **One script per picture:** `renders/<name>.py`. It uses `renders/lib/studio.py` (a clean scene: seamless light grey backdrop, soft three-light setup, camera at a three-quarter view, Cycles on the CPU, a fixed seed, a transparent background with no shadow for part cards) and `renders/lib/parts.py` (simple models at real size: a resistor with colour bands from its value, a 5 mm LED in a colour, a tactile button, a board of a given size with header pins, a breadboard).
- **Build models from these helpers** with real sizes in millimetres. Add a helper to `renders/lib/parts.py` when one is missing. Models are never downloaded.
- **Run** `make renders` (all) or `make renders/<name>`. Each calls `blender --background --factory-startup --python renders/<name>.py -- --out <png> --size 1200 --samples 64`.
- **Size:** part cards are square, 1:1; covers and the manual's front are 2:1 (name those scripts `cover-…` or `manual-…`).
- **Name:** the output name is the bom id, so a new render replaces the line drawing everywhere the card is shown.
- **Blender is installed by the user.** If it is missing, ask. Never install or download it, or any model, texture or add-on. Render only the scripts in `renders/`.
- **Every part gets a full-quality render.** When a part is added to `hardware/parts.yml` or its model changes, write `renders/<bom id>.py`, try it as a draft (`make renders/<bom id> SAMPLES=16 SIZE=600`, a few seconds), look at the picture, then render it at full quality with `make renders/<bom id>` (1200 px, 64 samples). Point the part page's `image:` at the PNG and remove the old line drawing.
- **Look before you keep it.** Open the PNG and check it against the real part: colours (a resistor's bands from its value), proportions, legs, no faceted round surfaces, nothing cut off at the edges. Fix the model in `renders/lib/parts.py` and render again; never retouch a PNG.
- **Time.** A full-quality render takes about a minute on the CPU, all parts together a few minutes: run `make renders` in the background. Keep each render under 2 minutes; if one takes longer, simplify the model rather than lowering the quality.
- **Never ship a draft.** Drafts are for checking the model only. The pictures in `docs/public/assets/parts/` are always full quality; the studio saves them as 8-bit PNGs at full compression, without dates or file names in them.
- **Git:** saved `.blend` files and caches stay out (`.gitignore`). Commit a render only when the user has looked at it.

## Drawings

| Subject | Make it with |
|---|---|
| Breadboard layout | `hardware/breadboard/<name>.breadboard.yml`, shown with `:::breadboard` |
| Circuit | A Lini file with `layout: schematic;` |
| Anything else | A Lini file (flow or grid), or a plain SVG |

Break a complex drawing into steps with `:::steps`. More than about five parts or wires at once is too many.

## Before you say it's done

`make check` passes, or at least `zenmd check .` and `zenmd check docs/public` show nothing. After a layout change run `make drawings` and look at the result. Say what you could not verify: only a person can see a real LED.
