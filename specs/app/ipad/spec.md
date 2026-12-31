---
layout: spec
status: draft
wave: 104
depends-on: [app/ios, kit/ios]
owns: ["kit/ios/**", "apps/ios/**", "engine/capture/**", "internal/cli/capture.go", "internal/cli/capture_test.go", "docs/wiki/ui/ipad-mockup.html"]
target: Later
branch: feature/app-ipad
---
# app/ipad

## Purpose

Read your Zenmark folders on an iPad, with the page list, the page and a note
side by side. It is the [iPhone app](../ios/spec.md) on a larger screen, not a
separate iPad app. The wide layout is shared: every Zenmark app for iOS gets it,
and the reader is the first.

Everything in app/ios holds here unless this spec changes it.

| Phase | Wave | What you get | Needs |
|---|---|---|---|
| 1 | 104 | Read: columns, windows, keyboard | app/ios phase 1 |
| 2 | 105 | Listen and add beside the page | app/ios phases 2 and 3 |

## Behaviour

### Phase 1: read

![The page list on the left, the page on the right, the actions at the top](assets/read.png)

1. **The same app on both.** Each Zenmark app runs on iPhone and iPad, with the same folders in iCloud Drive. An app without Listen or Add shows no button, shortcut or menu item for it. Each device keeps its own offline copy, reading settings and places.
2. **Wide and narrow.** The window's width class picks the layout, never the device. A regular width gets the wide layout below. A compact width gets the iPhone layout, unchanged.
3. **Page list.** It is a column on the left, 300 pt wide. In windows of 1,000 pt or more it sits beside the page; in narrower ones it opens over the page and closes when you choose a page. The button at the top left and ⌘\\ show or hide it, and each window remembers.
4. **Actions at the top.** Contents, Find, **Aa**, Listen and **Add** sit at the top right, with back and forward at the top left. The top bar stays while you scroll. Until phase 2, Listen and Add work as on the iPhone.
5. **Contents** opens as a list under its button. Choosing a heading goes there and closes the list.
6. **Line width.** Text starts at 18 px in the Mac's Narrow width (68 characters). **Aa** adds the Mac's line width setting: Narrow, Normal, Wide. Layouts that set their own width keep it.
7. **Windows.** Touch and hold a page or a link, then **Open in New Window**. Each window has its own folder, page, history and place, and comes back after the app restarts.
8. **Resizing keeps your place.** After a resize, a rotation or a switch between wide and narrow, the first line that was on screen is still on screen. An open note, a search and a recording carry on.
9. **Keyboard.** The Mac's shortcuts do the same thing here (UI, Keyboard). Space and the arrow keys scroll. Every control can be reached without touch.
10. **Menu bar.** Every shortcut is also an item in the iPad menu bar, under the Mac's menu names. An item that can't be used now is dimmed.

### Phase 2: listen and add

:::tab-set
:::tab-item{title="Add"}
![A note being recorded in a panel beside the page](assets/add.png)
:::
:::tab-item{title="Listen"}
![An upright iPad reading a page aloud, with the player in one row below](assets/listen.png)
:::
:::

11. **Player.** The controls sit in one row under the page, and never cover the page list.
12. **One voice.** Only one page is read aloud at a time, whatever the number of windows. Starting Listen in another window stops the first. The player shows only in the window being read.
13. **Talk beside the page.** **Add** opens a panel on the right and starts recording. The page stays usable: you can scroll, follow links and find while you talk. The note stays about the page you started from.
14. **Room for the page.** The page keeps at least 400 pt. When it can't, the page list hides first, then the note takes the whole window.
15. **One recording.** Choosing **Add** in a second window brings the recording window forward instead of starting another.
16. **Type or write.** **Type** in the panel, or ⌘N, opens the note for typing without recording. With Apple Pencil, handwriting in the note becomes text in the languages iPadOS supports. The note is saved like a spoken one, with `source: typed`.
17. **Inbox.** The list of notes and the chosen note show side by side. The tidied version sits next to your words where there is room, else under them.
18. **From outside.** The Control Center button, the Lock Screen and Siri start a note as on the iPhone. It opens in the last window used.

