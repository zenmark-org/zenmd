# ui/check-settings

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: a config key, `zenmd check` flags and a Settings section; every check stays on by default) |
| Branch | `feature/ui-check-settings` |
| Wave | 75 (after plugins/lini-export-wiring, which owns `engine/config/` and `internal/cli/` now) |
| Depends on | #52 (`check.links`), kit/addons (Vale), plugins/lini-export-wiring (the `lini` check), ui/settings-layout (the Settings frame) |
| Owns | `engine/config/` (the `check:` keys), `engine/session/checks.go` (new: `Checks`, `SetCheck`) and the gates in `engine/session/lint.go` and `structure.go`, `builtins/plugins/lini/static.go` (the gate on the check hook), `internal/cli/check.go` (+ test), `apps/zenmark/frontend/src/shell/checks.ts` (new: the section, + test), `kit/ui/src/inspector/problems.ts` (+ test: kinds that are off are not listed), docs: `docs/public/zenmd/reference/configuration.md`, `cli.md`, `docs/public/zenmd/configuration/settings.md`, this spec |

## Purpose

Zenmark checks pages in several ways: Vale's spelling and style, the page's
structure against its template and layout, links and images that lead
nowhere, and (with the add-on) Lini's own errors. Today each one is turned
off differently, or cannot be. This gives them one config key, matching
`zenmd check` flags, and one Settings section where each check is turned on
or off, for all folders or for this folder.

## Behaviour

### One key (CLI first)

