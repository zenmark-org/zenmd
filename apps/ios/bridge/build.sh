#!/bin/bash
# Builds apps/ios/build/ZMBridge.xcframework, the engine for the iPhone app. Run it on a Mac with Xcode.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
build="$here/../build"
work="$build/bridge"
framework="$build/ZMBridge.xcframework"
rm -rf "$work" "$framework"
mkdir -p "$work"

args=()
# archive <sdk> <clang target>
archive() {
	local sdk=$1 target=$2 out="$work/$1"
	local clang sysroot flags
	clang=$(xcrun --sdk "$sdk" --find clang)
	sysroot=$(xcrun --sdk "$sdk" --show-sdk-path)
	flags="-isysroot $sysroot -target $target"
	mkdir -p "$out/headers"
	(cd "$here" && GOOS=ios GOARCH=arm64 CGO_ENABLED=1 CC="$clang" CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
		go build -tags appstore -buildmode=c-archive -trimpath -ldflags "-s -w" -o "$out/libZMBridge.a" .)
	mv "$out/libZMBridge.h" "$out/headers/ZMBridge.h"
	printf 'module ZMBridge {\n\theader "ZMBridge.h"\n\texport *\n}\n' >"$out/headers/module.modulemap"
	echo "$sdk: $(du -h "$out/libZMBridge.a" | cut -f1) ($(wc -c <"$out/libZMBridge.a" | tr -d ' ') bytes)"
	args+=(-library "$out/libZMBridge.a" -headers "$out/headers")
}

archive iphoneos arm64-apple-ios26.0
archive iphonesimulator arm64-apple-ios26.0-simulator

xcodebuild -create-xcframework "${args[@]}" -output "$framework"
rm -rf "$work"
echo "$framework"
