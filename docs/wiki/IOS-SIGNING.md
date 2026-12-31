# Signing Zenmark for your iPhone or iPad

What an iOS build needs to open on your own device, and how to keep it opening
with Developer Mode turned off. The Mac app's signing is in
[DISTRIBUTION.md](DISTRIBUTION.md).

## Two kinds of build

| Build | Command | Certificate | Needs Developer Mode |
|---|---|---|---|
| Development, for trying a change | `task ios:device` | Apple Development | yes |
| Release (ad hoc), for everyday use | `task ios:release` | Apple Distribution | no |

Both need a paid Apple Developer team and the device registered to it.
`task ios:device` registers a connected device the first time it runs.

## One time: the certificates

Certificates are made and kept by Xcode in your keychain. Never copy them into
the repository or paste them anywhere.

1. Open Xcode, then **Xcode › Settings…** (⌘,) and the **Accounts** tab.
2. If your Apple ID is not in the list, click **+** at the bottom left, choose
   **Apple ID** and sign in.
3. Select the Apple ID, then your team on the right, and click
   **Manage Certificates…**.
4. Click **+** at the bottom left and choose:
   - **Apple Development**, for `task ios:device`;
   - **Apple Distribution**, for `task ios:release`.

   Skip one that is already in the list.
5. Click **Done**.

To check, run this in Terminal. It lists the certificates that can sign; each
name must appear once:

```sh
security find-identity -v -p codesigning | grep -E "Apple (Development|Distribution)"
```

## One time: the device

1. Connect the iPhone or iPad by cable, unlock it and tap **Trust**.
2. For a development build only: on the device, **Settings › Privacy & Security
   › Developer Mode**, turn it on and restart when it asks. The switch appears
   after the first development install has been tried.
3. Run `task ios:device DEVICE="<device name>"` once. It registers the device
   with the team, which the release build needs too.

## Everyday use without Developer Mode

1. Connect the device and unlock it.
2. Run `task ios:release DEVICE="<device name>"`. The first run makes the ad hoc
   profile for your registered devices; Xcode does this itself.
3. Open Zenmark on the device once to check it starts.
4. On the device, **Settings › Privacy & Security › Developer Mode**, turn it off
   and restart. Zenmark keeps opening.

## Once a year

An ad hoc build stops opening when its profile expires, a year after it was
made; the Apple Distribution certificate also lasts a year. Before then, connect
the device and run `task ios:release` again. When the certificate has expired,
make a new one as above first; your folders and places on the device are kept.

## When it goes wrong

| What you see | What to do |
|---|---|
| "No signing certificate" | make the certificate for that build (above) |
| `errSecInternalComponent` | macOS did not let the build use your key: unlock the Mac and run it again |
| "Untrusted Developer" on the device | **Settings › General › VPN & Device Management**, choose your team, **Trust** |
| A development build won't open | Developer Mode is off: turn it on, or install the release build |
| The device is not found | connect it by cable, unlock it, tap **Trust**, and give its exact name or UDID in `DEVICE=` |

TestFlight is the other way to install without Developer Mode: it uploads the
build to App Store Connect and installs it through the TestFlight app. It is not
set up for this repository yet.
