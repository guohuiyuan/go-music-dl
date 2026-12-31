#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
if [[ $# -eq 0 ]]; then
  bash desktop_app/apple/Scripts/ffmpeg-ios.sh tools
  set -- device
fi

case "$1" in
  ffmpeg) shift; exec bash desktop_app/apple/Scripts/ffmpeg-ios.sh "$@" ;;
  help|-h|--help)
    echo "No arguments: install missing build tools, then build the device IPA."
    echo "Usage: bash package_ios.sh [device|simulator|all|generate|archive]"
    exec bash desktop_app/apple/Scripts/ffmpeg-ios.sh help ;;
esac
exec bash desktop_app/apple/Scripts/build-ios.sh "$@"
