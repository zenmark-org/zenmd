# Document a hardware project

Start a folder for a board, a lamp or any small build: a plan, a parts list with
pictures, breadboards step by step, a test log that checks itself and a manual.

## Steps

1. Create the project:
   ```sh
   zenmd init --blueprint electronics ~/Projects/lamp --title "Button lamp"
   ```
   It asks for your board's name. A button that turns an LED on and off comes
   with it as an example; `--no-examples` leaves it out. In the app, choose
   **New from Blueprint** and pick **Electronics project**.
2. Open it with `zenmd ~/Projects/lamp`. The home shows the status, the next
   step, a block diagram and the way through the build.
3. List your parts in `hardware/parts.yml`, one line each with an `id`, a name
   and a status of `needed`, `ordered` or `have`. The page `docs/wiki/bom.md`
   shows them as a table or as picture cards, and `zenmd parts` prints them.
4. Name a part's picture after its `id` and put it in
   `docs/public/assets/parts/`. A part's page is `docs/wiki/parts/<id>.md`.
5. Test each part on a breadboard. Describe the layout in
   `hardware/breadboard/<name>.breadboard.yml`, show it with `:::breadboard`, and
   check it with `zenmd breadboard check`. New Page in
   `docs/public/how-to/test-parts/` starts a test with every step in place.
6. Write what you measured in the test log. A `:::measure` block works out pass,
   fail or open.
7. Run `make check` before you call it done. `make site` builds the website.

## Work with a coding agent

The folder has a `CLAUDE.md` that tells an agent where things are, the rules of
the project and which `zenmd` command to use for each task.

It also shows the agent how to make realistic part pictures with Blender. The
scripts are in `renders/`, and `make renders` runs them. Install Blender 4 or
later yourself: nothing in the project downloads it. Look at a picture before
you commit it, and point the part page's `image:` at the new PNG.

## Publish only the public pages

`docs/public/` links only to itself, so it can be published alone. Its
`:::breadboard` blocks read layouts in `hardware/`, so publish the whole project
(`make site`) when you want them drawn.

## Troubleshooting

- **`make` says a tool is missing:** install it, or give its path, such as
  `make check ZENMD=/path/to/zenmd`.
- **A card has no picture:** the file name must be the part's `id`.

## Learn more

- [Start from a blueprint](start-from-a-blueprint.md): how blueprints make a folder.
- [Plan work with specs](plan-work-with-specs.md): the spec board in `docs/plan/`.
- The [bom](../reference/plugins/bom.md), [breadboard](../reference/plugins/breadboard.md)
  and [measure](../reference/plugins/measure.md) blocks.
