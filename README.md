# wiki-docker

A fast, lightweight, self-hosted personal & team wiki packaged in a single Alpine Docker container — built with **Go**, **PostgreSQL**, plain **filesystem attachment storage**, and a **TipTap** WYSIWYG editor.

No paywalls, no greyed-out enterprise tabs, no Redis, no Node.js runtime, and no vendor lock-in.

---

## Features

- **Spaces & unlimited nested page trees** — Resizable sidebar navigation with breadcrumbs and per-space sorting (**Alphabetical A–Z** by default, or **Manual** drag-and-drop ordering). Drag any page onto another page to nest it, or reorder siblings freely.
- **Per-page visibility, guest mode & flexible passwords** — Control who sees each page directly from the header or editor:
  - **Public** — Readable by everyone, including anonymous guests (read-only), when guest access is enabled.
  - **Members** — Visible and editable by signed-in wiki accounts.
  - **Private** — Visible only to the page owner, admins, and specifically selected accounts (with optional per-person edit rights).
  - **Adjustable password policy** — Built for home/LAN convenience by default (minimum length `1`, so simple passwords like `1234` work), with Admin Settings controls for minimum password length and an optional special-character requirement if you ever expose it publicly.
- **Real-time collaborative editing** — Multiple accounts can edit the same page simultaneously with **live colored cursors, name badges, and title sync** (powered by Yjs CRDT over a built-in Go WebSocket hub — still zero Node.js and zero Redis).
  - Unsaved shared drafts live in memory while at least one collaborator has the page open and are snapshotted into PostgreSQL revision history when anyone saves.
  - Gracefully falls back to standard single-editor mode with conflict detection if WebSockets are blocked.
- **Rich WYSIWYG editor (TipTap)** —
  - Quick inline **`/`** and **`{`** command menus (Confluence-friendly `{children}`, `{code}`, `{info}`, etc.).
  - **Auto-updating Subpages block** (`/children` or `{children}`) that stays in sync automatically as child pages are added, renamed, or moved.
  - **Syntax-highlighted code blocks** with language picker and a **1-click Copy** button.
  - **Tables & Callout boxes** (Info, Tip, Warning, Danger).
  - **Clean HTML paste** so you can selectively copy-paste pages from older wikis without bringing bloated markup along.
- **Filesystem-backed attachments** — Pasted screenshots, drag-and-drop images (with inline resizing), and file attachments are saved directly to `/data/uploads/` on disk — never stored as binary blobs in PostgreSQL. Access checks enforce page visibility on every attachment download.
- **Page version history & configurable Recycle Bin** — Every edit automatically snapshots a revision with preview and 1-click restore. Deleted pages move to the **Recycle bin** (keeping attachments safely on disk until purged) with 1-click recovery and configurable retention in Wiki Settings (**Keep forever**, **30**, **60**, or **90 days**).
- **PostgreSQL full-text & fuzzy search** — Instant `Ctrl+K` / `Cmd+K` search powered by `tsvector` and `pg_trgm` with highlighted snippets.
- **Desktop-first layout & Home dashboard** — Full-width, left-aligned pages by default (with a per-browser **Full width / Compact centered** option in Account settings), automatic Light/Dark theme, and a two-column Home view with **Recently visited**, **Recently worked on**, **Saved for later** bookmarks, an instant inline filter, and a configurable right-panel widget (**Blank**, **GitHub-style edit activity heatmap**, **Personal quick scratchpad** with 1-click *"Save as wiki page"*, or **Pinned image** with lightbox zoom).
- **Zero lock-in exports** — Export individual pages as Markdown or HTML, or download an entire Space (or the whole wiki) as a structured Markdown + attachments ZIP archive.
- **Multi-arch Alpine container** — Prebuilt `linux/amd64` (x86_64 PCs, servers, UGREEN/Synology NAS) and `linux/arm64` (ARM NAS, Raspberry Pi) images published automatically to GitHub Container Registry (`ghcr.io/pat-e/wiki-docker`).

