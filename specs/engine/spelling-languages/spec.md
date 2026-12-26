---
layout: spec
status: in-progress
wave: 99
depends-on: [ui/lint, ui/check-settings, ui/selection-menu, kit/addons]
owns:
  - "engine/spelling/**"
  - "engine/lint/**"
  - "engine/session/lint.go"
  - "engine/session/lint_test.go"
  - "engine/session/spelling.go"
  - "engine/session/spelling_test.go"
  - "engine/config/spelling.go"
  - "engine/config/spelling_test.go"
  - "internal/cli/spelling.go"
  - "internal/cli/spelling_test.go"
  - "apps/zenmark/spelling.go"
  - "apps/zenmark/spelling_test.go"
  - "apps/zenmark/frontend/src/shell/checks.ts"
  - "apps/zenmark/frontend/src/shell/checks.test.ts"
  - "apps/zenmark/frontend/src/shell/spelling.ts"
  - "apps/zenmark/frontend/src/shell/spelling.test.ts"
  - "docs/public/zenmd/how-tos/check-spelling-in-your-language.md"
target: 0.12.0
branch: feature/engine-spelling-languages
---
# engine/spelling-languages

## Purpose

Check spelling in Romanian as well as English. You install Romanian from Settings with one click, or add dictionary
files of your own for any other language.

| Phase | Wave | What you get |
|---|---|---|
| 1 | 99 | The engine and `zenmd spelling`: install Romanian, add your own files, choose languages |
| 2 | 100 | The same in Settings › Checks, and Install on a page whose language is missing |

**Words used here.** A **language** is a full word list that Vale checks against. **My Dictionary** and **This Folder's
Dictionary** stay what they are: single words you add. The app and the CLI never call a language a dictionary, except for
the files you add, because that is what those files are called.

## Behaviour

### Languages

