# app/updates

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 |
| Branch | `feature/app-updates` |
| Wave | 82 |
| Depends on | packaging/macos and the release workflow (signed, notarised DMG on each GitHub release; done) |
| Owns | `kit/updates/**` (new); `apps/zenmark/updates.go` and `updates_test.go` (new); `apps/zenmark/frontend/src/shell/updates.ts` and `updates.test.ts` (new); `internal/cli/update.go` and `update_test.go` (new); `docs/public/zenmd/how-tos/update-zenmark.md` (new) |

## Purpose

Zenmark keeps itself up to date. It checks for a new release, downloads it,
checks that it is ours, and installs it when the app quits. This is an assembly
feature, `updates`: a build that leaves it out has no update code paths in its
menus or Settings. The App Store build leaves it out, because the App Store
updates the app.

## Behaviour

### The feature

1. **`updates`** joins the feature list (`features:` in
   `apps/<app>/app-assembly.yml`, docs/wiki/BUILD.md).
   - It needs nothing.
   - Without it there is no menu item, no Settings section and no background
     check, and its service methods refuse ("this app is built without
     updates").
   - `features: all` includes it, except on `CHANNEL=appstore`, which removes it,
     as `newsite` is removed when there are no blueprints.
2. **Builds that can't update** still show the section and can check for a new
   version, but say why they can't install it:
   - a `dev` version;
   - an ad-hoc signature (no Team ID);
   - an app run from a DMG or from a translocated path.
   In that case the section offers **Download…**, which opens the release page.

### Checking

3. **When.** The app checks 30 seconds after launch, then every 24 hours while it
   runs. The global setting `updates.check` decides: `daily` (the default),
   `weekly` or `off`. The setting lives only in `config.yml`; it is not a
   per-folder key.
4. **On demand.** These check at once, whatever `updates.check` says:
   - the Zenmark menu › **Check for Updates…**;
   - Settings › Updates › **Check now**;
   - `zenmd update --check`.
5. **The feed.** The app fetches `update.json` and `update.json.sig` from
   `https://github.com/zenmark-org/zenmd/releases/latest/download/`.
   - It uses HTTPS only, follows at most 3 redirects, all to `github.com` or
     `*.githubusercontent.com`, times out after 15 seconds, and reads at most
     64 KB.
   - The request carries only `User-Agent: Zenmark/<version>`: no identifiers,
     no folder names.
6. **The manifest** is JSON:
   `{ "version": "0.9.1", "date": "2026-12-20", "notes": "<markdown, ≤ 4 KB>", "url": "https://github.com/zenmark-org/zenmd/releases/download/v0.9.1/Zenmark-0.9.1.dmg", "sha256": "…", "size": 123456789, "minimumSystem": "13.0" }`.
   - It is signed with Ed25519, and the signature is in `update.json.sig`
     (base64).
   - The public key is built into the app. More than one key may be built in,
     so a key can be rotated.
   - The app rejects, and reports as "the update could not be checked", a
     manifest with:
     - a bad or missing signature;
     - a version that isn't semver;
     - a `url` outside `https://github.com/zenmark-org/zenmd/releases/download/`;
     - a size over 1 GB;
     - a `minimumSystem` newer than the running macOS.
     In the last case the app says so ("needs macOS 14").
   - **No downgrade.** A version at or below the running one means "up to date".
     A version below the newest the app has ever seen (`updates.seen` in the app's
     state) is ignored, so an old manifest can't be replayed.

### Downloading

7. **`updates.download: auto|ask`** (default `auto`). With `auto` the DMG
   downloads in the background. With `ask`, Settings › Updates shows
   **Download** and the menu says "Download Zenmark 0.9.1…".
8. **Where.** The DMG goes to `~/Library/Caches/zenmark/updates/<version>/`.
   - The file's size and SHA-256 must match the manifest.
   - A mismatch deletes the file, and the next check tries again.
   - Only one download runs at a time.
   - Older versions' folders are removed.
9. **Checking the app.** The app checks the download before it says the update
   is ready:
   - The DMG is mounted read-only, hidden and without auto-open, at a random
     mount point (`hdiutil attach -nobrowse -readonly -noautoopen -mountrandom`).
   - It must hold exactly one `Zenmark.app`, which is copied to the cache with
     `ditto`. Then the DMG is detached.
   - The copied app must pass all of these:
     - `codesign --verify --deep --strict`;
     - its Team ID equals the running app's Team ID;
     - its bundle id equals the running app's;
     - its `CFBundleShortVersionString` equals the manifest's version;
     - `spctl --assess --type execute` (notarised).
   - Any failure deletes the copy and is reported. It is never installed.

### Installing

10. **Ready.** When an update is ready:
    - Settings › Updates shows "Zenmark 0.9.1 is ready", the notes, and
      **Restart now**.
    - The Zenmark menu shows **Restart to Update…**.
    - The Settings view button carries a small dot and the accessible
      description "Update ready".
11. **`updates.install: on-quit|ask`** (default `on-quit`).
    - With `on-quit`, a normal quit installs the update.
    - With `ask`, only Restart now or Restart to Update installs it.
    - Both go through the normal quit path, so unsaved pages are asked about
      first. Cancelling the quit cancels the install.
12. **How it installs.**
    - The app starts the new bundle's `zenmd` in a hidden mode,
      `zenmd __install-update <pid> <staged app> <target app>`, from the checked
      copy, then quits.
    - The helper waits for that pid to exit (at most 30 seconds), then:
      - copies the staged app next to the target as `.Zenmark.app.new`;
      - renames the target to `.Zenmark.app.old`;
      - renames `.new` to the target name;
      - removes `.old`;
      - starts the new app with `open`.
    - If a rename fails, it puts `.old` back, starts the old app, and leaves a
      note that Settings › Updates shows on the next launch.
13. **No admin prompt.** If the folder that holds the app can't be written to
    (a standard user with `/Applications` owned by an admin), the app doesn't
    install. It opens the checked DMG in Finder instead, with the note "Drag
    Zenmark to Applications to finish the update".
14. **After the update.** The new app shows the version and notes once in
    Settings › Updates ("Updated to 0.9.1"), and removes the cache.

### Command line (CLI first)

15. **`zenmd update --check`** prints `Zenmark 0.9.0 — up to date`, or
    `Zenmark 0.9.0 — 0.9.1 is available (2026-12-20)` with the notes.
    - It exits 0 when up to date, 10 when an update is available, and 1 on
      error.
    - It works in the app's `zenmd` on macOS.
16. **`zenmd update`** checks, downloads and checks the download (6–9), then
    installs it (12) when Zenmark isn't running.
    - If Zenmark is running, it tells the app, which marks the update ready
      without downloading it again, and prints "Zenmark will update when you
      quit it".
    - `--yes` skips the confirmation.
17. **The command-line-only build** (`cmd/zenmd`, including Linux) has no
    `update` command. It prints "zenmd update is part of the Zenmark app; on this
    system, download a new release from
    https://github.com/zenmark-org/zenmd/releases" and exits 2.
18. **Config keys** in `config.yml` only:
    `updates: { check: daily|weekly|off, download: auto|ask, install: on-quit|ask }`.
    `updates.seen` is app state, not config.

### Publishing (release side)

19. **The release workflow** writes `update.json` from the version, the
    CHANGELOG section's first paragraph or first 4 KB, and the DMG's URL, size
    and SHA-256.
    - It signs the manifest with the key from the repository secret
      `ZEN_UPDATE_KEY`, and attaches both files to the GitHub release.
    - A dry run signs nothing.
20. **The signing tool** is `go run ./kit/updates/cmd/sign -key-file <path> update.json`.
    It reads the private key only from a file or `ZEN_UPDATE_KEY`, never from a
    flag value.
    - `-keygen <dir>` makes a key pair for the account owner to run once. The
      public key goes into `build/update-keys.txt` (one per line), and the
      private key goes into the secret.
    - This mirrors engine/template-catalog.

## Architecture

- **`kit/updates`** (Go):
  - `manifest.go`: parsing, verification (`crypto/ed25519`), choosing a version,
    and rollback.
  - `fetch.go`: `net/http` with the limits in 5.
  - `download.go`: the cache, size and SHA-256.
  - `verify_darwin.go`: `hdiutil`, `ditto`, `codesign` and `spctl`, run with
    `exec.Command` and fixed arguments, never a shell. The running app's Team ID
    comes from `codesign -dv` of `os.Executable()`'s bundle.
  - `install_darwin.go`: the helper's steps.
  - `install_other.go`: "not available".
  - `cmd/sign`: the publishing tool.
  - No new dependencies.
  - The built-in public keys come from `build/update-keys.txt`, embedded at
    build time through a generated file or ldflags; the subagent chooses and
    says which.
- **`apps/zenmark/updates.go`:** the service.
  - Methods: `UpdateStatus()`, `CheckForUpdates()`, `DownloadUpdate()`,
    `RestartToUpdate()`.
  - Events: `updates:changed`.
  - It runs the schedule and the quit hook.
  - Every method calls `requireFeature("updates")`.
- **The frontend:** `apps/zenmark/frontend/src/shell/updates.ts` is the Settings
  › Updates section and the view-button dot.
- **`internal/cli/update.go`:** `zenmd update [--check] [--yes]` and the hidden
  `__install-update` mode, dispatched before argument parsing like
  `scriptplugins.HostArg`.

## Interfaces

```go
package updates

type Manifest struct {
    Version, Date, Notes, URL, SHA256, MinimumSystem string
    Size int64
}

type State string // "idle", "checking", "up-to-date", "available", "downloading", "ready", "error", "cannot-install"

type Status struct {
    Current, Latest string
    State           State
    Notes           string
    Error           string // plain text for the user
    Why             string // for cannot-install: "dev build", "not signed", "run from a disk image", "folder not writable"
    CheckedAt       time.Time
}

func ParseManifest(data, sig []byte, keys []ed25519.PublicKey) (Manifest, error)
func Newer(m Manifest, current, seen string) bool
func Fetch(ctx context.Context, c *http.Client, base string) (data, sig []byte, err error)
func Download(ctx context.Context, c *http.Client, m Manifest, cacheDir string, progress func(done, total int64)) (dmg string, err error)
func VerifyApp(dmg, stageDir string, want Identity) (app string, err error) // darwin
func Install(pid int, staged, target string) error                         // darwin; the helper

type Identity struct{ TeamID, BundleID, Version string }
```

```ts
// api (Wails service, feature "updates")
updateStatus(): Promise<UpdateStatus>
checkForUpdates(): Promise<UpdateStatus>
downloadUpdate(): Promise<void>
restartToUpdate(): Promise<void>
// event "updates:changed": UpdateStatus
```

CLI: `zenmd update [--check] [--yes]`.

Config: `updates.check`, `updates.download`, `updates.install`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | Feature known; all on devid; removed on appstore; services refuse without it | `kit/assembly/assembly_test.go: TestUpdatesFeature` (integration), `apps/zenmark/updates_test.go: TestRequiresFeature` |
| 2 | Cannot-install reasons: dev, ad hoc, DMG or translocated path | `kit/updates/identity_test.go: TestCannotInstall` |
| 3 | Schedule: 30 s after launch, daily, weekly, off | `apps/zenmark/updates_test.go: TestSchedule` (fake clock) |
| 4 | On-demand check ignores off | `apps/zenmark/updates_test.go: TestCheckNow` |
| 5 | HTTPS only, redirect hosts, timeout, 64 KB cap, User-Agent only | `kit/updates/fetch_test.go: TestFetchLimits` (httptest) |
| 6 | Signature, bad fields, URL prefix, size, minimum system | `kit/updates/manifest_test.go: TestParseManifest` |
| 6 | No downgrade; rollback by `seen` | `kit/updates/manifest_test.go: TestNewer` |
| 7–8 | auto and ask; cache path; size and SHA mismatch deletes; one at a time; old versions removed | `kit/updates/download_test.go: TestDownload` |
| 9 | Each check rejects (wrong team, bundle id, version, unsigned, not notarised), using the command runner faked | `kit/updates/verify_darwin_test.go: TestVerifyRejects` |
| 9 | A real round trip: a DMG made in the test with `hdiutil create` holding an ad-hoc-signed app | `kit/updates/verify_darwin_test.go: TestVerifyMountsAndCopies`, with the team check faked |
| 10 | Ready: section, menu label, dot and description | `apps/zenmark/frontend/src/shell/updates.test.ts: TestReadyState` |
| 11 | on-quit installs; ask doesn't; a cancelled quit cancels | `apps/zenmark/updates_test.go: TestQuitHook` |
| 12 | Helper: waits, swaps, restores on failure, relaunches | `kit/updates/install_darwin_test.go: TestInstallSwap`, `TestInstallRestoresOld` (temp folders and a fake `open`) |
| 13 | Folder not writable: opens the DMG instead | `apps/zenmark/updates_test.go: TestNotWritableOpensDMG` |
| 14 | Shown once after the update; cache removed | `apps/zenmark/updates_test.go: TestAfterUpdate` |
| 15–16 | `zenmd update --check` output and exit codes; `zenmd update` while the app runs | `internal/cli/update_test.go: TestUpdateCheck`, `TestUpdateWhileRunning` |
| 17 | The command-line-only build refuses | `internal/cli/update_test.go: TestUpdateNotInCLIBuild` |
| 18 | Keys in config.yml only; a `.zenmd.yml` `updates:` key is a warning | `apps/zenmark/updates_test.go: TestConfigKeys` |
| 19–20 | Sign and verify round trip; key only from a file or the environment | `kit/updates/cmd/sign/sign_test.go: TestSignRoundTrip`, `TestNoKeyFlag` |

Edge cases to cover:
- a manifest and signature from different releases;
- a `url` with `..`;
- a DMG with two apps;
- an app inside a symlinked folder;
- the network going away mid-download;
- a target path with spaces;
- a quit during download, which leaves no partial install.

## UI

- **Settings › Updates** uses the Settings frame (docs/wiki/UI.md). The left
  column has two items:
  - **This version** (right column: current version, state, last check, notes,
    and the action of the moment: Check now, Download, Restart now, or
    Download… for builds that can't install).
  - **Automatic updates** (right column: three `zen-settings-segment` choices,
    for Check (Daily, Weekly, Off), Download (Automatically, Ask) and Install
    (When I quit, Ask)).
  - States use the existing styles: empty, loading ("Checking…" with the
    existing progress line), error (the error style) and ready.
- **Menu:** Zenmark › **Check for Updates…** goes after About. It becomes
  **Restart to Update…** when an update is ready (apps/zenmark/menu.go).
- **The dot on the Settings view button** is a new pattern. There is no
  app-wide notice yet, and a dot is the quietest sign that fits "Quiet chrome".
  - It is a 6 px circle in `--fg`, at the button's top right, with
    `aria-description="Update ready"`.
  - It is the only badge the view buttons have. A later notice for anything
    else must reuse it.
- Keyboard reachable; tokens only; no motion.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A forged or replayed update | Ed25519-signed manifest with built-in keys, no downgrade, `seen` rollback check, URL prefix pinned | `TestParseManifest`, `TestNewer` |
| A swapped DMG | Size and SHA-256 from the signed manifest | `TestDownload` |
| A validly signed app from someone else | Team ID and bundle id equal the running app's; notarisation checked with `spctl` | `TestVerifyRejects` |
| Command injection through paths or versions | `exec.Command` with fixed argument lists, no shell; the version is semver-checked before it is used in a path | `TestVerifyRejects`, `TestDownload` |
| A half-installed app | Copy then rename, keep `.old` until the new app is in place, restore on failure | `TestInstallRestoresOld` |
| Privilege escalation | Never asks for admin rights; if the folder isn't writable, the user drags the app | `TestNotWritableOpensDMG` |
| Tracking | The request carries only the User-Agent with the version; `updates.check: off` stops every background request | `TestFetchLimits`, `TestSchedule` |
| A key leak | The private key is read only from a file or an environment secret, never a flag; key rotation through several built-in keys | `TestNoKeyFlag` |

## Notes

- **Out of scope:**
  - beta channel;
  - delta updates;
  - resumable downloads;
  - Linux and Windows self-update (Linux users use the release archives);
  - Sparkle, which would be a new dependency.
- **Integration (done by the lead at merge):**
  - `kit/assembly/catalog.go`: add `updates` to `knownFeatures`.
  - `kit/assembly/assembly.go`: drop `updates` when the channel is `appstore`.
  - Then run `go run ./kit/assembly/cmd/gen apps/zenmark`.
  - `apps/zenmark/app-assembly.yml`: add `updates` to `features:`.
  - `apps/zenmark/menu.go`: add Check for Updates… after About, with
    `when(has("updates"))` and the Restart to Update… label.
  - `apps/zenmark/main.go` or `service.go`: register the updates service and the
    quit hook.
  - `kit/ui/src/shell/layout.ts`: support the dot on view buttons, as one shared
    option, with a test.
  - Register the Settings › Updates section where the other sections are
    registered.
  - `internal/cli/cli.go`: send `update` to `runUpdate`, add the hidden
    `__install-update` mode, and add rows to `reference.go`. Then paste
    `zenmd help --markdown` into `cli.md`.
  - `engine/config`: add the `updates:` keys, which are global only.
  - `.github/workflows/release.yml` and `Taskfile`: build and sign
    `update.json`, then attach it and its signature (19).
  - `build/update-keys.txt`: the public key, from the account owner's
    `-keygen` run (the user runs it; the key never goes in chat).
  - docs/wiki/BUILD.md: add a feature table row.
  - docs/wiki/DISTRIBUTION.md and docs/wiki/UPDATES.md: the key, the secret, each release, rotation.
  - `docs/public/zenmd/how-tos/index.md`: add a link to the how-to.
- **Before the first release with updates:**
  - the user makes the key pair and adds `ZEN_UPDATE_KEY` as a repository
    secret;
  - the first updatable release is the one after the first release that ships
    this feature, because older apps don't check.
- **App Store / sandbox:** the feature is removed on `CHANNEL=appstore`.
- **Changelog:** Added: Zenmark updates itself: it checks for a new release
  each day, downloads it, checks its signature, Team ID and notarisation, and
  installs it when you quit. Settings › Updates, Zenmark › Check for Updates…
  and `zenmd update [--check]`; `updates.*` in config.yml (app/updates).

## Prompt

> Implement `specs/app/updates/spec.md` following the rules in
> `specs/README.md`. Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/app-updates` on branch
> `feature/app-updates`, and only on the paths in Owns.
>
> **Context:**
> - Read CLAUDE.md, docs/wiki/BUILD.md (features), docs/wiki/DISTRIBUTION.md
>   (how releases are signed and published) and docs/wiki/UI.md (the Settings
>   frame).
> - Read `specs/engine/template-catalog/spec.md` for the Ed25519 signing
>   pattern to mirror.
> - See how a feature is enforced (`requireFeature` in `apps/zenmark`, `has()`
>   in the frontend and the menu) and how a Settings section is built
>   (`kit/ui/src/shell/settings.ts`, e.g. `apps/zenmark/frontend/src/shell/pluginhelp.ts`).
> - The hidden helper mode follows `scriptplugins.HostArg` in `cmd/zenmd/main.go`
>   and the root `main.go`.
> - Everything under Integration is the lead's. Test your packages directly,
>   with fakes for the clock, the HTTP server (`httptest`) and the command
>   runner.
>
> **Rules:**
> - Tests first, committed failing, then the code.
> - No new dependencies or downloads. The tests use `httptest` and local
>   files; they never fetch from GitHub.
> - Never launch the app, run `task install`, `task package` or `task release`,
>   start servers outside tests, push, or touch `main`.
> - Never touch `/Applications` or `~/Library/Application Support/zenmark`. The
>   tests install into temporary folders only.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout before the Go tests.
> - Never generate or commit a real signing key. Tests make throwaway keys in
>   memory.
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
> - the exact integration lines, including the release workflow step;
> - anything you could not verify. Say that a real install from a GitHub
>   release can only be tried after two signed releases.
