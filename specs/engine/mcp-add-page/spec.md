---
layout: spec
status: done
wave: 108
depends-on: [engine/page-import, engine/import-images]
owns:
  - "engine/mcp/**"
  - "internal/cli/mcp.go"
  - "internal/cli/mcp_test.go"
  - "docs/public/zenmd/how-tos/add-pages-from-an-agent.md"
target: 0.12.0
branch: feature/engine-mcp-add-page
---
# engine/mcp-add-page

## Purpose

Add a recipe from the agent you already talk to. In Claude (or any MCP client) you paste a screenshot or a recipe's text
and say "add this to the DASHBook". The agent reads it, asks zenmd for the recipe template and the categories, and adds
the page with its pictures. Zenmark's import rules check what it writes, so the result is the same as File › New from
Photo or File….

## Behaviour

### Turning it on

1. `zenmd mcp` stays read only. Writing needs `zenmd mcp --allow-add`. A folder's `.zenmd.yml` cannot turn it on: an old `mcp:` key is ignored with a warning (changed after the merge, so a folder from someone else never makes an agent write).
   Without it the two new tools are not listed. Even with it, nothing is ever replaced or deleted.

### The tools

2. **`page_templates`** (read only): the templates the folder's path rules use, each with its fields (type, required,
   choices), its headings, its skeleton, the syntax of the plugins it lists, and the categories it can go in (the
   folders with an `index.md` under its part of the site). It is the same information New from Photo or File… gives an
   agent (page-import rule 6).
3. **`add_page`**: `template`, `category`, `page` (the same JSON an import agent answers with: fields and the markdown
   body), and optional `pictures`. Each picture is either a box on an `image` the call carries (as in
   engine/import-images), or a whole image with a role. Images come as base64 JPEG, PNG or WebP, at most 4 per call and
   10 MB in all.
4. It builds the page **as the import does**: only the template's fields, checked; raw HTML removed; links and pictures
   the agent wrote become text, except the pictures it passed; plugin blocks the template does not list shown as code;
   pictures cut, cleaned and saved by engine/import-images' rules.
5. It **saves** the page in the category, with the next free name, and its pictures, all together or nothing. The
   answer gives the path, the pictures written, and the problems `zenmd check` finds on the new page, so the agent can
   fix them by calling `add_page` again for a new page, or tell the user.
6. **A wrong category or template** is an error naming the right choices; an unsure field is set to the template's
   default and listed in the answer ("Servings: not given, set to 4").
7. The open Zenmark window shows the new page in its category at once (the file watcher), and Problems lists anything
   left.

## Architecture

`engine/mcp/tools.go` gains the two tools; `engine/mcp/add.go` calls `pageimport` (the same `Parse`-and-`Save` path
the dialog uses, with a new entry that takes the draft as JSON instead of an agent's text) and engine/import-images'
picture cleanup. `add_page` is annotated `readOnlyHint: false, destructiveHint: false, idempotentHint: false`.
`internal/cli/mcp.go` gets `--allow-add`. No network: zenmd still talks to no provider; the client brings the agent.

## Interfaces

```sh
zenmd mcp [--allow-add]
```

```json
{ "name": "add_page",
  "arguments": { "template": "recipe", "category": "recipes/soups",
                 "page": { "fields": { "title": "Lentil and tomato soup", "servings": 2 }, "body": "…" },
                 "images": [ { "data": "<base64>", "type": "image/png" } ],
                 "pictures": [ { "image": 0, "box": [0.05, 0.08, 0.9, 0.35], "role": "cover", "alt": "A bowl of soup" } ] } }
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | off by default, listed with the flag or the key | `engine/mcp/add_test.go: TestAddOffByDefault` |
| 2 | templates, fields, categories | `engine/mcp/add_test.go: TestPageTemplates` |
| 3, 4 | the page built as the import builds it, limits | `engine/mcp/add_test.go: TestAddPageSanitised`, `TestAddPageLimits` |
| 5 | saved with a free name, pictures, problems in the answer | `engine/mcp/add_test.go: TestAddPageSaves` |
| 6 | wrong category or template, unsure fields | `engine/mcp/add_test.go: TestAddPageErrors` |
| 1 | the flag | `internal/cli/mcp_test.go: TestMCPAllowAdd` |

## UI

None in the app: the page appears as any new file does. The how-to shows how to add zenmd to Claude Desktop and
Claude Code with `--allow-add` for one folder.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| An agent writes where it should not | off by default; only new files, in a category folder of the template, names made by zenmd | `TestAddOffByDefault`, `TestAddPageSaves` |
| A prompt injection in a recipe makes the agent add pages | it can only add, never change or delete; each page is checked as an import; the user sees them in the sidebar | `TestAddPageSanitised` |
| Big images exhaust memory | 4 images, 10 MB in all, 40 megapixels each, checked before decoding | `TestAddPageLimits` |
| Markup or scripts in the page | the import's sanitiser | `TestAddPageSanitised` |

## Notes

- **Out of scope:** editing or deleting pages from MCP, more than one page per call, fetching a URL.
- **Integration:** the MCP section of `docs/public/zenmd/reference/cli.md`;
  the how-to in `docs/public/zenmd/how-tos/index.md`.
- **App Store / sandbox:** the App Store build has no `zenmd mcp` command line; nothing changes there.
- **Changelog:** `zenmd mcp --allow-add: an agent such as Claude can list the page templates and add a page, such as a recipe from a screenshot with its pictures, checked as an import is (engine/mcp-add-page).`

## Prompt

> Implement `specs/engine/mcp-add-page/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/engine-mcp-add-page` on `feature/engine-mcp-add-page`, made from `main` after
> engine/import-images is merged. Read `engine/mcp/` and `engine/pageimport/` first. Only the Owns paths; if
> `pageimport` needs a new exported entry, describe it in your report and the lead adds it. Tests first, committed
> failing. No new dependencies. Check every Security row. Done when the tests pass, with `go vet ./...` and
> `go test ./...`. Do not start a preview, a server or the app.
