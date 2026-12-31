# Design Ideas & Future Backlog

A living scratchpad for UX, layout, and feature ideas collected while using **wiki-docker** day to day.

---

## Future Ideas (Not Built Yet)

- **Authelia / OIDC Single Sign-On (optional, for public-facing setups):**
  - Delegate public authentication, TOTP, WebAuthn/Passkeys, and brute-force protection to a battle-tested, externally audited identity provider (**Authelia** via standard OpenID Connect, which also works with Authentik, Pocket ID, Keycloak, etc.) instead of rolling custom 2FA/public auth logic in-app.
  - Keep **anonymous Public page reading** working seamlessly without hitting a reverse-proxy forward-auth wall — users click a single **"Sign in with Authelia / SSO"** button (configured under **Wiki Settings → Security**), while keeping built-in local user management intact (with an optional toggle to hide local password login for public deployments).
  - Account provisioning / mapping (e.g. matching existing users or auto-creating accounts from OIDC claims `preferred_username` / `name` / `email` / `groups`, whether backed by Authelia's file backend or LLDAP) to be finalized when we implement it.

> **Parked / Out-of-scope note:** A built-in RSS reader was brainstormed earlier, but intentionally parked as a separate future Docker project so `wiki-docker` stays lean and focused on knowledge & notes.

---

## Implemented from Earlier Notes

- **Home two-column layout & Confluence-style sidebar split:**
  - Dashboard sidebar mode (`My work` + `Spaces`) on Home, switching to full-height Space Page Tree inside any space
  - Wide right-anchored widget rail (720 px on 1440p) with no duplicate Spaces card
- **"My Work" views & live filter:** `Recently visited`, `Recently worked on`, `Saved for later` bookmarks with inline `Filter` and aligned `Page` / `Space` / timestamp column headers
- **Configurable Home right-panel widget** (Account preference + quick switcher):
  - **Blank** (minimalist Home view)
  - **Edit activity heatmap** (GitHub-style 52-week contribution calendar from `page_revisions`)
  - **Personal quick scratchpad** (Postgres-synced auto-saving notepad with 1-click *"Save as wiki page"*)
  - **Pinned image** (filesystem-backed image card under `/data/uploads/` with caption & fullscreen lightbox)
