# Zenmark for iPhone: the trial

Phase 0 of [specs/app/ios/spec.md](../../specs/app/ios/spec.md): a bare app that opens a folder,
shows a page, reads it aloud and records one note.

## Build

Needs a Mac with Xcode 26, Go, and an iPhone on iOS 26.

1. `apps/ios/bridge/build.sh` builds the engine into `apps/ios/build/ZMBridge.xcframework`.
2. Open `apps/ios/Zenmark.xcodeproj`.
3. Target ZenmarkTrial, Signing & Capabilities: choose your team. Change the bundle id if it is taken.
4. Choose your iPhone and Run. Product ▸ Test runs the measurements; lines start with `TRIAL`.

## The five trial points

Numbers are in **Results** (bottom bar). Tap **Copy** and paste them back. **Reset** starts over.

1. [ ] **Engine.** The app builds and **Open the Demo** lists and shows its pages.
       Write down: any page that fails or looks wrong.
2. [ ] **Speed and memory.** Open a 50 KB page of your own, then several others.
       Write down: `page_load_ms` (goal under 300) and `app_memory_mb_peak` (goal under 200).
       Memory is the app's own process; for the web view's, look in Xcode's Instruments.
3. [ ] **iCloud folder.** Remove some downloads in Files first, then **Open a Folder** in iCloud Drive.
       Quit the app, restart the phone, open the app.
       Write down: whether it opened by itself, and the `folder_files` line from before and after.
4. [ ] **Locked listening.** Open a page, **Listen** (Repeat on), lock the phone for 30 minutes,
       and don't open other apps. Try pause and play on the Lock Screen.
       Write down: `minutes_listened_in_background` and whether the sound ever stopped.
5. [ ] **A two-minute note.** **Record**, speak English for two minutes, **Done**.
       Write down: `transcription_seconds`, `transcription_module`, and whether you would keep the text.
