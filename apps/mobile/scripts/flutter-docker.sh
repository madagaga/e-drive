#!/usr/bin/env bash
# Runs a command in a throwaway Flutter + Android SDK container, in apps/mobile, so nothing is installed on the host.
#
#   bash apps/mobile/scripts/flutter-docker.sh flutter test
#   bash apps/mobile/scripts/flutter-docker.sh flutter build apk --release --target-platform android-arm,android-arm64
#
# The pub and Gradle caches live in two named volumes (edrive-mobile-pub, edrive-mobile-gradle); remove them with
# `docker volume rm edrive-mobile-pub edrive-mobile-gradle` when you are done.
#
# The image is amd64 only: on an arm64 machine (Windows on Arm, Apple silicon) it runs under emulation, which is slow
# (a first release build takes a good ten minutes, and `build_runner` about five). The container runs as root: on a
# Linux host the files it writes (build/, .dart_tool/) belong to root.
set -euo pipefail
cd "$(dirname "$0")/../../.."

# Git Bash on Windows rewrites container paths; keep them as they are.
export MSYS_NO_PATHCONV=1
HOST_ROOT="${HOST_ROOT:-$(pwd -W 2>/dev/null || pwd)}"   # the repository path as the Docker daemon sees it

# Pinned: keep equal to flutter-version in .github/actions/flutter-setup/action.yml.
IMAGE="${FLUTTER_IMAGE:-ghcr.io/cirruslabs/flutter:3.44.0}"

exec docker run --rm --platform linux/amd64 \
  -v "$HOST_ROOT:/repo" \
  -v edrive-mobile-pub:/root/.pub-cache \
  -v edrive-mobile-gradle:/root/.gradle \
  -w /repo/apps/mobile \
  "$IMAGE" "$@"
