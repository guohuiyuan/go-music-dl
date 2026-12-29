#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-device}
IOS_APP_ID=${IOS_APP_ID:-${BUNDLE_ID:-com.guohuiyuan.musicdl}}
case "$mode" in
  generate) slices=all ;;
  device|simulator|all) slices=$mode ;;
  archive)
    slices=device
    : "${TEAM_ID:?Set TEAM_ID to your Apple developer team}"
    : "${EXPORT_OPTIONS:?Set EXPORT_OPTIONS to an absolute ExportOptions.plist path}"
    [[ "$EXPORT_OPTIONS" == /* && -f "$EXPORT_OPTIONS" ]] || { echo 'Invalid EXPORT_OPTIONS path' >&2; exit 1; } ;;
  *) echo 'Usage: bash Scripts/build-ios.sh [device|simulator|all|generate|archive]' >&2; exit 2 ;;
esac
[[ $(uname -s) == Darwin ]] || { echo 'Building iOS requires macOS and Xcode.' >&2; exit 1; }
for tool in go xcodebuild xcodegen xcrun ditto; do
  command -v "$tool" >/dev/null || { echo "Missing tool: $tool" >&2; exit 1; }
done
number=${BUILD_NUMBER:-$(git rev-list --count HEAD 2>/dev/null || echo 1)}
version=${APP_VERSION:-}
if [[ -z "$version" && ${GITHUB_REF:-} =~ ^refs/tags/v([0-9]+\.[0-9]+\.[0-9]+)([-+].*)?$ ]]; then
  version=${BASH_REMATCH[1]}
fi
version=${version:-1.0.0}
[[ $number =~ ^[1-9][0-9]*$ && $version =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || {
  echo 'Expected positive BUILD_NUMBER and numeric APP_VERSION (e.g. 1.2.0)' >&2; exit 2;
}
export GOWORK=off
bash Scripts/build-core.sh "$slices"
xcodegen generate --spec project.yml
if [[ $mode == generate ]]; then exit 0; fi
out="$PWD/build"
root=$(cd ../.. && pwd)
copy_packages() {
  cp "$@" "$root/"
  echo "Copied iOS packages to $root"
}
args=(-project MusicDL.xcodeproj -scheme MusicDL-iOS -derivedDataPath "$out/DerivedData"
      "IOS_APP_ID=$IOS_APP_ID" "CURRENT_PROJECT_VERSION=$number" "MARKETING_VERSION=$version")
if [[ $mode == archive ]]; then
  archive="$out/MusicDL.xcarchive"
  xcodebuild "${args[@]}" -configuration Release -destination 'generic/platform=iOS' \
    -archivePath "$archive" "DEVELOPMENT_TEAM=$TEAM_ID" \
    -allowProvisioningUpdates archive
  xcodebuild -exportArchive -archivePath "$archive" -exportPath "$out/export" \
    -exportOptionsPlist "$EXPORT_OPTIONS" -allowProvisioningUpdates
  for ipa in "$out/export/"*.ipa; do
    if [[ -f "$ipa" ]]; then copy_packages "$ipa"; fi
  done
  exit 0
fi
stage=$(mktemp -d "$out/package.XXXXXX")
trap 'rm -rf -- "$stage"' EXIT
if [[ $mode == simulator || $mode == all ]]; then
  xcodebuild "${args[@]}" -configuration Debug -destination 'generic/platform=iOS Simulator' \
    ONLY_ACTIVE_ARCH=NO CODE_SIGNING_ALLOWED=NO build
  ditto -c -k --keepParent "$out/DerivedData/Build/Products/Debug-iphonesimulator/MusicDL.app" \
    "$stage/music-dl-ios-simulator.zip"
  mv -f "$stage/music-dl-ios-simulator.zip" "$out/"
  copy_packages "$out/music-dl-ios-simulator.zip"
  echo "Simulator: $out/music-dl-ios-simulator.zip"
fi
if [[ $mode == device || $mode == all ]]; then
  xcodebuild "${args[@]}" -configuration Release -destination 'generic/platform=iOS' \
    CODE_SIGNING_ALLOWED=NO build
  mkdir "$stage/Payload"
  ditto "$out/DerivedData/Build/Products/Release-iphoneos/MusicDL.app" "$stage/Payload/MusicDL.app"
  ditto -c -k --norsrc --keepParent "$stage/Payload" "$stage/music-dl-ios-unsigned.ipa"
  (cd "$stage" && shasum -a 256 music-dl-ios-unsigned.ipa > music-dl-ios-unsigned.ipa.sha256)
  mv -f "$stage/music-dl-ios-unsigned.ipa" "$stage/music-dl-ios-unsigned.ipa.sha256" "$out/"
  copy_packages "$out/music-dl-ios-unsigned.ipa" "$out/music-dl-ios-unsigned.ipa.sha256"
  echo "Unsigned device package (requires signing): $out/music-dl-ios-unsigned.ipa"
fi
