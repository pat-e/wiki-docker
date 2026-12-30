# wiki-docker

Lightweight, self-hosted personal wiki in Docker — built with Go, PostgreSQL, local filesystem attachment storage, and a TipTap WYSIWYG editor.

## Planned Core Features

- **Spaces & nested page trees** with sidebar navigation and breadcrumbs
- **Recent activity / recently visited** home view
- **Auto-updating subpage index** (`/children` and `{children}` block)
- **WYSIWYG editor (TipTap)** with quick inline slash/`{` commands and clean HTML paste
- **Code blocks** with syntax highlighting and 1-click copy
- **Filesystem-backed attachments** (`/data/uploads/`) with drag-and-drop / clipboard image paste & inline resize
- **PostgreSQL full-text search** (`tsvector` + `pg_trgm`)
- **Single lightweight Alpine Docker container** (Go binary with embedded frontend, zero paywalls, zero external cache/broker required)

## Status

Initial repository setup. Implementation starting soon.
