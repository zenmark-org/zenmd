---
layout: spec
status: in-progress
wave: 97
depends-on: [ui/selection-menu, engine/templates-blueprints, ui/new-page, plugins/recipe-layout, plugins/ingredients, plugins/cookbook-blueprint]
owns:
  - "engine/pageimport/**"
  - "engine/agents/images.go"
  - "engine/agents/images_test.go"
  - "engine/agents/seecheck.go"
  - "engine/agents/seecheck_test.go"
  - "internal/cli/import.go"
  - "internal/cli/import_test.go"
  - "apps/zenmark/importpage.go"
  - "apps/zenmark/importpage_test.go"
  - "apps/zenmark/frontend/src/shell/importpage.ts"
  - "apps/zenmark/frontend/src/shell/importpage.test.ts"
  - "docs/public/zenmd/how-tos/import-a-recipe.md"
target: 0.12.0
branch: feature/engine-page-import
---
# engine/page-import

## Purpose

Turn a photo or a file into a page. You choose a photo of a recipe, your agent reads it, and Zenmark shows the
recipe in the template's structure with a category picked. You check it beside the photo and save.

It works for every page template. Recipes are the first use and the one it is tested with.

| Phase | Wave | What you get |
|---|---|---|
| 1 | 97 | Photos (JPEG, PNG; on a Mac also HEIC, WebP) and text files (`.md`, `.txt`), one page at a time |
| 2 | 98 | PDFs, saved web pages, dropping a file on the window, a new category from the dialog, your own command-line agents with photos |

Phase 1 is useful alone. Phase 2 gets its details, and its rows below, before it is built.

## Behaviour

### Choose

1. **File › New from Photo or File…** is on with a folder open and the `editor` and `agents` features in the build. It
   opens the system's file chooser, then the import dialog. With no agent set up, the dialog says so and offers **Set Up an Agent…**.
2. **One page per import**, from 1 to 6 photos (a recipe over two pages) or one text file, not both. More, or another type, is
   refused with the types that work.
3. **Text or dish photo.** Each photo is marked **Recipe text** (the default) or **Dish photo**. At most one is the dish
   photo. It is saved as `images/<name>.jpg` beside the page, becomes the page's `cover`, and is never sent to the
   agent. The choice shows only when the template has an `image` field.
4. **The template** is the one the folder's path rules give the page being read, so in a cookbook it is Recipe. On a page
   at the top with no rule it is the first rule's template. Otherwise you choose. With more than one agent set up, you can choose that too.

### Read

5. **Photos are prepared first.** Zenmark turns each one upright, scales it to at most 2,000 px on its long side and
   saves it again as JPEG. That drops the camera's details, such as where it was taken. The file you chose is not changed.
6. **What is sent:** the photos or the text (at most 48,000 characters, never cut), the template's fields, headings and
   skeleton, the syntax of the plugins the template lists, and the category titles. File names, paths and other pages are not sent.
7. **Permission.** An agent you allowed to receive text asks once more before its first photo. The dialog shows the
   photos and the exact text. For a model server it says that they stay on this Mac.
8. **How a photo reaches each agent:**

   | Agent | Photo | Text file |
   |---|---|---|
   | `preset: claude` | an image block on standard input; tools stay off | as today |
   | `endpoint` | an image part with a `data:` address, to this Mac only | as today |
   | `run` | not in phase 1: "This agent gets text only. Choose another agent for photos." | as today |

9. **A model that cannot see must not guess.** Before an `endpoint` model gets its first photo, Zenmark sends it a small
   picture of a random four-digit number. If the answer lacks that number, the import stops with "This model can't read
   photos. Choose one that can, or import a text file." A pass is remembered for that address and model.
10. **Only what is there.** The agent is told to copy amounts, units and times as written, to keep the recipe's own language, and
    to leave out what it cannot find. The headings are the template's. What it cannot read well it lists as unsure.
11. **Stop** ends it, as in the Agent panel. A failed read keeps the chosen files and offers **Try Again**.

### Check and save

12. **The preview** shows the original on the left and the page on the right, rendered, with a **Source** toggle that can be edited.
    Nothing is written before **Save**.
13. **The category** is a folder of the template's part of the site (`recipes/**`) that has an `index.md`. The agent picks one from
    the list, and you can change it. An answer that is not on the list counts as none. With none, Save is off until you choose.
