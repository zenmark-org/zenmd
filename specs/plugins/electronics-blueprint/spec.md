---
layout: spec
status: specified
wave: 112
depends-on: [plugins/bom, plugins/pinout, plugins/measure, plugins/breadboard, plugins/electronics-layouts, plugins/specbook-blueprint]
owns:
  - "builtins/blueprints/electronics/**"
  - "builtins/blueprints/electronics_test.go"
  - "builtins/pagetemplates/part.yml"
  - "builtins/pagetemplates/bench-test.yml"
  - "builtins/pagetemplates/project-home.yml"
  - "builtins/pagetemplates/manual.yml"
  - "engine/sitetemplates/manifest.go"
  - "engine/sitetemplates/create.go"
  - "engine/sitetemplates/homefile_test.go"
  - "docs/public/zenmd/how-tos/document-a-hardware-project.md"
target: 0.12.0
branch: feature/plugins-electronics-blueprint
---
# plugins/electronics-blueprint

## Purpose

New from Blueprint › Electronics project (`zenmd init --blueprint electronics`) makes a hardware project folder in
the shape of `~/Developer/DIY/_template_project_`: a project home, the plan with its spec board, public how-tos and a
manual, an internal wiki with the parts, part pages and the test log, and the hardware, firmware and enclosure folders.
It uses the electronics plugins and layouts of wave 111, and it comes with instructions for a coding agent that know
the `zenmd` tool and how to make realistic part pictures with Blender. It closes the "proven in Zenmark first" step of
#56 for the documentation side.

## Behaviour

### The folder

1. **The blueprint `electronics`** asks for the project's title, the author, the controller's name (default
   `ESP32-S3 board`) and whether to include the example (a button that turns an LED on and off, as in the template).
2. **It makes this tree** (every docs folder with an `index.md` of `layout: landing` and a `tagline`, as the template's
   rule says):

   | Path | What | Layout or template |
   |---|---|---|
   | `README.md` | the home: status, next step, block diagram, the way through, folders, commands | `project` / `project-home` |
   | `CLAUDE.md`, `AGENTS.md` | the agent instructions (items 9–12) | – |
   | `Makefile` | `check`, `drawings`, `renders`, `parts`, `site`, `pdf` (item 8) | – |
   | `.zenmd.yml` | the layout, template and plugin rules (item 7) | – |
   | `docs/index.md` | Docs: public, plan, wiki | `landing` |
   | `docs/plan/` | `index.md` with `:::spec-board` (status and waves), `project.md` (goal, hardware, a `:::pinout` of the controller, power, open decisions), `rules.md`, `specs/{firmware,hardware,enclosure}/` with an index each | specbook pieces, `spec` |
   | `docs/public/how-to/` | measure, test the parts (board, led, button, together), simulate, solder, enclosure | `course`, `bench-test` |
   | `docs/public/manual/` | `index.md` and `manual.md` | `manual` |
   | `docs/public/assets/` | `parts/` (pictures by bom id), `diagrams/` (Lini), `breadboards/` (drawn SVGs), `photos/`, `ui/` | – |
   | `docs/wiki/` | `bom.md` (`:::bom` with the switch), `parts/<id>.md` (one per part), `test-log.md` (`:::measure`), `upgrades.md` | `part`, `docs` |
   | `hardware/` | `README.md`, `parts.yml`, `breadboard/*.breadboard.yml` | – |
   | `firmware/`, `enclosure/` | a `README.md` each, saying what goes there | – |
   | `renders/` | `README.md`, `lib/studio.py`, `lib/parts.py`, one script per example part (item 12) | – |

