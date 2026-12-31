#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tag=v9.1.0
revision=6eb6061ca3b4c7b1d20402709f58a65679b0925a
src="$PWD/build/_ffmpeg-next/$revision"
pkg="$PWD/build/ffmpeg-kit"

download() {
  if [[ ! -d "$src/.git" ]]; then
    mkdir -p "$(dirname "$src")"
    git clone --depth 1 --branch "$tag" https://github.com/arthenica/ffmpeg-kit-next.git "$src"
  fi
  [[ $(git -C "$src" rev-parse HEAD) == "$revision" ]] || {
    echo "Unexpected FFmpegKitNext revision at $src" >&2
    exit 1
  }
  echo "FFmpegKitNext $tag ($revision)"
}

build() {
  [[ $(uname -s) == Darwin ]] || { echo "Building requires macOS and Xcode" >&2; exit 1; }
  local key stage target
  key=$({ shasum -a 256 Scripts/ffmpeg-ios.sh; xcodebuild -version; uname -m; } | shasum -a 256 | cut -d' ' -f1)
  if [[ -f "$pkg/.build-key" && $(cat "$pkg/.build-key") == "$key" &&
        -s "$pkg/Package.swift" && -s "$pkg/ffmpegkit.xcframework/Info.plist" ]]; then
    echo "Using cached FFmpegKitNext $tag"
    return
  fi
  download
  export PATH="$(brew --prefix gettext)/bin:$(brew --prefix bison)/bin:$(brew --prefix texinfo)/bin:$PATH"
  export ACLOCAL_PATH="$(brew --prefix gettext)/share/aclocal:$(brew --prefix)/share/aclocal"
  export SED="$(brew --prefix gnu-sed)/bin/gsed"
  stage=$(mktemp -d "$PWD/build/_ffmpeg-build.XXXXXX")
  git -C "$src" archive "$revision" | tar -x -C "$stage"
  (cd "$stage" && ./ios.sh -x --spm --target=16.0 \
    --disable-arch-arm64e --disable-arch-arm64-mac-catalyst --disable-arch-x86-64-mac-catalyst \
    --enable-lib-ios-videotoolbox --enable-lib-ios-audiotoolbox --enable-lib-ios-zlib) || {
    tail -80 "$stage/build.log" >&2 || true
    echo "Build directory: $stage" >&2
    exit 1
  }
  target="$stage/prebuilt/bundle-apple-xcframework-ios-16.0"
  [[ -s "$target/ffmpegkit.xcframework/Info.plist" ]]
  swift package --package-path "$target" dump-package >/dev/null
  echo "$key" > "$target/.build-key"
  if [[ -d "$pkg" ]]; then mv "$pkg" "$stage/previous"; fi
  mv "$target" "$pkg" || { if [[ -d "$stage/previous" ]]; then mv "$stage/previous" "$pkg"; fi; exit 1; }
  rm -rf -- "$stage"
}

case ${1:-help} in
  tools)
    [[ $(uname -s) == Darwin ]] || { echo "Building requires macOS and Xcode" >&2; exit 1; }
    command -v brew >/dev/null || { echo "Install Homebrew first." >&2; exit 1; }
    installed=$(brew list --formula -1)
    missing=()
    for tool in xcodegen autoconf automake libtool pkgconf gettext cmake bison meson ninja nasm yasm gperf ragel texinfo autogen gtk-doc libtasn1 doxygen wget gnu-sed xz; do
      grep -Fxq "$tool" <<< "$installed" || missing+=("$tool")
    done
    if (( ${#missing[@]} )); then
      brew install "${missing[@]}"
    fi
    ;;
  download) download ;;
  build) build ;;
  package)
    build
    (cd build && ditto -c -k --keepParent ffmpeg-kit "ffmpeg-kit-next-$tag-ios.zip")
    echo "$PWD/build/ffmpeg-kit-next-$tag-ios.zip" ;;
  help|-h|--help) echo "Usage: bash package_ios.sh ffmpeg {tools|download|build|package}" ;;
  *) echo "Unknown FFmpegKitNext command: $1" >&2; exit 2 ;;
esac
