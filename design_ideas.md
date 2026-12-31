# Design Ideas & Future Backlog

A living scratchpad for UX, layout, and feature ideas collected while using **wiki-docker** day to day.

---

## Future Ideas (Not Built Yet)

*(Empty for now — ready for the next batch of ideas from real-world daily use!)*

> **Parked / Out-of-scope note:** A built-in RSS reader was brainstormed earlier, but intentionally parked as a separate future Docker project so `wiki-docker` stays lean and focused on knowledge & notes.

---

## Implemented from Earlier Notes

- **Home two-column layout** (`ActivityFeed` + modular right rail `SpacesPanel`)
- **"My Work" tabs** (`Recently visited`, `Recently worked on`, `Saved for later` bookmarks)
- **Live inline `Filter` input** on Home lists
- **Configurable Home right-panel widget** (Account preference + quick switcher):
  - **Blank** (minimalist right rail)
  - **Edit activity heatmap** (GitHub-style 52-week contribution calendar from `page_revisions`)
  - **Personal quick scratchpad** (Postgres-synced auto-saving notepad with 1-click *"Save as wiki page"*)
  - **Pinned image** (filesystem-backed image card under `/data/uploads/` with caption & fullscreen lightbox)
