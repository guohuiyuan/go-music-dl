#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"
exec bash desktop_app/apple/Scripts/build-ios.sh "$@"
