#!/usr/bin/env bash
set -euo pipefail
apple=$(cd "$(dirname "$0")/.." && pwd)
cd "$apple/../.."
out="$apple/build"
mkdir -p "$out"

slice() {
  local sdk=$1 arch=$2 target=$3 sdkroot flags
  sdkroot=$(xcrun --sdk "$sdk" --show-sdk-path)
  flags="-isysroot \"$sdkroot\" -target $target"
  mkdir -p "$out/$target"
  echo "Building MusicDLCore: $target"
  GOOS=ios GOARCH="$arch" CGO_ENABLED=1 GOWORK=off \
    CC="$(xcrun --sdk "$sdk" --find clang)" \
    CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
    go build -mod=readonly -trimpath -buildmode=c-archive -ldflags=-w \
      -o "$out/$target/libMusicDLCore.a" ./desktop_app/apple/Backend
  grep -q 'MusicDLStart(' "$out/$target/libMusicDLCore.h"
  grep -q 'MusicDLProbe(' "$out/$target/libMusicDLCore.h"
  grep -q 'MusicDLFree(' "$out/$target/libMusicDLCore.h"
}

mode=${1:-all}
case "$mode" in device|simulator|all) ;; *) echo 'Expected device, simulator or all' >&2; exit 2 ;; esac
libraries=()
if [[ "$mode" != simulator ]]; then
  slice iphoneos arm64 arm64-apple-ios16.0
  libraries+=(-library "$out/arm64-apple-ios16.0/libMusicDLCore.a" -headers "$apple/Headers")
fi
if [[ "$mode" != device ]]; then
  slice iphonesimulator arm64 arm64-apple-ios16.0-simulator
  slice iphonesimulator amd64 x86_64-apple-ios16.0-simulator
  # Device arm64 cannot be combined with simulator arm64 in a fat library.
  mkdir -p "$out/simulator"
  xcrun lipo -create "$out/arm64-apple-ios16.0-simulator/libMusicDLCore.a" \
    "$out/x86_64-apple-ios16.0-simulator/libMusicDLCore.a" -output "$out/simulator/libMusicDLCore.a"
  libraries+=(-library "$out/simulator/libMusicDLCore.a" -headers "$apple/Headers")
fi
stage=$(mktemp -d "$out/core.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
xcodebuild -create-xcframework "${libraries[@]}" -output "$stage/MusicDLCore.xcframework"
framework="$out/MusicDLCore.xcframework"
if [[ -d "$framework" ]]; then mv "$framework" "$stage/previous.xcframework"; fi
mv "$stage/MusicDLCore.xcframework" "$framework"