1. The `check:` mapping, in `config.yml` (all folders) and `.zenmd.yml`
   (this folder), has one switch per check, each `true` by default:

   | Key | Check | What it finds | Exists when |
   |---|---|---|---|
   | `check.spelling` | Spelling and style | Vale's alerts | the build has the `vale` add-on |
   | `check.structure` | Page structure | sections a page template or layout needs | always |
   | `check.links` | Links and images | targets missing from the folder | always (#52) |
   | `check.lini` | Lini figures | the `lini` tool's errors and warnings | the build has the `lini` add-on |

   The folder's value wins over the global one. Any other key under
   `check:` warns `unknown key check.x`, as now. A key for an add-on the
   build lacks is accepted silently, so one `.zenmd.yml` works in every
   build.
2. `plugins: { lint: false }` still turns spelling off, as the old way of
   saying `check.spelling: false`; when both are given, `check.spelling`
   wins. The config templates and the docs show only `check.spelling`.
3. `zenmd check` gains `--no-structure`, `--no-spelling` and `--no-lini`
   next to `--no-links`; a flag wins over the config. `--no-spelling` is
   accepted, and does nothing, while `zenmd check` does not run Vale (see
   Out of scope).

### A check that is off

4. Is not computed: Vale is not run for the page, structure is not compared,
   broken links are not looked up, the `lini` tool is not run for checking.
5. Is not shown anywhere: no Problems rows, no Inspector rows, no squiggles
   in the source, no lines in `zenmd check` or in the warnings of
   `zenmd export site`. Its count is not in the Problems summary.
6. Problems and the Inspector, when they have nothing to show and a check is
   off, say so under the empty text: "Spelling and Page structure are off
   (Settings › Checks)".

### Settings › Checks

7. A new section, **Checks**, in the Settings frame, after Markdown (the
   reader feature; absent in a build without it). Left column: one item per
   check of behaviour 1 that exists in this build, in that order, with a
   note "Off" when it is off for the open folder.
8. Right column for the selected check: its name, one sentence on what it
   finds, an example line as Problems shows it, and two switches:
   - **All folders**: writes `check.<key>` in `config.yml`;
   - **This folder**: writes it in `.zenmd.yml`; disabled, with the
     existing folder-only tip, when no folder is open or the window is a
     single file.

   Each switch shows the value of its file, and a line says which one
   applies ("This folder turns it off"). Writing keeps the file's comments
   and order, as Settings › Markdown's dialect switches do.
9. A change applies at once: the open page is checked again and Problems
   refreshes, without reopening the folder.

## Architecture

- `engine/config`: `Config.Check(id string) bool` for `spelling`,
  `structure`, `links`, `lini`; `CheckLinks()` stays as a wrapper.
  `parseCheck` reads the four keys; `plugins.lint` feeds `spelling` when
  `check.spelling` is not given.
- `engine/session/checks.go`: `Checks() []CheckInfo` (the checks of this
  build, each with its values in both files and the one that applies) and
  `SetCheck(id, which string, on bool) error` (`which` is `global` or
  `workspace`), written like `SetDialect` (comment-keeping YAML edit,
  `writable`, then the same re-render and events).
- The gates: `lint.go` returns no alerts when spelling is off (no Vale run);
  `structure.go` skips the comparison; the render's link check reads the
  same `Config.Check("links")`; the lini check hook is not called when
  `lini` is off (read through the render context's config).
- `internal/cli/check.go`: the three new flags map to `CheckOptions`.
- Frontend: `checks.ts` builds the section with the shared Settings frame and
  the switch row the Markdown section uses; `problems.ts` filters kinds by
  the `checks` the API reports and writes the empty-text line.

## Interfaces

```go
// engine/config
func (c *Config) Check(id string) bool // "spelling" | "structure" | "links" | "lini"; true when unset

// engine/session
type CheckInfo struct {
    ID      string `json:"id"`      // "spelling"
    Name    string `json:"name"`    // "Spelling and style"
    Summary string `json:"summary"` // what it finds
    Global  *bool  `json:"global"`  // config.yml's value, nil when unset
    Folder  *bool  `json:"folder"`  // .zenmd.yml's value, nil when unset or no folder
    On      bool   `json:"on"`      // what applies to the open folder
}
func (s *Session) Checks() []CheckInfo
func (s *Session) SetCheck(id, which string, on bool) error // which: "global" | "workspace"

// engine/session
type CheckOptions struct {
    // …existing…
    NoStructure, NoSpelling, NoLini bool
}
```

```yaml
check:
  spelling: true    # Vale (with the vale add-on)
  structure: true
  links: true
  lini: true        # with the lini add-on
```

```text
zenmd check [folder] [--no-structure] [--no-links] [--no-spelling] [--no-lini]
```

```ts
// apps/zenmark/frontend/src/api (Integration: index, fake, wails)
export type CheckInfo = { id: string; name: string; summary: string; global: boolean | null; folder: boolean | null; on: boolean };
checks(): Promise<CheckInfo[]>;
setCheck(id: string, which: "global" | "workspace", on: boolean): Promise<void>;
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the four keys, defaults, folder over global, unknown key, add-on keys accepted | `engine/config/check_test.go: TestCheckKeys`, `TestCheckFolderWins`, `TestCheckUnknownKey`, `TestCheckAddonKeyAccepted` |
| 2 | `plugins.lint: false` is spelling off; `check.spelling` wins | `TestCheckOldLintKey` |
| 3 | `zenmd check` flags, flag over config | `internal/cli/check_test.go: TestCheckNoStructure`, `TestCheckFlagsWin`, `TestCheckNoSpellingAccepted` |
| 4 | an off check is not computed | `engine/session/checks_test.go: TestSpellingOffRunsNoLinter` (counting fake linter), `TestStructureOff`, `TestLiniCheckOff` (fake hook) |
| 5 | not shown: Problems, Inspector, export warnings | `kit/ui/src/inspector/problems.test.ts: kinds that are off are not listed`; `engine/session: TestBuildWarningsFollowChecks` |
| 6 | the empty-text line | `problems.test.ts: says which checks are off` |
| 7 | the section, its items, only the checks of this build | `apps/zenmark/frontend/src/shell/checks.test.ts: lists the checks`, `no spelling without vale` |
| 8 | the two switches, folder-only tip, which applies, comments kept | `checks.test.ts: switches write the right file`, `folder switch disabled without a folder`; `engine/session: TestSetCheckKeepsComments`, `TestSetCheckReadOnly` |
| 9 | applies at once | `engine/session: TestSetCheckRerenders` (event, like `TestSetDialect`) |

Edge cases to cover: `check: false` (not a mapping) warns and leaves all on;
`check.links: "no"` warns; a read-only folder (the folder switch errors,
as SetDialect does); a single-file window; a page whose frontmatter sets
`plugins.lint` (still honoured per page for spelling).

## UI

- **Settings › Checks** uses the Settings frame unchanged: items on the
  left, details on the right, the empty text ("No checks in this build") on
  the left. The switch rows are the ones Settings › Markdown uses for
  dialects. The "Off" note is the frame's item note. No new pattern.
- States: loading and error as the other sections (status line); a failed
  write shows its message under the switch, as the dialect switches do.
- Keyboard: the frame's own (arrows in the list, Tab to the switches).
- Black-and-white tokens only; respects reduced motion (no animation added).

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A setting turns off a check the user relies on, silently | Problems and the Inspector name the checks that are off (behaviour 6); `zenmd check` prints nothing new but its flags are explicit | `says which checks are off` |
| Writing config.yml or .zenmd.yml corrupts them | the same comment-keeping writer as `SetDialect`, read-only folders refused | `TestSetCheckKeepsComments`, `TestSetCheckReadOnly` |

## Notes

- **Out of scope:** `zenmd check` running Vale (it does not today; a later
  spec can add it, and `--no-spelling` is ready for it); per-page `check:`
  in frontmatter; choosing Vale styles or rules (Vale's own `.vale.ini`).
- **Integration (done by the lead at merge):**
  - `apps/zenmark/frontend/src/shell/settings.ts`: add the Checks section
    after Markdown, under `hasFeature(api, "reader")`.
  - `apps/zenmark/frontend/src/api/{index,fake,wails}.ts`: `CheckInfo`,
    `checks`, `setCheck`; `apps/zenmark` service methods `Checks` and
    `SetCheck`; regenerate the bindings.
  - `engine/session/config.go`: the config templates show `check:` instead
    of `plugins: lint`.
  - `CHANGELOG.md`, `specs/README.md`.
- **App Store / sandbox:** none (config files the app already writes).
- **Changelog (Added):** Settings › Checks turns each check on or off, for
  all folders or this folder: spelling and style (Vale), page structure,
  links and images, and Lini figures. The same switches are `check:` keys
  in `config.yml` and `.zenmd.yml` and `zenmd check --no-structure`,
  `--no-links`, `--no-spelling` and `--no-lini` (ui/check-settings).

## Prompt

> Implement `specs/ui/check-settings/spec.md` following the rules in
> `specs/README.md`. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/ui-check-settings` on branch
> `feature/ui-check-settings`, and only in the paths under *Owns*.
>
> **Context:**
> - `check.links` (#52) is the model for a check switch: `engine/config`
>   `parseCheck`, `CheckLinks`, `CheckOptions.NoLinks`, `--no-links`.
> - `Session.SetDialect` and Settings › Markdown (`settings.ts`, the reader
>   section) are the model for writing a config switch from Settings and
>   re-rendering; reuse their writer and their switch rows.
> - Vale runs through `engine/session/lint.go` (`currentLinter`); it already
>   honours `plugins.lint`. The Lini check hook is in
>   `builtins/plugins/lini/static.go`.
> - The Settings frame and its rules are in docs/wiki/UI.md (Principles):
>   items left, details right, empty text left.
> - Shared files (settings.ts, the api files, service methods, config
>   templates) are Integration; build `checks.ts` so the lead only has to
>   register it, and test it with the fake api.
>
> **Rules:**
> - tests first, committed failing;
> - no new dependencies or downloads (`GOPROXY=off`);
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`.
>
> **Done when:**
> - every test in the table passes, and the edge cases are covered;
> - `go vet ./... && go test ./...` passes, also with `-tags addon_vale` and
>   `-tags addon_lini`; `npx tsc --noEmit && npx vitest run` passes;
> - your report lists the Integration lines and anything unverified.
