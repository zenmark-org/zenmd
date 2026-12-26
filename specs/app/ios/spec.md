---
layout: spec
status: draft
wave: 100
depends-on: [kit/ios]
owns: ["kit/ios/**", "apps/ios/zenmark/**", "engine/speech/**", "engine/capture/**", "internal/cli/speech.go", "internal/cli/speech_test.go", "internal/cli/capture.go", "internal/cli/capture_test.go", "docs/wiki/ui/ios-mockup.html", ".github/workflows/ios.yml"]
target: Later
branch: feature/app-ios
---
# app/ios

## Purpose

Read your Zenmark folders on an iPhone, on screen or read aloud, offline.
Add to them by talking. Reading comes first: it is built first, and adding
never gets in its way.

| Phase | Wave | What you get |
|---|---|---|
| 0 | 100 | A trial on a real iPhone that proves the risky parts (Notes, Trial) |
| 1 | 101 | Read: open a folder, read and search it offline |
| 2 | 102 | Listen: any page read aloud, with the sentence marked |
| 3 | 103 | Add: voice notes into the folder |
| 4 | later | Your zenmark.org library as a second shelf |

Each phase is useful alone and merges on its own.

## Behaviour

### Phase 1: read

:::tab-set
:::tab-item{title="Pages"}
![The page list: Continue at the top, then Inbox and the folder's pages](assets/pages.png)
:::
:::tab-item{title="Read"}
![A page with Contents, Find, Listen and Add at the bottom](assets/read.png)
:::
:::

1. **Open a folder.** The first screen has one button, **Open a Folder**, which shows the system folder picker (iCloud Drive, On My iPhone, or another provider that allows folders). The app remembers the folder. Several folders can be added and switched between.
2. **Offline.** The app copies the folder's pages to the phone, then the images. Everything copied opens with no network. An image that is not there yet shows its alt text and a **Load** button.
3. **Fresh.** The copy updates when the app opens, when it comes back to the front, and on pull to refresh. The page on screen never reloads by itself: **Updated · Show** appears instead.
4. **Page list.** It has the same order, titles and hidden pages as the Mac sidebar. **Continue** at the top opens the last page where you left it.
5. **Same pages.** The zenmd engine renders on the phone, so layouts, callouts, tabs, maths, Lini and Mermaid match the Mac. What cannot run on iOS is listed in Architecture and shows its source with one line saying why.
6. **Phone reading.** Text starts at 18 px with 20 px margins and follows the system text size. **Aa** sets size, font, line spacing and theme: the Mac's reading settings, kept per phone.
7. **Quiet chrome.** The bars hide as you scroll down and return as you scroll up. Every page keeps its place.
8. **Moving around.** Contents lists the page's headings. Swiping from the left edge goes back. The end of a page links to the next one in the page list. Links between pages open in the app; outside links ask first, then open in Safari.
9. **Big things.** Tables, diagrams and images open full screen with pinch and pan.
10. **Search.** Folder search and find in page use the engine's search and mark matches as on the Mac.

### Phase 2: listen

:::tab-set
:::tab-item{title="Listen"}
![A page being read aloud, with the current sentence marked and a player below](assets/listen.png)
:::
:::

11. **Start.** **Listen** starts at the first sentence on screen. Selecting text offers **Listen from Here**.
12. **Follow along.** The current sentence is marked and kept in view. Scrolling away stops the following; **Back to Voice** resumes it.
13. **What is said.** Headings, paragraphs, lists and callouts are read. Code, tables, maths and diagrams are announced in a few words ("Table, 4 rows") and skipped. A diagram or image with a caption or alt text has that read. Link addresses, footnote marks and frontmatter are never read.
14. **Controls.** Play, pause, sentence back and forward, speed from 0.75× to 2×, a sleep timer, and **Continue to Next Page** (off by default).
15. **Screen locked.** Sound continues with the phone locked or another app open. The Lock Screen, Control Centre and headphones control it. A call or alarm pauses it.
16. **Voice.** It uses voices installed on the phone, with no network. The language comes from the page's `lang`, else the folder's, else English. You pick a voice per language and hear a sample.

### Phase 3: add by voice

:::tab-set
:::tab-item{title="Talk"}
![Recording, with the words appearing as they are spoken](assets/add.png)
:::
:::tab-item{title="Saved"}
![A saved note with its tidied version and Add to a Page](assets/saved.png)
:::
:::

17. **One tap.** **Add** is on every screen and starts recording at once. Words appear as you speak. It listens for English unless you choose another language in Settings. **Done** saves; there is nothing else to fill in.
18. **Your words are the note.** Done writes one new file, `inbox/<date>-<time>.md`, with exactly the transcript. The title is its first words. If you began on a page, the note links back to it.
19. **Never lost.** The recording is kept on the phone until its file is written. It survives a crash, a call or a full iCloud. If transcription fails, the note stays in Inbox with **Try Again**. After saving, the recording is deleted.
20. **Tidy.** On phones with Apple Intelligence, a tidied version (punctuation, paragraphs, lists, check boxes) appears under your words. **Use Tidied** or **Keep Mine**; nothing changes until you choose. Other phones don't show it.
21. **Add to a page.** From Inbox, choose a page and a heading. The note is appended there and leaves Inbox, with **Undo**. If the page changed since the phone last read it, the app refreshes it and appends to the new version; it never overwrites.
22. **While listening.** Add pauses the voice, links the note to the current sentence's heading, and carries on after Done.
23. **From outside.** The Action button, a Control Centre button, a Lock Screen widget and Siri ("Add a note in Zenmark") open the app already recording. A locked phone asks for Face ID first.
24. **Private until filed.** Inbox notes have `draft: true`, so exports and publishing leave them out by default.

### Phase 4: zenmark.org

25. When the service exists, signing in adds a **Library** shelf of your publications and those shared with you. They are read-only, because a publication is a built website. This phase gets its own spec.

## Architecture

:::tab-set
:::tab-item{title="1. Read"}
The Mac and the phone share one folder. The phone reads from its own copy.

```lini assets/parts-1.lini
```
:::
:::tab-item{title="2. Listen"}
The engine turns the page into sentences; the player speaks them and marks them on the page.

```lini assets/parts-2.lini
```
:::
:::tab-item{title="3. Add"}
A voice note is a new file in the shared folder, so it cannot collide with an edit on the Mac.

```lini assets/parts-3.lini
```
:::
:::

The finished drawings for other viewers: [parts](assets/parts.svg), [voice note](assets/voice.svg).

| Decision | Choice | Why |
|---|---|---|
| Where content lives | the folder you already have, in iCloud Drive (owner decision, 23 December 2026) | works with no server; markdown can be added to, a built site can't |
| Rendering | the Go engine inside the app, pages in a web view | one renderer; a second one in Swift would drift |
| App shell | SwiftUI: the screens in `kit/ios`, shared by every iOS app, and Zenmark itself in `apps/ios/zenmark` ([kit/ios](../../kit/ios/spec.md)) | recording, the player, widgets and Siri are system features. Wails v3 has iOS support but calls it experimental, and its guide doesn't cover audio, widgets or extensions |
| Offline copy | Swift copies files with a file coordinator; the engine opens the copy read-only | the engine never meets a file iCloud hasn't downloaded |
| Speech to text | Apple's on-device `SpeechTranscriber`, else `DictationTranscriber` | no audio leaves the phone; needs iOS 26 |
| Read aloud | `AVSpeechSynthesizer` writes audio that the app's own player plays | developers report live speech stalling when the phone locks; a player also gives real seeking |
| Tidying | Apple's on-device model | private and free; optional because older phones lack it |

**The engine on iOS.** `kit/ios/bridge` is the engine for Swift, and `apps/ios/build.sh` builds it as a C archive for each app. The
web view loads pages through a custom URL scheme answered by
`Session.Handler()`, with no local web server. The page runtime gets a
`RuntimeHost` over the web view's message channel.

**What does not run on iOS.** iOS apps can't start other programs, and App Store
rule 2.5.2 bars downloaded code that changes an app's features. So the bridge
is built with the `appstore` tag and leaves out external and script plugins, a
folder's own plugin scripts, the sandbox plugin, Vale and agents.

**A voice note, step by step:**

:::tab-set
:::tab-item{title="1. Talk"}
```lini assets/voice-1.lini
```
:::
:::tab-item{title="2. Save"}
```lini assets/voice-2.lini
```
:::
:::tab-item{title="3. Tidy and file"}
```lini assets/voice-3.lini
```
:::
:::

## Interfaces

Command line first; the app calls the same code.

```sh
zenmd speech <page> [--json]            # the sentences Listen would say
zenmd capture [folder] [--title <s>] [--about <page>] [--json]   # stdin becomes an inbox note
zenmd capture file <note> --to <page>[#heading]                  # append it to a page, remove the note
```

Config: `capture.inbox` (default `inbox`), `speech.lang` (default `en`), `speech.voice` (per
language), `speech.code` and `speech.tables` (`announce`, the default, or `read`).

```go
package speech
type Part struct { Kind, Text, Lang, Block string; Start, End int } // Block and offsets locate the sentence on the page
type Options struct { Lang string; Code, Tables string }
func Script(pageHTML string, o Options) ([]Part, error)

package capture
type Note struct { Title, Body, About string; At time.Time }
func Write(root, inbox string, n Note) (page string, err error)          // never replaces a file
func File(root, note, page, heading, ifHash string) error                // ErrChanged when the page's hash differs
```

An inbox note:

```markdown
---
title: The one in the back bedroom
created: 2026-10-04T09:41:00+01:00
source: voice
about: /heating/bleeding-the-radiators.md
draft: true
---
The one in the back bedroom needed two goes this year. …
```

Bridge (C): the functions in [kit/ios](../../kit/ios/spec.md), which take the
session of an open folder. Methods: `tree`, `page`, `search`, `speech`, `captureWrite`,
`captureFile`, `storageGet`, `storageSet`, `storageKeys`.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1–3 | folder access, copy, refresh, access withdrawn | `apps/ios/Tests/MirrorTests.swift` |
| 4, 5, 10 | the bridge returns the same tree, HTML and matches as a desktop session | `kit/ios/bridge/bridge_test.go: TestSameAsSession` |
| 5 | excluded plugins show source and a reason | `kit/ios/bridge/bridge_test.go: TestExcludedPlugins` |
| 6–9 | text size, hidden bars, saved place, full screen | `apps/ios/UITests/ReadingTests.swift` |
| 6 | every layout fits 390 px, with 44 px touch targets | `apps/ios/web/phone.test.ts` |
| 11, 12 | start point, marking, following | `apps/ios/UITests/ListenTests.swift` |
| 13 | what is said and skipped, for every block kind | `engine/speech/speech_test.go: TestScript, TestOffsetsMatchPage` |
| 14–16 | controls, interruption, language choice | `apps/ios/Tests/PlayerTests.swift` |
| 17, 19 | recording survives a crash, a call, no space | `apps/ios/Tests/RecorderTests.swift` |
| 18, 24 | the note's content, name and draft flag; no overwrite | `engine/capture/capture_test.go: TestWrite, TestWriteNeverReplaces, TestDraft` |
| 20 | nothing changes until chosen; hidden without the model | `apps/ios/Tests/TidyTests.swift` |
| 21 | append under a heading; a changed page is refused | `engine/capture/file_test.go: TestAppend, TestChanged` |
| 22, 23 | the note links to the heading being read; shortcuts start recording | `apps/ios/UITests/AddTests.swift` |
| CLI | output, exit codes | `internal/cli/speech_test.go`, `internal/cli/capture_test.go` |

Edge cases: a folder of 5,000 pages; a 200 KB page; a page in two languages; a
sentence that spans a link and bold text; two notes in the same second; a
folder renamed on the Mac; a 30-minute note; no speech model for the language.

By hand, on a phone: Listen for 30 minutes locked, a call during a recording,
VoiceOver through the three main tasks, and the Action button from locked.

## UI

The mockup (`docs/wiki/ui/ios-mockup.html`) is the reference for spacing and look.

- **Reused:** the colour and type tokens, the page styles, the reading settings, the image and table views, the `icons.ts` icons, and the search result rows.
- **New, with a reason:** a bottom bar (Contents, Find, Listen, Add), because the thumb reaches the bottom of a phone; a player and a recording screen, which the Mac doesn't have.
- **Add** is the only filled button on a reading screen.
- **States:** no folder; copying (with a count); empty folder; page not on the phone yet; folder access withdrawn (**Choose Again**); microphone refused (link to Settings, and typing a note still works); speech model downloading.
- **Accessibility:** system text sizes up to the largest, VoiceOver labels and order, 44 pt targets, Reduce Motion (no wave), Increase Contrast. Recording is shown in words as well as by the wave, with a haptic at start and stop.
- **Today's gap:** I exported `examples/showcase` and opened its 39 pages at 390 px. None scrolls sideways, but many controls are under 44 px high. Phase 1 fixes those in the shared styles.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| Recording without knowing | starts only from a tap, shortcut or Siri; the system's microphone mark and an on-screen timer | `AddTests.swift: testNeverRecordsOnLaunch` |
| Speech leaves the phone | on-device models only; no fallback to a server | `RecorderTests.swift: testNoNetworkRecognition` |
| Notes published by accident | `draft: true` until filed | `capture_test.go: TestDraft` |
| Page content reaching app functions | the web view can call only the `RuntimeHost` methods; the engine's sanitiser and content policy stay on | `bridge_test.go: TestHostMethodsOnly` |
| Reading or writing outside the folder | the engine's containment rule on the copy; writes only through `capture` | `capture_test.go: TestNoEscape` |
| Lost edits | new file per note; append only on a matching hash | `file_test.go: TestChanged` |
| Lost or stolen phone | the copy and recordings use iOS file protection; removing a folder deletes its copy | `MirrorTests.swift: testProtection, testRemove` |

## Notes

- **Out of scope:** a full editor on the phone; iPad layouts, Apple Watch and CarPlay; Android; cloud voices; keeping recordings; spoken formatting commands; filling page templates by voice (a good next step for recipes and trip days, #67 and #68).
- **Trial (phase 0), on a real iPhone.** Go on only if all five hold:
  1. The engine builds for iOS and renders `examples/demo`. It compiles for macOS arm64 without cgo today; the iOS build needs a Mac and is untested.
  2. A 50 KB page shows within 300 ms, and the app stays under 200 MB of memory.
  3. A folder picked in iCloud Drive opens after a restart, with files not yet downloaded.
  4. Listen runs 30 minutes with the phone locked.
  5. A two-minute note is transcribed well enough to keep, in English.
- **Decided by the owner, 23 December 2026:** content comes from folders in iCloud Drive; reading means on screen and aloud; English is the default language for speaking and listening; tidying always asks before it changes your words.
- **zenmark.org gaps for phase 4:** the draft API lists publications, but its tokens are scoped `publish` only. Reading in the app needs a read scope and a way through the access gate without a browser sign-in. The content domain, gate and family details are still draft choices.
- **App Store:** an Apple Developer account; microphone and speech usage texts; background audio. TestFlight first.
- **Integration (done by the lead at merge):** the spec row in specs/README.md; an iPhone row in docs/wiki/ENGINE.md, "The apps"; `speech` and `capture` in `internal/cli/cli.go` and the CLI reference; the config keys in `engine/config`; the Voice rows in docs/wiki/ADDONS.md point here.
- **Changelog:** Added: Zenmark for iPhone reads your folders on screen or aloud, offline, and adds voice notes to them (app/ios).
- **Sources (checked 23 December 2026):** [SpeechTranscriber](https://developer.apple.com/documentation/speech/speechtranscriber), [DictationTranscriber](https://developer.apple.com/documentation/speech/dictationtranscriber), [AVSpeechSynthesizer](https://developer.apple.com/documentation/avfaudio/avspeechsynthesizer), [speech stalling at lock](https://developer.apple.com/forums/thread/849627), [recording from the Lock Screen](https://developer.apple.com/forums/thread/836958), [folder access](https://developer.apple.com/documentation/uikit/providing-access-to-directories), [Foundation Models](https://developer.apple.com/documentation/foundationmodels), [App Review Guidelines](https://developer.apple.com/app-store/review/guidelines/), [Wails on iOS](https://v3.wails.io/guides/mobile/ios).

## Prompt

> Implement phase 0 of `specs/app/ios/spec.md` following the rules in
> `specs/README.md`. Needs a Mac with Xcode and an iPhone on iOS 26. Build
> `apps/ios/bridge` as a C archive with the `appstore` tag and a bare SwiftUI
> app that opens a picked folder, copies it, shows one page, speaks it and
> records one note. Write `kit/ios/bridge/bridge_test.go` first and commit it
> failing. Work only in your worktree and `apps/ios/**`; no new dependencies;
> don't push or touch `main`. Done when each of the five trial points in Notes
> has a measured result, good or bad. Report the numbers, and stop there.
