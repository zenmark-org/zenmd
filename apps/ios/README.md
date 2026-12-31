# Zenmark on iPhone and iPad

The apps of [specs/kit/ios](../../specs/kit/ios/spec.md). The engine is the desktop's, the screens
are `kit/ios` (the Swift package ZenmarkKit), and each app is a folder here: its assembly, a
generated Go file and one Swift file.

Zenmark is a reader ([specs/app/ipad-reader](../../specs/app/ipad-reader/spec.md)): one button
opens a folder, the page list is beside the page, and back and forward work as on the Mac.
Cookbook is still the trial of phase 0 of [specs/app/ios](../../specs/app/ios/spec.md).

## Build

Needs a Mac with Xcode 26 or newer, Go, and an iPhone or iPad on iOS 26 or newer, or a simulator.

From the repository's root, each command builds Zenmark, installs it and opens it:

| Command | Opens it on |
|---|---|
| `task ios:iphone` | the newest iPhone Pro simulator |
| `task ios:iphone-max` | the newest iPhone Pro Max simulator |
| `task ios:ipad` | the newest 11-inch iPad Pro simulator |
| `task ios:device` | the connected iPhone or iPad |

`APP=cookbook` builds Cookbook instead. `SIM="iPhone Air"` chooses another simulator, and `DEVICE="My iPad"` one of several
connected devices.

Before the first `task ios:device`: add your Apple ID in Xcode ▸ Settings, connect the device by cable, unlock it and tap
Trust, and turn on Settings ▸ Privacy & Security ▸ Developer Mode on it. The command signs with the team chosen in the project,
or else the team of your certificate, and registers the device with that team, as Xcode's Run does. `TEAM=` names another team
and `BUNDLE_ID=` another bundle id; nothing is written to the project. If signing stops with `errSecInternalComponent`, macOS
did not let it use your key: unlock the Mac and run it again.

### In Xcode

1. `apps/ios/build.sh` builds each app's engine into `apps/ios/build/<app>/Engine.xcframework`.
   Name apps to build only those: `apps/ios/build.sh cookbook`.
2. Open `apps/ios/Zenmark.xcodeproj`.
3. Target Zenmark (or Cookbook), Signing & Capabilities: choose your team. Change the bundle id if it is taken.
4. Choose the scheme and your iPhone, and Run. Product ▸ Test runs the tests and measurements;
   lines start with `TRIAL`.

## Read a git repository on the iPad

The official GitHub app cannot clone. Use a git client that shows its folders in Files, such as Working Copy (cloning and
pulling are free):

1. In Working Copy, clone the repository.
2. Make it visible in Files. Either switch on **Working Copy** under Locations (Files, **Browse**, **…** › **Edit**), or, if it
   does not appear there, open the repository in Working Copy and use **Setup Folder Sync** to link it to a folder in
   **On My iPad**.
3. In Zenmark, **Open a Folder** and pick the repository (or the linked folder). Zenmark opens it again at every start.

Only pages, the files they use and pictures are copied, never code, CAD files or node_modules (unless a page refers to one); `zenmd files <folder>` on the Mac lists them. Zenmark reads a copy of the folder. It shows the copy at once and brings it up to date behind it, at every start and each
time you come back to the app. After a pull, tap **Updated · Show** to see the new text of the page you are on. A share on
a server (Files, **Connect to Server**) works the same way: when it can't be reached, Zenmark shows its copy and says from
when it is. Without a git client, a folder in iCloud Drive kept up to date from the Mac works too.

## Use Zenmark without Developer Mode

A development build, as `task ios:device` makes it, opens only with Developer Mode on; an ad hoc build opens without it.
Run `task ios:release DEVICE="My iPad"` (`TEAM=` and `BUNDLE_ID=` as above), then turn Developer Mode off on the iPad.
The certificate it needs, the device steps, the yearly renewal and what to do when it fails are in
[Signing for iPhone and iPad](../../docs/wiki/IOS-SIGNING.md).

## Add an app

1. Make `apps/ios/<app>/` with an `app-assembly.yml` (`app: <app>`, `platform: ios`).
2. Generate its Go file and add its `main.go`, as in `apps/ios/cookbook`.
3. Add `apps/ios/<app>/App/<Name>App.swift`: a `ZenmarkScene` with a `Brand` of its name and tint.
4. In Xcode, duplicate a target and its test target. Set the bundle id, the display name, its `App`
   folder and `build/<app>/Engine.xcframework`; add a shared scheme.
5. `apps/ios/build.sh <app>`, then run the scheme.

## The five trial points

These are Cookbook's (`APP=cookbook`), which has Listen, Record, the demo and the results. Numbers are in **Results** (bottom bar). Tap **Copy** and paste them back. **Reset** starts over.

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
