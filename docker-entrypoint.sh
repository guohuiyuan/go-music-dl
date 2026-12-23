#!/bin/sh
set -eu

data_dir="/home/appuser/data"
uid=$(id -u)
gid=$(id -g)
if [ "$uid" = 0 ]; then
    uid=$(id -u appuser)
    gid=$(id -g appuser)
fi
uid=${PUID:-$uid}
gid=${PGID:-$gid}
UMASK=${UMASK:-022}

fail() {
    echo "music-dl: $*" >&2
    exit 1
}

valid_id() {
    case "$1" in
        ''|*[!0-9]*|0?*) return 1 ;;
    esac
    [ "${#1}" -le 10 ] && [ "$1" -le 2147483647 ]
}

valid_id "$uid" && [ "$uid" != 0 ] || fail "PUID must be a positive decimal user ID"
valid_id "$gid" || fail "PGID must be a decimal group ID"
case "$UMASK" in
    [0-7][0-7][0-7]|0[0-7][0-7][0-7]) ;;
    *) fail "UMASK must be an octal mask such as 022 or 0002" ;;
esac

# Only repair paths the selected user cannot already write. Never walk
# the library or follow links supplied by a mounted directory.
[ ! -L "$data_dir" ] || fail "$data_dir must not be a symlink"
mkdir -p "$data_dir"
if [ "$(id -u)" = 0 ]; then
    for path in "$data_dir" "$data_dir/downloads" "$data_dir/video_output" \
        "$data_dir/settings.db" "$data_dir/settings.db-journal" \
        "$data_dir/settings.db-wal" "$data_dir/settings.db-shm"; do
        [ -e "$path" ] && [ ! -L "$path" ] || continue
        if su-exec "$uid:$gid" sh -c '[ -w "$1" ] && { [ ! -d "$1" ] || [ -x "$1" ]; }' sh "$path"; then
            continue
        fi
        if [ -d "$path" ] || { [ -f "$path" ] && [ "$(stat -c %h "$path")" = 1 ]; }; then
            chown -h "$uid:$gid" "$path"
        fi
    done
    set -- su-exec "$uid:$gid" "$@"
elif [ "$uid:$gid" != "$(id -u):$(id -g)" ]; then
    fail "PUID/PGID must match the running user when the container starts without root"
fi

# Require admin login before writing downloads into the container's local
# storage (browser downloads stay unrestricted). Users may set this to 0 to
# opt out explicitly.
export MUSIC_DL_REQUIRE_AUTH_FOR_LOCAL_DOWNLOAD="${MUSIC_DL_REQUIRE_AUTH_FOR_LOCAL_DOWNLOAD:-1}"

export UMASK
umask "$UMASK"
exec "$@"
