# Features & Usage

## Spaces, Sidebar & Navigation

- **Context-aware sidebar:**
  - On **Home** (and Recycle bin), the left sidebar shows **My work** (`Recently visited`, `Recently worked on`, `Saved for later`) and **Spaces** (all accessible spaces plus `+` to create a new space).
  - Inside a **Space**, the sidebar switches to the active space header (with quick space switcher & settings) and dedicates the full sidebar height to the nested **Page Tree**. The Space overview itself lists clean top-level pages only.
- **Resizable sidebar:** Drag the right edge of the sidebar to resize (`200px`–`520px`), or double-click the handle to reset to `280px`.
- **Sorting & nesting:** Spaces sort pages **Alphabetically (A–Z)** by default, or switch to **Manual** mode to drag-and-drop pages to reorder siblings or nest subpages.
- **Active-branch tree expansion:** Entering a Space overview starts cleanly collapsed; opening a page expands only the active branch (default **1 level** underneath, or **Expand all** in **Your account**) and collapses unrelated branches automatically.
- **Desktop-first layout:** Full-width, left-aligned pages by default, with a per-browser **Page width** toggle (**Full width** / **Compact centered**) and **Light / Dark / System** theme switcher.

## Home Dashboard & Configurable Widgets

- **My work views:** Switch between **Recently visited**, **Recently worked on**, and **Saved for later** (bookmarks) from the left sidebar, with an instant inline **Filter** box and aligned `Page`, `Space`, and timestamp columns.
- **Configurable right-panel widget** (switchable from the Home widget icon or **Your account**):
  - **Edit activity** — GitHub-style 52-week contribution heatmap built from `page_revisions` (All vs. Mine, Last 12 months or by year, click any day to inspect edited pages).
  - **Quick scratchpad** — Personal PostgreSQL-backed auto-saving notepad with a 1-click **Save as wiki page** action.
  - **Pinned image** — Personal image card stored on disk under `/data/uploads/` with optional caption and click-to-zoom lightbox.
  - **Blank** — Minimalist distraction-free Home view.

## WYSIWYG Editor & Commands

Built on **TipTap**, designed for fast daily note-taking without raw Markdown friction:

- Type **`/`** or **`{`** anywhere in the editor to open the inline command menu:
  - `{children}` / `/children` — Auto-updating **Subpages** block that stays in sync whenever child pages are added, renamed, or moved.
  - `{code}` / `/code` — Syntax-highlighted code block with language selector and 1-click **Copy** button.
  - `{link}` / `/link` — Keyboard-navigable link & page picker (`↑`/`↓`/`Enter`) that inserts permanent `/p/<id>` links so renaming or moving pages never breaks links (dragging a page from the sidebar into the editor inserts a `/p/<id>` link too).
  - `{info}`, `{tip}`, `{warning}`, `{danger}` — Callout boxes.
  - Tables, headings, bullet/numbered/task lists, horizontal rules, images, and file attachments.
- **Clean Confluence paste:** Copy-pasting pages from Confluence (Server/DC view & edit mode, or Cloud) automatically converts Confluence code blocks and info/tip/note/warning callouts into native wiki blocks, strips line-number gutters, detects languages, and normalizes non-breaking spaces.
- **Attachments & in-page image viewer:** Paste screenshots or drag-and-drop files directly into the editor. Images include edge-drag resize handles and natural-size presets (`25%`, `50%`, `75%`, `100%` original 1:1, `150%`). Clicking any inline image, image attachment, or pinned Home image opens a full-screen dark overlay lightbox with `−` / `+` / `100%` / `Fit` controls, mouse-wheel zoom, drag-to-pan, gallery navigation (`←`/`→`), and direct download. Files are saved to `/data/uploads/` (never as binary blobs in PostgreSQL), and the Attachments footer hides automatically in View mode when a page has no files.

## Real-Time Collaborative Editing

