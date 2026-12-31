#!/bin/bash
# Builds an app of apps/ios in Release, signs it for ad hoc distribution and installs it on a connected
# iPhone or iPad. That build opens with Developer Mode turned off (specs/app/ipad-reader; the how-to is
# in README.md). Taskfile.yml calls it:
#
#   task ios:release
#
# Settings, on the command line or in the environment; none is written to the repository:
#   APP=cookbook        the app, a folder here (default: zenmark)
#   DEVICE="My iPad"    which device, by name or UDID, when several are connected
#   TEAM=ABCDE12345     the signing team (default: the project's, else the one of your certificate)
#   BUNDLE_ID=com.x.y   another bundle id, when the app's own is taken
#
# The archive, the .ipa and the log stay under build/<app>/, which git ignores.
# Works with macOS's bash 3.2.
set -euo pipefail
export LC_ALL=C

here=$(cd "$(dirname "$0")" && pwd)
project="$here/Zenmark.xcodeproj"
app=${APP:-zenmark}

fail() {
	printf '%s\n' "$@" >&2
	exit 1
}

[ "$(uname -s)" = Darwin ] || fail "The iPhone and iPad apps are built on a Mac with Xcode."
[[ $app =~ ^[a-z][a-z0-9-]*$ ]] && [ -f "$here/$app/app-assembly.yml" ] || fail "no app '$app' in apps/ios"
# the scheme has the name of the app's Swift file: App/CookbookApp.swift is Cookbook
swift=$(cd "$here/$app/App" && ls ./*App.swift | head -1)
scheme=${swift#./}
scheme=${scheme%App.swift}

xcrun --sdk iphoneos --show-sdk-path >/dev/null 2>&1 || fail \
	"No iOS SDK. Install Xcode from the App Store and open it once. If it is installed, choose it with:" \
	"  sudo xcode-select -s /Applications/Xcode.app"

# devices: "<udid> <name>" of each paired iPhone and iPad within reach, never a simulator.
# Reads the JSON file of `devicectl list devices`. Developer Mode may be off: that is what this is for.
devices() {
	local json=$1 count i
	field() { plutil -extract "result.devices.$i.$1" raw -o - "$json" 2>/dev/null || true; }
	count=$(plutil -extract result.devices raw -o - "$json" 2>/dev/null) || count=0
	for ((i = 0; i < count; i++)); do
		[ "$(field hardwareProperties.reality)" = physical ] || continue
		case "$(field hardwareProperties.deviceType)" in iPhone | iPad) ;; *) continue ;; esac
		[ "$(field connectionProperties.pairingState)" = paired ] || continue
		[ "$(field connectionProperties.tunnelState)" != unavailable ] || continue
		echo "$(field hardwareProperties.udid) $(field deviceProperties.name)"
	done
}

# teams: the team of each valid Apple Development certificate in the keychain.
teams() {
	local cert="" line
	{ security find-certificate -a -c "Apple Development" -p 2>/dev/null || true; } | while IFS= read -r line; do
		cert+=$line$'\n'
		[ "$line" = "-----END CERTIFICATE-----" ] || continue
		if openssl x509 -checkend 0 -noout <<<"$cert" >/dev/null 2>&1; then
			openssl x509 -noout -subject <<<"$cert" | sed -n 's/.*OU *= *\([A-Z0-9]\{10\}\).*/\1/p'
		fi
		cert=""
	done | sort -u
}

# What to install on comes before the build, which takes minutes.
json=$(mktemp)
trap 'rm -f "$json"' EXIT
xcrun devicectl list devices --json-output "$json" >/dev/null 2>&1 || true
found=$(devices "$json")
if [ -n "${DEVICE:-}" ]; then
	found=$(while read -r id name; do
		if [ "$id" = "$DEVICE" ] || [ "$name" = "$DEVICE" ]; then echo "$id $name"; fi
	done <<<"$found")
