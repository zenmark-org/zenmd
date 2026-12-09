# plugins/spec-layout

| | |
|---|---|
| Status | done |
| Target version | 0.9.0 |
| Branch | `feature/plugins-spec-layout` |
| Wave | 80 |
| Depends on | engine/page-query (merged); plugins/specs (same wave: only the `.zen-status` class names and the frontmatter keys, both fixed in that spec) |
| Owns | `builtins/layouts/spec/**` (new), `builtins/pagetemplates/spec.yml` (new), `builtins/layouts/spec_test.go` (new) |

## Purpose

A spec page gets its own look and shape. A header card shows its facts:
status, wave, target, branch, depends on and owns. A Copy Prompt button puts
the spec's Prompt section on the clipboard, ready to paste into Claude Code.
New Page › Spec starts a page with every section of this repo's spec format,
and the structure check says which sections are missing.

## Behaviour

### The layout `spec`

1. **The header.** Above the page title, a header card shows the spec's
   frontmatter:
   - the status as the shared badge (`.zen-status .zen-status-<status>`, from
     plugins/specs);
   - then Wave, Target and Branch;
   - then Depends on, as a list of spec ids;
   - then Owns, as a list of code paths.

   A missing key is left out, and the card is never empty: the status always
   shows, as draft when it is missing.
2. **Links to dependencies.** Each depends-on id becomes a link to
   `<root>/<id>/spec.md`, relative to the page.
   - `root` is the layout option `root` (default `specs`), set in the page's
     `layoutOptions` or in the folder's layout options.
   - The links are made in Go when the layout template can compute them;
     otherwise the layout's script makes them, and without a script the ids
     stay plain text.
   - An id that is not a spec still shows, as text; plugins/specs reports it.
3. **The body.** The page body reads as the `docs` layout does: a reading
   column and an "On this page" rail of the h2 and h3 headings.
4. **Copy Prompt.** When the page has an h2 named exactly `Prompt`, the header
   has a **Copy Prompt** button (`.zen-btn`).
   - It copies the plain text of that section, from the heading to the next
     h2 or the end. Quote markers are removed and list markers and code are
     kept as text.
   - The copied text starts with one line: `Spec: <workspace path>`.
   - Afterwards the button reads "Copied" for 2 seconds, announced through an
     `aria-live` region, then goes back.
   - When the clipboard is refused, it shows "Can't copy here" the same way.
   - Without a Prompt section there is no button.
5. **Print and export.** The button is hidden in print and in exported sites
   with scripts off. The header prints as a plain bordered box.
6. **Fields.** The layout's `structure.fields` declare:
   - `status`: enum draft, specified, in-progress, done; a warning;
   - `wave`: int;
   - `depends-on`, `owns`: lists;
   - `target`, `branch`: strings.

   A wrong type is a structure problem, as for other layouts.
7. **Sections.** The layout's `structure.body` asks for these h2 sections, in
   this order: Purpose, Behaviour, Architecture, Interfaces, Tests, UI,
   Security, Notes, Prompt.
   - A missing section is a warning naming it; one out of order is a
     suggestion.
   - Tests must contain a table, as a warning.
   - Extra sections are allowed anywhere.
8. **Help.** The help summary explains the frontmatter keys and the sections.
   There is one snippet: a small complete spec.

### The page template `spec`

9. **New Page › Spec** (`builtins/pagetemplates/spec.yml`, layout `spec`)
   asks for a title (required) and writes:
   - frontmatter with `status: draft`, an empty `wave`, `depends-on: []` and
     `owns: []`;
   - `# {{title}}`;
   - the nine sections, each with a one-line hint of what goes there: the
     wording of `specs/_template/spec.md`, without its facts table, which
     frontmatter replaces;
   - a Tests table with the header `| # | Behaviour | Test |`.
10. **A clean start.** The template's own output passes the layout's structure
    check with no errors.

## Architecture

