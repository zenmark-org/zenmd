#!/bin/bash
# Builds an app of apps/ios and opens it in a simulator or on a connected iPhone or iPad
# (specs/kit/ios). The Makefile calls it:
#
#   make ios-iphone | ios-iphone-max | ios-ipad     # the newest such simulator of this Xcode
#   make ios-device                                 # the connected iPhone or iPad
#
# Settings, on the command line or in the environment; none is written to the repository:
#   APP=cookbook        the app, a folder here (default: zenmark)
#   SIM="iPhone Air"    another simulator, by its exact name
#   DEVICE="My iPad"    which device, by name or UDID, when several are connected
#   TEAM=ABCDE12345     the signing team (default: the project's, else the one of your certificate)
#   BUNDLE_ID=com.x.y   another bundle id, when the app's own is taken
#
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

case "${1:-}" in
iphone | iphone-max | ipad | device) kind=$1 ;;
*) fail "usage: apps/ios/run.sh iphone|iphone-max|ipad|device" ;;
esac
[ "$(uname -s)" = Darwin ] || fail "The iPhone and iPad apps are built on a Mac with Xcode."
[[ $app =~ ^[a-z][a-z0-9-]*$ ]] && [ -f "$here/$app/app-assembly.yml" ] || fail "no app '$app' in apps/ios"
# the scheme has the name of the app's Swift file: App/CookbookApp.swift is Cookbook
swift=$(cd "$here/$app/App" && ls ./*App.swift | head -1)
scheme=${swift#./}
scheme=${scheme%App.swift}

xcrun --sdk iphoneos --show-sdk-path >/dev/null 2>&1 || fail \
	"No iOS SDK. Install Xcode from the App Store and open it once. If it is installed, choose it with:" \
	"  sudo xcode-select -s /Applications/Xcode.app"

# simulator: "<udid> <name>" of the simulator to use, or nothing. Reads `simctl list devices available`.
simulator() {
	awk -v kind="$kind" -v want="${SIM:-}" '
		/^-- / { ios = ($2 == "iOS" && $3 + 0 >= 26) ? $3 + 0 : 0; next }
		ios && match($0, /\([0-9A-F]+-[0-9A-F-]+\)/) {
			id = substr($0, RSTART + 1, RLENGTH - 2)
			name = substr($0, 1, RSTART - 1)
			gsub(/^ +| +$/, "", name)
			model = name
			gsub(/[^0-9]+/, " ", model)
			n = split(model, part, " ")
			best = 0
			if (want != "") { if (name == want) best = 1 }
			else if (kind == "iphone") { if (name ~ /^iPhone [0-9]+ Pro$/) best = 2; else if (name ~ /^iPhone/) best = 1 }
			else if (kind == "iphone-max") { if (name ~ /^iPhone [0-9]+ Pro Max$/) best = 1 }
			else { if (name ~ /^iPad Pro.* 11-inch/) best = 2; else if (name ~ /^iPad/) best = 1 }
			if (!best) next
			# the kind first, then the newest iOS, then the newest model
			score = best * 1000000 + ios * 1000 + (n ? part[n] : 0)
			if (score > top) { top = score; found = id " " name }
		}
		END { if (found != "") print found }'
}

# devices: "<udid> <developer mode> <name>" of each paired iPhone and iPad within reach.
# Reads the JSON file of `devicectl list devices`.
devices() {
	local json=$1 count i at
	field() { plutil -extract "result.devices.$i.$1" raw -o - "$json" 2>/dev/null || true; }
	count=$(plutil -extract result.devices raw -o - "$json" 2>/dev/null) || count=0
	for ((i = 0; i < count; i++)); do
		[ "$(field hardwareProperties.reality)" = physical ] || continue
		case "$(field hardwareProperties.deviceType)" in iPhone | iPad) ;; *) continue ;; esac
		[ "$(field connectionProperties.pairingState)" = paired ] || continue
		at=$(field connectionProperties.tunnelState)
		[ "$at" != unavailable ] || continue
		at=$(field deviceProperties.developerModeStatus)
		echo "$(field hardwareProperties.udid) ${at:-unknown} $(field deviceProperties.name)"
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

settings=()
[ -z "${BUNDLE_ID:-}" ] || settings+=("PRODUCT_BUNDLE_IDENTIFIER=$BUNDLE_ID")

# What to run it on comes before the build, which takes minutes the first time.
if [ "$kind" = device ]; then
	json=$(mktemp)
	trap 'rm -f "$json"' EXIT
	xcrun devicectl list devices --json-output "$json" >/dev/null 2>&1 || true
	found=$(devices "$json")
	if [ -n "${DEVICE:-}" ]; then
		found=$(while read -r id mode name; do
			if [ "$id" = "$DEVICE" ] || [ "$name" = "$DEVICE" ]; then echo "$id $mode $name"; fi
		done <<<"$found")
	fi
	[ -n "$found" ] || fail "No ${DEVICE:-iPhone or iPad} found. Connect it by cable, unlock it and tap Trust, then try again."
	if [ "$(wc -l <<<"$found")" -gt 1 ]; then
		fail "Several devices are connected. Choose one with DEVICE=\"name\":" "$(cut -d' ' -f3- <<<"$found" | sed 's/^/  /')"
	fi
	read -r id mode name <<<"$found"
	[ "$mode" != disabled ] || fail "Developer Mode is off on $name. Turn it on in Settings > Privacy & Security > Developer Mode" \
		"(the device restarts), then try again."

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
	# as Xcode's Run does: register the device with the team, and make its profile
	settings+=(-allowProvisioningUpdates -allowProvisioningDeviceRegistration)
	products=Debug-iphoneos
else
	found=$(xcrun simctl list devices available | simulator)
	[ -n "$found" ] || fail "No simulator ${SIM:+named '$SIM' }for this, on iOS 26 or newer. Add one in Xcode, or choose one with SIM=\"name\":" \
		"  xcrun simctl list devices available"
	read -r id name <<<"$found"
	products=Debug-iphonesimulator
fi

echo "Building $scheme for $name"
log="$here/build/$app-$kind.log"
mkdir -p "$here/build"
"$here/build.sh" "$app" >"$log" 2>&1 || {
	tail -20 "$log" >&2
	fail "The engine did not build. The whole log: $log"
}
xcodebuild build -project "$project" -scheme "$scheme" -configuration Debug -destination "id=$id" \
	-derivedDataPath "$here/build/derived" ${settings[@]+"${settings[@]}"} >>"$log" 2>&1 || {
	grep -E 'error:|Undefined|ld:|errSec' "$log" | sort -u | head -20 >&2 || true
	! grep -q errSecInternalComponent "$log" || echo "macOS did not let codesign use your signing key. Unlock the Mac, try again, and allow it if asked." >&2
	fail "The app did not build. The whole log: $log"
}
product="$here/build/derived/Build/Products/$products/$scheme.app"
bundle=$(plutil -extract CFBundleIdentifier raw -o - "$product/Info.plist")

if [ "$kind" = device ]; then
	xcrun devicectl device install app --device "$id" "$product" >>"$log" 2>&1 || {
		tail -10 "$log" >&2
		fail "$scheme was not installed on $name. Keep it connected and unlocked, then try again."
	}
	xcrun devicectl device process launch --terminate-existing --device "$id" "$bundle" >>"$log" 2>&1 || fail \
		"$scheme is installed on $name but did not open. Unlock it and tap the app. If it says Untrusted Developer," \
		"trust yourself in Settings > General > VPN & Device Management."
else
	xcrun simctl bootstatus "$id" -b >>"$log" 2>&1
	# its window: Device Hub in Xcode 27, Simulator before that
	developer=$(xcode-select -p)
	for window in "$developer/../Applications/DeviceHub.app" "$developer/Applications/Simulator.app"; do
		[ -d "$window" ] || continue
		open "$window"
		break
	done
	xcrun simctl install "$id" "$product"
	xcrun simctl launch --terminate-running-process "$id" "$bundle" >>"$log"
fi
echo "$scheme is open on $name"
