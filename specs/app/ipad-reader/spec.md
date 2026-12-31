---
layout: spec
status: specified
wave: 113
depends-on: [kit/ios, app/ios]
owns: ["kit/ios/Sources/ZenmarkKit/**", "apps/ios/Tests/**", "apps/ios/zenmark/**", "apps/ios/README.md", "apps/ios/release.sh", "apps/ios/release_test.go", "apps/ios/ExportOptions.plist"]
target: Later
branch: feature/app-ipad-reader
---
# app/ipad-reader

## Purpose

Zenmark on the iPad as a calm reader that looks and moves like the Mac app: one
button to open a folder, the page list beside the page, back and forward, and
pages that open at once. Reading only: no listening, recording or trial tools in
the Zenmark app. It is the reading part of [app/ipad](../ipad/spec.md) phase 1,
narrowed so it can ship now, and it keeps working with the iPad's Developer Mode
turned off.

## Behaviour

### Start

1. **One button.** With no folder open, the window shows the Zenmark mark, the
   line "Read a folder of Markdown pages", and one filled button in the centre:
   **Open a Folder**. It opens the system folder picker (iCloud Drive, On My
   iPad, a server share such as SMB, or a provider like Working Copy). There is
   nothing else on this screen: no Demo, Record or Results.
2. **Comes back where you left.** The app remembers the folder and the last page,
   and at start opens that page in that folder, scrolled to where you were.

### Reading

3. **Like the Mac.** In a regular width the page list is a column on the left
   (300 pt) and the page fills the rest. The list shows the folder's tree with the
   Mac sidebar's titles, order, hidden pages and sections; sections fold and
   unfold, and each window remembers what is folded. The page you read is marked
   in the list, also after following a link, and the list scrolls to show it.
4. **Folder menu.** The folder's name heads the list. Its menu has **Open Another
   Folder…**, the last five folders (choose one to switch), and **Close Folder**,
   which returns to the start screen and forgets the folder.
5. **Hide the list.** A button at the top left and ⌘\ show or hide the list.
   Below 1,000 pt the list opens over the page and closes when you pick a page.
   In a compact width (iPad split view, iPhone) the app is a stack: the list,
   then the page with a back button to it.
6. **Search** stays in the list (the `find` feature): matches replace the tree
   while you type, and choosing one opens the page.

### Moving around

7. **Back and forward.** ‹ and › at the top left of the page go through the
   pages read in this window, as in a browser and in the Mac app. They are dimmed
   at the ends. ⌘[ and ⌘] do the same, and swiping from the left edge goes back.
   Going back returns to the place on that page you left.
8. **Links.** Links between pages open in the app and add to the history. A jump
   within a page (a heading link) is part of the history too. Outside links ask
   first, then open in Safari.
9. **Title.** The top bar shows the page's title, never its path.

### Speed

10. **Open at once.** Opening a folder that has been opened before shows its last
    copy straight away: the list and the last page appear without waiting for the
    folder to be read again. The copy is brought up to date in the background, a
    small "Updating… 120 files" line sits at the foot of the list meanwhile, and
    the list refreshes when it is done.
11. **One web view.** One web view per window shows every page: choosing a page
    loads it into that view instead of making a new one. A web view is made ready
    while the app starts, before the first page is asked for.
12. **Targets,** on the slowest iPad in use (iPad Pro 11-inch, 2018):
    a page of 50 KB shows in under 300 ms after it is chosen; the app shows the
    last page under 1.5 s after a cold start, when the folder has a copy; going
    back shows the previous page in under 150 ms. Measured by the app's own
    timings in the tests (`PageLoadTests`).
13. **Changed under you.** When the update finds the page on screen changed, the
    page stays as it is and a small **Updated · Show** pill appears at the top;
    tapping it reloads the page at the same place.
14. **Out of reach.** When the folder can't be read (a server share that dropped,
    iCloud offline), the app opens its last copy and shows "Showing the copy from
    14:05. The folder can't be reached." with **Try Again** and **Choose Again**.
    Without a copy, the start screen shows the same message under the button.

### Reading only

15. **No other tools.** Zenmark for iOS is built with the features `reader`,
    `nav` and `find` only, so no Listen, Record, microphone request or player
    exists in it. The trial's **Open the Demo** and **Results** appear only in a
    build with the new `trial` feature (`features: [reader, nav, find, trial]`),
    which the Cookbook trial keeps.

### Without Developer Mode

16. **Release install.** `task ios:release DEVICE="My iPad"` builds Zenmark in
    Release, signs it for ad hoc distribution with the team's Apple Distribution
    certificate and an ad hoc profile for the registered devices (Xcode makes
    both on first use with `-allowProvisioningUpdates`), and installs it on the
    connected device. That build opens with Developer Mode turned off.
