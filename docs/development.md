# Development & Architecture

## Repository Layout

```text
.github/workflows/       CI (Go + frontend checks) and multi-arch GHCR Docker builds
docs/                    User & developer documentation
src/
  cmd/wiki/              Go entrypoint (HTTP server, migrations, background trash purge)
  internal/
    auth/                Session cookies, bcrypt password hashing & policy validation
    collab/              Yjs WebSocket hub, room memory limits & origin checks
    config/              Environment configuration loader
    db/                  PostgreSQL pool & embedded SQL migrations (001–005)
    export/              Markdown, sanitized HTML, and streaming ZIP exporters
    handlers/            REST API & WebSocket handlers
    models/              Shared Go structs
    server/              HTTP router, middleware, embedded SPA static serving
    web/dist/            Built frontend assets embedded into the Go binary via //go:embed
  frontend/              React + TypeScript + Tailwind + TipTap v2 SPA (Vite)
  go.mod / go.sum        Go 1.26 module files
Dockerfile               Multi-stage build (node:22-alpine -> golang:1.26-alpine -> alpine:3.23)
docker-compose.example.yml
```

## Architecture Notes

- **Single binary at runtime:** Vite compiles the React frontend into `src/internal/web/dist/`, and the Go server embeds those static files via `//go:embed`. The final Alpine image contains only the static Go binary and `su-exec` (~40 MB on disk, ~11 MB compressed).
- **Automatic migrations:** Embedded SQL files in `src/internal/db/migrations/` run automatically on startup under a PostgreSQL advisory lock, so upgrading is a plain container pull & restart.
- **No external services beyond PostgreSQL:** Full-text search uses PostgreSQL `tsvector` + `pg_trgm`, attachments live on `/data/uploads/`, and real-time collaboration runs in-process over Go WebSockets.

## Running Locally

### 1. Start PostgreSQL

Start a local Postgres 18 instance (or reuse an existing one) with a `wiki` database.

### 2. Frontend dev server

```sh
cd src/frontend
npm install
npm run dev
```

Vite proxies `/api` (including WebSockets) to `http://localhost:8080`.

### 3. Go backend

```sh
cd src
DATABASE_URL="postgres://wiki:wiki@localhost:5432/wiki?sslmode=disable" \
DATA_DIR="../data" \
go run ./cmd/wiki
```

## Testing & Verification

### Go tests (local or inside Docker)

If you have Go 1.26 installed locally:

```sh
cd src
go vet ./...
go test -race ./...
```

Or run the full Go suite without installing Go on your host:

```sh
docker run --rm -v "$PWD/src:/src" -w /src golang:1.26-alpine sh -c "go vet ./... && go test ./..."
```

*(Set `TEST_DATABASE_URL` to a disposable PostgreSQL database to also run the integration tests for Recycle Bin, Bookmarks, and Home Widgets.)*

### Frontend checks

```sh
cd src/frontend
npx tsc --noEmit && npm run build
```

### Production Docker build

From the repository root:

```sh
docker build -t wiki-docker:local .
```
