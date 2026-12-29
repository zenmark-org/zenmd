# ui/import-window

| | |
|---|---|
| Status | draft |
| Target version | 0.11.0 |
| Branch | `feature/ui-import-window` |
| Wave | 110 |
| Depends on | engine/page-import, engine/import-images, engine/import-text-photos |
| Owns | `apps/zenmark/frontend/src/shell/importpage.ts`, `importpage.css`, `importpage.test.ts`, `apps/zenmark/importpage.go`, `apps/zenmark/importpage_test.go`, `engine/pageimport/checks.go`, `engine/pageimport/checks_test.go`, `engine/pageimport/files.go`, `engine/pageimport/files_test.go`, `engine/pageimport/attached.go`, `engine/pageimport/attached_test.go`, `internal/cli/import.go`, `internal/cli/import_test.go`, `docs/public/zenmd/how-tos/import-a-recipe.md` |

## Purpose

New from Photo or File… becomes one calm window where you gather everything for a recipe (the
pages of the recipe, the dish photo, step photos), see each one, and fix what the agent was
unsure of with a click, before saving.

## Behaviour

**One list of sources, each with a role**

1. The left column is **Sources**: every chosen file as a card with a thumbnail (a text file
   shows its first lines), its name and a **role**: *Recipe* (read by the agent), *Dish photo*
   (the cover), *Step n*, or *Not used*. The first source is *Recipe*; a text file is always
   *Recipe*; other photos chosen with a text file start as pictures (engine/import-text-photos
   rules).
2. Photos and a text file can be mixed: at most one text file, at most 6 *Recipe* photos, at
   most 6 picture photos. Only *Recipe* sources are ever sent to the agent; a picture photo is
   never sent (the rule of engine/import-text-photos, now for photos too).
3. **Add files…** under the list opens the file chooser again and appends what you pick, with
   the same limits. Drag and drop onto the column does the same. A source can be removed (×).
4. Changing which sources are *Recipe* (adding, removing or re-roling one) shows
   **Read again** (`.zen-btn-primary`); the draft keeps its edits until you press it.
   Changing only picture roles never asks the agent again.
5. Clicking a thumbnail opens it large (the image zoom); the pictures the agent cut out of a
   *Recipe* photo are listed under it with their own roles, as today.

**The draft and its checks**

6. The right column is the draft: the rendered page, with **Source** to edit the markdown, as
   today. Above it, the fields Template, Agent, Category and Name sit in one row that wraps.
7. **To check** is a list where each item has a kind and, where it can, a fix in place:
   - a missing or guessed field (servings, prep…) → a small field with the guessed value and
     **Apply**, which writes it into the frontmatter;
   - a missing section → **Add section**, which inserts `## <Section>` where the template puts it
     and opens Source at that line;
   - an *Unsure* note that quotes words of the page → **Show**, which opens Source with those
     words selected; and **OK**, which marks it checked;
   - a taken name → the Name field is focused, with the free name filled in;
   - anything else → **OK** only.
8. A fixed or OK'd item moves to a "Checked" count at the bottom of the list; the list's head
   says "3 to check" (or "Nothing to check"). Save is never blocked by checks.
9. Every fix edits the draft text the same way an edit in Source does (one undo step each), and
   the checks are worked out again from the new text (the same `check` as today).

**Look**

10. The window uses the New page dialog's frame and the panel columns: Sources at 300px, the
    draft filling the rest, one 1px rule between them, the footer (Keep the original, Cancel,
    Save) on a rule at the bottom. No boxes around boxes: cards are 1px `var(--rule)` with
    `var(--radius)`, the UI font at 13–14px, the draft in the page font.
11. Photo previews always show: the app window's image policy allows `data:` images (fixed in
    `apps/zenmark/service.go`, outside this spec).

**Loading without a flash**

12. While the agent reads, the draft column shows a **skeleton** of the page instead of the raw
    streamed text: a picture block, a title bar, a facts row and a few text lines in
    `var(--bg-subtle)`, with "Reading IMG_6997.HEIC…" and a progress line under the fields. The
    streamed text is still available behind **Show what the agent writes** (a quiet toggle), for
    those who want to watch it.
13. The draft is rendered off screen first (a hidden box), and shown only when its layout's
    stylesheets have loaded and its pictures have decoded, or after 1.5 s at most; then it
    replaces the skeleton in one step, with a 150 ms fade (none under `prefers-reduced-motion`).
    The skeleton has the page's widths, so nothing jumps when the draft comes in.
14. Re-rendering after an edit (Source, a fix, a new category or name) keeps the old render on
    screen until the new one is ready, the same way, so the page never goes blank or unstyled.
15. The checks list and the fields appear with the draft, not before it.

**Command line**

16. `zenmd import` takes the same mix: `--recipe <file>` marks a photo as read by the agent,
    `--dish` and `--step n=<photo>` mark pictures; with no marks the rules of 1 apply.
