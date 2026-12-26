---
layout: spec
status: in-progress
wave: 100
depends-on: [kit/assembly]
owns: ["kit/ios/**", "kit/assembly/**", "apps/ios/**", ".github/workflows/ios.yml"]
target: Later
branch: feature/kit-ios
---
# kit/ios

## Purpose

One foundation for every Zenmark app on iPhone and iPad, arranged as on the
desktop: the engine, a shared kit, and thin apps that each say what they are
made of. A new app is a folder with an assembly file, a name and an icon.

## Behaviour

### Layers

1. **Same three layers as the desktop.** The engine imports nothing above it, the kit never imports an app, and an app holds only what makes it itself.

   | Layer | Desktop | iPhone and iPad |
   |---|---|---|
   | Engine | `engine/`, `builtins/`, `runtime/` | the same code, unchanged |
   | Kit | `kit/desktop`, `kit/ui` | `kit/ios` |
   | App | `apps/zenmark` | `apps/ios/zenmark`, `apps/ios/cookbook`, … |

2. **The kit has every screen.** Folder access, page list, page, Listen, Add, Settings and the iPad layouts live in `kit/ios`. A fix there reaches every app.
3. **An app is small.** Its folder has `app-assembly.yml`, the generated Go file, one Swift file with its name and own colours, and its icon. An app may add screens of its own.

### What an app is made of

4. **One file.** `app-assembly.yml` is the desktop's file with one new key, `platform: ios` (`desktop` when missing). It lists the features, plugins, layouts, blueprints, dialects and theme.
5. **Features on iOS** are `reader`, `nav`, `find`, `listen` and `capture` (Add by voice). `nav`, `find`, `listen` and `capture` need `reader`. A desktop feature in an iOS assembly fails the build and lists the known ones, and the other way round. `features` missing means all of the platform's.
6. **Add-ons** are refused on iOS, because they are programs an app would have to start.
7. **A feature left out leaves nothing behind**: no button, menu item, shortcut, or permission request.
8. **Two apps on one phone** are separate: their own folders, copy, reading places and storage.

### The bridge

9. **A session for each open folder.** Opening returns a number that every later call takes, so two iPad windows can show two folders. Closing frees it. A call with a closed or unknown number answers with an error and never reaches another folder.
10. **The app's own set.** A session has exactly the plugins, layouts and dialects of the app's assembly. A page that uses something else shows it as the desktop does for an unknown name.

### State

11. **Per window:** the open folder, page, and reading place. **Per app:** one player and one recorder, so two windows never speak at once.
12. **Every screen size.** Both device families, all orientations, a launch screen, and layouts chosen by width (size class), never by device name.

## Architecture

:::tab-set
:::tab-item{title="1. The engine"}
The desktop's engine, with no iOS code in it.

```lini assets/layers-1.lini
```
:::
:::tab-item{title="2. The kit"}
The bridge gives Swift the engine; ZenmarkKit has the screens.

```lini assets/layers-2.lini
```
:::
:::tab-item{title="3. The apps"}
Each app picks its parts and sits on the same kit.

```lini assets/layers-3.lini
```
:::
:::

```text
kit/ios/
  bridge/              Go: sessions, page documents, storage (no cgo, tested on Linux)
  bridge/capi/         Go: the C interface, nothing else
  Package.swift        the Swift package ZenmarkKit
  Sources/ZMBridge/    the C header the Swift code sees
  Sources/ZenmarkKit/  every shared screen and service
apps/ios/
  Zenmark.xcodeproj    one project, one target for each app
  build.sh             builds the engine of the apps named, or of all
  Tests/               tests that run inside an app
  zenmark/             app-assembly.yml, assembly_gen.go, main.go, App/
  cookbook/            the same
```

| Decision | Choice | Why |
|---|---|---|
| Where apps live | `apps/ios/<app>` | one Xcode project; an iOS app and its desktop namesake have different features, so they need separate assembly files |
| Engine per app | one archive for each app | each app registers only what its assembly lists, as on the desktop. The two archives are the same size today (28 MB), because `engine/session` links every built-in for its defaults |
| Swift and C | the kit sees only a header; each app links its own archive | the kit builds once and doesn't know which app it is in |
| Second app | Cookbook, as an assembly and a name only | proves the sharing now; what it becomes is a spec of its own |

## Interfaces

```yaml
# apps/ios/cookbook/app-assembly.yml
app: cookbook
platform: ios
features: all
plugins: all
layouts: [article, recipe, wide]
dialects: all
theme: default
```