- **`builtins/layouts/spec/`:**
  - `layout.yml`: id `spec`, `requires: [specs]`, `css`, `js`, the structure
    fields and body, and help;
  - `layout.html`: the header and the docs-like body (copy what `docs` does;
    don't import it);
  - `spec.css`, which uses `.zen-status` from plugins/specs and does not
    define it;
  - `spec.js`: Copy Prompt, plus the dependency links if Go can't make them.
    It mounts as other layout scripts do (`course.js`).
- **`builtins/pagetemplates/spec.yml`:** the template.
- **Not here.** Registration (the `//go:embed` list and `IDs` in
  `builtins/layouts/layouts.go`, `IDs` in
  `builtins/pagetemplates/pagetemplates.go`) is an integration line.
  `layout.yml` `requires: [specs]` means the assembly needs plugins/specs
  merged first; that is the merge order.

## Interfaces

```yaml
# a spec page
---
layout: spec
status: in-progress
wave: 80
depends-on: [engine/page-query]
owns: ["builtins/plugins/specs/**"]
target: 0.9.0
branch: feature/plugins-specs
---
# plugins/specs
```

Layout option: `root` (string, default `specs`). Script hooks:
`data-zen-attrs` carries `{root, path}`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | The header shows the fields; missing ones are left out; status defaults to draft | `builtins/layouts/spec_test.go: TestSpecHeader` |
| 2 | Dependency links are relative to the page, with the root option; an unknown id stays text | `spec_test.go: TestSpecDependsLinks` (Go), `builtins/layouts/spec/spec.test.ts: "links"` if made in JS |
| 3 | Docs-like body with the rail | `spec_test.go: TestSpecBody` |
| 4 | Copy Prompt: the section text, the `Spec:` line, "Copied" and its reset, the refusal message, no button without a Prompt | `builtins/layouts/spec/spec.test.ts` (happy-dom, a fake clipboard) |
| 5 | The print CSS hides the button | `spec.test.ts: "print"` or `spec_test.go: TestSpecPrintCSS` |
| 6 | Field types become structure problems | `spec_test.go: TestSpecFields` |
| 7 | Missing and out-of-order sections; Tests without a table | `spec_test.go: TestSpecSections` |
| 8 | Help snippet renders and passes structure | `spec_test.go: TestSpecHelp` |
| 9–10 | The page template writes every section and passes structure with no errors | `spec_test.go: TestSpecPageTemplate` |
| S1 | Frontmatter values with `<script>` or `javascript:` are escaped; depends links only ever point at `<root>/<id>/spec.md` inside the folder (`..` ids are text) | `spec_test.go: TestSpecEscapes` |

Edge cases to cover:
- `owns` with 50 entries, which wrap;
- a status in another case (`Done`), which counts as unknown and shows as
  Other with the badge's other style;
- a page with two `## Prompt` headings, where the first wins.

## UI

- **Patterns reused:**
  - the header card is the `cards` plugin's card frame;
  - the button is the plugin kit's `.zen-btn`;
  - the badge is plugins/specs' `.zen-status`, the one badge style;
  - the body is the `docs` layout's reading column and rail.

  A new pattern needs a reason, and nothing here is new.
- **Tokens.** Black and white tokens only. Works in dark mode and with
  forced colours.
- **Accessibility.**
  - The header is a `<dl>` of term and value pairs.
  - The button has a visible label and is in the Tab order before the title.
  - The "Copied" state is announced politely.
- **Motion.** `prefers-reduced-motion`: no transition on the button's state.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Frontmatter injects HTML or script URLs | `html/template`; values are text; links are built only from ids matching `^[a-z0-9][a-z0-9._/-]*$` without `..` | S1 |
| Copy Prompt reads more than the page | It reads only the rendered page's own section from the DOM, and only on a click | 4 |

## Notes

- **As built:**
  - a section out of the template's order is a warning, not a suggestion;
  - the page template writes no `depends-on`, `owns` or `wave`: the New Page writer quotes each default as one string, so it cannot write a list. The header leaves them out until they are added by hand;
  - a layout's `requires:` plugins now count as used on its pages (engine/render), so spec pages load the specs badge styles without a board.
- **Out of scope:**
  - editing frontmatter from the header;
  - a Copy Prompt with the rules page appended (the prompt names the rules
    file);
  - running an agent (a later add-on).
- **Integration (done by the lead at merge, after plugins/specs):**
  - `builtins/layouts/layouts.go`: add `spec` to the `//go:embed` line and to
    `IDs`, after `troubleshooting`;
  - `builtins/pagetemplates/pagetemplates.go`: add `"spec"` to `IDs`;
  - `docs/wiki/LAYOUTS.md`: add a row, if there is a built-in table.
- **App Store / sandbox:** none. The clipboard write is a user gesture in the
  web view.
- **Changelog:** Added: a `spec` layout and page template: a header with the spec's status, wave, dependencies and owned paths, a Copy Prompt button for Claude Code, and a structure check for the spec's sections (plugins/spec-layout).

## Prompt

> Implement `specs/plugins/spec-layout/spec.md` following the rules in
> `specs/README.md`, docs/wiki/LAYOUTS.md and docs/wiki/PLUGIN-UI.md (read
> its review list). Work only in the worktree
> `/Users/dragosh/Developer/zen-worktrees/plugins-spec-layout` on branch
> `feature/plugins-spec-layout`, and only on the paths in Owns.
>
> **Context:**
> - Look at `builtins/layouts/docs` (the body and rail),
>   `builtins/layouts/troubleshooting` (fields shown in a header) and
>   `builtins/layouts/course` (a layout script and `structure:`).
> - `builtins/pagetemplates/api-reference.yml` shows a page template with
>   `structure:`.
> - The `.zen-status` badge classes come from plugins/specs, which another
>   agent is building now. Use the class names; don't define their CSS.
> - Registration is an integration line. In tests, load the layout from
>   `builtins/layouts/spec` directly, the way the layout tests load others.
>
> **Rules:**
> - Tests first, committed failing, then the implementation.
> - No new dependencies or downloads.
> - Never launch the app, never run `task install`, `task package` or
>   `task release`, start no servers, don't push, and don't touch `main`.
> - Go commands use a throwaway HOME:
>   `export GOMODCACHE=$(go env GOMODCACHE) GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOPROXY=off; T=$(mktemp -d); export HOME=$T XDG_CONFIG_HOME=$T`.
> - Copy `apps/zenmark/frontend/dist` and `runtime/dist` from the main
>   checkout, and symlink `apps/zenmark/frontend/node_modules`.
>
> **Done when:** every test in the table passes, and
> `go vet ./... && go test ./...` and the relevant vitest project are green.
>
> **Report:**
> - the files changed;
> - the test output;
> - the exact integration lines;
> - a rendered sample of a spec page's header HTML;
> - anything you could not verify, such as the look in the app.
