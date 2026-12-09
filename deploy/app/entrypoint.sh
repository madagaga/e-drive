#!/bin/sh
# Prepares the state directory then drops privileges (PUID/PGID/UMASK).
set -eu

PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
UMASK="${UMASK:-022}"
STATE_DIR="${EDRIVE_STATE_DIR:-/var/lib/edrive}"

if [ "$(id -u)" = "0" ]; then
  mkdir -p "$STATE_DIR"
  # State only: /data (the user's disks) is never modified.
  chown "$PUID:$PGID" "$STATE_DIR"
  umask "$UMASK"
  export HOME="$STATE_DIR"
  # su-exec accepts numeric uid:gid without an /etc/passwd entry (read-only rootfs).
  exec su-exec "$PUID:$PGID" "$@"
fi

# Already non-root (e.g. `user:` in Compose): run directly.
umask "$UMASK"
exec "$@"
