# plugins/openapi

| | |
|---|---|
| Status | specified |
| Target version | 0.9.0 (MINOR: a new built-in, a blueprint option and a page template) |
| Branch | `feature/plugins-openapi` |
| Wave | 73 |
| Depends on | plugins/table (reading a file of the folder), plugins/diagram-files (`/` from the folder's root, `plugins.FileRef`), engine/templates-blueprints (sections, page templates, `--set`) |
| Owns | `builtins/plugins/openapi/` (new: `openapi.go`, `parse.go`, `render.go`, `*_test.go`, `testdata/`, `assets/openapi.css`, `assets/openapi.js`, `assets/openapi.test.ts`), `builtins/pagetemplates/api-reference.yml`, the `api` section of `builtins/blueprints/techdocs/blueprint.yml` and its example files, `when:` on blueprint sections in `engine/sitetemplates/sections.go` (+ test), `docs/public/zenmd/reference/plugins/openapi.md`, `examples/showcase/plugins/openapi.md` + `examples/showcase/plugins/petstore.yaml`, this spec |

## Purpose

An API documented the way Swagger UI does it, from the OpenAPI file the
project already has: every endpoint grouped by tag, with its method, path,
parameters, request body, responses, schemas and examples, readable in the app,
in a built site and in print. The techdocs blueprint gets an optional API
section that uses it (zenmark-org/zenmd#41).

```markdown
:::openapi{file=/api/openapi.yaml}
:::
```

## Behaviour

### Writing it

1. **The block.** `:::openapi{file=path}` (MyST: ```` ```{openapi} path ````)
   reads an OpenAPI **3.0 or 3.1** document, JSON or YAML, from the folder:
   - the path is relative to the page, or from the folder's root with `/`, as
     the diagram files are; it is read through `ctx.ReadFile`, so it stays in
     the folder;
   - the body is empty, or holds an intro shown above the reference.
2. **Options**, all optional:

   | Option | What it does | Default |
   |---|---|---|
   | `tag` | only the operations with this tag (comma-separated for several) | all |
   | `operation` | only one operation, by `operationId` or `METHOD /path` | all |
   | `schemas` | show the Schemas section (`true`, `false`, or names) | `true` when the whole file is shown |
   | `expand` | operations open at first: `none`, `all`, or `list` (only the first) | `none` |
   | `info` | show the title, version, description and servers | `true` when the whole file is shown |

   So one page can hold the whole API, or a page per tag
   (`:::openapi{file=/api/openapi.yaml tag=pets}`), or one operation inside a
   how-to. An unknown option warns, as every built-in does (#55).
3. **Swagger 2.0** files are not converted: the block shows one warning,
   "openapi: Swagger 2.0 is not supported; convert the file to OpenAPI 3", and
   the file's `info.title` only.

### What it shows

4. **Info** (when shown): the API title and version, the description
   (CommonMark, rendered through `ctx.Markdown` so it is sanitised), contact
   and licence lines, and the servers as a list of URLs with their
   descriptions.
5. **Operations, grouped by tag** in the order of the file's `tags` list, then
   tags in first-use order, then "Other" for untagged ones. Each group has the
   tag as an H2 and its description. Each operation is a `<details>` row:
   - the summary line: the method (an uppercase mono badge), the path in mono
     with `{params}` emphasised, the summary, and "Deprecated" when it is;
   - opened: the description, then **Parameters** (a table: name, in, type,
     required, description, default and example; grouped path, query,
     header, cookie), **Request body** (per media type: the schema and the
     example), **Responses** (per status code: the description, headers, the
     schema and the example), **Security** (the scheme names and scopes);
   - each operation has an anchor `op-<operationId>` (or a slug of method and
     path), so links and the page's contents can point at it, and Find and
     folder search see its text.
6. **Schemas** are shown as a tree, not raw JSON: property name, type
   (with format, enum values, `nullable`, array item types), required marker,
   description, default and constraints (min/max, pattern). `allOf` is
   merged; `oneOf`/`anyOf` show "one of" with each choice. A `$ref` to a
   component shows its name as a link to the Schemas section and opens
   inline on request; a cycle shows the name and "(recursive)" instead of
   expanding.
7. **Examples:** an operation's `example`/`examples` are shown as code blocks
   (JSON or YAML as written) through the codeblock plugin's highlighting.
   When none is given, an example is generated from the schema (types,
   formats, enums, defaults; arrays with one item; recursion stops at depth
   4) and labelled "Generated example".
8. **References:** `$ref` inside the file (`#/components/...`) and to other
   files of the folder (`schemas/pet.yaml#/Pet`) are resolved, read through
   `ctx.ReadFile`. A `$ref` to a URL is never fetched: it shows its target as
   text with a warning. A missing target warns and shows the reference.
9. **The Schemas section** (when shown) lists every component schema, in
   name order, each with its anchor `schema-<name>`.

### In the page

10. **No script is needed to read it.** The reference is rendered in Go as
    HTML: it reads in a feed, in print and with scripts off; `<details>`
    opens and closes by itself.
11. **The script** adds, when it runs:
    - a filter field above the operations ("Filter by path, method or
      summary"), which hides non-matching rows and empty tag groups;
    - Expand all / Collapse all buttons;
    - a Copy button on each path and example (the kit's copy pattern);
    - opening the operation named by the URL's fragment, and updating the
      fragment when one is opened.
12. **No "Try it out".** The page never sends requests to the API's servers:
    out of scope here (see Notes).
13. **Print** opens every operation and hides the filter and buttons.

### Checking it

14. `zenmd check` and the Problems console report, for each `openapi` block:
    a file that is missing, unreadable, over 10 MB or not OpenAPI 3; a `$ref`
    that resolves to nothing; an operation option that matches nothing; and
    duplicate `operationId`s. The file itself is not validated against the
    whole OpenAPI schema (a non-goal: other tools do that).
15. **Live reload:** editing the OpenAPI file re-renders the open page (the
    watcher passes `.yaml`, `.yml` and `.json` since #57).

### The techdocs blueprint

16. **Sections can be optional.** A blueprint section may say
    `when: <ask key>`; the section, its index and its pages are created only
    when that answer is `true`/`yes`. An `ask:` entry may have
    `type: boolean` (the app shows a checkbox, the CLI takes
    `--set api=true`).
17. **The API section** of techdocs: `ask: { api: { label: "Add an API
    reference (OpenAPI)", type: boolean, default: false } }` and a section
    `api` (folder `api/`, template `api-reference`, `when: api`) whose pages
    are `index.md` (landing, "Every endpoint, from the OpenAPI file") and
    `reference.md` with `:::openapi{file=/api/openapi.yaml}`, plus a small
    example `api/openapi.yaml` (two tags, four operations, two schemas) for
    the user to replace.
18. **The `api-reference` page template:** a title, one paragraph saying
    what the API is for and where its file lives, and the `openapi` block.
    The structure check asks for one `openapi` block (a warning when
    missing).

## Architecture

- **Go** (`builtins/plugins/openapi`):
  - `parse.go`: decodes JSON or YAML (`gopkg.in/yaml.v3`, already a
    dependency) into a small internal model (`Doc`, `Operation`, `Param`,
    `Body`, `Response`, `Schema`), resolves `$ref` with a visited set and a
    depth limit, merges `allOf`. No new dependency: no OpenAPI library.
  - `render.go`: the model to HTML with the plugin kit's classes
    (`.zen-block`, tables as the table plugin draws them, codeblocks through
    the codeblock plugin's highlighter).
  - `openapi.go`: the block (options, `plugins.FileRef`-style path
    resolution, warnings), the check hook, and the MyST argument.
- **JS** (`assets/openapi.js`): filter, expand/collapse, copy, fragment; it
  touches only its own block.
- **CSS** (`assets/openapi.css`): black and white tokens only
  (docs/wiki/UI.md): the method badge is mono uppercase text in a bordered
  box, the same for every method (no colours); deprecated rows use the muted
  colour and a strike on the path.
- **Blueprint:** `engine/sitetemplates/sections.go` learns `when:` and
  boolean asks; the techdocs blueprint and the new page template use it.

## Interfaces

```text
:::openapi{file=/api/openapi.yaml tag=pets expand=none schemas=true info=true}
```{openapi} /api/openapi.yaml
:tag: pets
```
zenmd init --blueprint techdocs --set api=true      (CLI first: the blueprint option)
zenmd check                                         (reports openapi problems)
```

```yaml
# blueprint.yml additions
ask:
  api: { label: "Add an API reference (OpenAPI)", type: boolean, default: false }
sections:
  - { id: api, title: API, folder: api, template: api-reference, when: api, ... }
```

```go
// builtins/plugins/openapi
func Parse(data []byte, read func(rel string) ([]byte, error)) (*Doc, []string /* warnings */, error)
func Example(s *Schema) any // a generated example, depth-limited
```

No export option and no new config key: the block's options are page content,
like the table plugin's.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | relative and `/` paths, JSON and YAML, intro body, MyST form | `openapi_test.go: TestFilePaths`, `TestJSONAndYAML`, `TestMyst` |
| 2 | `tag`, `operation`, `schemas`, `expand`, `info`; unknown option warns | `TestOptions` |
| 3 | Swagger 2.0 warns and shows the title | `TestSwagger2` |
| 4 | info, servers, description sanitised | `TestInfo`, `TestDescriptionSanitised` |
| 5 | grouping and order; untagged "Other"; anchors; deprecated | `TestTagOrder`, `TestAnchors` |
| 6 | schema tree: types, enums, nullable, arrays, allOf, oneOf, recursion | `parse_test.go: TestSchemas`, `TestRecursive` |
| 7 | given examples, generated examples, depth limit | `TestExamples`, `TestGeneratedExample` |
| 8 | local and folder `$ref`, URL refs never fetched, missing refs warn | `TestRefs`, `TestRemoteRefNotFetched` |
| 9 | the Schemas section | `TestSchemasSection` |
| 10 | HTML readable without script; print | `TestNoScriptMarkup`; `openapi.test.ts: print` |
| 11 | filter, expand/collapse, copy, fragment | `openapi.test.ts` |
| 14 | check reports file, ref, option and duplicate-id problems | `TestCheck` |
| 15 | editing the file re-renders | `TestReloadOnFileChange` (session) |
| 16 | `when:` and boolean asks; `--set api=true` | `engine/sitetemplates: TestSectionWhen` |
| 17–18 | techdocs with and without the API section; page template check | `TestTechdocsAPI`, `pagetemplates_test.go` |
| — | the showcase page renders | `TestShowcaseOpenAPI` |

Edge cases to cover: a 5 MB spec with 500 operations (render time under
1 s, benchmark); paths with special characters; an operation with no
responses; `$ref` chains; a schema that refers to itself through an array;
YAML anchors and aliases; a file that is valid YAML but not an object.

## UI

- **Pattern reused:** the plugin kit (docs/wiki/PLUGIN-UI.md): `.zen-block`,
  `.zen-btn-quiet` for Expand all / Collapse all / Copy, `.zen-field` for the
  filter; tables as the table plugin draws them; code examples as the
  codeblock plugin draws them; `<details>` rows like the `dropdown` plugin.
- **States:** loading (none: rendered in Go); empty (a file with no
  operations: "This file has no operations" in the muted colour); error (the
  figure plugin's "not found" box style with the reason); populated.
- **Keyboard:** each operation's summary is a focusable `<summary>`; the
  filter is reachable by Tab; Escape in the filter clears it.
- **Accessibility:** the method badge has the method as text (not only a
  shape); tables have headers; the filter has a label.
- Black and white tokens only, UI font at 14px for controls,
  `prefers-reduced-motion` respected (no animation when opening).

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A description injects script or HTML | Descriptions go through `ctx.Markdown` and the page sanitiser; names and paths are escaped | `TestDescriptionSanitised` |
| A `$ref` reads outside the folder | Folder refs go through `ctx.ReadFile`; `..` past the root and absolute paths are refused | `TestRefs` |
| A `$ref` makes the app fetch a URL | URL refs are never fetched | `TestRemoteRefNotFetched` |
| A huge or cyclic file stalls rendering | 10 MB file limit, a visited set and depth limit on refs and examples, 2,000 operations at most | `TestRecursive`, `TestLimits` |
| YAML bombs (alias expansion) | yaml.v3's alias limits, plus the size limit before decoding | `TestYAMLAliasBomb` |
| The page calls the API | No Try it out; the script makes no requests | `openapi.test.ts: no fetch` |

## Notes

- **Out of scope:**
  - **Try it out** (sending requests from the page): it needs network access,
    credentials and a CORS story; it belongs with the `http` plugin idea in
    docs/wiki/possible-plugins.md, as an opt-in, user-only option.
  - Swagger 2.0 conversion, AsyncAPI, GraphQL schemas.
  - Generating one Markdown page per tag (`zenmd api import`): a later
    option, if one page per tag by hand (`tag=`) is not enough.
  - Full OpenAPI schema validation.
- **Integration (done by the lead at merge):**
  - register `openapi` in the built-in registry and add it to the
    `plugins:` list of `apps/zenmark/app-assembly.yml` (regenerate
    `assembly_gen.go`), and the default sets the builtins/assembly/boundary
    tests pin;
  - docs/wiki/BUILD.md and the plugin reference index get the row;
  - the techdocs blueprint version bumps (minor);
  - close zenmark-org/zenmd#41 with the merge (`Fixes #41` on the feature
    commit);
  - the demo golden, if the showcase is part of it;
  - the changelog line.
- **App Store / sandbox:** none (reads files of the open folder only).
- **Changelog (Added):** An `openapi` built-in shows an API reference from an
  OpenAPI 3 file of the folder, as Swagger UI does: operations by tag with
  their parameters, bodies, responses, schemas and examples, a filter and
  links to each operation; the techdocs blueprint can add an API section
  (`--set api=true`) (plugins/openapi).

## Prompt

> Implement `specs/plugins/openapi/spec.md` following the rules in
> `specs/README.md` and docs/wiki/PLUGIN-UI.md. You work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-openapi` on branch
> `feature/plugins-openapi`, and only in the paths under *Owns*.
>
> **Context:**
> - `builtins/plugins/table/table.go` reads a file of the folder and renders
>   tables; `builtins/plugins/codeblock` highlights code; `engine/plugins/files.go`
>   (`FileRef`) and the lini and diagram plugins resolve `/` paths.
> - `builtins/plugins/dropdown` is the `<details>` pattern.
> - `engine/sitetemplates/sections.go` builds blueprint sections; `--set` is
>   in `internal/cli/cli.go`.
> - `builtins/blueprints/techdocs/blueprint.yml` and
>   `builtins/pagetemplates/reference.yml` show the formats.
> - Use the Swagger Petstore (OpenAPI 3) shape for test data, written by hand
>   (no download).
>
> **Rules:**
> - tests first, committed failing;
> - no new dependencies or downloads (`GOPROXY=off`); `gopkg.in/yaml.v3` is
>   already there;
> - never launch the app, run `task install`, `task package` or
>   `task release`, start servers, push, or touch `main`;
> - run go commands with a throwaway `HOME` and `XDG_CONFIG_HOME`, keeping
>   the real `GOMODCACHE`, `GOPATH` and `GOCACHE`.
>
> **Done when:**
> - every test in the table passes;
> - `go vet ./... && go test ./...` passes;
> - `cd apps/zenmark/frontend && npx tsc --noEmit && npx vitest run` passes;
> - your report lists the Integration lines and anything unverified (the
>   look in the real app).
