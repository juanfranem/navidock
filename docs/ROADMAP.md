# Roadmap

Status: `todo` · `doing` · `done` · `blocked (needs maintainer) #<issue>`.
Milestones run in order of dependencies; a blocked milestone does not stop independent ones.
🔒 = contains security/auth decisions → open a `needs-maintainer` issue for those parts.
🏛 = big or high-impact → the `architect` agent designs it (and may split it into `MNa`, `MNb`…) before implementation.

| # | Milestone | Depends on | Status |
|---|-----------|------------|--------|
| M0 | Scaffolding | – | done |
| M1a | Core dashboard: config storage & API | M0 | done |
| M1b | Core dashboard: view, import & export | M1a | done |
| M1c | Core dashboard: edit mode & drag and drop | M1b | done |
| M1d | Core dashboard: link status indicator 🔒 | M1c | done |
| M1e | Remote icons setting & Content-Security-Policy | M1c | done |
| M2a | Theming: light/dark themes & theme editor | M1e | done |
| M2b | Theming: card variants & list sections | M2a | done |
| M2c | Theming: custom CSS 🔒 | M2a | done |
| M2d | Theming: themes from a URL 🔒 | M2a | done |
| M3a | Auth: access-control seam | M1a | done |
| M3b1 | Auth: login, sessions & first admin (server) 🔒 | M3a | done |
| M3b2 | Auth: login page, user menu & login settings (UI) 🔒 | M3b1 | done |
| M3c | Auth: manage users 🔒 | M3b2 | todo |
| M3d | Auth: reverse-proxy header auth 🔒 | M3b1 | done |
| M3e | Auth: OIDC login 🔒🏛 | M3b2 | todo |
| M4 | Integration framework + weather & news 🔒🏛 | M1c | todo |
| M5 | Media: Jellyfin & *arr | M4 | todo |
| M6 | Home: Home Assistant & Frigate 🔒 | M4 | todo |
| M7 | Unraid & YouTube | M4 | todo |
| M8 | External plugins from GitHub URL 🔒🏛 | M4 | todo |
| M9 | Release 1.0 | all | todo |

## M0 — Scaffolding
Go module, SvelteKit (static) embedded in the Go binary, `Makefile` (dev/test/lint/build/fmt), golangci-lint, eslint/prettier, Vitest + Playwright setup, health endpoint, i18n skeleton (en/es), multi-arch Dockerfile (non-root).
CI (GitHub Actions) on PRs and `main`: test + lint + build, `govulncheck`, `npm audit --audit-level=high`, least-privilege `GITHUB_TOKEN`, actions pinned. Dependabot for Go modules, npm and GitHub Actions.
Format hook: `scripts/format-hook.sh` that runs `gofmt`/`prettier` on the edited file; give the maintainer the `PostToolUse` snippet for `.claude/settings.json`.
Fill the Commands section of `CLAUDE.md`. After CI exists, ask the maintainer to require the CI check on `main`.

