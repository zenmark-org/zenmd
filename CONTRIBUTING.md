# Contributing

Thank you for looking. This page says how to build the project, run its checks and send a change.

## What this repository is

`zenmark-org/zenmd` holds two things:

- **zenmd**, the engine and command line tool: it turns a folder of markdown into pages, a website or a PDF, with plugins and layouts. It has no windows.
- **Zenmark**, a macOS desktop app built on zenmd.

Imports only point down: `apps/zenmark` uses `kit`, which uses `engine`. Tests enforce it. [docs/wiki/ENGINE.md](docs/wiki/ENGINE.md) explains the layers.

## Licence

The code is proprietary: [LICENSE](LICENSE) grants no right to use, copy, modify or distribute it without written permission from Zenmark Studios. Read it before you send code. If you plan more than a small fix, open an issue first and say what you want to change.

## What you need

- Go 1.26 or newer (see `go.mod`).
- Node 22.12 or newer, for the frontend and the browser runtime.
- To build the Zenmark app: macOS 13 or newer with the Xcode command line tools, the Wails CLI and [Task](https://taskfile.dev). `sh build/setup.sh` installs the last two (later, `task setup`) and the frontend's packages, and says what else is missing.

The command line tool `zenmd` alone needs no Wails and no cgo. On Linux the Go tests also need `libgtk-4-dev` and `libwebkitgtk-6.0-dev`, as `.github/workflows/ci.yml` installs them.

## Build and test

```sh
git clone https://github.com/zenmark-org/zenmd && cd zenmd
(cd apps/zenmark/frontend && npm ci)
(cd apps/zenmark/frontend && npx vite build)   # apps/zenmark/frontend/dist
```

Then, for the engine and the command line tool:

```sh
go vet ./... && go test ./...
CGO_ENABLED=0 go build -o /dev/null ./cmd/zenmd    # the command-line-only zenmd, as CI builds it
```

For everything, as CI runs it:

```sh
task test      # Go tests (also with the vale and lini add-ons) and the frontend's tsc and tests
task build     # the frontend, the runtime and bin/zenmd
```

The frontend alone: `cd apps/zenmark/frontend && npx tsc --noEmit && npx vitest run`.

A few tests have timing limits and can fail on a busy machine (`TestLargeFile`, `TestLargeBlock`, `TestAtomicSave`, `TestDebounce`, and two stream tests). Run a failed one alone before you worry.

Generated files are checked in tests. The built browser runtime, `runtime/dist`, is committed, so that Go programs can import the engine without Node. After you change `runtime/src`, run `npm run build` in `runtime/` and commit `runtime/dist` too; do the same to settle a merge conflict in it. After you change `apps/zenmark/app-assembly.yml`, run `go run ./kit/assembly/cmd/gen apps/zenmark`. The Wails bindings are not committed; regenerate them with `wails3 generate bindings -d apps/zenmark/frontend/bindings -clean=true -ts -i ./apps/zenmark`.

## Tests first

Write the test that fails, then the change that makes it pass. A bug fix comes with a test that fails without it. A change that touches the Go API of `engine/` or `builtins/` is compared with the last release by `task api:check` (`apidiff`); a deliberate break is declared with `api-break: <reason>` in a commit message or the pull request.

## Where things live

| Path | What |
|---|---|
| `engine/` | The public Go packages: `session` (the front door), `render`, `plugins`, `extplugins`, `scriptplugins`, `layouts`, `site`, `config` and more. |
| `builtins/` | The built-in plugins, layouts, blueprints, page templates and dialects. |
| `runtime/` | The browser part, shared by the app and exported sites (TypeScript, embedded into Go). |
| `cmd/zenmd`, `internal/cli` | The `zenmd` command and its commands. |
| `kit/` | The desktop shell every app needs: windows, dialogs, the sidebar and the editor (`kit/desktop` in Go, `kit/ui` in TypeScript). |
| `apps/zenmark/` | The Zenmark app, with its frontend in `apps/zenmark/frontend`. |
| `specs/` | One spec per feature; [specs/README.md](specs/README.md) lists them. |
| `docs/` | Documentation, below. |
| `examples/` | The Zenmark guide (`demo`) and the feature tour (`showcase`) that tests use. |

## Rules that shape a change

- **Command line first.** Every option of an export, a build or any folder operation is a `zenmd` flag and a config key before it is a button. The app calls the same engine code. Export options are listed once, in `apps/zenmark/export-options.json`, and tests check the command and the Settings forms against it.
- **One look.** The interface uses black and white tokens only ([docs/wiki/UI.md](docs/wiki/UI.md)), is reachable by keyboard and respects `prefers-reduced-motion`. Fix a shared component rather than one instance. Plugins and layouts use the plugin kit ([docs/wiki/PLUGIN-UI.md](docs/wiki/PLUGIN-UI.md)).
- **Plugins ask first.** Nothing may run a folder's own plugin before the user allowed it ([docs/wiki/PLUGINS.md](docs/wiki/PLUGINS.md), "Trust").

## Documentation

- `docs/public/` is for readers. `docs/public/zenmd` is made with zenmd itself: check it with `zenmd check docs/public/zenmd --severity suggestion`.
- `docs/wiki/` is for the project's internal notes: plans, design and process.
- New documents go in one of the two, never loose in `docs/`.

## Changelog

Every change a user can see adds a line under `## [Unreleased]` in [CHANGELOG.md](CHANGELOG.md), in the [Keep a Changelog](https://keepachangelog.com) groups (Added, Changed, Fixed, Security), with the issue number when there is one. [docs/wiki/VERSIONING.md](docs/wiki/VERSIONING.md) says what raises which part of the version.

## Issues and pull requests

- Report a bug or propose a feature as a [GitHub issue](https://github.com/zenmark-org/zenmd/issues). Say what you did, what you expected and what happened, and the version (`zenmd --version`). Do not put personal data or private documents in an issue.
- `main` is the integration branch. Make your branch from it and open the pull request against it.
- Commit messages are plain sentences, with no `Co-Authored-By` lines. End one with `Fixes #N` when it closes an issue.
- Run the checks above before you push. A pull request that touches `docs/public/` is built and checked by CI with zenmd's own action.

[CLAUDE.md](CLAUDE.md) holds the maintainer's working notes for the coding agent that builds much of this project; it repeats the checks above and describes how the maintainer plans and reviews work.