fi
[ -n "$found" ] || fail "No iPhone or iPad found${DEVICE:+ named '$DEVICE'}. Connect it by cable, unlock it and tap Trust, then try again."
if [ "$(wc -l <<<"$found")" -gt 1 ]; then
	fail "Several devices are connected. Choose one with DEVICE=\"name\":" "$(cut -d' ' -f2- <<<"$found" | sed 's/^/  /')"
fi
read -r id name <<<"$found"

settings=()
[ -z "${BUNDLE_ID:-}" ] || settings+=("PRODUCT_BUNDLE_IDENTIFIER=$BUNDLE_ID")
team=${TEAM:-}
if [ -z "$team" ]; then
	own=$(xcodebuild -project "$project" -target "$scheme" -showBuildSettings 2>/dev/null | awk '$1 == "DEVELOPMENT_TEAM" { print $3; exit }')
	if [ -z "$own" ]; then
		team=$(teams)
		[ -n "$team" ] || fail "No signing certificate. Add your Apple ID in Xcode > Settings, then choose your team once in" \
			"the target's Signing & Capabilities, or pass TEAM=<team id>."
		[ "$(wc -l <<<"$team")" -eq 1 ] || fail "You have certificates of several teams. Choose one with TEAM=<team id>."
	fi
fi
[ -z "$team" ] || settings+=("DEVELOPMENT_TEAM=$team")

echo "Building $scheme for $name (Release)"
out="$here/build/$app"
log="$here/build/$app-release.log"
mkdir -p "$here/build"
"$here/build.sh" "$app" >"$log" 2>&1 || {
	tail -20 "$log" >&2
	fail "The engine did not build. The whole log: $log"
}

# said: the log's errors, without the hashes that name certificates and keys.
said() {
	{ grep -E 'error:|error |Undefined|ld:|errSec' "$log" || tail -5 "$log"; } |
		sed -E 's/[0-9A-Fa-f]{40,}/<hash>/g' | sort -u | head -20 >&2
}

# build.sh has just emptied $out, and the engine is in it
xcodebuild archive -project "$project" -scheme "$scheme" -configuration Release \
	-destination "generic/platform=iOS" -archivePath "$out/$scheme.xcarchive" \
	-derivedDataPath "$here/build/derived" -allowProvisioningUpdates \
	${settings[@]+"${settings[@]}"} >>"$log" 2>&1 || {
	said
	! grep -q errSecInternalComponent "$log" || echo "macOS did not let codesign use your signing key. Unlock the Mac, try again, and allow it if asked." >&2
	fail "The app did not build. The whole log: $log"
}

rm -rf "$out/export"
xcodebuild -exportArchive -archivePath "$out/$scheme.xcarchive" -exportPath "$out/export" \
	-exportOptionsPlist "$here/ExportOptions.plist" -allowProvisioningUpdates >>"$log" 2>&1 || {
	said
	fail "The app was built but not signed for release. It needs an Apple Distribution certificate: Xcode > Settings >" \
		"Accounts > Manage Certificates > + > Apple Distribution. And the device must be registered with the team:" \
		"run task ios:device once. The whole log: $log"
}
ipa="$out/export/$scheme.ipa"
[ -f "$ipa" ] || fail "The export made no $scheme.ipa. The whole log: $log"

xcrun devicectl device install app --device "$id" "$ipa" >>"$log" 2>&1 || {
	said
	fail "$scheme was not installed on $name. Keep it connected and unlocked, then try again. If it asks for" \
		"Developer Mode, turn it on in Settings > Privacy & Security, run this again, and turn it off after."
}
bundle=${BUNDLE_ID:-org.zenmark.ios.$app}
# With Developer Mode off the Mac may not start apps: that is no failure.
if xcrun devicectl device process launch --terminate-existing --device "$id" "$bundle" >>"$log" 2>&1; then
	echo "$scheme is open on $name"
else
	echo "$scheme is installed on $name. Tap it to open it."
fi
