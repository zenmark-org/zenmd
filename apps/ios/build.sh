#!/bin/bash
# Builds the engine of the iPhone and iPad apps (specs/kit/ios). Run it on a Mac with Xcode:
#
#   apps/ios/build.sh [app...]     # all apps when none is named
#
# An app is a folder here with an app-assembly.yml. For each, its assembly_gen.go is brought up to date and
# apps/ios/build/<app>/Engine.xcframework is made. Works with macOS's bash 3.2.
set -euo pipefail
export LC_ALL=C # so that [a-z] means only those

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)

if [ $# -eq 0 ]; then
	for f in "$here"/*/app-assembly.yml; do
		[ -f "$f" ] || continue
		d=${f%/app-assembly.yml}
		set -- ${@+"$@"} "${d##*/}"
	done
fi
if [ $# -eq 0 ]; then
	echo "no app: no folder in $here has an app-assembly.yml" >&2
	exit 1
fi

# every name is checked before anything is built
name='^[a-z][a-z0-9-]*$'
for app in "$@"; do
	if ! [[ $app =~ $name ]]; then
		echo "not an app name: '$app' (lower case letters, digits and -)" >&2
		exit 1
	fi
	if [ ! -f "$here/$app/app-assembly.yml" ]; then
		echo "no app '$app': $here/$app has no app-assembly.yml" >&2
		exit 1
	fi
done

# archive <app> <sdk> <clang target>
archive() {
	local app=$1 sdk=$2 target=$3
	local out="$here/build/$app/work/$sdk"
	local clang sysroot flags
	clang=$(xcrun --sdk "$sdk" --find clang)
	sysroot=$(xcrun --sdk "$sdk" --show-sdk-path)
	flags="-isysroot $sysroot -target $target"
	mkdir -p "$out"
	(cd "$repo" && GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="$clang" CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
		go build -tags appstore -buildmode=c-archive -trimpath -ldflags "-s -w" -o "$out/libZMEngine-$app.a" "./apps/ios/$app")
	echo "$app $sdk: $(du -h "$out/libZMEngine-$app.a" | cut -f1) ($(wc -c <"$out/libZMEngine-$app.a" | tr -d ' ') bytes)"
	libraries+=(-library "$out/libZMEngine-$app.a")
}

for app in "$@"; do
	(cd "$repo" && go run ./kit/assembly/cmd/gen "apps/ios/$app")
	rm -rf "$here/build/$app"
	libraries=()
	archive "$app" iphoneos arm64-apple-ios26.0
	archive "$app" iphonesimulator arm64-apple-ios26.0-simulator
	# no headers: the Swift package has its own (kit/ios/Sources/ZMBridge)
	xcodebuild -create-xcframework "${libraries[@]}" -output "$here/build/$app/Engine.xcframework"
	rm -rf "$here/build/$app/work"
	echo "$here/build/$app/Engine.xcframework"
done
