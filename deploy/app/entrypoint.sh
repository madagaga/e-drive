#!/bin/sh
# Prepares the state directory then drops privileges (PUID/PGID/UMASK).
#
# Binary updates: when a binary installed by the server ($STATE_DIR/bin/edrive, with its edrive.version) is newer
# than the image (EDRIVE_IMAGE_VERSION), `edrive ...` runs that one instead of /usr/local/bin/edrive. Every start
# of `edrive serve` with it is counted in $STATE_DIR/bin/failures; the server deletes the file once it has been
# healthy for a minute. After MAX_FAILURES starts that never got there, the image binary runs again and the
# marker $STATE_DIR/bin/reverted tells the server (the updated binary is tried again only after a new update or a
# revert from the settings page).
set -eu

PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
UMASK="${UMASK:-022}"
STATE_DIR="${EDRIVE_STATE_DIR:-/var/lib/edrive}"
BIN_DIR="$STATE_DIR/bin"
MAX_FAILURES=3

# Never inherited: only this script says that the updated binary runs.
unset EDRIVE_BINARY_OVERRIDE

# semver_valid V: success when V is X.Y.Z (digits only, optional leading "v").
semver_valid() {
  v="${1#v}"
  case "$v" in
    "" | *[!0-9.]* | .* | *. | *..*) return 1 ;;
    *.*.*.*) return 1 ;;
    *.*.*) return 0 ;;
  esac
  return 1
}

# semver_gt A B: success when A is greater than B. Invalid versions are never greater.
semver_gt() {
  semver_valid "$1" || return 1
  semver_valid "$2" || return 1
  a="${1#v}"
  b="${2#v}"
  IFS=. read -r a1 a2 a3 <<EOF
$a
EOF
  IFS=. read -r b1 b2 b3 <<EOF
$b
EOF
  if [ "$a1" -ne "$b1" ]; then [ "$a1" -gt "$b1" ]; return; fi
  if [ "$a2" -ne "$b2" ]; then [ "$a2" -gt "$b2" ]; return; fi
  [ "$a3" -gt "$b3" ]
}

# choose_binary ARGS...: sets OVERRIDE_BIN to the updated binary when it must run instead of the image one, "" otherwise.
# Only a command line starting with `edrive` is concerned; the start failures are counted for `edrive serve` only.
OVERRIDE_BIN=""
choose_binary() {
  OVERRIDE_BIN=""
  [ "${1:-}" = "edrive" ] || return 0
  [ -n "${EDRIVE_IMAGE_VERSION:-}" ] || return 0
  [ -x "$BIN_DIR/edrive" ] || return 0
  ver=""
  if [ -f "$BIN_DIR/edrive.version" ]; then read -r ver < "$BIN_DIR/edrive.version" || true; fi
  if ! semver_gt "$ver" "$EDRIVE_IMAGE_VERSION"; then
    # No (valid) version, or the image has caught up: the stored binary is obsolete.
    echo "entrypoint: ignoring the stored binary (version '$ver', image $EDRIVE_IMAGE_VERSION) and removing it" >&2
    rm -f "$BIN_DIR"/edrive "$BIN_DIR"/edrive.* "$BIN_DIR/failures" "$BIN_DIR/reverted" || true
    return 0
  fi
  n=0
  if [ -f "$BIN_DIR/failures" ]; then read -r n < "$BIN_DIR/failures" || true; fi
  case "$n" in "" | *[!0-9]*) n=0 ;; esac
  if [ "$n" -ge "$MAX_FAILURES" ]; then
    echo "entrypoint: updated binary $ver failed to start $n times in a row: running the image binary $EDRIVE_IMAGE_VERSION" >&2
    echo "$ver" > "$BIN_DIR/reverted"
    return 0
  fi
  if [ "${2:-}" = "serve" ]; then
    echo "$((n + 1))" > "$BIN_DIR/failures"
  fi
  OVERRIDE_BIN="$BIN_DIR/edrive"
}

# write_identity: fills /tmp/passwd and /tmp/group (where /etc/passwd and /etc/group point in the image) from the
# image's base files, adding an entry for the uid/gid the server runs as when it has none. ssh needs one.
write_identity() {
  [ -f /etc/passwd.base ] || return 0
  uid="$1"
  gid="$2"
  cp /etc/group.base /tmp/group.new
  if ! cut -d: -f3 /tmp/group.new | grep -qx "$gid"; then
    echo "edrive-$gid:x:$gid:" >> /tmp/group.new
  fi
  cp /etc/passwd.base /tmp/passwd.new
  if ! cut -d: -f3 /tmp/passwd.new | grep -qx "$uid"; then
    echo "edrive-$uid:x:$uid:$gid:e-drive:$STATE_DIR:/sbin/nologin" >> /tmp/passwd.new
  fi
  chmod 0644 /tmp/group.new /tmp/passwd.new
  mv -f /tmp/group.new /tmp/group
  mv -f /tmp/passwd.new /tmp/passwd
}

if [ "$(id -u)" = "0" ]; then
  mkdir -p "$STATE_DIR"
  write_identity "$PUID" "$PGID"
  # State only: /data (the user's disks) is never modified. Not recursive: root keeps only CHOWN, SETUID and SETGID
  # (no DAC_OVERRIDE), so it cannot even read the folders the server created with mode 0750, such as bin/.
  chown "$PUID:$PGID" "$STATE_DIR"
  umask "$UMASK"
  export HOME="$STATE_DIR"
  # The rest (choosing the binary, counting its starts) reads and writes bin/, which belongs to PUID: run it as PUID
  # by starting this script again without root. su-exec accepts numeric uid:gid without an /etc/passwd entry.
  export EDRIVE_ENTRYPOINT_DROPPED=1
  exec su-exec "$PUID:$PGID" "$0" "$@"
fi

# Non-root: either started again above, or already non-root (e.g. `user:` in Compose). In the second case write the
# passwd entry now; /tmp is world-writable, so it can still be written.
if [ "${EDRIVE_ENTRYPOINT_DROPPED:-}" != "1" ]; then
  write_identity "$(id -u)" "$(id -g)" || echo "entrypoint: cannot write the passwd entry: ssh backups may fail" >&2
fi
unset EDRIVE_ENTRYPOINT_DROPPED
choose_binary "$@"
if [ -n "$OVERRIDE_BIN" ]; then
  shift
  set -- "$OVERRIDE_BIN" "$@"
  export EDRIVE_BINARY_OVERRIDE=1
fi
umask "$UMASK"
exec "$@"