Multiple accounts can edit the same page simultaneously and see each other's **live colored cursors, name badges, edits, and title changes** in real time:

- Powered by **Yjs CRDT** over a built-in Go WebSocket hub (no Redis, no Node.js).
- Unsaved shared drafts live in memory while at least one editor has the page open, and are saved to PostgreSQL (creating a version snapshot) whenever anyone clicks **Save**.
- Leaving with **Cancel** while others are still editing leaves their shared session intact. If WebSockets are blocked by a proxy, the editor automatically falls back to single-editor mode with conflict detection.

## Visibility, Guest Mode & Password Rules

Every page has explicit visibility controls in its header and editor:

| Visibility | Who can view / edit |
| --- | --- |
| **Public** | Readable by everyone — including anonymous guests (read-only) when guest access is enabled in Wiki Settings; editable by signed-in members. |
| **Members** | Visible and editable by all signed-in wiki accounts. |
| **Private** | Visible only to the page creator, admins, and explicitly selected accounts (with per-account **View** or **Edit** permission). |

- **Optional email:** Email is optional and purely informational (omitted from first-run setup).
- **Adjustable password policy:** Designed for home/LAN convenience by default (minimum length `1`, so simple passwords like `1234` work). Admins can raise the minimum length (up to 72 bytes) and toggle a special-character requirement in **Wiki Settings** if exposing the wiki publicly.
- **Configurable link behavior:** Admins can choose in **Wiki Settings** whether **internal page links** (default: **Same tab**) and **external links** (default: **New tab**) open in the same tab or a new tab (`Ctrl+click` / middle-click always opens a new tab).

## Version History, Recycle Bin & Exports

- **Version history:** Every save creates a numbered revision with full preview and 1-click restore.
- **Recycle bin:** Deleting a page (and its subpages) moves it to the **Recycle bin** and blocks attachment downloads while keeping files intact on disk. Admins can configure automatic cleanup in **Wiki Settings**: **Keep forever** (`0`), **30**, **60**, or **90 days**.
- **Search:** Instant `Ctrl+K` / `Cmd+K` full-text & fuzzy search powered by PostgreSQL `tsvector` + `pg_trgm`, respecting all page visibility rules.
- **Exports:** Export any page as **Markdown** or sanitized **HTML**, or download an entire **Space** (or the entire wiki) as a streaming **ZIP** archive with Markdown files and attachments.
- **Confluence HTML Export Importer (`Wiki Settings → Import`):** Import entire Confluence Server/DC HTML Space Export `.zip` files directly from the server's `/data/import/` folder (streaming low-RAM support for multi-GB spaces) or via browser upload. Preserves the nested page tree, converts code blocks (with language), callouts, and `{children}` macros into live Subpages blocks, copies all images and file attachments with original filenames to `/data/uploads/`, rewrites internal links to permanent `/p/<id>` links, and tracks SHA-256 checksums to warn if an archive was already imported (even after renaming).
- **Automated `.7z` Backup & Restore (`Wiki Settings → Backup & restore`):** Create manual or scheduled (**Daily**, **Weekly**, or **Monthly**, default off / `03:10`) full-wiki `.7z` backups into `/data/backup/` owned by `PUID:PGID`. Includes **keep last N backups** file-count retention (default `7`), **skip if unchanged** change detection, and full **Restore** in **Merge** mode (keeps existing content, appending `(restored)` only on colliding pages) or **Overwrite** mode — plus 1-click restore directly from the **First-Run Setup** screen on a brand-new server.

## Keyboard Shortcuts

| Shortcut / Trigger | Action |
| --- | --- |
| `Ctrl+K` / `Cmd+K` | Open quick search |
| `C` | Create a new page (or subpage under the current page) |
| `E` | Edit current page (when viewing) |
| `Ctrl+S` / `Cmd+S` | Save changes (when editing) |
| `/` or `{` | Open inline editor command menu |
| Paste / Drop file | Upload directly to `/data/uploads/` and insert into page |
