# engine/blueprint-page-template

| | |
|---|---|
| Status | in progress |
| Target version | 0.11.0 (MINOR: two new keys on a blueprint page, techdocs 2.11.0, api-reference 1.1.0) |
| Branch | `feature/engine-blueprint-page-template` |
| Wave | 90 |
| Depends on | engine/templates-blueprints (sections, `when:`), plugins/openapi (the techdocs API section) |
| Owns | `engine/sitetemplates/sections.go`, `engine/sitetemplates/create.go` (only `inactive` callers if needed), `engine/sitetemplates/manifest.go` (validation), `engine/sitetemplates/sections_test.go`, `builtins/blueprints/techdocs/**`, `builtins/blueprints/techdocs_api_test.go`, `builtins/blueprints/techdocs_test.go`, `builtins/pagetemplates/api-reference.yml`, `builtins/pagetemplates/pagetemplates_test.go`, `docs/wiki/TEMPLATES.md`, `docs/public/zenmd/reference/plugins/openapi.md`, this spec |

## Purpose

An API reference is reference material, so the techdocs blueprint puts it in
the Reference section (`reference/api.md` and `reference/openapi.yaml`)
instead of a separate `api/` section. For that, one page of a section can
follow a page template other than the section's, and a blueprint file can be
made only together with one page.

## Behaviour

1. **`template:` on a section page.** `pages: [{ file: api.md, title: API reference, template: api-reference }]` makes the page from that page template's skeleton and defaults, and writes `template: api-reference` in its frontmatter, so it follows that template and not the section's path rule. The id is checked like a section's `template:`; an unknown template is an error naming the page. A page with `layout:` keeps today's rule (its own layout, `template: false`); `layout:` and `template:` together are an error.
2. **The page template is copied.** A template named by a page must be listed in the blueprint's `templates:`, or the manifest is invalid with a message naming the page and the template (the same rule as a section's template).
3. **`files:` on a section page.** `files: [openapi.yaml]` lists blueprint files, relative to the section's folder, that belong to the page: they are made only when the page is (its `when:`). A listed file that the blueprint does not have is an error. Without `files:`, nothing changes.
4. **techdocs 2.11.0.** The `api` section is removed. The `reference` section gets `{ file: api.md, title: API reference, template: api-reference, when: api, files: [openapi.yaml] }` after Configuration, and the example file moves to `builtins/blueprints/techdocs/reference/openapi.yaml`. With `api=true` the folder has `reference/api.md` and `reference/openapi.yaml`, `reference/index.md` links the API reference, and there is no `api/` folder, no `"api/**"` rule and no API link on the home. With `api=false` none of these exist. The ask stays `api` ("Add an API reference (OpenAPI)").
5. **api-reference 1.1.0.** Its skeleton points at `/reference/openapi.yaml` and its first paragraph says the file lives at `reference/openapi.yaml`. Its structure is unchanged.
6. A fresh techdocs folder with `api=true` has no problems in `zenmd check`, as today.
7. Installed copies follow the existing update rules (an unedited copy is replaced, an edited one gets `<id>.new`); nothing else migrates existing folders.

## Interfaces

```go
type Page struct {
	File, Title, Layout string
	Template            string   // page template id: the page's skeleton, and template: in its frontmatter
	Files               []string // blueprint files in the section's folder made only with this page
	Set                 []KV
	When                string
	Example             bool
}
```

```yaml
sections:
  - id: reference
    folder: reference
    template: reference
    pages:
      - { file: configuration.md, title: Configuration }
      - { file: api.md, title: API reference, template: api-reference, when: api, files: [openapi.yaml] }
```

No CLI flag changes (`zenmd init --blueprint techdocs --set api=true` as today).

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | a page with `template:` gets that skeleton and `template: <id>` in its frontmatter; layout+template is an error; unknown id is an error | `engine/sitetemplates/sections_test.go: TestPageTemplate, TestPageTemplateAndLayout, TestPageTemplateUnknown` |
| 2 | a page's template must be in `templates:` | `TestPageTemplateNotCopied` |
| 3 | `files:` are made only with the page; a missing file is an error | `TestPageFiles, TestPageFilesMissing` |
| 4 | techdocs with and without `api` | `builtins/blueprints/techdocs_api_test.go: TestTechdocsAPI` (rewritten for `reference/`) |
| 5 | api-reference skeleton | `builtins/pagetemplates/pagetemplates_test.go` (updated) |
| 6 | a fresh techdocs folder with `api=true` checks clean | existing check test in `builtins/blueprints` extended to `api=true` |

## UI

None. New from Blueprint shows the same ask; the made folder differs.

## Security

None new: `files:` names files inside the blueprint and the target folder, resolved through the existing copy code, which already refuses paths that leave either (`..`, absolute paths). Test: `TestPageFilesMissing` also covers `../x`.

## Notes

- **Out of scope:** `template:` on home pages; moving existing users' `api/` folders.
- **Integration (done by the lead at merge):** spec row in specs/README.md set to done.
- **App Store / sandbox:** none.
- **Changelog:** `Changed: the techdocs blueprint puts the API reference in Reference (reference/api.md, reference/openapi.yaml) instead of its own API section; a blueprint page can name its own template: and the files: that come with it (engine/blueprint-page-template).`

## Prompt

> Implement `specs/engine/blueprint-page-template/spec.md` following the rules in `specs/README.md`, in the worktree you are given. Tests first, committed failing, then the implementation. Only edit the Owns paths. No new dependencies or downloads. Never launch the app, run `task install|package|release`, start servers, push, or touch `main`. Done when the tests in the table pass and `go vet ./... && go test ./engine/... ./builtins/...` pass (build `apps/zenmark/frontend/dist` first only if `go test ./...` needs it), and `go run ./cmd/zenmd init --blueprint techdocs /tmp/x --set api=true` then `go run ./cmd/zenmd check /tmp/x` is clean.