17. `zenmd import --json` prints the draft as JSON: `text`, `folder`, `name`, `pictures` and
    `checks` (`[{kind, text, field, section, quote, value}]`), so the checks and their fixes
    are the engine's and the CLI's too.

## Architecture

- `engine/pageimport/checks.go`: `type Check struct{ Kind, Text, Field, Section, Quote, Value string }`
  with kinds `field`, `section`, `unsure`, `name`, `other`; `Draft.Checks []Check` made beside the
  existing `Draft.Check []string` (kept for older callers, built from `Checks`). `FixField`,
  `AddSection` return new text. `Quote` is a phrase the note quotes in `'…'` that occurs in the text.
- `files.go` / `attached.go`: sources with roles replace the photo/text split (`Source{File, Role, Step}`);
  `Accepts` checks the new limits.
- `apps/zenmark/importpage.go`: `AddImportFiles(id)` (the chooser again), `SetImportRoles(id, roles)`;
  `ImportDraft` returns `checks`.
- Frontend: `importpage.ts` split into `importsources.ts` (left column) and `importchecks.ts` if it
  grows past ~600 lines (both under `src/shell/`, owned).

## Interfaces

```go
// engine/pageimport
type Source struct{ File, Role string; Step int } // Role: "recipe", "dish", "step", ""
type Check struct{ Kind, Text, Field, Section, Quote, Value string }
func FixField(text, field, value string) (string, error)
func AddSection(t TemplateInfo, text, section string) (string, int, error) // new text, line
// app service
func (z *Zen) AddImportFiles(id string) (ImportFiles, error)
func (z *Zen) SetImportRoles(id string, roles []ImportRole) error
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–2 | Roles, limits, only Recipe sources sent | `files_test.go: TestAcceptsSources`, `attached_test.go: TestOnlyRecipeSent` |
| 3 | Add files appends within the limits | `importpage_test.go: TestAddImportFiles` |
| 4 | Read again only when Recipe sources change | `importpage.test.ts: read again appears` |
| 7 | Each check kind and its fix | `checks_test.go: TestChecksKinds`, `TestFixField`, `TestAddSection`, `TestQuoteFound` |
| 8–9 | Fixed/OK'd move to Checked; checks redone | `importpage.test.ts: checks fix in place` |
| 10 | Layout: two columns, footer, wraps narrow | `importpage.test.ts: layout` |
| 12 | Skeleton while reading; stream behind the toggle | `importpage.test.ts: skeleton while reading` |
| 13–14 | Shown only when styles and pictures are ready (or 1.5 s); old render kept on re-render | `importpage.test.ts: no unstyled flash` (fake stylesheet and image load events, fake timers) |
| 16–17 | CLI marks and --json | `import_test.go: TestImportSources`, `TestImportJSON` |

Edge cases: a quote that is not in the text (no Show); a field the template does not have; a
section already there; Unicode quotes (`‘…’`, `„…“`); 6 + 6 sources; removing the only Recipe source
(Read again disabled, "Choose a source to read").

## UI

Pattern: the New page dialog frame with the panel columns (docs/wiki/UI.md Principles); cards like
the import thumbnails; buttons `.zen-btn`, primary for Read again and Save, quiet for OK. States: no
draft yet (the sources and the skeleton), reading (skeleton, progress line), draft, error (one line above the draft, Read again).
Keyboard: Tab goes Sources (each card's role), Add files, the fields, the checks (each fix), the
draft, the footer; Esc closes; ⌘Enter saves. Black and white tokens only, `prefers-reduced-motion`.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Sending photos meant as pictures | Only Recipe sources are put in the request | `TestOnlyRecipeSent` |
| Files outside what the user chose | Add files goes through the chooser; Go keeps the paths, the frontend sees ids | `TestAddImportFiles` |
| A fix writing outside the draft | Fixes return text; Save is unchanged (never replaces) | `TestFixField` |

## Notes

- **Out of scope:** cropping in the window; reordering pages of a recipe by drag.
- **Integration (done by the lead at merge):** `api/index.ts`, `api/wails.ts`, `api/fake.ts` (the new
  methods and `checks`); bindings; cli.md regeneration; CHANGELOG; README status.
- **App Store / sandbox:** files only through the chooser; none.
- **Changelog:** `- The import window: one list of sources with a role each, Add files, and fixes in place for what the agent was unsure of (ui/import-window).`

## Prompt

> Implement `specs/ui/import-window/spec.md` following the rules in `specs/README.md`. Read the three
> import specs, all of `engine/pageimport/`, `apps/zenmark/importpage.go`, `internal/cli/import.go`,
> `apps/zenmark/frontend/src/shell/importpage.ts` and docs/wiki/UI.md first. Keep `Draft.Check` working.
> Done when every test passes, the checks are clean apart from the known failures, and the spec's
> status is done on the branch.
