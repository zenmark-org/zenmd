# engine/import-text-photos

| | |
|---|---|
| Status | draft |
| Target version | 0.11.0 |
| Branch | `feature/engine-import-text-photos` |
| Wave | 109 |
| Depends on | engine/page-import, engine/import-images |
| Owns | `engine/pageimport/files.go`, `engine/pageimport/files_test.go`, `engine/pageimport/attached.go`, `engine/pageimport/attached_test.go`, `engine/pageimport/testdata/attached/**`, `internal/cli/import.go`, `internal/cli/import_test.go`, `apps/zenmark/frontend/src/shell/importpage.ts`, `apps/zenmark/frontend/src/shell/importpage.css`, `apps/zenmark/frontend/src/shell/importpage.test.ts`, `docs/public/zenmd/how-tos/import-a-recipe.md` |

## Purpose

Import a recipe you already have as a text file (`.md` or `.txt`) together with its photos, in
one go: the agent reads the text, and the photos become the recipe's cover and step pictures.

## Behaviour

1. File › New from Photo or File… and `zenmd import` accept **one text file plus 1 to 6
   photos** (the photo types of the import). Two text files, or other types, are refused as
   today. Photos alone and a text file alone work as today.
2. With a text file, the photos are **attached**: they are never sent to the agent, and the
   agent is asked exactly what a text file alone asks (the request is byte for byte the same).
3. Each attached photo has a role: **Cover**, **Step n** (1 to the number of steps the draft
   has), or **Leave out**. Defaults: the first photo is the cover; the next ones are steps 1,
   2, 3… in order; a photo past the last step is Leave out, with a note.
4. `--dish <photo>` still marks the cover; with it, every other photo starts at step 1.
   `--step <n>=<photo>` sets a photo's step; a photo named twice, or a step out of range, is a
   usage error that names the photo (not its folder).
5. Two photos for the same step are both kept, in the order given. Two covers are refused
   ("Choose one cover").
6. An attached photo is cleaned as an imported picture is (`CleanPicture` with the whole image
   as its box): turned upright from its EXIF, trimmed, scaled, saved again without metadata,
   and saved by the page-images rule (`assets/images/<dir>/<name>.<ext>` for the cover, the
   step pictures beside it and linked under their step).
7. An attached photo for a role that the text file also fills with a linked picture wins; the
   linked one is left out with a note ("The attached photo replaces soup.jpg for the cover").
8. Save never replaces a file (the names follow `FreeName` and the existing picture rules); a
   recipe whose folder picture already exists still gets its own cover.
9. `--no-images` leaves the attached photos out too. `--dry-run` lists them with their sizes.
10. In the dialog the attached photos show as thumbnails under the text, each with a role
    choice listing Cover, Step 1…n and Leave out. Changing the draft's steps (Edit) updates the
    choices; a role that no longer exists becomes Leave out, with a note.

## Architecture

- `engine/pageimport/files.go`: `Accepts` returns `KindText` with attached photos instead of the
  "not both" error. `Options` gets `Attached []Attached`.
- `engine/pageimport/attached.go`: default roles, validation, and turning `Attached` into
  `Picture`s for `pictureFiles` (role `cover` or `step`, box `[0,0,1,1]`, `photo` index into a
  list that is never sent). It uses `CleanPicture`, `decodePicture` and the 40 MP limits of
  `pictures.go`, which it does not change.
- `internal/cli/import.go`: `--step`, positional photos after a text file, the roles in the
  `--dry-run` listing.
- `apps/zenmark/frontend/src/shell/importpage.ts`: the role choices; `ImportSave.pictures`
  already carries roles (engine/import-images).

## Interfaces

```go
// engine/pageimport
type Attached struct {
	File string // a chosen photo
	Role string // "cover", "step" or "" (leave out)
	Step int    // 1-based, for "step"
}
func DefaultRoles(photos []string, dish string, steps int) ([]Attached, []string) // roles, notes
func CheckRoles(a []Attached, steps int) error
```

App service: no new method. `ImportDraft` returns `pictures` with `role` and `step` for attached
photos too (`photo` is the index in the chosen files); `ImportSave` takes them back.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | One text + 1–6 photos accepted; 2 texts, 7 photos, other types refused | `engine/pageimport/files_test.go: TestAcceptsTextWithPhotos` |
| 2 | Photos never sent; request unchanged | `attached_test.go: TestAttachedNotSent` (fake agent records the request) |
| 3 | Default roles, past the last step left out | `attached_test.go: TestDefaultRoles` |
| 4 | --dish, --step, errors name the photo only | `internal/cli/import_test.go: TestImportTextWithPhotos`, `TestImportStepErrors` |
| 5 | Two for one step kept; two covers refused | `attached_test.go: TestCheckRoles` |
| 6 | Cleaned (EXIF upright, no metadata) and saved by the rule | `attached_test.go: TestAttachedSaved` |
| 7 | Attached wins over a linked picture, with a note | `attached_test.go: TestAttachedReplacesLinked` |
| 8 | Never replaces | `attached_test.go: TestAttachedNeverReplaces` |
| 9 | --no-images, --dry-run | `import_test.go: TestImportTextWithPhotosDryRun` |
| 10 | Dialog role choices and updates | `importpage.test.ts: attached photos get roles` |

Edge cases: a HEIC photo on a Mac (converted as today); a photo over 40 MP (refused by name);
a text file with no numbered steps (only Cover and Leave out); a `.txt` file; photo names with
spaces and uppercase extensions.

## UI

The import dialog as it is (engine/import-images thumbnails under the original). Each thumbnail
gets a `.zen-field` select: Cover, Step 1…n, Leave out. Same states as today; the note line uses
the dialog's existing note style. Keyboard: the selects are in the tab order after the text.
Black and white tokens only.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Sending private photos to the agent | Attached photos are never put in the request | `TestAttachedNotSent` |
| Metadata (GPS) in saved pictures | Re-encoded from pixels | `TestAttachedSaved` |
| Decompression bombs | The 40 MP `DecodeConfig` check before decoding | `TestAttachedSaved` (oversized case) |
| Overwriting files | `FreeName` and the picture rules; O_EXCL writes | `TestAttachedNeverReplaces` |
| Leaking folder names in errors | Messages name the file only | `TestImportStepErrors` |

## Notes

- **Out of scope:** cropping an attached photo; photos with no text file (that is the photo import).
- **Integration (done by the lead at merge):**
  - `docs/public/zenmd/reference/cli.md`: regenerate the help section (new `--step`).
  - `apps/zenmark/frontend/src/api/fake.ts`: an attached-photo draft for the browser preview.
  - CHANGELOG line, README status.
- **App Store / sandbox:** reads only files the user chose; none.
- **Changelog:** `- Import a recipe file together with its photos: the text goes to the agent, the photos become the cover and step pictures (engine/import-text-photos).`

## Prompt

> Implement `specs/engine/import-text-photos/spec.md` following the rules in `specs/README.md`.
> Read `specs/engine/page-import/spec.md`, `specs/engine/import-images/spec.md`, all of
> `engine/pageimport/`, `internal/cli/import.go` and `apps/zenmark/frontend/src/shell/importpage.ts`
> first. Do not change `pictures.go`, `save.go` or the request building; if you must, stop and say why.
> Done when every test passes, `go vet ./... && go test ./...` is clean apart from the known
> failures, tsc and vitest pass, and the spec's status is done on the branch.