17. **How-to.** `apps/ios/README.md` gets "Use Zenmark without Developer Mode":
    why a development build needs Developer Mode, the one-time steps (an Apple
    Distribution certificate in Xcode › Settings › Accounts › Manage
    Certificates; the iPad registered to the team, which `task ios:device` already
    did), then `task ios:release`, then turning Developer Mode off in
    Settings › Privacy & Security. It says an ad hoc build stops opening when its
    profile expires (one year) and how to renew (run `task ios:release` again),
    and names TestFlight as the other way.

## Architecture

All of it is SwiftUI in `kit/ios/Sources/ZenmarkKit`, shared by every iOS app;
the engine and the bridge do not change.

| Piece | Where | Change |
|---|---|---|
| Start screen | `StartView.swift` (new) | the mark, one line, **Open a Folder**, the out-of-reach message |
| Layout | `RootView.swift` | `NavigationSplitView` with the page list and one `ReaderView`; stack in compact width; ⌘\ |
| Page list | `PageList.swift` | the tree with folding sections and the marked page; folder menu; the update line |
| History | `History.swift` (new) | back and forward stacks of `(path, fragment, scroll)` per window |
| One web view | `PageView.swift`, `ReaderView.swift` (new, replaces `PageScreen.swift`) | one `WKWebView` per window that loads each page; reports the path it shows so the list follows links; restores scroll |
| Warm start | `WebViewPool.swift` (new) | one web view made at launch with the page scheme's configuration |
| Open fast | `Library.swift`, `Mirror.swift` | open the existing copy first, sync after, refresh the tree; out of reach falls back to the copy; recent folders and last page per folder in `BookmarkStore` |
| Features | `Features.swift`, `apps/ios/zenmark/app-assembly.yml` | `trial` gates Demo and Results; Zenmark lists `[reader, nav, find]` |
| Release | `apps/ios/release.sh`, `apps/ios/ExportOptions.plist`, `Taskfile.yml` (Integration) | archive, export for release-testing (ad hoc), install with `xcrun devicectl device install app` |

The page's look is the engine's: the same layouts and styles as the Mac. The
chrome around it uses the system's plain style with the brand tint (black), so
it stays black and white like the Mac (docs/wiki/UI.md).

## Interfaces

```swift
// History.swift
struct Place: Equatable, Codable { var path: String; var fragment: String?; var scroll: Double }
@MainActor final class History: ObservableObject {
    @Published private(set) var current: Place?
    var canGoBack: Bool { get }
    var canGoForward: Bool { get }
    func visit(_ place: Place)          // drops the forward stack
    func updateScroll(_ scroll: Double) // the place on the current page
    func back() -> Place?
    func forward() -> Place?
}

// Library.swift (additions)
enum FolderState: Equatable { case none, opening, ready, updating(files: Int), unreachable(copyFrom: Date?) }
@Published var state: FolderState
@Published var recent: [RecentFolder]           // at most 5, newest first
func close()                                    // start screen, forgets the folder
func lastPlace(for folder: Folder) -> Place?

// Features.swift
let trial: Bool                                  // "trial" in the assembly's features
```

```sh
task ios:release [DEVICE="name or UDID"] [TEAM=…] [APP=zenmark]   # apps/ios/release.sh
```

`kit/assembly`: `trial` joins `iosFeatures`, needing `reader` (Integration).

## Tests

Written first and committed failing. Swift tests are in `apps/ios/Tests` and run
with `xcodebuild test` on a simulator; Go tests check the scripts and files.

| # | Behaviour | Test |
|---|---|---|
| 1 | no folder → only Open a Folder | `apps/ios/Tests/StartTests.swift: testStartShowsOneButton` |
| 2 | last folder and page and scroll come back | `LibraryTests.swift: testRestoresLastPlace` |
| 3 | list follows links; folds kept | `PageListTests.swift: testMarkedRowFollowsPage`, `testFoldsKeptPerWindow` |
| 4 | recent folders, close | `LibraryTests.swift: testRecentFoldersAtMostFive`, `testCloseForgets` |
| 5 | layout by width | `RootTests.swift: testCompactIsStack` |
| 7 | back and forward, ends, scroll | `HistoryTests.swift: testBackForward`, `testVisitDropsForward`, `testBackRestoresScroll` |
| 8 | links and fragments in history; outside asks | `PageLoadTests.swift: testLinkAddsToHistory`, `testOutsideLinkAsks` |
| 10 | copy first, sync after | `LibraryTests.swift: testOpensCopyBeforeSync`, `testTreeRefreshedAfterSync` |
| 11 | one web view for all pages | `PageLoadTests.swift: testOneWebViewPerWindow` |
| 12 | timings | `PageLoadTests.swift: testPageUnder300ms`, `testBackUnder150ms` (simulator limits ×2; the device numbers go in the report) |
| 13 | changed page → pill, no reload | `LibraryTests.swift: testChangedPageShowsPill` |
| 14 | unreachable → copy with message | `LibraryTests.swift: testUnreachableOpensCopy` |
| 15 | features | `FeatureTests.swift: testReaderHasNoListenRecordDemoResults`; `kit/assembly/assembly_test.go` (lead, Integration) |
| 16 | release script | `apps/ios/release_test.go: TestReleaseScript` (stand-in xcodebuild and devicectl on PATH, as run_test.go does: archive, export with ExportOptions method release-testing, install) |
| 17 | how-to | `apps/ios/release_test.go: TestReleaseHowTo` (README section names task ios:release, Developer Mode, the expiry) |