---

## Quick Start (Docker Compose)

### Option 1: Standalone (includes PostgreSQL)

1. Download [docker-compose.example.yml](docker-compose.example.yml) as `docker-compose.yml` and change `change-me-please` to a strong password.
2. Start the stack:
   ```bash
   docker compose up -d
   ```
3. Open `http://<your-server-ip>:3006` in your browser and complete the one-time admin account setup.

### Option 2: Use an existing PostgreSQL server

Create a dedicated database and user in your existing PostgreSQL instance:

```sql
CREATE USER wiki WITH PASSWORD 'strong-password';
CREATE DATABASE wiki OWNER wiki;
```

Then run just the `wiki` service:

```yaml
services:
  wiki:
    image: ghcr.io/pat-e/wiki-docker:latest
    container_name: wiki-docker
    restart: unless-stopped
    ports:
      - "3006:8080"
    environment:
      TZ: Europe/Berlin
      PUID: 1000
      PGID: 1000
      DATABASE_URL: postgres://wiki:strong-password@postgres:5432/wiki?sslmode=disable
      APP_URL: https://wiki.example.com
    volumes:
      - ./data/uploads:/data/uploads
```

> **Reverse proxy note (Nginx Proxy Manager / Caddy / Traefik):** Point your proxy host to `http://wiki-docker:8080` and enable **Websockets Support** so real-time collaborative editing and live cursors work through the proxy. `SECURE_COOKIES=auto` automatically detects HTTPS via `X-Forwarded-Proto` while still allowing direct HTTP access over your LAN fallback port.

---

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port inside the container |
| `DATA_DIR` | `/data` | Base directory for attachments (`$DATA_DIR/uploads`) |
| `DATABASE_URL` | *(built from `DB_*`)* | Full PostgreSQL connection URI |
| `DB_HOST` | `postgres` | PostgreSQL host (used if `DATABASE_URL` is unset) |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `wiki` | PostgreSQL username |
| `DB_PASSWORD` | *(empty)* | PostgreSQL password |
| `DB_NAME` | `wiki` | PostgreSQL database name |
| `DB_SSLMODE` | `disable` | PostgreSQL SSL mode (`disable`, `require`, etc.) |
| `APP_URL` | *(empty)* | External base URL (optional) |
| `MAX_UPLOAD_MB` | `50` | Maximum single attachment size in MiB |
| `SESSION_DAYS` | `30` | Login session lifetime in days |
| `SECURE_COOKIES` | `auto` | `auto` (honors HTTPS / `X-Forwarded-Proto`), `true`, or `false` |
| `PUID` / `PGID` | `1000` / `1000` | Runtime user & group ID when started as root (ideal for NAS volume permissions) |

---

## Shortcuts & Editor Commands

| Shortcut / Trigger | Action |
| --- | --- |
| `Ctrl+K` / `Cmd+K` | Open quick search |
| `C` | Create a new page (or subpage under the current page) |
| `E` | Edit current page (when viewing) |
| `Ctrl+S` / `Cmd+S` | Save changes (when editing) |
| `/` or `{` | Open inline command menu (`children`, `code`, `info`, `tip`, `warning`, `danger`, `table`, `image`, `file`, headings, lists) |
| Paste / Drop image | Upload directly to `/data/uploads/` and insert with inline resize handles |

---

## Local Development

```bash
# 1. Start PostgreSQL (or point DATABASE_URL at an existing instance)
# 2. Frontend dev server (proxies /api -> localhost:8080)
cd frontend && npm install && npm run dev

# 3. Go backend
DATABASE_URL="postgres://wiki:wiki@localhost:5432/wiki?sslmode=disable" \
DATA_DIR="./data" \
go run ./cmd/wiki
```

To build the production container locally:

```bash
docker build -t wiki-docker:local .
```

---

## License

MIT — free and open-source. See [LICENSE](LICENSE).
