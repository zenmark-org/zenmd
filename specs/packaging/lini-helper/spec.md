# packaging/lini-helper

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (PATCH-sized for users: the `lini` add-on works without installing the tool; no new flag or key) |
| Branch | `feature/packaging-lini-helper` |
| Wave | 76 (after plugins/lini-export-wiring and the Lini add-on turned on in the assembly) |
| Depends on | packaging/macos (resources.yml, `build/darwin/resources`), kit/addons, plugins/lini-export-wiring |
| Owns | `build/darwin/resources/` (main.go + test), `resources.yml` (the `lini` entry), `docs/wiki/BUILD.md` (the helpers section), this spec |

## Purpose

Zenmark bundles `lini` in `Contents/Helpers`, as it bundles Vale, so Lini
figures export as SVG images without the user installing anything. Lini
publishes no binaries, only its source on crates.io, so `task package`
builds it from a pinned source tarball with `cargo`.

## Behaviour

### A helper built from source

1. A `resources.yml` entry may have a `build:` block instead of `sha256:`
   and `fetch:`. It names a source tarball (`url`, `sha256`), the folder in
   it (`dir`), the cargo binary (`bin`), the Rust target per architecture
   (`targets`), and the licence files to bundle (`licenses`, members of the
   tarball). An entry with both `build:` and `fetch:` or `sha256:` is
   invalid, and so is a `build:` without one of its fields; `-validate`
   reports it with its line.
