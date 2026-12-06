# Roadmap

Status: `todo` · `doing` · `done` · `blocked (needs maintainer)`.
Milestones run in order. 🔒 = contains security/auth decisions → stop and ask before implementing those parts.

| # | Milestone | Status |
|---|-----------|--------|
| M0 | Scaffolding | todo |
| M1 | Core dashboard | todo |
| M2 | Theming & card styles | todo |
| M3 | Optional authentication 🔒 | todo |
| M4 | Integration framework + weather & news | todo |
| M5 | Media: Jellyfin & *arr | todo |
| M6 | Home: Home Assistant & Frigate 🔒 | todo |
| M7 | Unraid & YouTube | todo |
| M8 | External plugins from GitHub URL 🔒 | todo |
| M9 | Release 1.0 | todo |

## M0 — Scaffolding
Go module, SvelteKit (static) embedded in the Go binary, `Makefile` (dev/test/lint/build), golangci-lint, eslint/prettier, Vitest + Playwright setup, GitHub Actions CI (test + lint + build on PRs), multi-arch Dockerfile, health endpoint, i18n skeleton (en/es). Fill the Commands section of `CLAUDE.md`.

## M1 — Core dashboard
Boards/pages, responsive grid layout (HA-dashboard-like), sections, edit mode with drag & drop, config persistence (decide storage in an ADR), import/export config. First card type: **shortcut/link card** (custom URL, icon, label, optional status ping).

## M2 — Theming & card styles
Several card variants (tile, compact, list, glance/stat), light/dark themes, theme editor in the control panel, custom CSS, themes loaded from a URL (🔒 part: remote CSS safety rules).

## M3 — Optional authentication 🔒
Auth on/off from the control panel, local users, sessions; optionally reverse-proxy header auth / OIDC. Design must be approved first.

## M4 — Integration framework + weather & news
Integration interface used by **all** built-in integrations (same contract external plugins will use in M8), per-integration settings form generated from a schema, server-side polling/caching, secret handling (🔒). First integrations: **AEMET forecast**, **news (RSS/Atom, multiple sources)**.

## M5 — Media
**Jellyfin** (latest, now playing, libraries), **\*arr** suite (Sonarr, Radarr, Lidarr, Prowlarr, Bazarr; queue, calendar, health).

## M6 — Home 🔒
**Home Assistant** (entities, toggles, sensors, HA-like cards), **Frigate** cameras (snapshots/live, events). Camera proxying is a security decision.

## M7 — Unraid & YouTube
**Unraid** (array, disks, docker containers, VMs), **YouTube** (subscriptions feed / recommended videos).

## M8 — External plugins from GitHub URL 🔒
Install cards/integrations from a GitHub repo URL (like Jellyfin plugin repositories): manifest format, versioning, sandboxing model, update flow.

## M9 — Release 1.0
User docs, contributor guide, plugin author guide, Docker image on GHCR, release automation, screenshots.
