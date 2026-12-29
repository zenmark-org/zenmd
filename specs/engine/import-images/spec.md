---
layout: spec
status: draft
wave: 107
depends-on: [engine/page-import, engine/page-images]
owns:
  - "engine/pageimport/**"
  - "internal/cli/import.go"
  - "internal/cli/import_test.go"
  - "apps/zenmark/importpage.go"
  - "apps/zenmark/importpage_test.go"
  - "apps/zenmark/frontend/src/shell/importpage.ts"
  - "apps/zenmark/frontend/src/shell/importpage.test.ts"
  - "apps/zenmark/frontend/src/shell/importpage.css"
  - "docs/public/zenmd/how-tos/import-a-recipe.md"
target: 0.12.0
branch: feature/engine-import-images
---
# engine/import-images

## Purpose

A screenshot of a recipe often holds pictures too: the dish at the top, a photo beside a step. When you import it, the
agent says where those pictures are, and Zenmark cuts them out, cleans them up and puts them where the cookbook looks
for them. The finished recipe has its cover and its step photos, with no manual cropping.

## Behaviour

### Finding the pictures

1. **The agent marks pictures.** Besides the page, the agent's answer may list the pictures it sees in each photo: a box
   (left, top, width, height, from 0 to 1 of the photo), a role (`cover` or `step`, with the step's number), and a
   short description for the alt text. At most 12 per import. A box outside the photo, smaller than 5% of either side, or
   with an unknown role is dropped, and To check says so.
2. **Text files** (`.md`, `.txt`) that link pictures of their own folder (`![…](photo.jpg)`) bring them along. They get
   the roles from where they stand: before the first heading, the cover; under a Method step, that step. Pictures from
   the web are not fetched; they stay as text, as now.
3. A photo marked **Dish photo** (page-import rule 3) is still the cover; a cover the agent found is then a step photo
   or dropped, as the agent's role says.

### Cleaning up

4. **Zenmark does the cleanup, not the agent.** Each picture is cut from the prepared photo (already upright, without
   camera details), then:
   - its plain border is trimmed (rows and columns at the edge within a small difference of one colour, such as an
     app's white margin), at most 10% of each side;
   - it is scaled to at most 1,600 px on its long side (a cover) or 1,200 px (a step), never up;
   - it is saved as JPEG at quality 85, with no metadata.
   Nothing else changes the picture: no new pixels, no filters, no AI editing.
5. **Where they go,** by the rule of engine/page-images: the cover is
   `assets/images/<section>/<category>/<page>.jpeg` (so `assets/images/recipes/soups/lentil-tomato-soup.jpeg`) and the
   page has no `cover:` line. A step photo is `assets/images/<section>/<category>/<page>-<n>.jpeg`, linked on its own
   line under step n with the description as alt text, as the recipe template asks. A name that exists gets `-2`; no
   file is replaced.
6. **In the preview** each picture shows as a thumbnail with its role. You can untick it (not saved), change its role
   (cover, step n, or none), and see it in the page. The crop itself is not edited in this version.
7. **Save** writes the page and all its pictures together, or nothing (page-import rule 17).

### The command line

8. `zenmd import <photo>...` saves the pictures the same way. `--no-images` leaves them out; `--dry-run` lists the files
   it would write, with their sizes.

## Architecture

`engine/pageimport/pictures.go` reads the `pictures` part of the agent's answer (a new optional key in the JSON the
prompt asks for), checks the boxes, and cuts and cleans them with Go's `image`, `image/jpeg`, `image/png` and
`image/draw` (`golang.org/x/image/draw` only if it is already in `go.mod`; else a simple box scaler in the package).
The prompt gains two lines asking for the pictures, their boxes and roles. `files.go` gains the image paths of rule 5.
The app's import dialog shows the thumbnails (from the prepared photo, cut in the page with CSS, so no extra files
before Save).

## Interfaces

```json
{ "page": { "…": "as now" },
  "pictures": [ { "photo": 0, "box": [0.05, 0.08, 0.9, 0.35], "role": "cover", "alt": "A bowl of lentil soup" },
                { "photo": 0, "box": [0.55, 0.6, 0.4, 0.25], "role": "step", "step": 3, "alt": "Lentils simmering" } ] }
```

```go
// engine/pageimport
type Picture struct {
    Photo int
    Box   [4]float64 // left, top, width, height, 0–1
    Role  string     // cover | step
    Step  int
    Alt   string
}
func CleanPicture(src image.Image, p Picture, maxSide int) (image.Image, error)
```

```sh
zenmd import <photo>... [--no-images] [--dry-run]
```

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | boxes read, bad ones dropped, at most 12 | `engine/pageimport/pictures_test.go: TestPicturesFromAnswer` |
| 2 | pictures of a text file, roles by place | `engine/pageimport/pictures_test.go: TestPicturesFromText` |
| 3 | Dish photo wins the cover | `engine/pageimport/pictures_test.go: TestDishPhotoWins` |
| 4 | crop, border trim limits, scale never up, no metadata | `engine/pageimport/pictures_test.go: TestCleanPicture` |
| 5 | paths, no `cover:`, step lines, no overwrite | `engine/pageimport/files_test.go: TestPicturePaths` |
| 6 | thumbnails, untick, change role | `apps/zenmark/frontend/src/shell/importpage.test.ts: pictures` |
| 7 | all or nothing | `engine/pageimport/files_test.go: TestSaveAllOrNothing` (with pictures) |
| 8 | the flags | `internal/cli/import_test.go: TestImportPictures` |

Edge cases: a box covering the whole photo (the photo is a dish photo); two boxes for one step (`-3a`, no: `-3`, `-4`
by order); a 1×1 crop after trimming (dropped); a PNG with transparency (white behind it); a photo the agent marks with
no pictures.

## UI

The pictures sit in a row under the original in the import dialog, as `.zen-choice` cards with a thumbnail and a role
choice (`.zen-field` select), in the dialog's existing style. Black and white tokens only; keyboard reachable; each
thumbnail's alt is the agent's description.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A huge or malformed image | decoded with a size check first (`image.DecodeConfig`, at most 40 megapixels), errors stop only that picture | `TestCleanPicture` |
| The agent names paths | it gives boxes only; Zenmark makes every path | `TestPicturePaths` |
| Metadata leaks (location) | pictures are re-encoded from pixels, with nothing else | `TestCleanPicture` |
| A text file links outside its folder | only pictures in the file's own folder or below, regular files, no symlinks out | `TestPicturesFromText` |

## Notes

- **Out of scope:** dragging the crop, straightening a skewed photo, removing text drawn over a picture, fetching web
  images.
- **Integration:** a line in `docs/public/zenmd/reference/cli.md` for the flags.
- **App Store / sandbox:** none; files are written inside the open folder.
- **Changelog:** `Importing a recipe keeps its pictures: the agent finds them in the screenshot, and Zenmark cuts them out, trims and scales them, and saves the cover and step photos where the cookbook finds them (engine/import-images).`

## Prompt

> Implement `specs/engine/import-images/spec.md` following the rules in `specs/README.md`, in the worktree
> `../zen-worktrees/engine-import-images` on `feature/engine-import-images`, made from `main` after engine/page-images
> is merged. Read `specs/engine/page-import/spec.md` and `engine/pageimport/` first. Only the Owns paths. Tests first,
> committed failing. No new dependencies. Check every Security row. Done when the tests pass, with `go vet ./...`,
> `go test ./...` and the frontend checks of CLAUDE.md. Do not start a preview or the app, and never call a real agent
> in a test.