1. **English is built in** (Vale's own). With only English on, checking works exactly as it does today.
2. **Romanian is offered by name.** Nothing is bundled. Installing downloads one pinned file of 0.6 MB, only when you ask.
3. **Your own files** can be:
   - a Hunspell pair, `xx.dic` and `xx.aff`, as LibreOffice and Firefox use. Choosing either one finds the other beside it;
   - a word list, `.txt`, one word a line, such as medical terms. It counts on every page, whatever its language.
4. **Installing turns the language on** for all folders, next to the ones already on.
5. **Removing** deletes its files and takes it out of `config.yml`. A folder that names it says it is not installed. English cannot be
   removed, only turned off.

### Which language a page is checked in

6. **A word is right when any language that is on knows it.** So a folder that mixes Romanian and English needs no setup.
   The cost is that a Romanian typo that is also an English word is not marked.
7. **A folder can choose** with `spelling.languages` in `.zenmd.yml`, which replaces the global list.
8. **A page can choose** with `lang: ro` in its frontmatter, the key exported websites already use. Then only that language
   and your word lists count. `ro-RO` means `ro`.
9. **A language that is not installed marks nothing.** The page's spelling is off, and Problems says "Spelling is off here:
   Romanian is not installed." Today such a page is checked as English.
10. **A folder with its own `.vale.ini`** keeps full control, as today. The languages here do not apply, and `zenmd spelling list` says so.

### Romanian

11. **Inflected forms are known**, such as *învățătorii* and *cetățenii*, and words with ă, â, î, ș and ț are checked. Vale's
    standard filter skips every word with such a letter, so Zenmark brings its own filters.
12. **Older ş and ţ (cedilla) count as ș and ț.** One Problems row per page suggests the comma-below letters; words are not marked for it.
13. **Words typed without diacritics are marked** when they are not words: *fierbinti* is, *fata* is not.

### Checking a file before it is kept

14. **Limits:** a `.dic` or `.txt` of at most 20 MB, an `.aff` of at most 4 MB, regular files only, in an encoding the `.aff`
    names or UTF-8. A `.dic` starts with its number of words.
15. **Shared flags are separated.** When a prefix class and a suffix class use one flag, Zenmark gives the prefix class a flag of
    its own in the installed copy (see Notes). Your file is not changed.
16. **A trial run:** Vale loads the language and checks one line. If it fails, nothing is installed and the reason is shown.
17. **All or nothing.** A failed or stopped install leaves what was there before. Installing again replaces the language.

### Settings (phase 2)

18. **Settings › Checks › Spelling and style** gains a **Languages** list: a switch for each installed language, **Install** on Romanian
    until it is there, **Remove** on the others, and **Add Dictionary Files…**.
19. Each language shows its source and licence. A change checks the open pages again at once.
20. The row of behaviour 9 has an **Install** button when the language is one Zenmark offers, and **Open Settings** when it is not.

## Architecture

:::tab-set
:::tab-item{title="1. Download"}
Only Install uses the network, for one file whose address and checksum are built in.

```lini assets/spelling-1.lini
```
:::
:::tab-item{title="2. Check and keep"}
The files are checked, prepared for Vale and tried before they are saved.

```lini assets/spelling-2.lini
```
:::
:::tab-item{title="3. Use"}
Vale marks the words that no language knows.

```lini assets/spelling-3.lini
```
:::
:::

The finished drawing for other viewers: [spelling](assets/spelling.svg).

- **`engine/spelling`** (new) holds the offered languages, the download, the checks, the flag rewrite and the store. It uses only the
  standard library. The CLI and the app both call it.
- **The store** is `spelling/` beside `config.yml`: `ro.dic`, `ro.aff`, `ro.yml` (name, source, version, licence, checksum) and
  `ro.license.txt`. All folders share it.
- **`engine/lint`** writes a private Vale setup for each set of languages: `Vale.Spelling = NO` and one rule, `Zenmark.Spelling`, with
  `custom: true`, `dicpath` set to the store, `append` when English is on, and Zenmark's filters. The rule's name
  ends in `.Spelling`, so My Dictionary keeps working on it. With only English on, today's setup is used unchanged.
- **`engine/session/lint.go`** works out the languages from the page, the folder and `config.yml`, in that order.

| Decision | Choice | Why |
|---|---|---|
| Bundle or download | download on request | nothing to add to the app for people who don't write Romanian, and Zenmark does not redistribute the files |
| Which Romanian | the Rospell word list 3.3.10, 181,357 entries | LibreOffice's own Romanian dictionary; the same version is in its repository today |
| Licence | used under MPL 1.1 (it is GPL 2, LGPL 2.1 or MPL 1.1, your choice) | the MPL covers only those files, not the app around them; the licence is saved beside them |
| Where from | `dictionary-ro` 3.0.0 on the npm registry | a published version cannot change, and one archive holds both files and the licence |
| Not the template catalog | a built-in address and checksum | the official catalog is not open yet, and it accepts only templates; Romanian can move there later |
| Mixed folders | any language that is on | guessing the language of short paragraphs, titles and lists would mark correct words |

## Interfaces

```sh
zenmd spelling list [--json]                  # installed and offered languages, and which are on here
zenmd spelling install ro                     # download, check, turn on
zenmd spelling add ./fr.dic [--name French]   # your own .dic with its .aff, or a .txt word list
zenmd spelling remove fr
zenmd spelling use en ro [--folder]           # all folders, or this folder's .zenmd.yml
```

An id is the file's name in lower case (`fr_FR.dic` is `fr`), or `--id`. `en` is reserved.

```yaml
# config.yml or .zenmd.yml
spelling:
  languages: [en, ro]   # default [en]
```

```go
package spelling
type Language struct {
	ID, Name, Version, Source, License string
	Installed, WordList                bool
}
type Store struct{ Dir string }
func Offered() []Language
func (s Store) List() ([]Language, error)
func (s Store) Install(ctx context.Context, id string, try Try) (Language, error)
func (s Store) Add(ctx context.Context, path, id, name string, try Try) (Language, error)
func (s Store) Remove(id string) error
type Try func(ctx context.Context, dir, id string) error  // the trial run; nil without Vale, and then it is skipped

package lint
type Languages struct { Dir string; IDs []string }        // IDs may hold "en"
func (l *Linter) LintLanguages(ctx context.Context, root, path string, content []byte, langs Languages) ([]Alert, error)

package config
func (c *Config) SpellingLanguages(frontmatter map[string]any) []string
```

`Linter.Lint` stays, so apps on the engine keep compiling. `LintResult` gains `missing`, the language of behaviour 9.
App service: `SpellingLanguages()`, `InstallLanguage(id)`, `AddLanguage()` (opens the file chooser), `RemoveLanguage(id)`,
`UseLanguages(ids, folder)`, and the event `spelling:changed`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | only English: the same setup and arguments as today | `engine/lint/languages_test.go: TestEnglishUnchanged` |
| 2, 17 | the pinned file from a fake server; a wrong checksum or a stop leaves nothing | `engine/spelling/install_test.go: TestInstall, TestChecksum, TestStopped` |
| 3 | pair, missing `.aff`, word list | `engine/spelling/add_test.go: TestPair, TestNoAff, TestWordList` |
| 4, 5 | on after install, off after remove, English stays | `internal/cli/spelling_test.go: TestInstallTurnsOn, TestRemove` |
| 6, 7, 8 | page over folder over global; `ro-RO`; word lists always | `engine/config/spelling_test.go: TestLanguages` |
| 9 | not installed: Vale is not run and `missing` is set | `engine/session/spelling_test.go: TestMissing` |
| 10 | `.vale.ini` wins | `engine/lint/languages_test.go: TestOwnConfig` |
| 11 | the filters check words with diacritics and skip `README.md`, `v2.1`, `HTTP`, `GitHub` | `engine/lint/languages_test.go: TestFilters` |
| 11, 13 | real Vale, small Romanian fixture: inflected forms, typos, no diacritics | `engine/lint/romanian_test.go: TestRomanian` (skipped without Vale) |
| 12 | cedilla accepted, one row | `engine/lint/romanian_test.go: TestCedilla`, `engine/session/spelling_test.go: TestCedillaRow` |
| 14, 16 | limits, links, encodings, a file Vale cannot load | `engine/spelling/add_test.go: TestLimits, TestEncoding, TestTrial` |
| 15 | shared flags with one-letter, long, number and aliased flags; the source untouched | `engine/spelling/flags_test.go: TestSeparate, TestSourceUntouched` |
| 18, 19, 20 | list, switches, Install, Remove, errors, the Problems row | `apps/zenmark/frontend/src/shell/spelling.test.ts` |

Edge cases: `lang: fr` with only Romanian installed; a folder list that is empty (spelling off) or names an unknown id;
no network; the store deleted while the app runs; two windows installing at once; a word right in one language and in My Dictionary.

The fixture is a few dozen words written for the test, so no licensed word list enters this repository.

By hand, on a Mac: install Romanian, open a Romanian and a mixed page, add a French dictionary from LibreOffice, remove both.

## UI

```text
Checks                 │ Spelling and style
  Spelling and style   │ …the two switches, as today…
  Page structure       │
  Links and images     │ Languages
  Lini figures         │ ☑ English    Built in
                       │ ☑ Romanian   Rospell 3.3.10 · MPL 1.1        [Remove]
                       │ ☐ French     Your files                      [Remove]
                       │ [Add Dictionary Files…]
```

- **Reused:** the Settings frame, the switch rows of Settings › Checks, the quiet kit buttons, and the file chooser of File › Open…. No new pattern.
- **Romanian before it is installed:** its row has no switch, only **Install (0.6 MB)**.
- **States:** installing, with Stop; no network ("Could not download Romanian. Check your connection."); a refused file, with the
  reason under the list; read-only app, everything greyed with the existing tip.
- **Keyboard:** Tab through the switches and buttons; after Remove the focus goes to the next row.
- **Accessibility:** installing, done and failed are announced; each button names its language ("Remove Romanian").

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A changed or swapped download | HTTPS, one built-in address, SHA-256 checked before unpacking | `install_test.go: TestChecksum` |
| An archive that writes elsewhere or is huge | only the three named files are read, into memory, with size limits | `install_test.go: TestArchive` |
| A crafted dictionary | limits, regular files, the trial run, and Vale's existing time limit and separate process | `add_test.go: TestLimits, TestTrial` |
| An id that leaves the store | ids are letters, digits, `-` and `_` | `add_test.go: TestID` |
| A folder you downloaded installs something | a folder can only name languages; installing takes your click or command | `spelling_test.go: TestFolderNeverInstalls` |
| The download says who you are | no cookies, no folder or page data, `User-Agent: zenmd/<version>` | `install_test.go: TestRequest` |

## Notes

- **Phase 1 is built.** Phase 2 also has to reload the settings of open windows: a folder that is open does not see a change the
  command line makes to `config.yml` until it is opened again.
- **Details settled while building:** an empty list turns only spelling off, and Vale's other checks stay; with a page `lang`, the word
  lists that are on count, not every installed one; the cedilla row is a suggestion named `Zenmark.Letters`.
- **Tested on 24 December 2026** with Vale 3.25.1, the version Zenmark bundles, and the Romanian file above:
  - Vale keeps one affix class per flag. The Romanian file uses 11 flags for a prefix and a suffix class at once, so one
    replaces the other. On 3,156 words from the Romanian manual pages, Vale marked 373 that Hunspell accepts, such as *acesta* and *afișează*.
  - After behaviour 15, Vale and Hunspell gave the same answer for all 3,156 words, and also with 1,500 misspelled words, without
    diacritics, and with cedillas. None of 14 other dictionaries tried (Bulgarian to Ukrainian) shares flags.
  - Today's English check marks 38 words of a 98-word Romanian page and skips all with diacritics.
  - With English also on, 2 of 1,484 misspelled words pass, because they are English words.
  - A check took about 0.2 s with Romanian and 0.1 s without.
- **Known limit:** with Romanian on, *café* and *naïve* on an English page are marked, because Vale's filter no longer hides them. My Dictionary takes them.
- **Out of scope:** guessing a page's language; suggested spellings; `zenmd check` running Vale (it does not today); LibreOffice
  `.oxt` files; Romanian grammar; more offered languages (each is a row in a table, once tested).
- **Also tried on real files:** Romanian installed from the registry, and 14 other dictionaries added and loaded by Vale.
- **Integration (done by the lead at merge):** `spelling` in `internal/cli/cli.go` and the CLI reference; the `spelling:` key in
  `engine/config/config.go` and the configuration reference; the store and trial run in `addons/vale`; the api files and the fake; the Problems row
  in `kit/ui/src/inspector/problems.ts`; docs/wiki/{ADDONS,PLAN,UI}.md; the row in specs/README.md.
- **App Store / sandbox:** the store is in the app's container, and files come through the file chooser. Check that this build may
  make outgoing connections; if not, it offers only Add Dictionary Files….
- **Changelog:** Added: spelling in Romanian, installed from Settings › Checks or with `zenmd spelling install ro`, and in any other language from your own dictionary files (engine/spelling-languages).
- **Sources:** [Vale's spelling rule](https://docs.vale.sh/checks/spelling), [Vale and Hunspell](https://docs.vale.sh/guides/hunspell), [dictionary-ro](https://npmjs.com/package/dictionary-ro).

## Prompt

> Implement phase 1 of `specs/engine/spelling-languages/spec.md` following the rules in `specs/README.md`. Context: Vale runs in
> `engine/lint/lint.go`, the session calls it in `engine/session/lint.go`, single words are in `engine/config/dictionary_edit.go`, and
> `internal/cli/dictionary.go` is the model for the command. Read Notes first: the flag rewrite (behaviour 15) is what makes Romanian
> right. Tests first, committed failing. Use a fake server and a small fixture; no test downloads anything. No new
> dependencies. Leave the files under Integration to the lead: list the exact lines you need there. Done when the phase 1 tests
> in the table pass, with `go vet ./... && go test ./...`, also with `-tags addon_vale`.
