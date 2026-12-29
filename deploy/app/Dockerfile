# syntax=docker/dockerfile:1
# Build context: repository root.
#   docker buildx build -f deploy/app/Dockerfile --build-arg VERSION=dev .

# ---- Stage 1: front end (Vite). Independent of the target platform. ----
FROM --platform=$BUILDPLATFORM oven/bun:1-alpine AS web
WORKDIR /src/apps/web
COPY apps/web/ ./
# Expected output: /src/apps/server/internal/web/dist (Vite outDir).
RUN mkdir -p /src/apps/server/internal/web/dist \
 && touch /src/apps/server/internal/web/dist/.gitkeep \
 && if [ -f package.json ]; then \
      bun install --frozen-lockfile && bun run build; \
    else \
      echo "apps/web/package.json missing: front end skipped"; \
    fi

# ---- Stage 2: static Go binary (native cross-compilation). ----
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
WORKDIR /src/apps/server
COPY apps/server/go.mod apps/server/go.sum* ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY apps/server/ ./
COPY --from=web /src/apps/server/internal/web/dist ./internal/web/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" \
      -o /out/edrive ./cmd/edrive

# ---- Stage 3: final image. ----
FROM alpine:3.20
# The version of the image: the entrypoint runs an updated binary of the state directory only when it is newer.
ARG VERSION=dev
# Pull security fixes newer than the base image (e.g. musl CVE-2026-107891).
RUN apk upgrade --no-cache \
 && apk add --no-cache vips-tools vips-heif ffmpeg poppler-utils rsync openssh-client ca-certificates tzdata su-exec \
 && mkdir -p /var/lib/edrive /data \
 && addgroup -g 1000 edrive \
 && adduser -D -H -u 1000 -G edrive -h /var/lib/edrive -s /sbin/nologin edrive

COPY --from=build /out/edrive /usr/local/bin/edrive
COPY deploy/app/entrypoint.sh /usr/local/bin/entrypoint.sh
# The Android app the server offers (e-drive.apk and app.json, put there by the release workflow). The directory of
# the repository holds only a placeholder: an image built without them has no app to offer.
COPY deploy/app/android/ /usr/share/edrive/app/
# ssh refuses to run for a uid without a passwd entry, and the root filesystem is read-only: /etc/passwd and
# /etc/group point to copies in /tmp that the entrypoint writes at each start, with an entry for any PUID/PGID.
RUN chmod 0755 /usr/local/bin/entrypoint.sh /usr/local/bin/edrive \
 && mv /etc/passwd /etc/passwd.base && ln -s /tmp/passwd /etc/passwd \
 && mv /etc/group /etc/group.base && ln -s /tmp/group /etc/group

ENV EDRIVE_IMAGE_VERSION=$VERSION \
    EDRIVE_STATE_DIR=/var/lib/edrive \
    EDRIVE_DATA_DIR=/data \
    EDRIVE_LISTEN=:8080 \
    PUID=1000 PGID=1000 UMASK=022

VOLUME /var/lib/edrive
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1

# Starts as root only to chown the state + su-exec to PUID:PGID.
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
CMD ["edrive", "serve"]