```go
// kit/assembly
type Assembly struct { /* … */ Platform string } // "desktop" or "ios"

// kit/ios/bridge
type Config struct {
	Info     session.BuildInfo
	Plugins  func() *plugins.Registry
	Layouts  func(version string) *layouts.Registry
	Dialects func() *dialects.Registry
}
func New(c Config) *Bridge
func (b *Bridge) Info() []byte
func (b *Bridge) Open(dir, dataDir string) []byte
func (b *Bridge) Call(session int64, method, params string) []byte
func (b *Bridge) Serve(session int64, path string) (status int, mime string, body []byte)
func (b *Bridge) CloseSession(session int64)

// kit/ios/bridge/capi: what an app's main.go calls
func Register(c bridge.Config)
```

```c
char *ZMInfo(void);                        // the app's BuildInfo
char *ZMOpen(char *dir, char *dataDir);    // {"session","name","home"} or {"error"}
char *ZMCall(long long session, char *method, char *json);
void *ZMServe(long long session, char *path, int *status, char **mime, long long *length);
void  ZMClose(long long session);
void  ZMFree(void *p);
```

```swift
// An app, whole
@main struct CookbookApp: App {
    var body: some Scene { ZenmarkScene(brand: Brand(name: "Cookbook", tint: .primary)) }
}
```

No `zenmd` flag is added: this is how apps are built, not something a folder does.

## Tests

| # | Behaviour | Test |
|---|---|---|
| 1 | the kit imports no app; package lists | `engine/boundary_test.go: TestKitDoesNotImportApps, TestPackageLayout` |
| 2, 3 | both apps build from the kit and show a page | the ios workflow; `apps/ios/Tests/EngineTests.swift` |
| 4–6 | platform key, features of each platform, add-ons refused | `kit/assembly/platform_test.go: TestPlatformFeatures, TestPlatformUnknown, TestNoAddonsOnIOS` |
| 4 | the generated files match | `apps/ios/assembly_test.go: TestAssembliesGenerated` |
| 7 | nothing shown for a missing feature | `apps/ios/Tests/FeatureTests.swift` |
| 8 | data folders differ by app | `apps/ios/Tests/FeatureTests.swift: testDataFolderIsPerApp` |
| 9 | two folders at once; closed and unknown sessions | `kit/ios/bridge/bridge_test.go: TestTwoSessions, TestClosedSession` |
| 10 | only the assembly's plugins and layouts | `kit/ios/bridge/bridge_test.go: TestUsesConfig` |
| 11 | one player for two windows | `apps/ios/Tests/FeatureTests.swift: testOnePlayer` |
| 12 | families, orientations, launch screen | `apps/ios/project_test.go: TestTargets` |

Edge cases: a folder closed while a page loads; the same folder in two windows; an assembly with only `reader`.

## UI

None of its own: the screens are specified in [app/ios](../../app/ios/spec.md)
and the iPad spec, and both put them in the kit. An app changes its name, icon
and tint, and nothing else about a shared screen, so the apps stay alike.

## Security

| Risk | Mitigation | Test |
|---|---|---|
| A page reaches another open folder | a web view serves one session, fixed when it is made; numbers are never reused | `TestTwoSessions`, `TestClosedSession` |
| A microphone request in an app without Add | the recorder is made only with `capture` | `FeatureTests.swift: testNoRecorderWithoutCapture` |
| The generator writes code from YAML | the same id checks as the desktop; `platform` is one of two words | `TestPlatformUnknown` |

## Notes

- **Out of scope:** what Cookbook or any later app adds; the look of the screens; sharing Swift code with the Mac app, whose shell is Wails.
- **Mac App Store finding:** `extplugins.Available` has no caller outside tests, so the `appstore` tag does not stop the sandbox plugin by itself. The bridge replaces the plugin with one that shows the source. The Mac App Store build may need the same.
- **Integration (done by the lead at merge):** the spec row in specs/README.md; the iOS rows in docs/wiki/ENGINE.md; the package lists in `engine/boundary_test.go`; the paths in specs/app/ios/spec.md.
- **Changelog:** none until an app ships.

## Prompt

> Implement `specs/kit/ios/spec.md` following the rules in `specs/README.md`.
> The trial's bridge and app exist under `apps/ios`; move them, don't rewrite
> them. Two subagents: Go (`kit/assembly`, `kit/ios/bridge`, the Go files in
> `apps/ios`) and Swift (`kit/ios` Swift files, the Xcode project, the tests).
> Done when the Tests table passes and both apps build.
