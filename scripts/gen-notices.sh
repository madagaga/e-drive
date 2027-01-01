#!/usr/bin/env bash
# Regenerates THIRD_PARTY_NOTICES.md (repository root) and its embedded copy
# apps/server/internal/licenses/THIRD_PARTY_NOTICES.md, and fails when a licence is not on the allow-list.
#
#   bash scripts/gen-notices.sh
#
# Needs Docker only (nothing is installed on the host). Three throwaway containers collect the inputs:
#   1. bun:    production install of apps/web (a copy: the host node_modules is not touched);
#   2. alpine: the package set of deploy/app/Dockerfile, to read its licence database;
#   3. golang: runs .github/scripts/notices, which reads the Go module cache, both inputs above, and writes the files.
set -euo pipefail
cd "$(dirname "$0")/.."

# Git Bash on Windows rewrites container paths; keep them as they are.
export MSYS_NO_PATHCONV=1
HOST_ROOT="${HOST_ROOT:-$(pwd -W 2>/dev/null || pwd)}"   # the repository path as the Docker daemon sees it

BUN_IMAGE=oven/bun:1-alpine        # as in deploy/app/Dockerfile
GO_IMAGE=golang:1.26-alpine        # as in deploy/app/Dockerfile
ALPINE_IMAGE="$(sed -n 's/^FROM \(alpine:[0-9.]*\)$/\1/p' deploy/app/Dockerfile)"

# The packages installed by the Dockerfile (single source of truth).
PACKAGES="$(sed -n 's/^.*apk add --no-cache \([^\\&]*\).*$/\1/p' deploy/app/Dockerfile | head -1)"
if [ -z "$PACKAGES" ] || [ -z "$ALPINE_IMAGE" ]; then
  echo "cannot find the 'FROM alpine' or the 'apk add' line of deploy/app/Dockerfile" >&2
  exit 1
fi

VOL="edrive-notices-$$"
docker volume create "$VOL" >/dev/null
trap 'docker volume rm -f "$VOL" >/dev/null 2>&1 || true' EXIT

echo ">> web: production dependencies"
docker run --rm -v "$HOST_ROOT/apps/web:/in:ro" -v "$VOL:/out" "$BUN_IMAGE" sh -c \
  'mkdir -p /out/web && cp /in/package.json /in/bun.lock /out/web/ && cd /out/web && bun install --frozen-lockfile --production --ignore-scripts >/dev/null'

echo ">> image: $PACKAGES"
docker run --rm -v "$VOL:/out" "$ALPINE_IMAGE" sh -c \
  "set -e; : > /out/apk-installed
   # The image ships for amd64 and arm64, whose dependency sets differ: resolve both, without emulation.
   for arch in x86_64 aarch64; do
     r=/tmp/root-\$arch; mkdir -p \$r/etc/apk/keys
     cp /usr/share/apk/keys/\$arch/* \$r/etc/apk/keys/; cp /etc/apk/repositories \$r/etc/apk/
     apk add -q --root \$r --initdb --arch \$arch --no-cache --no-scripts \$(cat /etc/apk/world) $PACKAGES
     cat \$r/lib/apk/db/installed >> /out/apk-installed; printf '\n' >> /out/apk-installed
   done"

echo ">> generate"
docker run --rm -v "$HOST_ROOT:/src" -v "$VOL:/in:ro" -w /src/.github/scripts/notices \
  -e GOFLAGS=-mod=readonly -e GOPATH=/tmp/gopath -e GOCACHE=/tmp/gocache "$GO_IMAGE" sh -c \
  'cd /src/apps/server && go mod download && cd /src/.github/scripts/notices && go run . -root /src -web /in/web -apk /in/apk-installed'