## Architecture

:::tab-set
:::tab-item{title="1. One window"}
The same path as on the iPhone: copy, render, show.

```lini assets/parts-1.lini
```
:::
:::tab-item{title="2. More windows"}
Windows on the same folder share one copy and one engine session.

```lini assets/parts-2.lini
```
:::
:::tab-item{title="3. One player, one recorder"}
Both belong to the running app, not to a window, so closing a window can't lose a note.

```lini assets/parts-3.lini
```
:::
:::

The finished drawing for other viewers: [parts](assets/parts.svg).

| Decision | Choice | Why |
|---|---|---|
| Devices | each app is one target for iPhone and iPad | one renderer, one set of fixes, one store page per app |
| Several apps | the wide layout, windows, shortcuts and tests live in the shared part, `kit/ios`; an app's folder only says what it is made of | as `kit/desktop` and `apps/zenmark` on the desktop; the owner expects more iOS apps (26 December 2026) |
| Layout switch | the horizontal size class | windows change size while open, and Apple gives the same advice for iPhone Duo, whose inner display is regular width |
| Columns | SwiftUI's `NavigationSplitView` | it collapses to the iPhone's single stack by itself |
| Windows | one SwiftUI scene per window, holding only that window's state | the system restores scenes |
| Engine | one session per open folder, shared by its windows | a second session would index the folder twice |
| Player, recorder | one each, owned by the app | one speaker and one microphone |

**What app/ios has to do from the start.** These cost little in the trial app
and a rewrite later:

- target both device families and allow every orientation;
- include a launch screen and leave out `UIRequiresFullScreen`;
- keep the folder, page and place per scene;
- give every bridge call a session handle.

## Interfaces

**Bridge.** This replaces the calls in app/ios, which take no session:

```c
int   ZMOpen(char *dir);  // a session, or -1
void  ZMClose(int session);
char *ZMCall(int session, char *method, char *json);
char *ZMServe(int session, char *path);
void  ZMFree(void *ptr);
```

`ZMFree` releases what `ZMCall` and `ZMServe` return. Page addresses carry the handle (`zenmark://<session>/<page>`), so one window
can't load another folder's page.

**Per window**, in `kit/ios`:

```swift
struct WindowState: Codable {
    var folder: FolderID?
    var page: String?
    var history: [String]
    var place: Place          // block id and offset, not pixels
    var listVisible: Bool
}
```

**Capture.** Command line first. `capture.Note` gains `Source`:

```sh
zenmd capture [folder] [--source voice|typed]   # default: typed
```

The iPhone and iPad apps pass `voice` for spoken notes. There are no new config
keys; the line width is a reading setting kept per device.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | settings and places stay on the device | `kit/ios/Tests/SettingsTests.swift: testPerDevice` |
| 1 | an app without Listen or Add shows no trace of them | `kit/ios/Tests/FeatureTests.swift: testAbsentFeatures` |
| 2 | the size class picks the layout, both ways | `kit/ios/UITests/WideTests.swift: testCompactIsPhoneLayout` |
| 3, 4 | the list beside or over the page; remembered; the top bar stays | `kit/ios/UITests/WideTests.swift: testList, testTopBar` |
| 5 | Contents goes to the heading and closes | `kit/ios/UITests/WideTests.swift: testContents` |
| 6 | every layout fits 534, 834, 894 and 1,194 px, no sideways scroll, 44 px targets | `kit/ios/web/tablet.test.ts` |
| 7 | windows are independent and come back | `kit/ios/UITests/WindowTests.swift: testIndependent, testRestore` |
| 7 | two sessions never mix pages | `kit/ios/bridge/bridge_test.go: TestTwoSessions` |
| 8 | the first line stays through resize, rotation and layout switch | `kit/ios/UITests/WindowTests.swift: testKeepsPlace` |
| 9, 10 | each shortcut works and has a menu item with the Mac's name | `kit/ios/Tests/CommandTests.swift: testMatchesMac` |
| 11, 12 | the player's place; starting a second voice stops the first | `kit/ios/UITests/ListenWideTests.swift` |
| 13, 14 | the page works while recording; the 400 pt rule; the note's page | `kit/ios/UITests/AddWideTests.swift: testPageUsable, testWidths, testAbout` |
| 15 | a second Add goes to the first recording | `kit/ios/UITests/AddWideTests.swift: testOneRecording` |
| 16 | Type never starts the microphone | `kit/ios/UITests/AddWideTests.swift: testTypeIsSilent` |
| 16 | the source is saved; an unknown one is refused | `engine/capture/capture_test.go: TestSource`, `internal/cli/capture_test.go: TestSourceFlag` |
| 17, 18 | the Inbox columns; the window a shortcut opens | `kit/ios/UITests/InboxWideTests.swift` |

