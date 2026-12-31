# Configuration & Deployment

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port inside the container |
| `DATA_DIR` | `/data` | Base directory on disk (`uploads/`, `import/`, and `backup/`) |
| `DATABASE_URL` | *(built from `DB_*`)* | Full PostgreSQL connection URI |
| `DB_HOST` | `postgres` | PostgreSQL host (used if `DATABASE_URL` is unset) |
| `DB_PORT` | `5432` | PostgreSQL port |
| `DB_USER` | `wiki` | PostgreSQL username |
| `DB_PASSWORD` | *(empty)* | PostgreSQL password |
| `DB_NAME` | `wiki` | PostgreSQL database name |
| `DB_SSLMODE` | `disable` | PostgreSQL SSL mode (`disable`, `require`, etc.) |
| `APP_URL` | *(empty)* | External base URL (recommended behind reverse proxies, especially on non-standard ports) |
| `MAX_UPLOAD_MB` | `50` | Maximum single attachment size in MiB |
| `SESSION_DAYS` | `30` | Login session lifetime in days |
| `SECURE_COOKIES` | `auto` | `auto` (honors HTTPS / `X-Forwarded-Proto`), `true`, or `false` |
| `PUID` / `PGID` | `1000` / `1000` | Runtime UID/GID applied by the entrypoint when started as root |

## Using an Existing PostgreSQL Server

If you already run PostgreSQL (e.g., a shared PostgreSQL 18 container on your home server), create a dedicated database and user:

```sql
CREATE USER wiki WITH PASSWORD 'strong-password';
CREATE DATABASE wiki OWNER wiki;
```

Then run just the `wiki` service in your `docker-compose.yml`:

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
      - ./data/wiki:/data
```

> **PostgreSQL 18 volume note:** Official `postgres:18` images require mounting your host volume at `/var/lib/postgresql` (not `/var/lib/postgresql/data`). See [docker-compose.example.yml](../docker-compose.example.yml).

## Reverse Proxy & WebSockets

- **Nginx Proxy Manager (NPM):** Point the proxy host to `http://wiki-docker:8080` and enable **Websockets Support** so real-time collaborative editing and live cursors work.
- **Caddy / Traefik / Nginx:** Standard HTTP + WebSocket upgrade forwarding works out of the box. If your proxy serves on a non-standard port (e.g., `:8443`), set `APP_URL` or forward the port in `X-Forwarded-Host` so WebSocket origin checks accept the connection.
- **Dual LAN + HTTPS access:** `SECURE_COOKIES=auto` automatically sets `Secure` cookies over HTTPS (`X-Forwarded-Proto: https`) while still allowing direct HTTP logins on your LAN fallback port (e.g., `http://192.168.1.10:3006`).

## NAS File Permissions (`PUID` / `PGID` vs. `user:`)

`wiki-docker` supports both conventions:

- **Default (`PUID` / `PGID`):** Set `PUID` and `PGID` to your host user/group IDs; the entrypoint ensures `/data` and its `uploads/`, `import/`, and `backup/` subdirectories are owned by `PUID:PGID` and drops privileges via `su-exec`.
- **Non-root `user:` directive:** You can also run the container directly with `user: "1000:1000"` in Compose (make sure `./data/wiki` is already writable by `1000:1000`).

## Data Directory Layout (`/data`)

When you mount a host directory to `/data` (e.g. `./data/wiki:/data`), `wiki-docker` manages three folders with `PUID:PGID` ownership:

- **`/data/uploads/`** — All uploaded images, pinned images, and file attachments on plain disk.
- **`/data/import/`** — Drop large Confluence HTML Export `.zip` archives or `.7z` backup files here via SMB/SFTP/SSH so the backend can stream them directly without browser/proxy upload limits.
- **`/data/backup/`** — Full-wiki `.7z` backup archives created manually or on your configured schedule.

## Backup & Restore

### Built-in `.7z` Backups (Recommended)

Open **Wiki Settings → Backup & restore** to run a manual backup or enable the built-in scheduler (**Daily**, **Weekly**, or **Monthly**, defaulting to `03:10` in your container `TZ` with **keep last 7 files** and **skip if unchanged**). Each `.7z` archive in `/data/backup/` contains a PostgreSQL-version-independent database snapshot plus all files from `/data/uploads/` and is verified with `7zz t` before finalizing.

To restore:
- **On an existing wiki:** Open **Wiki Settings → Backup & restore**, pick a `.7z` from `/data/backup/`, `/data/import/`, or upload one, and choose **Merge** (keeps existing content, appends `(restored)` only on conflicts) or **Overwrite** (full replacement).
- **On a fresh empty wiki:** Place your `.7z` archive in `/data/backup/` or `/data/import/` and click **Restore from a backup** right on the First-Run Setup screen.

### Manual PostgreSQL + File Backup

If you prefer external backups alongside your other containers, all wiki state lives in just two places:

1. **PostgreSQL database** (pages, spaces, revisions, users, bookmarks, scratchpads):
   ```sh
   docker exec postgres pg_dump -U wiki -Fc wiki > wiki-$(date +%F).dump
   ```
2. **Uploads folder** (`/data/uploads/` on plain disk — images, attachments, pinned images):
   Back up `./data/wiki/uploads` with your regular file backup tool (`rsync`, `restic`, `7z`, etc.).
