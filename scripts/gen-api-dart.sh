#!/usr/bin/env bash
# Regenerates the Dart client of the API (package e_drive_api, a dio client with its models) from api/openapi.yaml
# into packages/e_drive_api. The Flutter app (apps/mobile) depends on it by path.
#
# Only the operations the app calls are generated (OPERATIONS below): the generator's built_value output for the whole
# spec is ~700 files and the app does not need it. Add an operationId (and its inline models, see MODELS) to grow it.
# The committed result is the generator output only; the built_value part (*.g.dart) is produced by
# `dart run build_runner build` (see apps/mobile/README.md) and is not versioned.
#
#   bash scripts/gen-api-dart.sh
#
# Needs Docker only (nothing is installed on the host): the generator runs in a throwaway container.
# The generator version is pinned; keep it equal to OPENAPI_GENERATOR_IMAGE in .github/workflows/ci.yml.
set -euo pipefail
cd "$(dirname "$0")/.."

# The enum value `name` (SearchHit.match) would clash with built_value's own `name`: see --enum-name-mappings.

# Git Bash on Windows rewrites container paths; keep them as they are.
export MSYS_NO_PATHCONV=1
HOST_ROOT="${HOST_ROOT:-$(pwd -W 2>/dev/null || pwd)}"   # the repository path as the Docker daemon sees it

IMAGE="${OPENAPI_GENERATOR_IMAGE:-openapitools/openapi-generator-cli:v7.10.0}"
OUT="${OUT_DIR:-packages/e_drive_api}"                    # relative to the repository root
OPERATIONS='getVersion|getAndroidApp|getAuthState|claimDevicePairing|pollDevicePairing|revokeDevice|listSpaces|listNodes|searchNodes|listFavorites|getKindStats|listRecentFiles|browseFiles|listPhotos|getPhotosSummary|getMediaInfo|listAlbums|getAlbum|getReceivingFolder|listLinks'
# Schema names as the generator sees them: inline request and response bodies are named <operationId>_request and
# <operationId>_<status>_response.
MODELS='Error:inline_object_1:Version:AuthState:claimDevicePairing_request:claimDevicePairing_200_response:pollDevicePairing_request:pollDevicePairing_200_response:listSpaces_200_response:Space:SpaceCapacity:AndroidApp:listNodes_200_response:Node:Media:SearchResult:SearchHit:SkippedSpace:FileKind:KindStats:KindTotal:RecentFiles:RecentGroup:BrowseItem:BrowsePage:PhotosPage:Photo:PhotosSummary:PhotosSummary_months_inner:MediaDetail:MediaDetail_allOf_albums:listAlbums_200_response:Album:AlbumView:ReceivingFolder:ReceivingFolder_proposed:listLinks_200_response:ShareLink'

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
  --enum-name-mappings name=byName \
  --openapi-normalizer "FILTER=operationId:$OPERATIONS" \
  --global-property "apis,models=$MODELS,supportingFiles" \
  --additional-properties=pubName=e_drive_api,pubVersion=0.0.0,pubDescription="Client of the e-drive HTTP API (generated from api/openapi.yaml)"

echo "Dart client written to $OUT"