14. **To check** lists, above the page: what the agent was unsure of; each required field that the original does not
    give ("Servings: not in the photo, set to 4"); and the problems `zenmd check` finds.
15. **The name** comes from the title, as New Page makes it. If the file exists, the name gets `-2` and the dialog says so. No file is replaced.
16. **Keep the original** is a checkbox, off by default and remembered per folder. When on, the prepared photo is saved in
    `assets/originals/`, and `source` links to it. When the recipe names its own source, that text stays and the link follows
    it. The dialog says "It is published if you export this folder as a website."
17. **Save** writes the page and its pictures together, or nothing, and opens the page. The recipe shows in its category by itself.
18. **Zenmark builds the page, not the agent.** Only the template's fields are kept, each checked against its type and
    choices. The layout comes from the template. Raw HTML is removed, pictures and links the agent adds become plain text, and a
    block from a plugin the template does not list is shown as code.

### Command line

19. `zenmd import` prints the page and writes nothing. With `--save` it writes the page and prints its path. The suggested path
    and what to check go to standard error.
20. With `--save` and no category that fits, it exits 1, writes nothing and lists the folders to give to `--folder`.

## Architecture

:::tab-set
:::tab-item{title="1. Read"}
Zenmark prepares the photo and asks the agent you chose.

```lini assets/import-1.lini
```
:::
:::tab-item{title="2. Check"}
The answer is data. Zenmark builds the page from it and shows it beside the photo.

```lini assets/import-2.lini
```
:::
:::tab-item{title="3. Save"}
Only Save writes to the folder.

```lini assets/import-3.lini
```
:::
:::

The finished drawing for other viewers: [import](assets/import.svg).

- **`engine/pageimport`** prepares the files, makes the request, turns the answer into a draft and saves it. It uses
  `engine/agents` to ask, `engine/sitetemplates` for the template, path rules and page names, and `engine/structure` to
  check. The CLI and the app both call it.
- **The answer format** is a markdown page with two extra frontmatter keys, `_folder` and `_unsure`, which Zenmark takes
  out. Small local models write a page more reliably than nested JSON, and it can be read as it streams.
- **`engine/agents`** gains images on a request. The claude preset adds `--input-format stream-json` for a request with
  photos and writes one JSON message to standard input. Text requests stay as they are.
- **Decoding** uses Go's own JPEG and PNG readers. On a Mac, `/usr/bin/sips` converts HEIC and WebP. There is no new
  dependency. Elsewhere those two are refused with "Save it as JPEG first."
- **The frontend** never sees a path. Go keeps the chosen files under a draft id until Save, Cancel or the window closes.

| Decision | Choice | Why |
|---|---|---|
| Reading the photo | the agent you already have | no new service or key; Zenmark still talks to no provider |
| No category fits | you choose | a guess would hide the recipe in the wrong place |
| Original photo | off by default | an export copies it to the website, and a cookbook page is often someone else's work |
| Review | always | a misread amount spoils the dish |

## Interfaces

```sh
zenmd import <file>... [--template <id>] [--folder <path>] [--name <file>] [--dish <photo>]
             [--agent <id>] [--keep-original] [--save] [--yes]
zenmd import ~/Desktop/beans.heic                       # print the recipe
zenmd import page1.jpg page2.jpg --dish soup.jpg --save # write it, in the category the agent picked
zenmd import inbox/2026-10-04-0941.md --template recipe # a voice note becomes a recipe
```

Config, in `.zenmd.yml`: `import.keep-original` (default `false`). A page template may carry a hint for the agent:

```yaml
# builtins/pagetemplates/recipe.yml
import:
  hint: "One ingredient per line inside :::ingredients, amount first. One action per step in Method."
```

```go
package agents
type Image struct { Mime string; Data []byte }            // Request.Images []Image `json:"-"`; ActionImport = "import"
func (a Agent) TakesImages() bool                         // the claude preset and endpoints
func CanSee(ctx context.Context, a Agent) (bool, error)   // behaviour 9
func (s *Store) AllowedImages(a Agent) bool               // a permission of its own beside Allowed
func (s *Store) AllowImages(a Agent) error

package pageimport
type Options struct {
	Root, Template, Folder, Name, Dish string
	Files                              []string
	KeepOriginal                       bool
	// and what the host gives: the built-in templates and plugins, config.yml, a photo cache, the problem check
}
type Folder struct { Path, Title string }
type Draft struct {
	Folder, Name, Text string    // Folder is "" when none fits
	Folders            []Folder
	Check              []string  // behaviour 14
}
func Request(o Options) (agents.Request, error)           // also what the permission dialog shows
func Parse(o Options, answer string) (Draft, error)       // behaviours 13, 14 and 18
func Save(o Options, d Draft) (page string, err error)    // all the files or none
```

