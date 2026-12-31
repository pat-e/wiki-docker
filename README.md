# wiki-docker

**wiki-docker** is a fast, lightweight, self-hosted personal and team wiki packaged in a single multi-arch Alpine Docker container (~48 MB image, ~13 MiB RAM at idle). It is built with **Go**, **PostgreSQL**, plain **filesystem attachment storage**, and a **TipTap** WYSIWYG editor — no paywalls, no Redis, no Node.js runtime, and no vendor lock-in.

## What it does

- **Confluence-style navigation** — Clean Dashboard sidebar (`My work` + `Spaces`) on Home that switches into a full-height nested **Page Tree** once you enter a space, with alphabetical (default) or drag-and-drop manual ordering, resizable sidebar, and breadcrumbs.
- **Rich WYSIWYG editor** — Inline `/` and `{` command menus (`{children}`, `{code}`, `{info}`, `{tip}`, `{warning}`, `{danger}`, tables), auto-updating Subpages blocks, syntax-highlighted code blocks with 1-click Copy, clean HTML paste, and clipboard/drag-and-drop images with inline resizing.
- **Live collaborative editing** — Multiple accounts can edit the same page simultaneously with colored named cursors and title sync (powered by Yjs over Go WebSockets, with automatic fallback if WebSockets are blocked).
- **Per-page visibility & home-friendly auth** — Mark pages **Public** (anonymous read-only when guest mode is enabled), **Members**, or **Private** (with per-account view/edit grants). Supports simple home/LAN passwords by default, with configurable minimum length and special-character rules in Wiki Settings.
- **Version history, Recycle Bin & Search** — Automatic revision snapshots with 1-click restore, configurable Recycle Bin (**Keep forever**, **30**, **60**, or **90 days**), and instant `Ctrl+K` PostgreSQL full-text & fuzzy search.
- **Personal Home dashboard, Confluence import & `.7z` backups** — **Recently visited**, **Recently worked on**, and **Saved for later** bookmarks with live filtering, plus a configurable right-panel widget (**Edit activity** heatmap, **Quick scratchpad**, **Pinned image**, or **Blank**). Import full **Confluence HTML Space Exports** (including large multi-GB archives via `/data/import/`), schedule automated **`.7z` full-wiki backups** with smart skip-if-unchanged & retention rotation, and restore in **Merge** or **Overwrite** mode — or export cleanly to Markdown/HTML/ZIP anytime.

## Quick start

Prebuilt `linux/amd64` and `linux/arm64` images are published to GitHub Container Registry (`ghcr.io/pat-e/wiki-docker:latest`), so it runs out of the box on Linux servers, x86 NAS systems (UGREEN, Synology, Unraid), and ARM boards.

1. Download [docker-compose.example.yml](docker-compose.example.yml) as `docker-compose.yml` and change `change-me-please` to a strong database password.
2. Start the stack:
   ```sh
   docker compose up -d
   ```
3. Open **http://\<your-server-ip\>:3006** and complete the one-time admin setup.

*(Already running PostgreSQL? See [Configuration & deployment](docs/configuration.md#using-an-existing-postgresql-server) to run only the `wiki` container. Behind Nginx Proxy Manager or another reverse proxy? Enable **Websockets Support** so live collaborative editing works.)*

## Documentation

- **[Features & usage](docs/features.md)** — Sidebar modes, editor `/` & `{` commands, live collaborative editing, visibility & password rules, Recycle Bin, Home widgets, exports, and keyboard shortcuts
- **[Configuration & deployment](docs/configuration.md)** — Environment variables, existing PostgreSQL setup, reverse proxy & WebSocket config, NAS `PUID`/`PGID` permissions, and backup/restore
- **[Development & architecture](docs/development.md)** — `src/` repository layout, running locally, building the Docker image, and running tests
- **[Design ideas & backlog](docs/design_ideas.md)** — Living scratchpad of UX and feature ideas

## License

MIT — free and open-source. See [LICENSE](LICENSE).