3. **The example** (when chosen) is the template's button lamp: 5 parts in `hardware/parts.yml` (controller, red LED,
   330 Ω resistor, push button, half-size solderable breadboard) with refs U1, D1, R1, S1; `led`, `button`, `board`
   and `together` breadboard layouts (as plugins/breadboard's files, drawn by `:::breadboard`, not SVG files); the four
   test-parts pages with `:::breadboard`, `:::check` and a `:::measure` of what to expect; three example specs
   (firmware/button-lamp, hardware/main-board, enclosure/box); a test log with the template's bench tests; the manual
   with its front figure. Part pictures are simple line drawings (SVG) named by bom id, to be replaced by renders.
4. **Without the example** there are no parts, layouts, test pages or example specs; every index says what goes in its
   folder and no page mentions the example. Deleting the example pages by hand leaves no broken link.
5. **Public pages link only to public pages** (`docs/public/**` links stay inside `docs/public/`), so that folder can
   be published alone. Other files are named as `code`, without a link.
6. A fresh project, with and without the example, has no errors and no warnings in `zenmd check .` and
   `zenmd check docs/public`, and `zenmd breadboard check` and `zenmd parts` pass on its files.
7. **`.zenmd.yml`**: `README.md` → `project`; `docs/**/index.md` → `landing`; `docs/public/how-to/**` → `course`;
   `docs/public/manual/manual.md` → `manual`; `docs/plan/specs/**/spec.md` → `spec`; `docs/wiki/parts/**` → `part`;
   `docs/plan/**`, `docs/wiki/**` → `wide`. Templates: `docs/plan/specs/**` → `spec`, `docs/wiki/parts/**` → `part`,
   `docs/public/how-to/test-parts/**` → `bench-test`. Plugins on: `specs { root: docs/plan/specs }`, `steps`, `lini`,
   `bom { src: hardware/parts.yml, images: docs/public/assets/parts, pages: docs/wiki/parts }`, `pinout`, `measure`,
   `breadboard`, `check`, `figure`. `check: { links: true }`, `export: { lini: browser }`.
8. **The Makefile** uses only `zenmd`, `lini` and Blender, each found on the PATH or in its usual macOS place, and says
   what to install when one is missing: `check` (`zenmd check .`, then `docs/public` alone with broken links as
   errors, then `lini --check --strict` on the diagrams), `drawings` (`zenmd breadboard draw --pages
   hardware/breadboard/*.breadboard.yml -o docs/public/assets/breadboards`), `parts` (`zenmd parts`), `renders`
   (item 12), `site` (`zenmd export site -o exports/html .`), `pdf` (`zenmd export pdf`). Firmware and KiCad targets
   are left out (see Notes).

### The agent instructions

9. **`CLAUDE.md`** (and `AGENTS.md`, which says to read CLAUDE.md first and adds only what differs in a sandbox) holds:
   where things are, the rules of the template (pins in one place, links inside the folder, public links stay public,
   parts lists say what a part is and does but never where it was bought, every docs folder has a landing index, keep
   it short, the test log records only what was really measured, with the date), and how-to page rules for the
   `course` layout.
10. **The `zenmd` section** tells the agent that `zenmd` is the tool for this folder and when to use each command:

    | Task | Command |
    |---|---|
    | check the docs, links and blocks before saying it is done | `zenmd check .` and `zenmd check docs/public` |
    | see the sidebar the reader gets, after adding or moving pages | `zenmd tree .` |
    | learn the syntax of the blocks on a page before editing it | `zenmd plugins guide --page <file>` |
    | list layouts and page templates, and start a page from one | `zenmd layouts`, `zenmd templates list`, `zenmd templates show <id>` |
    | find where something is written | `zenmd search <text>` |
    | the parts and their totals | `zenmd parts [--status needed]` |
    | redraw breadboards after changing a layout file | `zenmd breadboard check …`, then `make drawings` |
    | build the website or the PDF | `make site`, `make pdf` |

    It also says which blocks this folder uses (`:::bom`, `:::pinout`, `:::measure`, `:::breadboard`, `:::steps`,
    ` ```lini `, `:::check`, `:::figure`, `:::spec-board`) with one line each, that the agent never edits a drawn SVG
    by hand (change the `.breadboard.yml` or Lini file), and that it runs `zenmd check` after every change.
11. **The pictures section** says where pictures go and how they are found: part pictures in
    `docs/public/assets/parts/<bom id>.png` (the BOM cards and part pages pick them up by name), page pictures by
    the page-images rule, diagrams as Lini files in `docs/public/assets/diagrams/`.
12. **The Blender section** tells the agent how to make realistic pictures:
    - One script per picture in `renders/<name>.py`, using `renders/lib/studio.py` (a clean scene: a seamless light
      grey backdrop, a soft three-light setup, a camera at a three-quarter view, Cycles on the CPU, a fixed seed, a
      transparent background for part cards) and `renders/lib/parts.py` (simple, sized models: a resistor with colour
      bands from its value, a 5 mm LED in a colour, a tactile button, a board of a given size with header pins, a
      breadboard). Models are built from these helpers and real sizes in millimetres, never downloaded.
    - Run with `make renders` (all) or `make renders/<name>`, which calls
      `blender --background --factory-startup --python renders/<name>.py -- --out <png> --size 1200 --samples 64`.
      Part cards are square 1:1, covers and the manual's front 2:1. The output name is the bom id, so a new render
      replaces the line drawing everywhere.
    - Blender is installed by the user: if it is missing, the agent asks, and never installs or downloads it, nor any
      model, texture or add-on. It renders only scripts in `renders/`, and keeps renders under 2 minutes each
      (lower `--samples` for drafts).
    - The `.blend` files, if any are saved, and caches stay out of git (`.gitignore`), and a render is committed only
      when the user has looked at it.

### Page templates

13. **`part`**: the part layout's fields (`id`, `value`, `package`, `refs`, `qty`, `datasheet`) and sections Pins,
    Test it, Where it is used. **`bench-test`**: the template's test-parts shape: Get the parts (with a `:::check`),
    Wire it (a `:::breadboard`), Run the test, Check what you see (a `:::measure`), If it fails, and a Next line.
    **`project-home`**: the README shape of item 2. **`manual`**: What it does (with a figure), Start, Use, If
    something is wrong, Care and safety, Facts. Each passes its own structure check.

### The engine

14. **A blueprint home that is `README.md`.** `home: { file: README.md }` makes the home `README.md` instead of
    `index.md` (only `index.md` and `README.md` are allowed); everything that finds a folder's home already accepts
    both.

## Architecture

The blueprint is data in `builtins/blueprints/electronics/` (`blueprint.yml` and the files it copies), following the
blueprint model of engine/blueprint-hierarchy: section pages come from page templates, starting pages use `body:`,
copied files are listed in `files:`, example pages use `when: examples`. Python files in `renders/` are copied as text
and never run by Zenmark. The `home.file` change is a small field in `engine/sitetemplates/manifest.go` and its use in
`create.go`.

## Interfaces

```sh
zenmd init --blueprint electronics <folder> --title "Button lamp" [--set controller="FeatherS3[D]"] [--no-examples]
```

```yaml
# builtins/blueprints/electronics/blueprint.yml (shape)
id: electronics
name: Electronics project
description: A hardware project: plan and specs, parts with pictures, breadboards step by step, tests that check themselves, a manual, and agent instructions
version: 1.0.0
ask:
  title:      { label: Project title, default: "{{folder}}" }
  author:     { label: Author, default: "{{user}}" }
  controller: { label: Controller board, default: "ESP32-S3 board" }
  examples:   { label: "Include the button lamp example", type: boolean, default: true }
home: { file: README.md, template: project-home }
templates: [project-home, part, bench-test, manual, spec, section-index]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–3 | asks, the tree, the example | `builtins/blueprints/electronics_test.go: TestElectronicsTree` |
| 4 | without the example | `electronics_test.go: TestElectronicsNoExample` |
| 5 | public links stay public | `electronics_test.go: TestPublicLinks` |
| 6 | clean checks, breadboards and parts pass | `electronics_test.go: TestElectronicsClean`, `builtins/blueprints/check_test.go` |
| 7 | the layouts, templates and plugins each page gets | `electronics_test.go: TestElectronicsRules` |
| 8 | Makefile targets name only zenmd, lini, Blender | `electronics_test.go: TestMakefile` |
| 9–12 | the instructions: sections, every command in the table exists in `internal/cli/reference.go`, every block named is a registered plugin | `electronics_test.go: TestAgentInstructions` |
| 13 | page templates pass their own check | `builtins/pagetemplates/pagetemplates_test.go` (existing, runs on every template) |
| 14 | `home.file: README.md`, and only the two names | `engine/sitetemplates/homefile_test.go: TestHomeFile` |

Edge cases: a title with `[` and `*`; a controller name with quotes; `--no-examples` then New Page in
`docs/wiki/parts/`; an existing folder (the usual clash rules); the Python scripts are copied byte for byte.

## UI

None of its own: the card in New from Blueprint, as the Cookbook has, and the layouts and plugins of wave 111.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| The blueprint runs code | it copies text only; Zenmark never runs the Makefile or the Python scripts; the instructions say the agent runs Blender only on `renders/` scripts and never downloads | `TestAgentInstructions` |
| Instructions send an agent outside the folder | every path in them is inside the project; no shop links, tokens or personal data | `TestAgentInstructions` |
| `home.file` names another path | only `index.md` or `README.md` | `TestHomeFile` |

## Notes

- **Out of scope:** the firmware (ESP-IDF project, bench tests, Wokwi simulation), the KiCad schematic and the coding
  sandbox (`sbx/`) of the template, which are code and tools of the user's own project and stay in their template;
  a `zenmd render` command or Blender add-on (the instructions and Makefile are enough for now, and keep running code
  out of Zenmark); the Electronics app itself (`specs/app/electronics`, after this proves the pieces).
- **Integration (lead, at merge):** add `electronics` to `builtins/blueprints/presets.go`; the four page templates to
  the built-in template list in `builtins/pagetemplates/pagetemplates.go`; regenerate the assembly; a line in
  `docs/public/zenmd/how-tos/index.md`; the blueprint in `docs/public/zenmd/reference/blueprints.md`.
- **App Store / sandbox:** none; the Makefile and Blender run only in the user's terminal.
- **Changelog:** `An Electronics project blueprint (zenmd init --blueprint electronics): plan and specs, a parts list with picture cards, breadboards step by step, a test log that checks itself, a manual, and agent instructions that know zenmd and how to render part pictures with Blender (plugins/electronics-blueprint, #56).`

## Prompt

> Implement `specs/plugins/electronics-blueprint/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/plugins-electronics-blueprint` on `feature/plugins-electronics-blueprint`, made from `main` after
> wave 111 is merged. Only the Owns paths. Tests first, committed failing. No new dependencies, no downloads. The
> model is `~/Developer/DIY/_template_project_`: read all of its docs, `CLAUDE.md`, `AGENTS.md`, `Makefile` and
> `hardware/`, keep its wording where it fits, and never edit that folder. Model `blueprint.yml` on
> `builtins/blueprints/cookbook` and `specbook`. Write the Blender helpers as plain `bpy` Python for Blender 4 and
> later; you cannot run Blender, so say so in your report. Check every Security row. Do not edit `presets.go`,
> `pagetemplates.go` or the assembly: list those changes in your report. Done when the tests pass, with
> `go vet ./...` and `go test ./...`. Never launch the app, start servers, push or touch `main`.