App service: `PickImport() (ImportFiles, error)`, `ImportPrompt(id, options)`, `StartImport(id, options)` (streams through
`agent:output`), `ImportDraft(id)`, `SaveImport(id, draft)`, `CancelImport(id)`, `ImportTemplateFor(folder)`, `ImportAllow(id, options)`, `ImportName(id, folder, name)`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1, 3, 4, 11, 12 | dialog: no agent, photo roles, template, Try Again, nothing written before Save | `apps/zenmark/frontend/src/shell/importpage.test.ts` |
| 2 | types and counts | `engine/pageimport/files_test.go: TestAccepts` |
| 5 | upright, scaled, no camera details; the original untouched | `engine/pageimport/photo_test.go: TestPrepare, TestDropsLocation` |
| 5 | HEIC and WebP on a Mac; the message elsewhere | `engine/pageimport/photo_test.go: TestConvert` |
| 6 | what is sent, and that names and paths are not | `engine/pageimport/request_test.go: TestRequest, TestNoPaths` |
| 7 | text permission does not cover photos | `engine/agents/images_test.go: TestImagePermission` |
| 8 | the bytes each kind of agent gets; text requests unchanged | `engine/agents/images_test.go: TestClaudeInput, TestEndpointInput, TestTextUnchanged` |
| 9 | a server that ignores the picture is refused; a pass is remembered | `engine/agents/seecheck_test.go: TestBlindModel, TestRemembered` |
| 10, 14 | unsure items and missing required fields are listed | `engine/pageimport/parse_test.go: TestToCheck` |
| 13 | the category list; an answer off the list is none | `engine/pageimport/folders_test.go: TestFolders, TestUnknownFolder` |
| 15, 17 | names, no overwrite, all or nothing | `engine/pageimport/save_test.go: TestName, TestNeverReplaces, TestAllOrNothing` |
| 16 | the original and `source`, with and without a source in the recipe | `engine/pageimport/save_test.go: TestKeepOriginal` |
| 18 | fields, HTML, links, pictures, blocks | `engine/pageimport/parse_test.go: TestOnlyTemplate` |
| 19, 20 | output, exit codes | `internal/cli/import_test.go` |
| all | a fake agent's recipe saved in a fresh cookbook has no problems in `zenmd check` | `internal/cli/import_test.go: TestCookbook` |

Edge cases: a sideways photo; a 50-megapixel photo; a recipe in Romanian; two recipes in one photo (the first is read and
the other is named under To check); no recipe in the photo; a folder with no categories; an answer wrapped in a code fence or
after a `<think>` section; a full disk.

By hand, on a Mac, before it is called done: a printed page, a handwritten card and a phone screenshot, each with
Claude Code and with one local vision model. Compare every amount with the original.

## UI

```text
┌ New from photo ──────────────────────────────────────────┐
│ Template [Recipe ▾]  Category [Soups ▾]  Name [bean-soup] │
├──────────────────────────┬───────────────────────────────┤
│                          │ To check                      │
│   the photo              │ · Servings: not in the photo  │
│   (‹ 1 of 2 ›)           │ Bean soup          [Source]   │
│                          │ Ingredients · Method …        │
├──────────────────────────┴───────────────────────────────┤
│ ☐ Keep the original                     [Cancel] [Save]   │
└──────────────────────────────────────────────────────────┘
```

- **Reused:** the New Page dialog (frame, labels, Template picker, focus and Esc), the Agent panel's first-use dialog, streaming
  text and Stop, `host.preview` for the rendered page, image zoom for the photo, and the problem rows of the Inspector.
