# Changelog

## 1.0.0 — 2026-12-02

First stable release.

### Repositories and hosts

- GitHub, GitLab and Codeberg support out of the box.
- Self-hosted hosts through the **Hosts** page or
  `REPOHERDER_ALLOWED_HOSTS`.
- Nested GitLab groups, a per-repository host folder, flat layout, categories
  and custom-directory subfolders.
- Per-host tokens, scoped to the matching host only.
- Private and loopback address blocking, with an explicit
  `REPOHERDER_ALLOW_PRIVATE_HOSTS` opt-in.

### Dashboard

- Branded dashboard with live stat cards, herd health and recently updated
  repositories.
- Comfortable and compact layouts.
- Search, sorting, download, pause/resume, sync now, sync all and optional
  checkout deletion.
- Light and dark theme toggle, with the system preference as the default.
- Bottom-left toasts and in-place sync/pause actions that keep the scroll
  position.
- Responsive sidebar with a mobile menu.

### Operations

- Argon2id admin password, in-memory sessions, session rotation and CSRF
  protection.
- Docker Compose packaging with a non-root container, read-only root filesystem
  and dropped capabilities.
- Five predeclared host-folder slots, custom clone roots and a documented path
  for adding more.
- Manrope and OpenMono served locally; new dog brand assets.
- Full documentation set: design, security, development, notes, TODO, release
  notes and a dashboard screenshot.
- Licensed under GPL-3.0-only.
