# Plan work with specs

Plan a piece of work as a spec, build it with Claude Code, and keep the status
on one board.

## Steps

1. Create a spec book:
   ```sh
   zenmd init site --specbook ~/Plans/acme
   ```
   Open it with `zenmd ~/Plans/acme`. The home page shows the board. `rules.md`
   has the rules every agent follows.
2. Write a spec. Choose **New Page** in a folder under `specs/` and pick **Spec**.
   Name the folder after the feature, such as `specs/billing/invoices/`. The
   page has every section a spec needs.
3. Fill in the frontmatter:
   - `wave`: the number of the wave. Specs in one wave are built at the same time.
   - `owns`: the paths only this spec may change.
   - `depends-on`: the ids of the specs that must be done first.
4. Read the board on the home page, and open Problems. It reports two specs in
   one wave that own the same paths, a dependency that is missing, and a
   dependency in the same wave or a later one. Move a spec to another wave or
   change its `owns` until Problems is empty.
5. Open a spec and choose **Copy Prompt**. Paste it into Claude Code. Start one
   agent for each spec in the wave, each in its own worktree.
6. Review each result. When it is merged, set the spec's `status` to `done`.

## Learn more

- [Configuration reference](../reference/configuration.md): the `layouts:`, `templates:` and `plugins:` keys.
- [Start from a blueprint](start-from-a-blueprint.md): how blueprints make a folder.
- Choose the `spec` layout in Help to see its frontmatter keys and sections.

## Troubleshooting

- **A spec is missing from the board:** it must be a page named `spec.md` inside a folder under `specs/`.
- **"which is not in an earlier wave":** give the spec a higher wave than the specs it depends on.
