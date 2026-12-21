# The template catalog

Blueprints and page templates can be published and installed apart from the app.
The design is in `specs/engine/template-catalog/spec.md`. This page is the short
reference for what works today (phase 1: local archives and folders; the network
comes in phase 2).

## A pack

One blueprint or one page template, as a `.tar.gz` that holds one folder, `<id>/`:

- a blueprint has `blueprint.yml` (and any files it copies);
- a page template has only `template.yml`.

A pack is data, never code. Allowed files: `.yml .yaml .md .txt .png .jpg .jpeg .gif .webp .svg`
(`.DS_Store` is skipped). Anything else refuses the whole pack.

Every archive and folder goes through the same rules before anything is written:
no `..` or absolute paths, no links, devices or FIFOs, at most 500 entries, 5 MB packed and
unpacked, 1 MB a file, no duplicate or case-only duplicate names, exactly one top-level folder
whose name is the manifest's `id`. It is unpacked into a scratch folder, its manifest is
checked, and only then is it installed (`sitetemplates.InstallFrom`).

## Installing and updating

- An untouched copy (its fingerprint matches the install) is replaced in place.
- An edited copy is never touched: the new version goes to `<id>.new` (`<id>.yml.new`).
- The record `.zen-templates.yml` keeps each id's `version` and `source`.
- The same or an older version is refused; `--force` allows it.
- A blueprint's `templates:` are installed too when they are found beside it
  (`<id>-<version>.tar.gz` or `<id>/` in the same folder, or in a `pages/` folder).

## Commands

| Command | |
|---|---|
| `zenmd catalog install <path> [--yes] [--force] [--entry <file.json>]` | A local folder or `.tar.gz`. It is unsigned, so it asks (default no) or takes `--yes`. `--entry` checks the archive's size, SHA-256, id, kind and version against an index entry. |
| `zenmd catalog pack <folder> -o <dir> [--zen <range>] [--url-prefix <https://…/>] [--changes <text>]` | Checks the folder and writes `<id>-<version>.tar.gz` (the same bytes every time) and `<id>-<version>.json`, its index entry. |
| `zenmd catalog index <dir> -o <index.json> [--sign-key-file <file>] [--source <name>]` | Builds the catalog from the entries in `<dir>` (each archive must be there and match) and signs it. |
| `zenmd catalog list --installed [--json]` | What is installed, its version, source and state (up to date or edited). |

## The catalog format

`index.json`, with the signature beside it as `index.json.sig` (base64 of the Ed25519
signature over the exact bytes of `index.json`):

```json
{
  "schema": 1,
  "source": "acme",
  "generated": "2026-11-22T18:00:00Z",
  "packs": [
    { "id": "techdocs", "kind": "blueprint", "version": "2.4.0", "name": "…",
      "requires": { "zen": ">=0.7.0", "layouts": ["docs"], "plugins": ["codeblock"], "templates": ["how-to"] },
      "url": "https://…/techdocs-2.4.0.tar.gz", "sha256": "…", "size": 18234, "changes": "…" }
  ]
}
```

`requires.zen` is a range of comparators (`>=0.7.0`, `>=0.7.0 <1.0.0`, `0.8.0`). The newest
version whose range matches this build and whose layouts and plugins are all present is chosen;
a newer one that does not fit is reported with the reason and never installed. A reader accepts
up to two public keys (`ed25519:<base64>`), the current and the next, so a key can be rotated.

## Signing

The private key is never a flag value. `zenmd catalog index` reads it only from
`--sign-key-file <file>` or the `ZEN_CATALOG_KEY` environment variable (base64 of the 64-byte
private key or its 32-byte seed), refuses `--sign-key <value>` and similar, and never prints it.
Keep it out of chat and out of git; in CI it is a repository secret. Without a key the catalog
is written unsigned, and a source without a key needs the user's confirmation.