- **New, with a reason:** two columns inside a dialog, because the photo and the page have to be compared. They stack under 900 px, as the editor's Split does.
- **States:** no agent; asking permission; reading (the text as it arrives); this model can't read photos; failed; ready; saving failed.
- **Keyboard:** Tab runs through the fields, the photo, the page and the buttons; ⌘↩ saves; Esc asks before it throws away a finished page.
- **Accessibility:** "Reading…" and "Ready to check" are announced; To check is a list that takes the focus when it has rows; reduced motion is respected.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Text in a photo or file gives the agent orders | it is marked as data, the claude preset has no tools, and the answer can only become a page (18) that you review | `parse_test.go: TestOnlyTemplate`, `request_test.go: TestMarked` |
| The answer picks where to write | the folder must be on Zenmark's list and the name goes through `PagePath`; links on the way are refused | `save_test.go: TestNoEscape` |
| A photo leaves the Mac without your knowing | its own permission, showing the photos; a model server must be on this Mac | `images_test.go: TestImagePermission, TestLoopbackOnly` |
| A photo gives away where it was taken | camera details are dropped before sending and before saving | `photo_test.go: TestDropsLocation` |
| A crafted or huge image | size and pixel limits (40 MB, 100 megapixels) are read from the header before decoding; `sips` runs by full path with a time limit | `photo_test.go: TestLimits` |
| A downloaded cookbook's template steers the agent | its text is in the prompt you are shown, and the answer has the same limits | `request_test.go: TestTemplateIsData` |
| Private text in logs | only counts, sizes and outcomes are logged | `apps/zenmark/importpage_test.go: TestNotLogged` |

## Notes

- **Out of scope:** importing from a web address (the engine does not fetch); translating or converting units; cutting the
  dish out of a page photo; several recipes in one go; changing an existing page from a photo; reading text in photos without an agent.
- **Phase 1 is built.** The check by hand on a Mac (Tests) is still to do: real photos, HEIC and WebP through `sips`, and the file chooser.
- **iPhone (app/ios).** Agents don't run there. A voice note is already a text file in `inbox/`, so phase 1 can turn it into
  a recipe on the Mac. A photo from the phone can take the same way later.
- **Recipe pictures.** The dish photo goes in the template's `image` field, `cover` today. If the recipe layout's picture work
  changes that field, this follows it.
- **Checked on 24 December 2026.** Claude Code 2.1.358 accepts the preset's options together with `--input-format stream-json`
  and an image message, but reading a photo was not tried, because it was not signed in there. Ollama's documentation lists
  base64 images for `/v1/chat/completions`. For mlx-vlm I did not find `data:` addresses documented, so behaviour 9 decides. A kept
  original linked from `source` passes `zenmd check` and is copied into the exported website.
- **Integration (done by the lead at merge):** `Request.Images` and `ActionImport` in `engine/agents/{prompt,run,endpoint,allow}.go`;
  `import:` in `engine/sitetemplates/pages.go` and the hint in `builtins/pagetemplates/recipe.yml`; `import.keep-original` in
  `engine/config`; `import` in `internal/cli/cli.go` and the CLI reference; the menu item in `apps/zenmark/menu.go`; the service calls in
  docs/wiki/PLAN.md and the fake api; a step in `keep-a-cookbook.md` and `ask-an-agent.md`; the dialog in docs/wiki/UI.md; the row in specs/README.md.
- **App Store / sandbox:** that build has no agents, so it has no import.
- **Changelog:** Added: New from Photo or File… and `zenmd import` turn a photo or a text file into a page with your agent, such as a recipe in the right category, and show it for checking before anything is saved (engine/page-import).
- **Sources:** [images in Claude Code's streaming input](https://code.claude.com/docs/en/agent-sdk/streaming-vs-single-mode.md), [Ollama's OpenAI compatibility](https://docs.ollama.com/api/openai-compatibility), [mlx-vlm](https://github.com/Blaizzy/mlx-vlm).

## Prompt

> Implement phase 1 of `specs/engine/page-import/spec.md` following the rules in `specs/README.md`. Context: agents are in
> `engine/agents` (read `run.go`, `endpoint.go`, `prompt.go`, `allow.go`), page templates and page names in
> `engine/sitetemplates`, and the dialog to copy is `apps/zenmark/frontend/src/shell/newpage.ts`. Tests first, committed failing.
> Use a fake agent and a fake server; no test needs a real model or the network. No new dependencies. Leave the files under
> Integration to the lead: list the exact lines you need there. Done when the tests in the table pass, with
> `go vet ./... && go test ./...` and, in the frontend, `npx tsc --noEmit && npx vitest run`.
