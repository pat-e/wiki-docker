# Design Ideas & Future Backlog

A living scratchpad for UX, layout, and feature ideas collected while using **wiki-docker** day to day.

---

## Future Ideas (Not Built Yet)

### Configurable Right-Panel Widget on Home (User Preference)
Let each user pick what appears in the Home page's right-hand panel (alongside or below Spaces), stored per user/browser:

1. **Blank / Minimal** — Keep the right side clean with nothing extra (or just Spaces).
2. **GitHub-style edit activity heatmap** — Compact 12-month calendar grid powered directly by `page_revisions` (`GROUP BY date_trunc('day', created_at)` — zero extra tables, negligible DB cost) with optional year switcher and recent-month summary.
3. **Personal Quick Scratchpad** — A small auto-saving note pad right on Home for jotting down quick commands, IPs, or snippets before deciding whether they belong in a wiki page (optionally with a 1-click **"Save as wiki page"** button).
4. **Pinned image / dashboard visual** — Display a chosen uploaded image (e.g., network diagram, cheat sheet, rack map) right on Home.

> **Scope note on RSS:** A built-in RSS reader was brainstormed too, but is intentionally parked — outbound feed polling, XML/Atom parsing, and SSRF protection add real complexity to a 13 MB wiki binary when dedicated RSS readers (like TT-RSS) already do it better.

---

## Implemented from Earlier Notes

- Home two-column layout (`ActivityFeed` + modular right rail `SpacesPanel`)
- "My Work" tabs (`Recently visited`, `Recently worked on`, `Saved for later` bookmarks)
- Live inline `Filter` input on Home lists
