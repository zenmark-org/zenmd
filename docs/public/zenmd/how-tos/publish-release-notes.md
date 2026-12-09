# Publish release notes

Turn your `CHANGELOG.md` into release pages: one page for each version, and one draft for the changes not yet released.

## Before you start

Your changelog follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Each version is a level-2 heading with a semver version and an ISO date, such as `## [1.2.0] - 2026-11-25`. The changes not yet released go under `## [Unreleased]`.

## Steps

1. Run the command in your workspace folder:
   ```sh
   zenmd release import
   ```
   This reads `CHANGELOG.md` and writes `releases/v1.2.0.md` for each version. The changes under `[Unreleased]` go to `releases/unreleased.md`, a draft that exports leave out unless you include drafts.
2. See what it would do first, if you like:
   ```sh
   zenmd release import --dry-run
   ```
   It lists what it would write, update or remove, and writes nothing.
3. Run it again after each release. Pages that changed are updated. Pages that did not change are left as they are.

Each line of the report says what happened to one page: `wrote`, `updated`, `unchanged`, `kept (edited by hand)` or `removed`. A line at the end gives the counts. Problems with the changelog, such as a version that is not semver or a heading with no date, go to stderr, and that section is skipped.

## Choose the files

Both defaults can be set. Give a different changelog and folder on the command line:

```sh
zenmd release import docs/HISTORY.md --folder docs/releases
```

Or set them in `.zenmd.yml`. Both paths are relative to the workspace:

```yaml
releases:
  changelog: CHANGELOG.md
  folder: releases
```

A flag wins over `.zenmd.yml`. The folder must be inside the workspace.

## Edit a page by hand

A page the command wrote has `generated: zenmd release import` in its frontmatter, and a `source-hash` of its text. If you change the text of a page, the command sees that the hash no longer matches and keeps your page. The report says `kept (edited by hand)`.

- To take the changelog's text back for pages you edited, run `zenmd release import --force`.
- A page without `generated:` is never touched, even with `--force`. To write your own page for a version, remove the `generated:` line.
- You can edit the frontmatter, such as adding `name:`. The command still sees the page as unedited and rewrites the frontmatter it owns.

## List the releases

Put these two markers in `releases/index.md`, where the list should go:

```md
<!-- generated: zenmd release import -->
<!-- end generated -->
```

Each run fills in the list between them, newest version first. The unreleased page comes first when there is one. Without the markers, the index is not touched, and the run tells you how to add them.

## Troubleshooting

- **A version is missing:** look for a warning on stderr. The heading needs a semver version and a date, and each version may appear once.
- **A link is broken:** relative links in the changelog are rewritten to work from the releases folder. Check that the link works from the changelog's folder.
- **"is not inside" error:** the folder must be inside the workspace. Links that lead out of it are followed before the check.
