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
| M2e | Theming: style options & ready-made themes | M2d | done |
| M3a | Auth: access-control seam | M1a | done |
| M3b1 | Auth: login, sessions & first admin (server) 🔒 | M3a | done |
| M3b2 | Auth: login page, user menu & login settings (UI) 🔒 | M3b1 | done |
| M3c | Auth: manage users 🔒 | M3b2 | done |
| M3d | Auth: reverse-proxy header auth 🔒 | M3b1 | done |
| M3e1 | Auth: OIDC login (server) 🔒 | M3c, M3d | done |
| M3e2 | Auth: OIDC login (UI) 🔒 | M3e1 | done |
| M4a | Integrations: contract, field schema & catalog (server) | M1c | done |
| M4b | Integrations: fetching, cache & values API (server) | M4a | done |
| M4c | Integrations: card forms, views & stat variant (UI) | M4b | done |
| M4d1 | Integrations: connections, contract & config (server) | M4c | done |
| M4d2 | Integrations: secrets store, API & injection (server) 🔒 | M4d1 | done |
| M4d3 | Integrations: Connections dialog (UI) 🔒 | M4d2 | done |
| M4e | Integrations: news (RSS/Atom) 🔒 | M4c | done |
| M4f | Integrations: AEMET forecast 🔒 | M4d3 | done |
| M5a | Media: Jellyfin connection & latest items | M4d3 | done |
| M5b | Media: Jellyfin now playing, `progress` view & live cards | M5a | done |
| M5c | Media: Jellyfin libraries & `counts` view | M5a | done |
| M5d | Media: *arr base & Sonarr (queue, calendar, health) | M5b | done |
| M5e | Media: Radarr & Lidarr | M5d | done |
| M5f | Media: Prowlarr & Bazarr | M5c, M5d | done |
| M6a | Home: Home Assistant entities (read-only) | M4d3 | done |
| M6b | Home: Home Assistant toggles & actions 🔒 | M6a | done |
| M6c | Home: Frigate connection & events 🔒 | M6a | done |
| M6d | Home: camera snapshots 🔒 | M6c | done |
| M6e | Home: live camera view 🔒 | M6d | done |
| M7a | YouTube: latest videos from channels (no key) | M4e | done |
| M7b | Unraid: connection, status view & array card 🔒 | M4d3 | done |
| M7c | Unraid: Docker containers & VMs (read-only) 🔒 | M7b | done |
| M7d | Unraid: start/stop containers & VMs 🔒🏛 | M6b, M7c | done |
| M7e | YouTube: thumbnails 🔒 | M7a | done |
| M7f | YouTube: import subscriptions from Google Takeout | M7a | done |
| M8a | Plugins: package format & versions (server) | M4c | done |
| M8b | Plugins: live catalog & cards of missing plugins | M8a | done |
| M8c | Plugins: runtime & loading installed plugins 🔒 | M8b | done |
| M8d | Plugins: install, update, rollback & remove from GitHub 🔒 | M8c | done |
| M8e | Plugins: Plugins dialog (UI) 🔒 | M8d | done |
| M8f | Plugins: connections & secrets 🔒 | M4d2, M8c | done |
| M9a | Release 1.0: user documentation | M8e | done |
| M9b | Release 1.0: screenshots | M9a | done |
| M9c | Release 1.0: plugin author guide | M8f, M9a | done |
| M9d | Release 1.0: versioning, release automation, GHCR image & binaries | M0 | done |
| M9e | Release 1.0: release checklist & 1.0.0 tag | M8f, M9a, M9b, M9c, M9d | done |
| M10a | Docs: card gallery with a screenshot of every card | M9b | done |
| M10b | Docs: card styles & views gallery for plugin authors | M10a | done |
| M10c | Docs: one page per integration | M10a | done |
| M10d | Docs: example dashboards to import | M10a | done |
| M11a | Widgets: clock/date & note cards | M4c | done |
| M11b | Widgets: bookmarks group card | M11a | done |
| M11c | Widgets: web search card 🔒 | M11a | done |
| M11d | Widgets: Open-Meteo forecast (no key) | M4f | done |
| M11e1 | Widgets: secret addresses (host mechanism for the calendar) 🔒 | M4e | done |
| M11e2 | Widgets: calendar from an iCal URL, single events 🔒 | M11e1 | done |
| M11e3 | Widgets: calendar, repeating events & time zones | M11e2 | done |
| M11e4 | Widgets: calendar, up to 5 calendars 🔒 | M11e2, M12c | done |
| M12a | Artwork: `posters` view & Jellyfin artwork 🔒 | M6d | done |
| M12b | Artwork: \*arr posters, wanted counts & disk space 🔒 | M12a | done |
| M12c | Media: one "upcoming" card across the \*arr apps 🏛 | M5e | done |
| M12d | Views: `chart` (sparkline) & `gauge` | M4c | done |
| M12e | Views: chart history kept by the host | M12d | done |
| M13a1 | Home Assistant: camera entities 🔒 | M6d | done |
| M13a2 | Home Assistant: sensor history, climate & covers (read-only) | M6d, M12d | done |
| M13b1 | Unraid: system, load & shares 🔒 | M7c, M12e | done |
| M13b2 | Unraid: UPS & notifications 🔒 | M13a1, M13b1 | done |
| M13c | AEMET: municipality search, hourly forecast & warnings | M4f | done |
| M13d1 | News thumbnails 🔒 | M7e | done |
| M13d2 | YouTube @handles & Frigate stats | M7e, M6c | done |
| M14a1 | Downloads: host sign-in with a session & qBittorrent 🔒 | M5d | done |
| M14a2 | Downloads: Basic sign-in, Transmission & SABnzbd 🔒 | M14a1 | done |
| M14b1 | Network: Pi-hole v6 🔒 | M12d, M14a1 | done |
| M14b2 | Network: AdGuard Home 🔒 | M12d, M14a2 | done |
| M14c1 | Media: Seerr (Jellyseerr/Overseerr) | M5e | done |
| M14c2 | Media: Tautulli | M12a | done |
| M14d | Media: Plex 🔒 | M12a, M13a1 | done |
| M14e1 | Server: Proxmox & Portainer 🔒 | M12e, M13b1 | done |
| M14e2 | Server: Uptime Kuma & Glances 🔒 | M12e, M14a2 | done |
| M14f | Server: Docker through a socket proxy 🔒 | M14e1 | done |
| M14g1 | Apps: Immich & Paperless-ngx | M12d | done |
| M14g2 | Apps: Nextcloud & Speedtest Tracker | M12d | done |
| M15 | Tooling: a model per skill and agent, by kind of work | – | done |
| M16a | Docs: integration catalog page (categories, card pictures, filter) | M10c | done |
| M16b | Docs: one header template for every integration page | M16a | done |
| M16c | Add-card picker grouped by category, with search (UI) | M16a | done |
| M17a | Actions: who may use them, per connection 🔒🏛 | M6b, M7d | done |
| M17b | Actions: pause/resume downloads 🔒 | M17a | done ([spec](specs/m17b-download-actions.md)) |
| M17c | Actions: pause DNS blocking for a while 🔒 | M17a | done ([spec](specs/m17c-dns-pause.md)) |
| M17d | Actions: approve/decline Seerr requests 🔒 | M17a | done ([spec](specs/m17d-seerr-actions.md)) |
| M17e | Actions: start/stop/restart Docker & Portainer containers 🔒 | M17a | done ([spec](specs/m17e-container-actions.md)) |
| M18a | Cards across services: one downloads card 🏛 | M12c | done |
| M18b | Cards across services: one DNS card (Pi-hole + AdGuard) | M18a | done |
| M18c | Cards across services: one calendar (iCal + \*arr + Home Assistant) | M18a | done ([spec](specs/m18c-merged-calendar.md)) |
| M18d | Cards across services: one "now playing" (Jellyfin + Plex + Emby) | M18a, M19a1 | done ([spec](specs/m18d-merged-now-playing.md)) |
| M19a1 | New integrations: Emby | M14d | done ([spec](specs/m19a1-emby.md)) |
| M19a2 | New integrations: Navidrome | M14d | done ([spec](specs/m19a2-navidrome.md)) |
| M19a3 | New integrations: Audiobookshelf | M14d | done ([spec](specs/m19a3-audiobookshelf.md)) |
| M19b | New integrations: NZBGet & Deluge 🔒 | M14a2 | done (NZBGet; Deluge, #180 = A, [ADR 0082](adr/0082-session-json-rpc-password-list.md)) |
| M19c | New integrations: Jackett & Tdarr | M5f | done ([spec](specs/m19c-jackett-tdarr.md)) |
| M19d1 | New integrations: NUT (PeaNUT) and TrueNAS 🔒 | M14e1 | done (decided #187) ([spec](specs/m19d1-truenas-nut.md)) |
| M19d2 | New integrations: Synology DSM and OpenMediaVault 🔒 | M19d1 | done ([ADR 0081](adr/0081-session-constants-extra-expired-body.md), [spec](specs/m19d2-synology-openmediavault.md)) |
| M19e1 | New integrations: Beszel, Gatus, Healthchecks | M14e2 | done (Gatus, Healthchecks, Beszel; Beszel sign-in: [ADR 0083](adr/0083-session-authorization-header.md), #183 answered A; [spec](specs/m19e1-beszel-gatus-healthchecks.md)) |
| M19e2 | New integrations: Scrutiny, What's Up Docker | M14e2 | done ([spec](specs/m19e2-scrutiny-wud.md)) |
| M19f1 | New integrations: Technitium DNS (+ merged DNS card) | M18b | done ([spec](specs/m19f1-technitium.md)) |
| M19f2 | New integrations: UniFi Network (API key) | M14e1 | done ([spec](specs/m19f2-unifi.md)) |
| M19f3 | New integrations: OPNsense (pfSense on hold) 🔒 | M14b2 | blocked (needs maintainer) #190 ([spec](specs/m19f3-opnsense.md)) |
| M19f4 | New integrations: Traefik 🔒 | M14b2 | blocked (needs maintainer) #190 ([spec](specs/m19f4-traefik.md)) |
| M19g | New integrations: ntfy & Gotify notifications | M4d3 | done |
| M20a | Widgets: releases of GitHub repos | M11a | done |
| M20b | Widgets: air quality & UV (Open-Meteo) | M11d | done |
| M20c | Widgets: countdown & world clocks | M11a | done |
| M20d | Widgets: embedded page (iframe) 🔒 | M1e | done ([spec](specs/m20d-iframe.md)) |
| M20e | Widgets: releases of container images | M20a | done ([spec](specs/m20e-image-releases.md)) |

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
- **M2e — Style options & ready-made themes** ([spec](specs/m2e-theme-styles.md)): schema v10 `settings.theme.style` (corners, cards, buttons, density, font, background as fixed words, [ADR 0057](adr/0057-theme-style-options.md)), theme file version 2, a Style block in the theme dialog, and ten themes in `themes/` with a screenshot each.

## M3 — Optional authentication 🔒🏛
Auth on/off from the control panel, local users, sessions; optionally reverse-proxy header auth / OIDC. Design must be approved first.
Designed and split: architecture in [ADR 0012](adr/0012-auth-architecture.md) (auth state in separate `auth.json`, off by default, per-route access classes, HTTP contract); the security choices were answered on #28 (1C 2A 3A 4A 5B 6B) and are recorded in [ADR 0013](adr/0013-m3-security-decisions.md):
- **M3a — Access-control seam** ([spec](specs/m3a-access-control-seam.md)): shared atomic file writer, every `/api/` route classified public/read/write behind one gate (always allows until M3b), `GET /api/auth/session` (`enabled:false`), UI handling of `401`. No behaviour change.
- **M3b1 — Login, sessions & first admin, server 🔒** ([spec](specs/m3b1-login-backend.md), Q1–Q4): `auth.json`, Argon2id hashing, login/logout, session cookie and throttling, login on/off with the first admin, change own password, `-reset-auth` recovery.
- **M3b2 — Login UI 🔒** ([spec](specs/m3b2-login-ui.md)): `/login` page, user menu (sign out, change password), "Users & login" dialog to turn login on/off and set guest view.
- **M3c — Manage users 🔒** ([spec](specs/m3c-manage-users.md), Q1, Q3): add/remove users and reset another user's password in the "Users & login" dialog.
- **M3d — Reverse-proxy header auth 🔒** ([spec](specs/m3d-proxy-header-auth.md), Q5 = B): trusted header + trusted proxies, env/flag only.
- **M3e — OIDC login 🔒🏛** (Q6 = B): `go-oidc` + `oauth2`. Designed in [ADR 0020](adr/0020-oidc-login.md) (accepted, #42 answered `A C A A A A A A`): server-side code flow with PKCE + state + nonce, lazy discovery, local accounts linked to an OIDC identity (`iss`+`sub`), ordinary sessions. Built; waiting for the reviewer passes on the PR:
  - **M3e1 — Server 🔒** ([spec](specs/m3e-oidc-login.md)): `NAVIDOCK_OIDC_*` settings, `/api/auth/oidc/login`, `/callback`, `/link`, `sso` in the session endpoint, links in `auth.json`, mock provider `internal/auth/oidctest` on `httptest` with fixtures.
  - **M3e2 — UI 🔒** ([spec](specs/m3e2-oidc-login-ui.md)): "Sign in with …" on `/login`, SSO error messages, link/unlink in the user menu.

## M4 — Integration framework + weather & news 🔒🏛
Integration interface used by **all** built-in integrations (same contract external plugins will use in M8), per-integration settings form generated from a schema, server-side polling/caching, secret handling (🔒). First integrations: **AEMET forecast**, **news (RSS/Atom, multiple sources)**. Adds the **stat (glance) card variant** together with the integration value contract (moved from M2b, ADR 0010). Create the `new-integration` skill (recipe: contract, fixtures, settings schema, card) once the interface exists.
Designed and split: contract in [ADR 0014](adr/0014-integration-contract.md), field schema and generated forms in [ADR 0015](adr/0015-integration-settings-schema.md), on-demand fetching with a TTL cache in [ADR 0016](adr/0016-integration-polling-and-cache.md), value contract, views and the `stat` variant in [ADR 0017](adr/0017-integration-values-and-stat-variant.md), network rules and route classes in [ADR 0018](adr/0018-integration-network-and-access.md). Security questions Q1–Q6 are answered in [ADR 0019](adr/0019-m4-security-decisions.md) (#35: `1A 2A 3B 4A(a) 5A 6A`); connections and host-injected secrets are designed in [ADR 0023](adr/0023-integration-connections-and-secrets.md) and the [M4d design](specs/m4d-connections.md):
- **M4a — Contract, field schema & catalog (server)** ([spec](specs/m4a-integration-contract.md)): `internal/integration` (contract v1, manifest, registry, field-schema validation with shared Go/TS test cases), schema v7 (integration card types validated by their fields, `stat` variant), `GET /api/integrations`, `forbidigo` rule. No built-in integration yet; no behaviour change.
- **M4b — Fetching, cache & values API (server)** ([spec](specs/m4b-integration-fetching.md)): value validation for the `list`/`forecast`/`stat` shapes, `Fetcher` (TTL cache keyed by type + options, stale-while-revalidate, last good value kept on errors with back-off, single-flight, 4 concurrent fetches, 20 s deadline, 64 KiB value cap, `Retain` on config change), host-built outbound client and `ReadBody`, `GET /api/values?cards=` (read class). Tested with a fake integration against `httptest`.
- **M4c — Card forms, views & stat variant (UI)** ([spec](specs/m4c-integration-ui.md)): catalog client, "add card" type picker (link + catalog card types), generic `SchemaForm` (6 field types, TS validator on the shared cases, manifest i18n lookup with `en` fallback), `IntegrationCard` with `list`/`forecast`/`stat` renderers, 14 inline-SVG condition icons, loading/stale/error states, values polling with `startPolling`. Playwright with intercepted `/api/integrations` and `/api/values`. JS size reported.
- **M4d1 — Connections: contract & config (server)** ([spec](specs/m4d1-connections-config.md), Q3, Q6): additive `Manifest.Connection` spec and `connection` field type, schema v9 top-level `connections` (id, integration, name, `insecureTls`, non-secret options) referenced by a card's `connection` field, `Card.Connection` passed to `Fetch`, cache key with the connection, per-fetch client (`insecureTls` from the connection, no local after public), plugin loader refuses connections until M8f. No secrets, no visible change.
- **M4d2 — Secrets: store, API & injection (server) 🔒** ([spec](specs/m4d2-secrets.md), Q1, Q2, Q4): `<data>/secrets.json` (0600), write-only `GET/PUT/DELETE /api/connections/{id}/secret`, `POST /api/connections/{id}/test`, host-side injection (header or query) only to the bound (integration, origin), `missing_secret`, secret revision in the cache key, pruning after config writes, no-leak tests.
- **M4d3 — Connections dialog (UI) 🔒** ([spec](specs/m4d3-connections-ui.md), Q2, Q4.1, Q6): lazy "Connections" dialog with secret field (Saved · Replace · Remove), Test, http/TLS warnings, `connection` field in card forms, secrets saved right after the document, `missing_secret` state.
- **M4e — News (RSS/Atom) 🔒** ([spec](specs/m4e-news.md), Q3, Q5): `news.feed` card (`sources`: 1–10 feed URLs, `limit` 1–50, default 10), RSS 2.0 and Atom 1.0 parsed with `encoding/xml` (UTF-8 and ISO-8859-1/Windows-1252 only), items merged and sorted by date, HTML reduced to text, `list` view + `stat` (items in the last 24 h); per-source errors do not hide other sources. Fixtures handcrafted from the [RSS 2.0 spec](https://www.rssboard.org/rss-specification) and [RFC 4287](https://www.rfc-editor.org/rfc/rfc4287). Creates the `new-integration` skill.
- **M4f — AEMET forecast 🔒** ([spec](specs/m4f-aemet.md), Q1, Q2, Q4 via M4d): `aemet.forecast` card (municipality INE code, 5 digits), connection with the API key host-injected in the `api_key` header (fixed origin `https://opendata.aemet.es`), two-step fetch (`datos` URL followed only on the same https host), `estado` 401/404/429 mapped to error codes (keys now expire every 3 months, so 401 shows "key invalid or expired"), latin-1/UTF-8 tolerant decoding, `estadoCielo` → condition mapping, `forecast` view + `stat` (today's max). Fixtures handcrafted from the [AEMET OpenData docs](https://opendata.aemet.es/dist/index.html) and the response's `metadatos` description. Updates the `new-integration` skill with the connection step.

## M5 — Media 🏛
**Jellyfin** (latest, now playing, libraries), **\*arr** suite (Sonarr, Radarr, Lidarr, Prowlarr, Bazarr; queue, calendar, health).
Designed and split: new views `progress` and `counts`, an optional `level` on `list` items and the stat label fallback in [ADR 0024](adr/0024-media-views.md); Jellyfin's `Authorization` header (additive `SecretSpec.suffix`), server-wide queries with the API key and user names hidden by default in [ADR 0025](adr/0025-jellyfin-integration.md); a 30 s TTL floor and faster polling for live cards in [ADR 0026](adr/0026-live-cards-short-ttl.md); one integration per \*arr app on a shared `internal/integration/arr` helper in [ADR 0027](adr/0027-arr-integrations.md). All connections are user-URL connections with a host-injected key, settled by [ADR 0019](adr/0019-m4-security-decisions.md) (Q1 A, Q2 A, Q3 B, Q4 A + 4.1 a, Q6 A). Each sub-milestone is shippable on its own:
- **M5a — Jellyfin connection & latest items** ([spec](specs/m5a-jellyfin-latest.md)): `SecretSpec.suffix`, `jellyfin` connection (URL + API key as `Authorization: MediaBrowser Token="…"`, TLS skip opt-in, test via `/System/Info`), `jellyfin.latest` card (`list` view: newest movies/episodes/albums from `/Items` sorted by date added, `kind` and `limit` options, links into Jellyfin's web client). No new view.
- **M5b — Jellyfin now playing, `progress` view & live cards** ([spec](specs/m5b-jellyfin-now-playing.md)): `progress` view (Go check, TS reader, shared cases, renderer, plugin shape), stat label fallback, `MinTTL` 30 s and poll interval from the board's smallest TTL (ADR 0026), `jellyfin.now-playing` (`/Sessions?activeWithinSeconds=960`, progress = position / runtime, paused state, `eta`, `showUsers` option default off, `stat` = active streams, TTL 30 s).
- **M5c — Jellyfin libraries & `counts` view** ([spec](specs/m5c-jellyfin-libraries.md)): `counts` view (label or manifest `labelKey`, `Intl.NumberFormat`, plugin shape), `jellyfin.libraries` (`/Library/MediaFolders` + one item count per library, bounded concurrency 2, label = the user's library name).
- **M5d — \*arr base & Sonarr** ([spec](specs/m5d-arr-sonarr.md)): `internal/integration/arr` helper (connection spec with `X-Api-Key`, status test, health, paged queue → `progress`, calendar window), `level` on `list` items, `sonarr` cards `queue`, `calendar`, `health`. Fixtures from the Sonarr OpenAPI file.
- **M5e — Radarr & Lidarr** ([spec](specs/m5e-radarr-lidarr.md)): the same three cards on the helper (`/api/v3` movies, `/api/v1` artists/albums); Radarr calendar `release` option (any / cinemas / digital / physical, each movie once); links `/movie/<titleSlug>` and `/artist/<MusicBrainz id>`; Lidarr's failed states in the shared queue mapping.
- **M5f — Prowlarr & Bazarr** ([spec](specs/m5f-prowlarr-bazarr.md)): `prowlarr.health`, `prowlarr.indexers` (`counts`: enabled / failing = enabled indexers whose `indexerstatus.disabledTill` is in the future); `bazarr` on the `arr` request helper with its own parsing (`X-API-KEY`, `/api/system/status` test), `bazarr.health` (issues as warnings), `bazarr.wanted` (`counts` with `labelKey`s from `/api/badges`: episodes, movies, paused providers).
- **Artwork (posters, album covers):** answered in [#60](https://github.com/juanfranem/navidock/issues/60), M5-Q1 = A: no images for now; revisit together with the M6 image route (M6-Q5 = A).

## M6 — Home 🔒🏛
**Home Assistant** (entities, toggles, sensors, HA-like cards), **Frigate** cameras (snapshots/live, events). Camera proxying is a security decision.
Designed and split: HA is read over REST with one `GET /api/states/<id>` per entity through the M4d connection and host-injected bearer token ([ADR 0030](adr/0030-home-assistant-access.md)); a new host view `entities` with closed state/icon vocabularies ([ADR 0031](adr/0031-entities-view.md)); built-in LAN integrations may use TTLs down to 10 s and the UI polls values at the shortest shown TTL (10–60 s), plugins keep the 5 min floor ([ADR 0032](adr/0032-short-ttl-for-built-in-integrations.md)). Security questions Q1–Q8 (token power, actions and who may trigger them, Frigate auth, camera image proxying and limits, guests, live view) are in [ADR 0033](adr/0033-m6-security-decisions.md), *proposed* until the maintainer answers; M6a does not wait for them:
- **M6a — Home Assistant entities, read-only** ([spec](specs/m6a-home-assistant-entities.md)): `homeassistant` connection (URL, token as `Authorization: Bearer`, TLS opt-in, Test via `GET /api/`), `homeassistant.entities` card (1–20 entity ids, TTL 15 s), `entities` view (Go + TS validation, 14 icons, translated state words, locale number formatting), domain/device-class mapping, 10 s built-in TTL floor and TTL-aware polling.
- **M6b — Home Assistant toggles & actions 🔒** ([spec](specs/m6b-home-assistant-actions.md); Q2 = B, Q3 = A; needs M6a): the shared card action contract of [ADR 0043](adr/0043-card-actions.md) (`POST /api/cards/{cardId}/action` with `{target, action}` from a host vocabulary, `integration.Actor` for built-ins only, per-integration policy, ≤ 1 action/s per card, audit log, cache refresh after success, `actions` in `/api/values` per caller) and the `homeassistant` actor: saved entities only, `toggle`/`turn_on`/`turn_off` for switch/light/input_boolean/fan, `activate` scene, `run` script, `press` button; switch and buttons on `entities` rows.
- **M6c — Frigate connection & events 🔒** ([spec](specs/m6c-frigate-events.md), [ADR 0045](adr/0045-frigate-events.md); Q4 = B, Q7 = B): `frigate` connection (URL, optional bearer token: new `SecretSpec.Optional`), `frigate.events` card (camera/label filters, 1–20 events; `list` view: label translated through the new list `titleKey`, camera · zones, time; stat = events in the last 24 h from one `GET /api/events?after=…&limit=100`, "100+" at the cap); private integration: guests get `sign_in_required`; no images, no `sub_label`.
- **M6d — Camera snapshots 🔒** ([spec](specs/m6d-camera-snapshots.md), [ADR 0047](adr/0047-card-images.md); Q5 = A, Q6 = A, Q7 = B): `integration.Imager` (built-ins only), write-class same-origin route `GET /api/cards/{cardId}/image?target=…` (JPEG/PNG/WebP by magic bytes, ≤ 2 MiB, ≤ 2 upstream fetches at once, 5 s shared cache, no redirects, `no-store`, `nosniff`, cross-site refused); new `image` view and `card-image:` references on `list` items; `frigate.camera` card (snapshot every 10 s) and event thumbnails (`frigate` 1.1.0). HA camera entities deferred (can reuse the route).
- **M6e — Live camera view 🔒** ([spec](specs/m6e-live-camera.md), [ADR 0048](adr/0048-live-camera-view.md); Q8 = A): the `image` view's snapshot opens a modal dialog with the snapshot asked for again 2 s after each frame while open, visible and not paused (Pause/Resume, "Updated" time, failed state); `live=1` on the image route refetches once the cached frame's fetch started ≥ 2 s ago (≤ 1 upstream fetch per 2 s per camera, shared by all viewers; other limits unchanged); same 480 px snapshot; no stream.

## M7 — Unraid & YouTube
**Unraid** (array, disks, docker containers, VMs), **YouTube** (subscriptions feed / recommended videos).
Designed and split: YouTube through the public channel feeds with the news parser moved to a shared `feed` package ([ADR 0040](adr/0040-youtube-channel-feeds.md); recommendations have no official API), Unraid through its GraphQL API with an `x-api-key` connection ([ADR 0041](adr/0041-unraid-graphql-api.md)), and a new `status` view for rows with a state, usage and temperature ([ADR 0042](adr/0042-status-view.md)). Security questions Q1–Q4 (thumbnails, own subscriptions/OAuth, Unraid key scope, container/VM actions) are in the [M7a spec](specs/m7a-youtube-channels.md#open-security-decisions-m7); **M7a and M7f do not depend on them**:
- **M7a — YouTube: latest videos from channels** ([spec](specs/m7a-youtube-channels.md)): `internal/integration/feed` shared with news (no behaviour change), `youtube.videos` card (≤ 50 channel/playlist ids or URLs, `limit`, Shorts hidden by default), fixed origin `https://www.youtube.com`, ordered by `published`, `list` view + `stat` (videos in the last 24 h). No key, no images.
- **M7b — Unraid: connection, status view & array card 🔒** ([spec](specs/m7b-unraid-array.md)) (Q3 = A): `unraid` connection (`url`, `insecureTls`, API key in `x-api-key`, Test with `info.os.hostname`), the `status` view (Go/TS checkers on shared cases, `StatusView` renderer, 7 translated states), `unraid.array` card (array state and capacity as summary, parity/data/cache disks with state, usage and temperature; `stat` = used %). Fixtures shaped by the published GraphQL schema.
- **M7c — Unraid: Docker containers & VMs 🔒** ([spec](specs/m7c-unraid-docker-vms.md)) (Q3): `unraid.docker` (state, web UI link) and `unraid.vms` cards on the `status` view, `stat` = running/total, partial GraphQL errors (VMs disabled) handled.
- **M7d — Unraid: start/stop containers & VMs 🔒🏛** (Q4 = B; needs M6b and M7c): reuses the card action contract of [ADR 0043](adr/0043-card-actions.md) built in M6b; adds an `unraid` actor with policy `ActSignedIn` (only signed-in users while login is on; no actions with login off), targets taken from the ids in the last fetched value, `start`/`stop`/`restart` by last state, GraphQL mutations with the id as a variable; an optional `id` on `status` view items; row buttons with a confirmation dialog for stop/restart. ([spec](specs/m7d-unraid-actions.md)) Containers and VMs get start/stop only (no restart: `docker.restart` needs Unraid API 4.36+, `vm.reboot` can give up without restarting); Unraid actions may take 30 s.
- **M7e — YouTube: thumbnails 🔒** ([spec](specs/m7e-youtube-thumbnails.md)) (Q1 = B): an optional `image` on `list` items, only the exact form `https://i.ytimg.com/vi/<id>/mqdefault.jpg` (server-built from a validated id, re-checked by `CheckValue` and the UI reader), loaded by the browser only while "Load icons from other sites" is on; hidden in cards narrower than 16rem.
- **M7f — YouTube: import subscriptions from Google Takeout** ([spec](specs/m7f-youtube-takeout-import.md)): read `subscriptions.csv` in the browser (id column found by content, so localised exports work) and fill the channels field through a new `import` field hint; nothing uploaded but the ids. Up to 50 per card: the overflow is reported, splitting into several cards is left for later. Data API key or OAuth variants only if Q2 = B/C (new sub-milestone then).

## M8 — External plugins from GitHub URL 🔒🏛
Install cards/integrations from a GitHub repo URL (like Jellyfin plugin repositories): manifest format, versioning, sandboxing model, update flow.
Designed and split: architecture in [ADR 0021](adr/0021-external-plugins-architecture.md) (one GitHub repo = one plugin, versions = releases carrying a `navidock-plugin.json` asset, packages stored in `<data>/plugins/` outside the config, live catalog swap without restart, cards of missing plugins kept as inert "not installed" cards); the declarative runtime (request templates + JSON-Pointer mapping onto host views, no third-party code) is [ADR 0022](adr/0022-declarative-plugin-runtime.md), *proposed* until Q1 is answered. Security questions Q1–Q8 are in the [M8a spec](specs/m8a-plugin-package.md#open-questions-for-the-maintainer); M8a and M8b do not depend on them:
- **M8a — Package format & versions (server)** ([spec](specs/m8a-plugin-package.md)): `internal/plugin` parses and checks `navidock-plugin.json` (shared manifest checks, `en`-only labels allowed for plugins), GitHub source parsing, semver. No network, no install.
- **M8b — Live catalog & cards of missing plugins** ([spec](specs/m8b-plugin-catalog.md)): `integration.Catalog` swappable at run time, external `<id>.<name>` cards valid whether or not installed (schema bump), fetch-time option checks, cache key with the plugin version, `not_installed`/`plugin_error`/`invalid_options` states in the UI.
- **M8c — Runtime & loading 🔒** ([spec](specs/m8c-plugin-runtime.md), Q1, Q5, Q6): declarative runtime (if Q1 = A), destination guard, start-up loading with digest check, `-no-plugins`.
- **M8d — Install, update, rollback & remove from GitHub 🔒** ([spec](specs/m8d-plugin-install.md), Q3, Q4, Q7, Q8): releases client on `httptest` fixtures, preview → install of a pinned digest, update/rollback/remove with catalog swap, write-class routes.
- **M8e — Plugins dialog (UI) 🔒** ([spec](specs/m8e-plugins-dialog.md), Q2, Q3, Q4, Q7): lazy-loaded dialog with preview (hosts, digest), update/rollback/remove.
- **M8f — Plugin connections & secrets 🔒** ([spec](specs/m8f-plugin-connections.md), Q6 = B, [ADR 0023](adr/0023-integration-connections-and-secrets.md)): lift the M4d1 loader refusal; plugin manifests may declare a `connection` (only with `urlField`: a plugin-chosen fixed origin would be Q6 option C) and a `connection` card field; `{{connection.<key>}}` request placeholders; the destination guard also allows the connection's origin; secret injection is the M4d2 host mechanism; the install preview shows where the secret is sent; card values carrying the secret are refused; #75 = B + D's warning: a secret is also bound to the plugin's source repository (another repository with the same id gets `missing_secret`), and the install and update previews warn when a saved secret would be sent elsewhere than where it was typed.

## M9 — Release 1.0 🏛 — done
**Released:** [NaviDock 1.0.0](https://github.com/juanfranem/navidock/releases/tag/v1.0.0) (2026-12-08), image `ghcr.io/juanfranem/navidock:1.0.0` (`1.0`, `1`, `latest`). The pre-release [v1.0.0-rc.1](https://github.com/juanfranem/navidock/releases/tag/v1.0.0-rc.1) is kept as history.

User docs, plugin author guide, Docker image on GHCR, release automation (changelog + versions from Conventional Commits), screenshots.
Designed and split: docs are Markdown in `docs/` checked by offline Go tests (links, anchors, images, every built-in card, every flag and `NAVIDOCK_*` variable, every plugin manifest key and limit) in [ADR 0054](adr/0054-documentation-layout-and-checks.md); SemVer tags `vX.Y.Z`, the version embedded with `-ldflags` (`X.Y.Z` for releases, `dev-<sha>` otherwise so plugin `minHost` checks stay correct) and what SemVer covers in [ADR 0051](adr/0051-versioning.md); an in-house `cmd/release` (standard library) that computes the next version and writes `CHANGELOG.md` from Conventional Commits, a release PR, and a tag-triggered `release.yml` (no third-party release action, no new secret, no `edge` image) in [ADR 0052](adr/0052-release-automation.md); image `ghcr.io/juanfranem/navidock` for amd64/arm64/arm/v7 with tags `X.Y.Z`/`X.Y`/`X`/`latest`, BuildKit provenance + SBOM, `packages: write` only on the push job, plus six plain binaries and `SHA256SUMS` in [ADR 0053](adr/0053-ghcr-image-and-binaries.md). No open security decision; M9e needs one maintainer click (GHCR package public). Order: M9a → M9b → M9c (once M8f is merged; M9d first if M8f is still open) → M9d → M9e.
- **M9a — User documentation** ([spec](specs/m9a-user-docs.md)): short README; `docs/user/` (install, configuration reference, dashboards, integrations, login, plugins, troubleshooting) with the README's content moved; `internal/docscheck` link/anchor/image checker; tests that every built-in card type and every flag/variable is documented.
- **M9b — Screenshots** ([spec](specs/m9b-screenshots.md)): Playwright script with its own config against the real binary, all data from fixtures through intercepted APIs, every non-loopback request aborted, fixed clock/locale/viewport; `make screenshots` → `docs/images/`; CI smoke run; unreferenced or oversized images fail the docs check.
- **M9c — Plugin author guide** ([spec](specs/m9c-plugin-author-guide.md)): `docs/plugins/` guide, reference tables and example packages (incl. a connection with a secret, `{{connection.<key>}}`, binding), tests that the examples load and run against `httptest` and that every reference table and limit equals the code; `navidock -check-plugin <file>` for offline checks.
- **M9d — Versioning, release automation, GHCR image & binaries** ([spec](specs/m9d-release-automation.md)): `internal/release` + `cmd/release` (`next`, `changelog`, `notes`, `tags`, `check-tag`), `-version`, Makefile `VERSION`/`dist`/`release-prepare`/`release-tag`, `arm/v7` image, `release.yml` with per-job permissions and a dry-run dispatch, PR-title check, `actionlint`.
- **M9e — Release checklist & 1.0.0** ([spec](specs/m9e-release-1-0.md)): 1.0 polish (README, SECURITY.md, issue template), budget numbers, `v1.0.0-rc.1` pre-release and smoke test, GHCR package made public by the maintainer, `chore(release): 1.0.0` PR, `v1.0.0` tag.

## M10 — Documentation: cards with pictures
Today the integrations page is text only: no card has a screenshot. Screenshots come from the existing `make screenshots` script (canned data, ADR 0054), so they are regenerated, never hand-made.
- **M10a — Card gallery** ([spec](specs/m10a-card-gallery.md), done): a new user page listing every card type (link and all built-in integration cards) with a screenshot, what it is for and its options; the screenshot script shoots one image per card type; a docs test fails when a built-in card type has no screenshot.
- **M10b — Card styles & views gallery** ([spec](specs/m10b-styles-views-gallery.md), done): Compact, Tile, Glance and list sections side by side in the user guide; in the plugin guide, every host view a plugin can use with a screenshot and the JSON value that produces it.
- **M10c — One page per integration** ([spec](specs/m10c-integration-pages.md), done): split `docs/user/integrations.md` into a page per integration (screenshot, connection steps, key permissions, options table, refresh time, what guests see); old anchors keep working.
- **M10d — Example dashboards**: importable config files (media, home, server) with a screenshot each, checked by a test that they load with the current schema.

## M11 — Widgets: cards that need no service
The 12 security questions of M11–M14 were answered in [#110](https://github.com/juanfranem/navidock/issues/110) and are recorded in [ADR 0061](adr/0061-m11-m14-security-decisions.md).
Today the only card without an integration is the link card.
- **M11a — Clock/date & note** ([spec](specs/m11a-clock-note.md), [ADR 0058](adr/0058-host-widget-cards.md), done): a clock card (time zone, 12/24 h, date) and a plain-text note card; rendered in the browser, no fetch.
- **M11b — Bookmarks group** ([spec](specs/m11b-bookmarks.md), done): several links in one card.
- **M11c — Web search 🔒**: a search box that opens the chosen engine in the browser. Sends typed text to another site: which engines and whether custom URLs are allowed is a maintainer decision.
- **M11d — Open-Meteo forecast** ([spec](specs/m11d-open-meteo.md), done): forecast for any place without a key (fixed origin, `forecast` view + `stat`); AEMET stays for Spain.
- **M11e — Calendar from an iCal URL 🔒** ([spec](specs/m11e-ical-calendar.md), ADR 0063), split in four (M11e1 secret addresses, M11e2 the calendar with single events, M11e3 repeating events, M11e4 several calendars): upcoming events of 1–5 `.ics` addresses (`list` view), with the news outbound rules (M4-Q3, Q5); in-house parser of the needed subset.

## M12 — Artwork & new views 🏛
- **M12a — `posters` view & Jellyfin artwork 🔒**: a grid-of-covers view and covers on `jellyfin.latest` / `now-playing` through the M6d image route. Reopens M5-Q1 (#60): images of a public integration shown to guests need an answer.
- **M12b — \*arr posters, wanted & disk space 🔒**: posters on queue and calendar cards, a `wanted` counts card and a disk-space card on the shared `arr` helper.
- **M12c — Upcoming across the \*arr apps 🏛**: one card merging the Sonarr, Radarr and Lidarr calendars; the first card using several connections, so the contract change is designed first.
- **M12d — `chart` & `gauge` views** ([spec](specs/m12d-chart-gauge-views.md), [ADR 0059](adr/0059-chart-and-gauge-views.md), done): a small history line and a round meter (Go + TS checkers on shared cases, plugin shapes). Designed in ADR 0059 and split: M12d builds the two views, M12e the history the host keeps.
- **M12e — Chart history kept by the host** ([spec](specs/m12e-chart-history.md), done): for services that only give a current number, the host records a sample at each fetch (memory only, bounded, lost at restart; ADR 0059). Needed by M13b and M14e.

## M13 — More from today's integrations
- **M13a — Home Assistant**, split in two ([M13a1 spec](specs/m13a1-ha-cameras.md), [M13a2 spec](specs/m13a2-ha-history-climate.md)): camera entities on the image route 🔒 (deferred in M6d), a sensor history card (`chart`), climate and cover states read-only.
- **M13b — Unraid 🔒**, split in two ([M13b1 spec](specs/m13b1-unraid-system-shares.md), [M13b2 spec](specs/m13b2-unraid-ups-notifications.md)): CPU, memory and uptime (`gauge`/`status`), shares, UPS and notifications; needs more key permissions, listed in the docs.
- **M13c — AEMET**: pick the municipality by name (bundled INE list), hourly forecast, weather warnings.
- **M13d — Small ones**, split in two ([M13d1 spec](specs/m13d1-news-thumbnails.md), [M13d2 spec](specs/m13d2-youtube-handles-frigate-stats.md)): YouTube @handles, news thumbnails 🔒 (remote images, as M7-Q1), Frigate camera and detector stats.

## M14 — New integrations 🏛
Each one follows the `new-integration` skill: user-URL connection with a host-injected key (ADR 0019), fixtures from the official API docs, read-only unless said. 🔒 marks a way of signing in the host does not have yet (login with user and password, session cookie, token pairs) or a wider reach.
- **M14a — Downloads 🔒** ([spec](specs/m14a-downloads.md), ADR 0062), split in two: M14a1 session sign-in and qBittorrent (done), M14a2 Basic sign-in, Transmission and SABnzbd (`progress` queue + `stat` speed).
- **M14b — Network 🔒**, split in two ([M14b1 spec](specs/m14b1-pihole.md), [M14b2 spec](specs/m14b2-adguard-home.md)): Pi-hole, AdGuard Home (queries, blocked %, `chart`); no enable/disable action at first.
- **M14c — Jellyseerr/Overseerr & Tautulli**, split in two ([M14c1 spec](specs/m14c1-seerr.md), [M14c2 spec](specs/m14c2-tautulli.md)): pending requests, activity and history.
- **M14d — Plex 🔒** ([spec](specs/m14d-plex.md)): latest, now playing, libraries; a Plex token reaches the whole account.
- **M14e — Server 🔒**, split in two ([M14e1 spec](specs/m14e1-proxmox-portainer.md), [M14e2 spec](specs/m14e2-uptime-kuma-glances.md)): Proxmox (nodes, guests), Portainer (containers), Uptime Kuma (monitors), Glances (host usage).
- **M14f — Docker without Portainer 🔒** ([spec](specs/m14f-docker-socket-proxy.md)): through a socket proxy the user runs (ADR 0061 Q12); NaviDock never mounts the Docker socket.
- **M14g — Apps**, split in two: **M14g1** Immich and Paperless-ngx ([spec](specs/m14g1-immich-paperless.md), done); **M14g2** Nextcloud and Speedtest Tracker ([spec](specs/m14g2-nextcloud-speedtest.md), done).

## M15 — Tooling: a model per skill and agent
Independent of the product milestones and cheap, so it can run first: every later milestone then costs less. No new skill or agent is created; only the existing ones in `.claude/skills/` (`milestone`, `new-integration`, `documentation`, `playwright-cli`) and `.claude/agents/` (`architect`, `pr-reviewer`, `security-reviewer`, `ui-verifier`) are adapted, through their `model` setting and, in `milestone`, the model asked for at each delegated step.
- **Fable**: only work that needs deep reasoning (security review, a design that touches several subsystems or a public contract).
- **Opus**: plans and analysis (specs, ADRs, splitting a milestone, pull request review).
- **Sonnet**: implementation (TDD loops, a new integration, docs pages, UI checks in the browser).
- **Haiku**: reading and summarising files, searches, log and test-output summaries.
The chosen model per skill, agent and step is listed in one table in `docs/agents/`, so the rule is written once.
Done ([spec](specs/m15-model-per-skill.md)): the table is [`docs/agents/models.md`](https://github.com/juanfranem/navidock/blob/main/docs/agents/models.md); a docs test keeps it equal to the `model` line of every skill and agent.

## M16–M20 — From the Homarr and Heimdall comparison
Compared on 2026-12-09 with [Homarr](https://github.com/homarr-labs/homarr) (~95 integrations, ~65 widgets) and [Heimdall](https://github.com/linuxserver/Heimdall) (a launcher: ~155 "enhanced" app tiles that show one or two numbers each).
- **Where NaviDock is already better:** each integration page says what the key can reach, what guests see and how often it refreshes, and has a screenshot of every card; sign-in lockouts are guarded; all tests run on fixtures. Heimdall's stats are a subset of our `stat` cards.
- **Gaps:** (1) the docs are hard to browse: a flat table and a flat menu, no logos, no categories, no search; (2) almost everything is read-only, while Homarr lets allowed users pause downloads, pause DNS blocking, approve requests and start containers, behind a per-integration "Interact" permission; (3) our cards belong to one service, while Homarr's widgets belong to a kind of service (one downloads widget fed by any download client); (4) missing popular services and small widgets.
- **Not taken:** Readarr (retired upstream), Pi-hole v5 (no longer maintained), stock prices, Minecraft status and the "custom API" widget: niche, and a [plugin](plugins/README.md) covers them.

### M16 — Docs: integrations the Homarr way, with our cards
- **M16a — Integration catalog page** ([spec](specs/m16a-integration-catalog.md), [ADR 0070](adr/0070-integration-categories.md)): `docs/user/integrations.md` becomes a filterable grid grouped by category (Media, Media management, Downloads, Network, Servers and containers, Monitoring, Smart home and cameras, Apps, News/weather/calendars). Each tile: name, one line, a picture of its card (from `docs/images/cards/`), its card types and what guests see; a text filter. The category is a field of each built-in integration (one source for docs and UI). The menu is grouped the same way. A docs test fails when an integration has no category or tile. **Logos deferred:** no logo files until their source and licence are chosen (nothing may load from another site).
- **M16b — Page header template**: every integration page starts the same: category line (logo deferred, ADR 0070), one paragraph, then **Cards** (thumbnail, one line, link to the gallery and to its options), then the existing Connect / Key permissions / Options / Refresh / What guests see. A shared "Before you connect" block (reachable address, least-privilege key, Connections, Test) replaces the repeated text. A docs test checks every page has the header and lists exactly its card types. Spec: [m16b-integration-page-header](specs/m16b-integration-page-header.md).
- **M16c — Add-card picker by category** ([spec](specs/m16c-add-card-picker.md)): **+ Add card** groups card types by the same categories, with a search box and the integration logo; i18n `en`/`es`.

### M17 — Actions 🔒🏛
Today only Home Assistant and Unraid have buttons. Write actions open a new reach on the user's services, so the rules were asked first and answered by the maintainer in [#157](https://github.com/juanfranem/navidock/issues/157) (A A A B A, [ADR 0073](adr/0073-action-permissions.md)):
- **Q1 = A**: a new "Allow actions" switch on each connection, off by default, only for the new families; Home Assistant and Unraid keep working as today. **Q2 = A**: the new actions are for signed-in users only, and only while login is on (login off: no buttons), like Unraid; guests never. **Q3 = A**: no action that loses data (pause/resume, pause/resume DNS blocking, approve/decline, start/stop/restart; no delete).
- **M17a — the shared mechanism** ([spec](specs/m17a-action-permissions.md)): `connections[].allowActions` (schema v14), the `ActOptIn` action policy, refusal in the action route (`login_required`, `401`, `actions_disabled`) with nothing sent upstream, no `actions` in the values of callers who may not act, audit lines for each action and for each change of the switch, the switch in the connection dialog, one list of actions that ask for confirmation.

Then one milestone per family, reusing the action contract of M6b/M7d, all with the `ActOptIn` policy:
- **M17b** pause/resume a torrent or the whole queue (qBittorrent, Transmission, SABnzbd; on the single-client cards, not on the merged `downloads.queue`); **M17c** pause DNS blocking for 5 min/30 min/until resumed and resume (Pi-hole, AdGuard Home; one action name per duration); **M17d** approve/decline pending Seerr requests (**Q5 = A**: allowed under Q1/Q2, **decline asks for confirmation**); **M17e** start/stop/restart containers through Portainer and through Docker (**Q4 = B**: Docker only works when the user has enabled `POST` on a socket proxy used by NaviDock alone; the Docker docs page warns that `POST` lets anything that reaches the proxy create and change containers).

### M18 — Cards across services
Homarr's widgets read any service of a kind. We already merge several connections in `arr.upcoming` (ADR 0060); extend that.
- **M18a 🏛** one `downloads` card over any mix of qBittorrent, Transmission, SABnzbd (and M19b ones): merged queue and total speed; the architect decides whether a "kind" (e.g. `download-client`) becomes part of the integration contract so plugins can join it. Spec: [m18a-downloads-card.md](specs/m18a-downloads-card.md); decided in [ADR 0071](adr/0071-merged-downloads-card.md) (no kind: the card lists the built-ins it accepts, ADR 0060 as is).
- **M18b** one DNS card summing a Pi-hole and an AdGuard Home server. Spec: [m18b-dns-card.md](specs/m18b-dns-card.md); [ADR 0072](adr/0072-merged-dns-card.md) (ADR 0071 applies); **M18c** one calendar with iCal events, \*arr releases and Home Assistant calendars; **M18d** one "now playing" over Jellyfin, Plex and Emby.

### M19 — New integrations
Chosen by how often they appear in homelabs and in Homarr/Heimdall; each follows the `new-integration` skill, read-only first.
- **M19a1** Emby (latest, now playing, libraries; Jellyfin-like API). **M19a2** Navidrome (now playing, counts). **M19a3** Audiobookshelf (libraries, listening stats). (M19a was split so each PR holds one integration.)
- **M19b 🔒** NZBGet (JSON-RPC, Basic) and Deluge (session cookie, password only). NZBGet and Deluge shipped (also in the merged downloads card, [spec](specs/m19b-nzbget-deluge.md)); Deluge signs in through the host session ([ADR 0082](adr/0082-session-json-rpc-password-list.md), issue #180 = A).
- **M19c** Jackett (indexer status) and Tdarr (transcode queue and saved space).
- **M19d 🔒** TrueNAS (pools, disks, alerts), Synology DSM (volumes, CPU/RAM; user + password, maybe 2FA), OpenMediaVault (system, disks; user + password), NUT / PeaNUT (UPS for anyone without Unraid). Split in two, all read-only, open security questions Q1–Q4 in the [M19d1 spec](specs/m19d1-truenas-nut.md#open-security-questions):
  - **M19d1** NUT through PeaNUT's HTTP API ([ADR 0076](adr/0076-nut-through-peanut.md); upsd over TCP is Q2) and TrueNAS 25.04+ over JSON-RPC on a WebSocket ([ADR 0077](adr/0077-truenas-json-rpc-websocket.md); REST is gone in TrueNAS 26). PeaNUT ships first; TrueNAS follows (Q1 A decided in #187: API key in the sign-in message, wss only).
  - **M19d2** Synology DSM and OpenMediaVault ([spec](specs/m19d2-synology-openmediavault.md)): both need a password session sign-in the host cannot express yet (Q3) and Synology 2FA (Q4).
- **M19e1** Beszel (systems grid), Gatus and Healthchecks (check status).
- **M19e2** Scrutiny (disk SMART health), What's Up Docker (containers with an update).
- **M19f 🔒** Technitium DNS (as Pi-hole), UniFi controller (clients, devices, WAN), OPNsense/pfSense (gateways, traffic; key + secret), Traefik (routers and services status). Split in four, all read-only, open security questions Q1–Q5 (#190) in the [M19f1 spec](specs/m19f1-technitium.md#open-security-questions):
  - **M19f1** Technitium DNS: Bearer API token, summary + activity, third source of `dns.summary` ([ADR 0079](adr/0079-technitium-dns-source.md)). Not blocked; pausing (Q5) stays out.
  - **M19f2** UniFi through the official Network Integration API with an API key, Network 9.0+ ([ADR 0078](adr/0078-unifi-integration-api.md)): devices, clients, gateway, WAN chart. Not blocked; a password login for older controllers is Q1 (shares #187 Q3).
  - **M19f3** OPNsense gateways and traffic (rates from counters, [ADR 0080](adr/0080-rates-from-counters.md)); waits on Q2 (key + secret as Basic). pfSense has no supported API to use today (Q3).
  - **M19f4** Traefik overview and problems; waits on Q4 (API exposure, optional Basic).
- **M19g** ntfy and Gotify: the latest notifications of chosen topics/apps (`list` view) ✅ (M19g, `ntfy.messages` and `gotify.messages`, both private cards).

### M20 — Widgets without a service
- **M20a** ([spec](specs/m20a-releases.md), done) Releases: the latest release of up to 10 chosen GitHub repositories, with the date (fixed origin `api.github.com`, optional token as a header secret, rate-limited; same outbound rules as YouTube). Container images split off to M20e.
- **M20e** ([spec](specs/m20e-image-releases.md), doing) Releases of container images: the newest version tag of up to 10 public Docker Hub or GHCR images, card `images.releases` (two fixed origins, no account; ADR 0074). "Newest" is the highest stable version-looking tag, variants and pre-releases ranked or skipped by fixed rules (ADR 0075). Registry tokens (private images) are an open security question in the spec.
- **M20b** ([spec](specs/m20b-air-quality.md), done): air quality & UV from Open-Meteo's air-quality API (no key): card `openmeteo.air-quality` (`list` + `stat`, European AQI and UV bands as text, PM2.5, PM10).
- **M20c** ([spec](specs/m20c-countdown-world-clocks.md), done) Countdown to a date (`countdown` card), and a clock card with up to 6 cities (`clock.zones`).
- **M20d 🔒** ([spec](specs/m20d-iframe.md), done; #179 = A, ADR 0084) Embedded page: an iframe of a user URL. Widens `frame-src` in the Content-Security-Policy, so which addresses are allowed is a maintainer decision.