Edge cases: a folder with one page and no sections; a page deleted while open
(history skips it with "That page is gone."); a fragment that no longer exists;
a folder renamed on the server (a new recent entry, the old one says it can't be
reached); 2,000 pages in the list (scrolls smoothly, built lazily).

## UI

- **Reuses:** the Mac's panel columns (page list left, page right, docs/wiki/UI.md
  Views) and its back and forward buttons; the system's split view, toolbar,
  menus and search field, tinted black. The start screen follows the Mac's empty
  states: one line and one filled button, centred.
- **New, with a reason:** the **Updated · Show** pill, from app/ios item 3; the
  out-of-reach line, because a server share can drop.
- **States:** no folder; opening (the list's rows as placeholders, under 1 s);
  updating (the line at the foot); ready; page gone; unreachable with a copy;
  unreachable without one.
- **Keyboard:** ⌘\ list, ⌘[ ⌘] back and forward, ⌘F search, ⌘O Open Another
  Folder, arrows and space scroll the page, Tab reaches every control.
- **Accessibility:** VoiceOver labels ("Back to Recipes", "Show page list"), 44 pt
  targets, Dynamic Type in the chrome, Reduce Motion (no slide when the list
  opens over the page), Increase Contrast.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| a page reaches outside the folder copy | unchanged: the page scheme serves only the copy (kit/ios) | existing `EngineTests` |
| an outside link opens without asking | the confirmation stays for http, https and mailto; other schemes are dropped | `testOutsideLinkAsks` |
| recent folders keep access to folders the user left | Close Folder and a recent entry's **Remove** delete its bookmark; at most five | `testCloseForgets` |
| the release script leaks signing data | it reads the team from the project or the certificate, prints no identity hashes, writes nothing to the project, keeps the archive under `apps/ios/build` (git-ignored) | `TestReleaseScript` |
| a script tries to install where it shouldn't | installs only to the named connected device, never a simulator, and stops when none is connected | `TestReleaseScript` |

## Notes

- **Out of scope:** reading settings (**Aa**), Contents, several windows, the
  menu bar, Listen and Add (app/ipad phases 1 and 2 keep them); TestFlight upload.
- **Integration (lead, at merge):**
  - `Taskfile.yml`: `ios:release`, running `apps/ios/release.sh` with the same env as the other `ios:` tasks.
  - `kit/assembly/catalog.go`: `trial` in `iosFeatures`, needing `reader`; regenerate `apps/ios/zenmark` and `apps/ios/cookbook`; the Cookbook assembly lists `features: [reader, nav, find, listen, capture, trial]` (it is the trial).
  - `kit/assembly/assembly_test.go`: the iOS feature list.
  - `specs/app/ipad/spec.md`: a line in Notes that this spec delivers its phase 1 reading items 2, 3 and 9 in part.
- **App Store / sandbox:** none new. Ad hoc builds are for the team's registered devices only.
- **Changelog:** `Zenmark for iPad as a reader: one button to open a folder, the page list beside the page like the Mac, back and forward, pages that open at once from the last copy, and task ios:release for a build that works with Developer Mode off (app/ipad-reader).`

## Prompt

> Implement `specs/app/ipad-reader/spec.md` following the rules in
> `specs/README.md`, in the worktree you are given. Read `specs/kit/ios/spec.md`,
> `specs/app/ios/spec.md` (Phase 1 and Architecture), `specs/app/ipad/spec.md`,
> `apps/ios/README.md`, `apps/ios/run.sh` and its `run_test.go`, and every file in
> `kit/ios/Sources/ZenmarkKit` and `apps/ios/Tests` first. Tests first, committed
> failing. You may build with `xcodebuild build` and run `xcodebuild test` on an
> iPad simulator destination (headless); never `task ios:*`, never a real device,
> never sign for distribution. Done when the Swift tests and `go test ./apps/ios/...`
> pass, the Go checks in CLAUDE.md pass, and your report has the Integration lines,
> the simulator timings and anything only a real iPad can show.
