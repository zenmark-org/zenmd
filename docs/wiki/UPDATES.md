# App updates

How Zenmark updates itself, and what the maintainer sets up and does for each
release. The spec is specs/app/updates; the user's side is
docs/public/zenmd/how-tos/update-zenmark.md.

## How it works

1. Each GitHub release carries two extra files: `update.json` (version, date,
   notes, the DMG's address, size and SHA-256, the minimum macOS) and
   `update.json.sig`, its Ed25519 signature.
2. The app fetches both from
   `https://github.com/zenmark-org/zenmd/releases/latest/download/`, 30 seconds
   after launch and then daily (`updates.check` in `config.yml`).
3. It checks the signature against the public keys built into the app, refuses
   a downgrade or a replayed old manifest, and refuses a DMG address outside
   this repository's releases.
4. It downloads the DMG to `~/Library/Caches/zenmark/updates/<version>/` and
   checks its size and SHA-256.
5. It mounts the DMG read-only, copies `Zenmark.app` out, and checks it with
   `codesign --verify --deep --strict`, the same Team ID and bundle id as the
   running app, the version in the manifest, and `spctl` (notarised).
6. On quit, a helper (`zenmd __install-update`, from the new app) swaps the
   bundle: `.Zenmark.app.new` in, the old one kept as `.Zenmark.app.old` until
   the new one is in place, then removed. On failure the old app is put back.
   If the app's folder isn't writable, the app opens the DMG for the user
   instead. It never asks for admin rights.

The feature is `updates` in `apps/zenmark/app-assembly.yml`. The App Store
build leaves it out (`CHANNEL=appstore`), since the App Store updates the app.

## Set up the key (once)

The update key is an Ed25519 key of its own. It is not the Developer ID
certificate. Do this on a Mac you trust, never in a chat or an issue.

1. Make the pair outside the repository:

   ```sh
   go run ./kit/updates/cmd/sign -keygen ~/zenmark-update-key
   ```

   It writes `update-key.private` (mode 0600) and `update-key.public`.

2. Put the line of `update-key.public` in `build/update-keys.txt`, below the
   comments, and commit it. The Taskfile builds it into every app with
   `-ldflags` (`kit/updates.keyList`).

3. Add the content of `update-key.private` as the repository secret
   `ZEN_UPDATE_KEY`:

   ```sh
   gh secret set ZEN_UPDATE_KEY -R zenmark-org/zenmd < ~/zenmark-update-key/update-key.private
   ```

4. Keep a backup of the private key off the repository, for example in a
   password manager. Losing it means a new key, and apps that only know the
   old key can't take updates signed with the new one: their users would have
   to download one release by hand.

Without a key in `build/update-keys.txt`, a build checks but rejects every
manifest and says "updates are not set up in this build".

## Each release

Nothing extra to do. The release workflow (`.github/workflows/release.yml`,
step "update manifest") runs `task release:update` after the DMG is built:

- it writes `bin/update.json` from the DMG and the CHANGELOG section (its first
  paragraph, or its first 4 KB), with `minimumSystem` from
  `LSMinimumSystemVersion` in `build/darwin/Info.plist`;
- it signs it into `bin/update.json.sig` with `ZEN_UPDATE_KEY`;
- `task release:publish` attaches both to the GitHub release.

A manual run of the workflow is a dry run and signs nothing. A tag run without
`ZEN_UPDATE_KEY` warns and publishes no manifest, so nobody is offered that
release.

To do it by hand (for example to re-sign a release):

```sh
task release:update VERSION=0.9.1 UPDATE_KEY_FILE=~/zenmark-update-key/update-key.private
gh release upload v0.9.1 bin/update.json bin/update.json.sig --clobber
```

The manifest points at the release's own DMG, so the DMG must be the
signed, notarised and stapled one already on the release.

## Check that it works

- `zenmd update --check` in the app's `zenmd` prints the running and the latest
  version (exit 0 up to date, 10 an update available, 1 an error).
- Settings › Updates shows the state, the last check and any error.
- The first release with this feature only starts the chain: apps before it
  never check. The first real update is from that release to the next one.
- A `dev` build or an ad-hoc signed build can check but never installs; it
  offers Download… (the release page) instead.

## Rotate the key

1. Make a new pair (as above) and add its public line to
   `build/update-keys.txt`, next to the old one.
2. Release, still signing with the old key. Apps from this release trust both
   keys.
3. Set `ZEN_UPDATE_KEY` to the new private key for the next release.
4. Some releases later, when few users are left on older versions, remove the
   old public line.

If the private key leaks, rotate at once and say so in the release notes.
A leaked key alone can't push a fake update: the app also requires the DMG to
come from this repository's releases, be signed with our Team ID and be
notarised.

## When something goes wrong

| What you see | Likely cause |
|---|---|
| "updates are not set up in this build" | `build/update-keys.txt` has no key, or the build didn't use the Taskfile |
| "the update could not be checked" | `update.json.sig` missing or signed with a key the app doesn't know; or the DMG address isn't under `releases/download/` |
| The latest release isn't offered | it is a draft or pre-release (`latest` skips them), or no manifest was published (no `ZEN_UPDATE_KEY` on the tag run) |
| "needs macOS …" | the manifest's `minimumSystem` is newer than the user's macOS |
| The download is refused | the DMG on the release was replaced after the manifest was made; run `task release:update` again |
| "Drag Zenmark to Applications to finish the update" | the app's folder isn't writable by the user (a standard account) |
| An install failed | the old app was put back; the note is in `~/Library/Caches/zenmark/updates/install-note.txt` and in Settings › Updates |