Edge cases: closing the window that is recording (the note is kept in Inbox);
closing the window being read (the voice stops); two windows on the same page
when it changes on the Mac; two windows filing notes to one page; a folder
removed while another window shows it; the smallest window iPadOS allows; an
external display.

By hand, on an iPad: resize slowly while a long page is open, write a note with
Apple Pencil, do the three main tasks with only a keyboard, then with VoiceOver.

## UI

The mockup (`docs/wiki/ui/ipad-mockup.html`) is the reference for spacing and
look. A narrow window follows `docs/wiki/ui/ios-mockup.html`.

- **Reused from the Mac:** the page list column, the top bar with icon buttons on the right, the side panel (one at a time, the page keeps 400), the line width setting and the `icons.ts` icons.
- **Reused from the iPhone:** the recording screen's parts, the player's controls, full-screen tables and images, and every state.
- **Different from the iPhone, with a reason:** the actions move from the bottom to the top, because a bar at the bottom of a wide screen is far from both hands and the Mac has them at the top. They don't hide on scroll, because there is room.
- **Add** is still the only filled button on a reading screen.
- **New states:** no page chosen (the folder's home page opens instead); a recording in another window (**Add** reads **Recording** and goes there).
- **Accessibility:** app/ios rules, plus a focus ring on every control, a VoiceOver order of list, page, panel, and the wide layout switching to narrow at the largest text sizes when the page would get under 400 pt.

**Keyboard**

| Keys | Does |
|---|---|
| ⌘O | Open a folder |
| ⌘F, ⌘G, ⇧⌘G | Find on the page, next, previous |
| ⇧⌘F | Search the folder |
| ⌘[ and ⌘] | Back and forward |
| ⌘\\ | Show or hide the page list |
| ⌘+, ⌘−, ⌘0 | Text larger, smaller, normal |
| ⌘, | Settings |
| ⌘N | New typed note (the Mac's New Page: both start writing) |
| ⇧⌘R | New spoken note, and Done while recording |
| ⇧⌘L | Listen, and pause |

On the Mac ⌘+ zooms the window; here it changes the text size, because an iPad
window has no zoom. ⇧⌘R and ⇧⌘L are new, and the Mac doesn't use them.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| One window reading another folder's pages | addresses carry the session; the bridge refuses a page outside it | `bridge_test.go: TestTwoSessions` |
| A recording left running in a hidden window | one recorder; the state shows in every window, and the system's microphone mark stays on | `AddWideTests.swift: testRecordingShownEverywhere` |
| Typing turns the microphone on | the typed note never asks for the microphone | `AddWideTests.swift: testTypeIsSilent` |
| Two windows filing to one page lose an edit | app/ios's hash check; the second append is redone on the new version | `file_test.go: TestTwoWriters` |
| A removed folder left readable in another window | removing it closes its session and its windows show Choose a Folder | `WindowTests.swift: testRemoveClosesWindows` |

Everything in app/ios, Security applies unchanged.

## Notes

- **Delivered early:** [app/ipad-reader](../ipad-reader/spec.md) (wave 113) ships part of phase 1 reading items 2, 3 and 9: the page list beside the page, back and forward with ⌘[ ⌘], and ⌘\ for the list.

- **Decided by the owner, 26 December 2026:** reading and notes first, so no page editor on iPad. An editor would get its own spec.
- **Assumed, not yet confirmed by the owner:** each app covers both iPhone and iPad.
- **Out of scope:** a page editor; drawing or marking up pages with Apple Pencil; two pages in one window (use two windows); dragging notes onto pages; an iPad-only layout for slides; the Mac app on iPad.
- **Paths:** `kit/ios` follows the desktop's `kit/desktop`. The structure is being set in app/ios; if it lands under another name, the paths here follow it.
- **Compared with app/ios:** its out-of-scope line for iPad layouts now points here.
- **Which iPads:** iPadOS 26, as app/ios needs iOS 26. Apple's list of iPads that can transcribe is shorter than its list for iPadOS 26, and the Apple Intelligence list is shorter again. So the app asks the system what is there: without transcription, Add opens for typing; without the on-device model, Tidy is hidden.
- **Not tested:** nothing here has run on an iPad. app/ios's trial comes first. Repeat its points 2 (speed and memory) and 3 (folder access) on an iPad, with two windows open, before phase 1 is called done.
- **App Store:** developers report, citing Apple's QA1623, that a released app can't drop a device it supported, though some say it worked for them. So the store build stays iPhone-only until phase 1 here is done; an iPad can still run it as an iPhone app. iPad screenshots are needed. A launch screen is required when building with the iOS 27 SDK.
- **Integration (done by the lead at merge):** the spec row in specs/README.md; `--source` in the CLI reference; the bridge signatures and the out-of-scope line in specs/app/ios/spec.md; an iPad line in docs/wiki/ENGINE.md, "The apps".
- **Changelog:** Added: Zenmark on iPad, with the page list, the page and your notes side by side, several windows and the Mac's shortcuts (app/ipad).
- **Sources (checked 26 December 2026):** [resizing and full screen, TN3192](https://developer.apple.com/documentation/technotes/tn3192-migrating-your-app-from-the-deprecated-uirequiresfullscreen-key), [NavigationSplitView](https://developer.apple.com/documentation/swiftui/navigationsplitview), [layout advice for iPhone Duo](https://developer.apple.com/forums/thread/847644), [controls](https://developer.apple.com/documentation/widgetkit/creating-controls-to-perform-actions-across-the-system), [menu bar in SwiftUI](https://developer.apple.com/documentation/swiftui/building-and-customizing-the-menu-bar-with-swiftui), [Scribble](https://support.apple.com/guide/ipad/enter-text-with-scribble-ipad355ab2a7/ipados), [iPads that transcribe](https://support.apple.com/guide/ipad/aside/ipad7a75585e/26/ipados/27), [iPads with Apple Intelligence](https://support.apple.com/guide/ipad/aside/ipadd1bec1d9/ipados), [dropping a device](https://developer.apple.com/forums/thread/701706).

## Prompt

> Implement phase 1 of `specs/app/ipad/spec.md` following the rules in
> `specs/README.md`. Read `specs/app/ios/spec.md` first: this extends that app
> and needs its phase 1 merged. Needs a Mac with Xcode, and an iPad on iPadOS 26
> for the last check. Add the wide layout with `NavigationSplitView`, chosen by
> size class, per-window state, the keyboard shortcuts and the menu bar. The
> narrow layout must not change. Write `TestTwoSessions`,
> `kit/ios/web/tablet.test.ts` and `CommandTests.swift` first and commit them
> failing. Work only in your worktree and the paths in *Owns*; no new
> dependencies; don't push or touch `main`. Done when the phase 1 tests pass,
> the iPhone tests still pass, and you report speed and memory with two windows
> open on a real iPad.
