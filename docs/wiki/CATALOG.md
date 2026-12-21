# The template catalog

Blueprints and page templates can be published and installed apart from the app.
The design is in `specs/engine/template-catalog/spec.md`. This page is the short
reference for what works today (phase 1: local archives and folders; phase 2: sources, check,
install by id, update, use-new, keep-mine, diff; Zenmark's own screens come in phase 3).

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
| `zenmd catalog list [--available\|--installed\|--outdated] [--json]` | id, kind, installed and newest fitting version, source and state. `--installed` needs no catalog; the others read the cache of the last check. |
| `zenmd catalog search <words>` | Packs whose id, name or description has every word. |
| `zenmd catalog show <id>` | The entry, what it needs, what changed, and the files of the installed copy. |
| `zenmd catalog check` | Fetches the catalogs now. Exit 0: nothing outdated. Exit 10: updates exist. |
| `zenmd catalog install <id>[@<version>] [--source <name>] [--force]` | Download, check, install, plus the blueprint's page templates from the same source. |
| `zenmd catalog install <path> [--yes] [--force] [--entry <file.json>]` | A local folder or `.tar.gz`. It is unsigned, so it asks (default no) or takes `--yes`. `--entry` checks the archive's size, SHA-256, id, kind and version against an index entry. |
| `zenmd catalog update <id>…\|--all [--dry-run]` | Untouched copies in place, edited copies to `<id>.new`, deleted ones stay deleted. |
| `zenmd catalog use-new <id>` / `keep-mine <id>` | The two answers to an edited copy's `.new`. |
| `zenmd catalog diff <id>` | Files added, removed and changed between your copy and `<id>.new`, with a line diff for text files. |
| `zenmd catalog sources` | Lists the sources: address, signed or not, on or off, last check. |
| `zenmd catalog sources add <name> <url> --key ed25519:<key>\|--unsigned` | Adds a source to `catalog.sources` in `config.yml`. |
| `zenmd catalog sources remove\|off\|on <name>` | Removes a source, or turns it off or on (the official one only off or on). |
| `zenmd catalog pack <folder> -o <dir> [--zen <range>] [--url-prefix <https://…/>] [--changes <text>]` | Checks the folder and writes `<id>-<version>.tar.gz` (the same bytes every time) and `<id>-<version>.json`, its index entry. |
| `zenmd catalog index <dir> -o <index.json> [--sign-key-file <file>] [--source <name>]` | Builds the catalog from the entries in `<dir>` (each archive must be there and match) and signs it. |

`zenmd templates update` keeps working as before for page templates; it is not routed through
`catalog update` yet.

## Sources

Only the user's `config.yml` has them; in a folder's `.zenmd.yml` the `catalog:` key is ignored with a
note in Problems.

```yaml
catalog:
  check: weekly            # daily | weekly | never; how often Zenmark looks (the CLI looks only when asked)
  sources:
    - name: official       # always there; only `off: true` can be set, never the address or the key
      off: true
    - name: acme
      url: https://templates.acme.example/
      key: "ed25519:BASE64…"
    - name: mine
      url: https://mine.example/
      unsigned: true       # no key: used only because you confirmed it (zenmd catalog sources add … --unsigned)
```

- The address must be https. A source is the folder that holds `index.json` and `index.json.sig`.
- A source needs a `key` or `unsigned: true`; one with neither is not used (a note says why).
- The official source's address is built in, and so are its keys, in `engine/catalog/keys.go`: two
  slots, the current and the next, so a key can be rotated with no app update between. **No key
  exists yet**: both slots are empty placeholders, and the official source answers "no key built in
  yet" instead of accepting a catalog nobody signed. The key pair is made in phase 4.
- Items of an unsigned source are marked Unsigned in lists.
- Names use lower case letters, digits and `-` (the name is also the folder in the cache).

## Checking

- A check asks for `index.json` and, for a signed source, `index.json.sig`, and nothing else.
- HTTPS only; redirects only over HTTPS and at most 5; no cookies; `User-Agent: zen/<version>`;
  a download stops at the size the signed index declares, plus one byte.
- A catalog is accepted only if its signature matches one of the source's keys, and its `generated`
  is not older than the last accepted one (rollback protection). It is cached in
  `<user cache dir>/zen/catalog/<source>/`: `index.json`, `index.json.sig` and `state.json` (the
  last `generated`, the last check, and the versions you chose to keep your copy against).
- A failed check (no network, a bad signature, an older catalog) uses the cache and says so.
- `check: never` makes a scheduled check never due (`catalog.Due`); a command you run is "asking".
- Installing a version lower than the installed one, or the same one again, needs `--force`.

## Installed, bundled and downloaded copies are one set

- A built-in copy counts as the official source at its version. When the official catalog lists a
  newer fitting version, `update` replaces an untouched copy in place; start-up's
  `sitetemplates.Install` keeps working with no network, and a newer bundled version also replaces
  an untouched downloaded copy. Whichever is newer wins.
- A template you deleted is not installed again by `update`; `install <id>` brings it back.
- Folders made from a blueprint are never touched.

## States

`up to date`, `update` (a newer version fits), `edited` (you changed the copy, so it is never
replaced; the update goes to `<id>.new`), `available` (listed, not installed), `needs Zenmark 0.9`
(only newer versions exist and they need more than this build has), `deleted`.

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
