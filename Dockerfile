# ---- Manager (React frontend) ----
# Builds the SPA from the source in wamux-manager/, using the committed
# package-lock.json. Bun is used because it installs straight from
# package-lock.json and is far
# faster than npm; the toolchain only exists in this stage.
FROM oven/bun:1.4.4-alpine@sha256:4cf82f5686b196504fe119db3fcd9185b191f82ece82c40680e597228ec6070a AS manager

WORKDIR /manager
COPY wamux-manager/package.json wamux-manager/bun.lock ./
RUN bun install --frozen-lockfile
COPY wamux-manager/ ./
RUN bun run build

FROM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build

RUN apk update && apk add --no-cache git build-base libjpeg-turbo-dev libwebp-dev

WORKDIR /build

# Copiar apenas arquivos de dependências primeiro para cachear o download
COPY go.mod go.sum ./

# whatsmeow agora vem do proxy oficial (go.mau.fi/whatsmeow, sem replace local) —
# não há mais submódulo whatsmeow-lib para copiar.
#
# BuildKit cache mounts keep the module cache and the Go build cache OUTSIDE the
# image layer graph, so they survive a `COPY . .` invalidation. Without them any
# source change lands on an empty GOCACHE and recompiles the whole 300+ module
# dependency tree (~38s of `go build`); with them only the changed packages
# recompile. The mounts are local to the builder and are exported to the CI cache
# via the workflow's `cache-to: type=gha`.
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copiar o restante do código
COPY . .

# The manager is only ever the fresh build, never a stale local copy.
RUN rm -rf manager/dist
COPY --from=manager /manager/dist ./manager/dist

ARG VERSION=dev
# Empty builds with encoding/json. Setting this to go_json selects goccy/go-json
# via pkg/jsonx, which is ~2 µs faster per event once warm but compiles an encoder
# for WhatsApp's protobuf types on first use: measured 2.75 s stalling the first
# message after every boot, and 175 MB of heap held for the life of the process.
ARG GO_JSON_TAG=
# -trimpath strips absolute build paths (smaller, reproducible); -s -w drops the
# symbol table and DWARF data. The cache mounts are what make a rebuild fast —
# see the note above the go mod download step.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=1 go build -tags "${GO_JSON_TAG}" -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o server ./cmd/wamux && \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o wamux-replay-webhook ./cmd/wamux-replay-webhook

# Runtime base is kept on the same Alpine major.minor as the build stage
# (golang:1.27.4-alpine is Alpine 3.24.x). The CGO binary links dynamically against
# musl, so building on 3.24 and running on 3.24 avoids a cross-version libc
# mismatch, and 3.24.4 carries the current ffmpeg/poppler/libjpeg/libwebp
# security fixes.
FROM alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS final

# Image metadata. This is an independent build; the labels mark it as such.
# The CI workflow adds source/revision/version on top of these.
LABEL org.opencontainers.image.title="WaMux" \
      org.opencontainers.image.description="WaMux — independent, self-hosted WhatsApp API (originally forked from Evolution Go). Not affiliated with, endorsed by, or an official release of Evolution Foundation." \
      org.opencontainers.image.url="https://github.com/FelipeEstevanatto/wamux" \
      org.opencontainers.image.source="https://github.com/FelipeEstevanatto/wamux" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.vendor="FelipeEstevanatto (community fork, not Evolution Foundation)"

# poppler-utils provides pdftoppm, used to rasterize PDF page 1 for /send/media document thumbnails.
# `apk upgrade` pulls security fixes for packages already in the pinned base
# (busybox, libssl3/libcrypto3, ...) that Alpine ships before a new base tag exists,
# so the Trivy scan does not fail on fixes that are one `apk` call away.
RUN apk upgrade --no-cache \
    && apk add --no-cache tzdata ffmpeg libjpeg-turbo libwebp poppler-utils

WORKDIR /app

COPY --from=build /build/server .
COPY --from=build /build/wamux-replay-webhook .
COPY --from=build /build/manager/dist ./manager/dist
COPY --from=build /build/VERSION ./VERSION

# Apache-2.0 §4(a): ship the license text with the Object form. NOTICE and
# TRADEMARKS carry the additional conditions, and FORK_NOTES explains what this
# fork changed (Apache-2.0 §4(b)).
COPY --from=build /build/LICENSE /build/NOTICE /build/TRADEMARKS.md /build/FORK_NOTES.md ./

# Run as an unprivileged user, not root. A non-root UID limits the blast radius
# of any compromise: no writes outside the mounted data volume, no ability to
# ptrace/modify other processes. The data and media directories are owned by the
# same UID so the app can still write logs, the sqlite fallback and stored media.
ARG UID=10001
RUN addgroup -S -g ${UID} wamux \
    && adduser -S -u ${UID} -G wamux -h /app -s /sbin/nologin wamux \
    && mkdir -p /app/data/logs /app/data/media \
    && chown -R wamux:wamux /app

USER wamux

ENV TZ=America/Sao_Paulo
ENV LOG_DIRECTORY=/app/data/logs

# Lets `docker ps` and `depends_on` tell a booted server from one still starting.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD wget -q --spider "http://127.0.0.1:${SERVER_PORT:-8080}/server/ok" || exit 1

ENTRYPOINT ["/app/server"]