## M1 — Core dashboard 🏛
Boards/pages, responsive grid layout (HA-dashboard-like), sections, edit mode with drag & drop, config persistence, import/export config. First card type: **shortcut/link card** (custom URL, icon, label, optional status ping).
Designed and split (ADRs 0003–0006); each sub-milestone is shippable on its own:
- **M1a — Config storage & API** ([spec](specs/m1a-config-store-api.md)): JSON file in a data dir with atomic writes, schema v1, `GET`/`PUT /api/config` with ETag and CSRF protection.
- **M1b — View, import & export** ([spec](specs/m1b-dashboard-view.md)): boards, sections, link cards in a responsive grid; export/import from the UI.
- **M1c — Edit mode & drag and drop** ([spec](specs/m1c-edit-mode.md)): forms, draft/save/cancel, in-house pointer + keyboard drag & drop.
- **M1d — Link status indicator 🔒** ([spec](specs/m1d-link-status.md)): server-side reachability check, as decided in [ADR 0007](adr/0007-m1-security-decisions.md) (#8). Independent of M2–M4.
- **M1e — Remote icons setting & CSP**: as decided in [ADR 0008](adr/0008-remote-icons-and-csp.md) (#13): a "load icons from other sites" setting (default on) and a Content-Security-Policy header (moved forward from M2).

## M2 — Theming & card styles
Several card variants (tile, compact, list, glance/stat), light/dark themes, theme editor in the control panel, custom CSS, themes loaded from a URL (🔒 part: remote CSS safety rules; tightens the CSP added in M1e).
Designed and split (ADRs 0009–0010); the non-security parts come first and do not depend on the 🔒 answers:
- **M2a — Light/dark themes & theme editor** ([spec](specs/m2a-themes.md)): schema v4 `settings.theme` (mode + hex-only colour palettes per scheme, [ADR 0009](adr/0009-theme-model-and-tokens.md)), applied through CSS variables without CSP changes, theme dialog with live preview.
- **M2b — Card variants & list sections** ([spec](specs/m2b-card-variants.md)): schema v5 card `variant` (compact/tile) and section `layout` (grid/list), [ADR 0010](adr/0010-card-variants-and-section-layout.md). The glance/stat variant moves to M4 (it needs integration values).
- **M2c — Custom CSS 🔒** ([spec](specs/m2c-custom-css.md)): as decided in [ADR 0011](adr/0011-custom-css-and-theme-import.md) (#20): CSS stored in the config and served as a same-origin stylesheet, `?safe` mode, per-request `img-src` when remote icons are blocked.
- **M2d — Themes from a URL 🔒** ([spec](specs/m2d-remote-themes.md)): as decided in [ADR 0011](adr/0011-custom-css-and-theme-import.md) (#21): one-time server-side import of a theme JSON (colours and mode only) with the ADR 0007 outbound rules.

## M3 — Optional authentication 🔒🏛
Auth on/off from the control panel, local users, sessions; optionally reverse-proxy header auth / OIDC. Design must be approved first.
Designed and split: architecture in [ADR 0012](adr/0012-auth-architecture.md) (auth state in separate `auth.json`, off by default, per-route access classes, HTTP contract); the security choices were answered on #28 (1C 2A 3A 4A 5B 6B) and are recorded in [ADR 0013](adr/0013-m3-security-decisions.md):
- **M3a — Access-control seam** ([spec](specs/m3a-access-control-seam.md)): shared atomic file writer, every `/api/` route classified public/read/write behind one gate (always allows until M3b), `GET /api/auth/session` (`enabled:false`), UI handling of `401`. No behaviour change.
- **M3b1 — Login, sessions & first admin, server 🔒** ([spec](specs/m3b1-login-backend.md), Q1–Q4): `auth.json`, Argon2id hashing, login/logout, session cookie and throttling, login on/off with the first admin, change own password, `-reset-auth` recovery.
- **M3b2 — Login UI 🔒** ([spec](specs/m3b2-login-ui.md)): `/login` page, user menu (sign out, change password), "Users & login" dialog to turn login on/off and set guest view.
- **M3c — Manage users 🔒** (Q1, Q3): add/remove users and reset another user's password in the "Users & login" dialog.
- **M3d — Reverse-proxy header auth 🔒** ([spec](specs/m3d-proxy-header-auth.md), Q5 = B): trusted header + trusted proxies, env/flag only.
- **M3e — OIDC login 🔒🏛** (Q6 = B): `go-oidc` + `oauth2`; designed by the architect when it starts.

## M4 — Integration framework + weather & news 🔒🏛
Integration interface used by **all** built-in integrations (same contract external plugins will use in M8), per-integration settings form generated from a schema, server-side polling/caching, secret handling (🔒). First integrations: **AEMET forecast**, **news (RSS/Atom, multiple sources)**. Adds the **stat (glance) card variant** together with the integration value contract (moved from M2b, ADR 0010). Create the `new-integration` skill (recipe: contract, fixtures, settings schema, card) once the interface exists.

## M5 — Media
**Jellyfin** (latest, now playing, libraries), **\*arr** suite (Sonarr, Radarr, Lidarr, Prowlarr, Bazarr; queue, calendar, health).

## M6 — Home 🔒
**Home Assistant** (entities, toggles, sensors, HA-like cards), **Frigate** cameras (snapshots/live, events). Camera proxying is a security decision.

## M7 — Unraid & YouTube
**Unraid** (array, disks, docker containers, VMs), **YouTube** (subscriptions feed / recommended videos).

## M8 — External plugins from GitHub URL 🔒🏛
Install cards/integrations from a GitHub repo URL (like Jellyfin plugin repositories): manifest format, versioning, sandboxing model, update flow.

## M9 — Release 1.0
User docs, plugin author guide, Docker image on GHCR, release automation (changelog + versions from Conventional Commits), screenshots.