2. With `-fetch` (`task darwin:fetch:helpers`, run by `task package`), a
   build entry of an add-on in the build is made for each architecture:
   - the tarball is downloaded (https:// or file://, the same size limit),
     its sha256 is checked, and it is extracted under
     `build/darwin/helpers/src/` (no member may leave that folder: no `..`,
     absolute paths or links);
   - `cargo build --release --locked --target <triple> --bin <bin>
     --manifest-path <dir>/Cargo.toml --target-dir build/darwin/helpers/target`
     runs with no shell; `--locked` makes cargo use the crate's own
     `Cargo.lock` and fail if it would change;
   - the binary is copied to the entry's `path` for that architecture, and
     a stamp file next to it (`<path>.built`) records the tarball's sha256
     and the target.
3. A helper whose stamp matches the entry (same tarball sha256, same
   target) and whose binary exists is not built again.
4. Without `cargo` on PATH, `-fetch` fails for that entry with
   `lini: building it needs Rust (cargo); install it from rustup.rs, or
   build without the lini add-on (ADDONS=vale)`. A missing Rust target
   (cargo's "target may not be installed") fails with
   `lini: rustup target add <triple>`. Nothing is downloaded by the tool
   for Rust itself.
5. Bundling (`-dest`) treats a build entry like any other: the binary must
   exist at `path`, and its stamp must match the entry (in place of the
   sha256 check of downloaded helpers); otherwise it fails before copying
   anything, naming `task darwin:fetch:helpers`. With `-arch universal`
   both architectures are built and merged with `lipo`, as now.
6. The licence notice `Resources/licenses/<name>.txt` is the `licenses`
   members joined in order, each under a line with its path in the tarball.
7. An entry of an add-on that is not in the build is not built, checked or
   bundled (as `addon:` does today).

### The lini entry

8. `resources.yml` gains:

   ```yaml
   - name: lini # Lini 1.1.1 diagram compiler (MIT), used by addons/lini
     addon: lini
     path:
       darwin-arm64: build/darwin/helpers/arm64/lini
       darwin-amd64: build/darwin/helpers/amd64/lini
     build:
       url: https://static.crates.io/crates/lini/lini-1.1.1.crate
       sha256: 28ecdb8d0a79ffccb5fd2d2a231c40e9648b6c799e934dc5b13c8364b86277b1
       dir: lini-1.1.1
       bin: lini
       targets:
         darwin-arm64: aarch64-apple-darwin
         darwin-amd64: x86_64-apple-darwin
       licenses: [lini-1.1.1/LICENSE, lini-1.1.1/LICENSES/google-sans, lini-1.1.1/LICENSES/google-sans-code, lini-1.1.1/LICENSES/phosphor]
   ```
9. The packaged app finds its own `lini` first (`addons/lini` already looks
   in `Contents/Helpers/lini` after `$ZEN_LINI`), so Settings › Add-ons
   shows `lini 1.1.1 at …/Zenmark.app/Contents/Helpers/lini`.

## Architecture

- `build/darwin/resources/main.go`: `entry` gains `Build *buildSpec`;
  `validate` accepts either a pinned binary (`sha256`, optional `fetch`)
  or a `build`; `fetchAll` calls `buildOne` for build entries; `verify`
  checks the stamp for them. Running cargo goes through a package
  variable (`runCargo`) so tests use a fake.
- `resources.yml`: the entry of behaviour 8.
- `build/darwin/Taskfile.yml` is unchanged: `package` already runs
  `fetch:helpers` with the build's ADDONS and architecture.
- `docs/wiki/BUILD.md`: the helpers section says how a build entry works,
  that packaging with the `lini` add-on needs Rust (rustup, and
  `rustup target add x86_64-apple-darwin` for universal builds), and
  `ADDONS=vale` to package without it.

## Interfaces

```go
// build/darwin/resources
type buildSpec struct {
    URL      string            `yaml:"url"`
    SHA256   string            `yaml:"sha256"`
    Dir      string            `yaml:"dir"`
    Bin      string            `yaml:"bin"`
    Targets  map[string]string `yaml:"targets"`  // "darwin-arm64": "aarch64-apple-darwin"
    Licenses []string          `yaml:"licenses"` // members of the tarball
}

// runCargo runs cargo with args in dir; tests replace it.
var runCargo = func(dir string, args ...string) ([]byte, error)
```

```text
<path>.built   one line: "<tarball sha256> <rust target>"
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | a valid build entry; build with fetch or sha256, missing fields, an unknown arch in targets | `build/darwin/resources/resources_test.go: TestBuildEntryValid`, `TestBuildEntryInvalid` (table) |
| 2 | fetch downloads (file://), checks the sha256, extracts, runs cargo with the exact args, copies the binary, writes the stamp | `TestBuildFetch` (fake `runCargo` writes the binary into the target dir) |
| 2 | a tarball with `..`, an absolute path or a link is refused | `TestBuildTarballEscapes` |
| 2 | a wrong tarball sha256 builds nothing | `TestBuildWrongSHA` |
| 3 | a matching stamp skips the build; another sha256 or target rebuilds | `TestBuildStampSkips`, `TestBuildStampStale` |
| 4 | no cargo, and a missing target, give the two messages | `TestBuildNoCargo`, `TestBuildMissingTarget` |
| 5 | bundling checks the stamp, fails before copying with a stale or missing one, and copies otherwise; universal builds both | `TestBuildBundle`, `TestBuildBundleStale`, `TestBuildUniversal` (fake `lipo` as the existing universal tests do) |
| 6 | the licence notice joins the members in order with their paths | `TestBuildLicenses` |
| 7 | an add-on not in the build is not built | `TestBuildAddonGated` |
| 8 | the real resources.yml validates, with lini in it | `TestManifestValid` (existing, extended) |

Edge cases to cover: a `build:` entry and a pinned entry in the same
manifest; cargo failing (its output is in the error, cut to its last
lines); a `dir` that is not in the tarball; a target folder left from an
older build.

## UI

None. Settings › Add-ons already shows the tool's version and path (behaviour 9).

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A changed source tarball on crates.io | the tarball's sha256 is pinned; a mismatch builds nothing | `TestBuildWrongSHA` |
| Changed dependencies | `cargo build --locked` uses the crate's `Cargo.lock`; cargo checks every crate's checksum against the registry | `TestBuildFetch` (asserts `--locked`) |
| A tarball that writes outside its folder | members with `..`, absolute paths or links are refused | `TestBuildTarballEscapes` |
| Arguments passed to a shell | cargo runs through `exec.Command` with an argument list, never `sh -c` | `TestBuildFetch` (fake records argv) |
| Build scripts of the crate's dependencies run while packaging | the same trust as `cargo install lini` on the developer's Mac, limited to the pinned versions; noted in BUILD.md | none (documented) |

## Notes

- **Out of scope:** CI packaging (CI release signing is still deferred; CI
  will need Rust and both targets when it packages with the lini add-on);
  Windows and Linux helpers; checking the built binary's sha256 (a rebuild
  is not byte-for-byte the same, so the stamp records the source instead).
- **Integration (done by the lead at merge):** none expected beyond
  `CHANGELOG.md` and `specs/README.md`; the lead runs `task package` (the
  first real cargo build, about a minute) and checks
  `bin/Zenmark.app/Contents/Helpers/lini --version`.
- **App Store / sandbox:** the App Store build refuses the lini add-on
  (plugins/lini-export-wiring), so it bundles nothing new.
- **Changelog (Added):** Zenmark bundles `lini` 1.1.1 in the app, built from
  its pinned crates.io source while packaging, so Lini figures export as
  images without installing the tool (packaging/lini-helper).

## Prompt

> Implement `specs/packaging/lini-helper/spec.md` following the rules in
> `specs/README.md`. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/packaging-lini-helper` on branch
> `feature/packaging-lini-helper`, and only in the paths under *Owns*.
>
> **Context:**
> - `build/darwin/resources/main.go` already verifies, fetches (a pinned
>   tarball and member) and bundles helpers, gated by `addon:`; Vale's entry
>   in `resources.yml` is the model. Extend it with `build:` entries; keep
>   the existing behaviour and tests unchanged.
> - The lini crate is `https://static.crates.io/crates/lini/lini-1.1.1.crate`
>   (a .tar.gz), sha256 `28ecdb8d…77b1` (full value in behaviour 8). Its
>   members are under `lini-1.1.1/`, with its own `Cargo.lock`.
> - `addons/lini` already looks for `Contents/Helpers/lini`; do not change it.
>
> **Rules:**
> - tests first, committed failing; tests use `file://` tarballs made in
>   the test and a fake `runCargo`, never the network or the real cargo;
> - no new dependencies or downloads (`GOPROXY=off`); do not run
>   `task darwin:fetch:helpers` or `task package` (they download and build
>   lini: the lead does that at merge);
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`.
>
> **Done when:**
> - every test in the table passes, and the edge cases are covered;
> - `go vet ./... && go test ./...` passes, and
>   `go run ./build/darwin/resources -manifest resources.yml -arch universal -validate` passes;
> - your report lists anything unverified (the real cargo build is).
