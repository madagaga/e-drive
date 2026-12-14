#!/usr/bin/env bash
# Regenerates the Dart client of the API (package e_drive_api, a dio client with its models) from api/openapi.yaml
# into packages/e_drive_api. The Flutter app (apps/mobile, not started yet) depends on it by path.
#
#   bash scripts/gen-api-dart.sh
#
# Needs Docker only (nothing is installed on the host): the generator runs in a throwaway container.
# The generator version is pinned; keep it equal to OPENAPI_GENERATOR_IMAGE in .github/workflows/ci.yml.
set -euo pipefail
cd "$(dirname "$0")/.."

# Git Bash on Windows rewrites container paths; keep them as they are.
export MSYS_NO_PATHCONV=1
HOST_ROOT="${HOST_ROOT:-$(pwd -W 2>/dev/null || pwd)}"   # the repository path as the Docker daemon sees it

IMAGE="${OPENAPI_GENERATOR_IMAGE:-openapitools/openapi-generator-cli:v7.10.0}"
OUT="${OUT_DIR:-packages/e_drive_api}"                    # relative to the repository root

rm -rf "$OUT"
mkdir -p "$OUT"

USER_ARGS=()
if command -v id >/dev/null 2>&1 && [ "$(uname -s)" = "Linux" ]; then
  USER_ARGS=(--user "$(id -u):$(id -g)")                  # the files belong to the caller, not to root
fi

docker run --rm "${USER_ARGS[@]}" -v "$HOST_ROOT:/local" "$IMAGE" generate \
  -i /local/api/openapi.yaml \
  -g dart-dio \
  -o "/local/$OUT" \
  --additional-properties=pubName=e_drive_api,pubVersion=0.0.0,pubDescription="Client of the e-drive HTTP API (generated from api/openapi.yaml)"

echo "Dart client written to $OUT"