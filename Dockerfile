# syntax=docker/dockerfile:1

# --- Stage 1: build the frontend (architecture independent) -------------------
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app
COPY src/frontend/package*.json ./
RUN npm ci
COPY src/frontend/ ./
RUN npm run build

# --- Stage 2: cross-compile the static Go binary ------------------------------
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/cmd/ ./cmd/
COPY src/internal/ ./internal/
# The frontend is embedded into the binary via go:embed.
COPY --from=frontend-builder /app/dist/ ./internal/web/dist/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/wiki ./cmd/wiki

# --- Stage 3: runtime ---------------------------------------------------------
FROM alpine:3.23 AS runtime

LABEL org.opencontainers.image.title="wiki-docker" \
      org.opencontainers.image.description="Self-hosted wiki backed by PostgreSQL" \
      org.opencontainers.image.source="https://github.com/pat-e/wiki-docker" \
      org.opencontainers.image.url="https://github.com/pat-e/wiki-docker" \
      org.opencontainers.image.documentation="https://github.com/pat-e/wiki-docker#readme" \
      org.opencontainers.image.licenses="MIT"

RUN apk add --no-cache ca-certificates tzdata wget su-exec 7zip \
    && addgroup -g 1000 -S wiki \
    && adduser -u 1000 -S -D -H -G wiki wiki \
    && mkdir -p /data/uploads /data/import /data/backup \
    && chown -R 1000:1000 /data

COPY --from=backend-builder /out/wiki /usr/local/bin/wiki

COPY --chmod=755 <<'EOF' /entrypoint.sh
#!/bin/sh
set -eu

# Started as non-root (e.g. `user: "1000:1000"` in Compose): just run.
if [ "$(id -u)" != "0" ]; then
    exec "$@"
fi

# Started as root: make the data directory writable for PUID:PGID, then drop
# privileges. Only the data dir itself and uploads/, import/ and backup/ are
# touched, so other content below it (such as a database volume) keeps its
# ownership.
PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
DATA_DIR="${DATA_DIR:-/data}"

find "$DATA_DIR" -maxdepth 0 \( ! -user "$PUID" -o ! -group "$PGID" \) -exec chown "$PUID:$PGID" {} + \
    || echo "entrypoint: warning: could not adjust ownership of $DATA_DIR" >&2
for dir in "$DATA_DIR/uploads" "$DATA_DIR/import" "$DATA_DIR/backup"; do
    mkdir -p "$dir" || echo "entrypoint: warning: cannot create $dir" >&2
    find "$dir" \( ! -user "$PUID" -o ! -group "$PGID" \) -exec chown -h "$PUID:$PGID" {} + \
        || echo "entrypoint: warning: could not adjust ownership of $dir" >&2
done

exec su-exec "$PUID:$PGID" "$@"
EOF

ENV PORT=8080 \
    DATA_DIR=/data \
    PUID=1000 \
    PGID=1000

EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD wget -q -O /dev/null "http://127.0.0.1:${PORT:-8080}/api/health" || exit 1

ENTRYPOINT ["/entrypoint.sh"]
CMD ["/usr/local/bin/wiki"]
