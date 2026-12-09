# plugins/specbook-blueprint

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 |
| Branch | `feature/plugins-specbook-blueprint` |
| Wave | 81 |
| Depends on | plugins/specs, plugins/spec-layout (both merged and registered) |
| Owns | `builtins/blueprints/specbook/**` (new), `builtins/blueprints/specbook_test.go` (new), `docs/public/zenmd/how-tos/plan-work-with-specs.md` (new) |

## Purpose

New Site › Spec book (`zenmd init site --specbook`) sets up a folder for
planning work as specs, the way this repository is built:
- a home page with the status board and the waves;
- the rules every agent follows;
- an example spec;
- settings that make every new page under `specs/` a spec.

A how-to explains the flow, from spec to wave to review to merge.

## Behaviour

1. **The blueprint.** `builtins/blueprints/specbook/blueprint.yml` has:
   - id `specbook`, name "Spec book", and the description "Specs for
     planned work: a status board, waves, rules for agents and a spec
     template";
   - `order: 40`;
   - `requires: { layouts: [landing, spec, docs], plugins: [specs] }`;
   - `ask:` a title (default `{{folder}}`) and an owner (default "the team").
2. **The files it writes:**
   - `index.md`, with layout `landing`: the title and a tagline, a short "How
     this works" paragraph, then `:::spec-board` (by status) and
     `:::spec-board{by=wave}`, and links to the rules and to the how-to on
     writing a spec.
   - `rules.md`, with layout `docs`: the rules for every agent:
     - work only in the worktree and on the paths the spec owns;
     - tests first, committed failing;
     - no new dependencies;
     - never push or merge;
     - report what was built, the tests, and what could not be checked.

     It also gives the lead's steps: spec, approval, wave, one agent per
     spec, review, merge in wave order. It is written for any project, with
     no zenmd-specific paths.
   - `specs/example/hello/spec.md`, with layout `spec`: a short, complete
     example spec, `status: specified` and `wave: 1`, with every section
     filled in. It passes the structure check and the specs checks with no
     problems.
   - `.zenmd.yml`:
     - `layouts: { "index.md": landing, "specs/**/spec.md": spec }`;
     - `templates: { "specs/**": spec }`;
     - `plugins: { specs: { root: specs } }`;
     - comments that explain each key, as the planner's file does.
3. **A clean start.** A new spec book opens with no errors in Problems and
   none in `zenmd check`.
4. **Commands.**
   - `zenmd init site --specbook <folder>` creates it.
   - New Site in the app lists it after Planner (order 40).
   - `zenmd init site --list` shows it.
5. **The how-to.** `docs/public/zenmd/how-tos/plan-work-with-specs.md`
   explains the flow in numbered steps:
   1. create a spec book;
   2. write a spec with New Page › Spec;
   3. set its wave, owns and depends-on;
   4. read the board and fix what Problems reports (overlaps, dependencies);
   5. use Copy Prompt to hand the spec to Claude Code, one agent per spec in
      a wave;
   6. review, then set the status to done.

   It links the configuration reference and the `spec` layout's help. It is
   added to the how-tos index, if that page lists its pages.

## Architecture

- `builtins/blueprints/specbook/` follows the planner's layout and uses the
  same `{{title}}`, `{{author}}` and `{{date}}` placeholders.
- `builtins/blueprints/specbook_test.go` uses the existing blueprint test
  helpers: install it into a temp folder, open a session, run the checks.
- **Not here.** Registration (`//go:embed` and `IDs` in
  `builtins/blueprints/presets.go`) and the `--specbook` flag (if the flags
  are a fixed list in `internal/cli`) are integration lines.
  `requires_test.go` covers the requirements once it is registered.

## Interfaces

```
zenmd init site --specbook [folder]
```

The blueprint id is `specbook`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Manifest fields, order, requires | `builtins/blueprints/specbook_test.go: TestSpecbookManifest` |
| 2 | Installs the four files with the placeholders filled in | `specbook_test.go: TestSpecbookFiles` |
| 3 | A fresh spec book has no problems (structure, specs checks, links) | `specbook_test.go: TestSpecbookClean` |
| 3 | The board on `index.md` lists the example spec under Specified and under Wave 1 | `specbook_test.go: TestSpecbookBoard` |
| 4 | `zenmd init site --specbook` and `--list` | `internal/cli` test added by the lead at merge (integration), or `specbook_test.go` through `cli.Run` if no CLI file needs changing |
| 5 | The how-to's links resolve (`zenmd check docs/public/zenmd` has no new problems) | `specbook_test.go: TestHowToLinks` or a manual check in the report |

## UI

- **Patterns reused.** New Site's existing card, so nothing new. The pages
  use the `landing`, `docs` and `spec` layouts.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Placeholders inject markup into the pages | Blueprints insert values as typed (no escaping), so the blueprint puts `{{title}}` and `{{author}}` only in the home page's markdown text, never in frontmatter or `.zenmd.yml`; the renderer's sanitiser strips markup there | 2, with a title containing `"` and `<` |

## Notes

- **Out of scope:**
  - converting this repository's own specs to the spec book format (a
    follow-up spec);
  - a separate Specbook app (a later multi-app spec);
  - running agents from the app.
- **Integration (done by the lead at merge):**
  - `builtins/blueprints/presets.go`: add `all:specbook` to `//go:embed` and
    `"specbook"` to `IDs`;
  - the `--specbook` flag in `internal/cli`, if the template flags are listed;
  - the how-tos index link.
- **App Store / sandbox:** none.
- **Changelog:** Added: a Spec book site template (New Site, `zenmd init site --specbook`): a status board, waves, rules for agents and an example spec, and a how-to on planning work with specs (plugins/specbook-blueprint).

## Prompt

> Implement `specs/plugins/specbook-blueprint/spec.md` following the rules in
> `specs/README.md`. Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-specbook-blueprint` on
> branch `feature/plugins-specbook-blueprint`, and only on the paths in Owns.
>
> **Context:**
> - plugins/specs and plugins/spec-layout are merged and registered on main.
>   Read their specs for the frontmatter keys, the board block and the
>   layout's sections.
> - Copy the structure of `builtins/blueprints/planner`: `blueprint.yml`,
>   `.zenmd.yml` and the placeholders. Its tests show how to install a
>   blueprint in a test.
> - Registration in `presets.go` is the lead's job. For tests, load the
>   blueprint from its folder, as the existing tests do, or say what blocks
>   you.
>
> **Rules:**
> - Tests first, committed failing, then the implementation.
> - No new dependencies or downloads.
> - Never launch the app, never run `task install`, `task package` or
>   `task release`, start no servers, don't push, and don't touch `main`.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout before running the Go tests.
> - Write the rules and the how-to in plain, short sentences.
>
> **Done when:** every test in the table passes and
> `go vet ./... && go test ./...` is green.
>
> **Report:**
> - the files changed;
> - the test output;
> - the exact integration lines;
> - `zenmd tree` of a fresh spec book;
> - anything you could not verify.
