#!/bin/sh
set -eu

data_dir="/home/appuser/data"

# Compose can create a missing bind-mount directory as root. Prepare it before
# dropping privileges so appuser can initialize the database and downloads.
mkdir -p "$data_dir"
chown -R appuser:appuser "$data_dir"

# Require admin login before writing downloads into the container's local
# storage (browser downloads stay unrestricted). Users may set this to 0 to
# opt out explicitly.
export MUSIC_DL_REQUIRE_AUTH_FOR_LOCAL_DOWNLOAD="${MUSIC_DL_REQUIRE_AUTH_FOR_LOCAL_DOWNLOAD:-1}"

exec su-exec appuser:appuser "$@"
